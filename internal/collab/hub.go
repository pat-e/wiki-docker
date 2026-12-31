// Package collab relays live editing sessions between browsers.
//
// The server never interprets the documents: Yjs updates are opaque bytes that are kept for as long as a page
// has editors and replayed to whoever joins. Saving still goes through the regular pages API.
package collab

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Every message is binary: one type byte followed by the payload.
const (
	MsgSync        byte = 0x00 // Yjs update, relayed and kept for later joiners
	MsgAwareness   byte = 0x01 // Yjs awareness (cursor) update, latest one kept per client
	MsgHello       byte = 0x02 // client → server: {"awarenessClientId": n}
	MsgReady       byte = 0x03 // server → client: replay is complete
	MsgPresence    byte = 0x04 // server → room: who is here
	MsgPageSaved   byte = 0x05 // someone stored the page
	MsgTitleUpdate byte = 0x06 // live title
	MsgSnapshot    byte = 0x07 // server → client: please compact (no payload); client → server: full Yjs state
)

// Close codes in the application range, so that clients can tell a deliberate close from a lost connection.
const (
	StatusReset   websocket.StatusCode = 4001 // the page was restored or deleted; local state is obsolete
	StatusRevoked websocket.StatusCode = 4003 // the user may no longer edit the page
)

const (
	maxMessageBytes = 16 << 20
	maxQueueBytes   = 48 << 20 // per client; a reader this far behind is better off reconnecting
	maxTitleBytes   = 4 << 10
	writeTimeout    = 15 * time.Second
)

type limits struct {
	// Above either of these, a client is asked for a snapshot that replaces the individual updates.
	compactUpdates, compactBytes int
	// Updates can't be dropped without corrupting the document for later joiners. A room that outgrows this
	// is closed instead: its clients reconnect and start a new one from their merged state.
	maxRoomBytes int
	// How long the first client may take to provide the initial content while others wait for it.
	seedTimeout time.Duration
	// Keeps proxies from closing idle connections, and is how often access is checked again.
	pingInterval time.Duration
}

var defaultLimits = limits{
	compactUpdates: 2000,
	compactBytes:   2 << 20,
	maxRoomBytes:   64 << 20,
	seedTimeout:    10 * time.Second,
	pingInterval:   25 * time.Second,
}

// User identifies the person behind a connection.
type User struct {
	ID   string
	Name string
}

// Peer is one connection in a room; the same user can be present more than once.
type Peer struct {
	ID                string  `json:"id"`
	UserID            string  `json:"userId"`
	Name              string  `json:"name"`
	Color             string  `json:"color"`
	AwarenessClientID *uint64 `json:"awarenessClientId,omitempty"`
}

type helloPayload struct {
	AwarenessClientID *uint64 `json:"awarenessClientId"`
}

type readyPayload struct {
	HasState bool   `json:"hasState"`
	Self     string `json:"self"`
	Color    string `json:"color"`
	Peers    []Peer `json:"peers"`
	// Title is the unsaved live title, when somebody changed it.
	Title *string `json:"title,omitempty"`
}

type presencePayload struct {
	Peers                    []Peer  `json:"peers"`
	RemovedAwarenessClientID *uint64 `json:"removedAwarenessClientId,omitempty"`
}

type savedPayload struct {
	Version   int    `json:"version"`
	Title     string `json:"title"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`
}

type titlePayload struct {
	Title string `json:"title"`
}

// Mid-tone colours: white text is readable on them, and they stand out on both the light and the dark page.
var palette = []string{
	"#2563eb", "#d1306a", "#0f7f5f", "#b8500b", "#7c4ddb", "#0b7a96", "#c4342d", "#8a6508", "#a336b5", "#4a7a1c",
}

type client struct {
	peer  Peer
	conn  *websocket.Conn
	ready bool // guarded by Hub.mu

	mu         sync.Mutex
	queue      [][]byte
	queueBytes int
	wake       chan struct{}
	recheck    chan struct{}
	closing    chan struct{} // closed once, after closeCode and closeText are set
	closeCode  websocket.StatusCode
	closeText  string
}

// send queues a message without blocking, so one slow connection can't stall the room.
func (c *client) send(msg []byte) {
	if c.isClosing() {
		return
	}
	c.mu.Lock()
	c.queue = append(c.queue, msg)
	c.queueBytes += len(msg)
	overflow := c.queueBytes > maxQueueBytes
	c.mu.Unlock()
	if overflow {
		c.close(websocket.StatusTryAgainLater, "connection too slow")
		return
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *client) isClosing() bool {
	select {
	case <-c.closing:
		return true
	default:
		return false
	}
}

func (c *client) take() [][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	batch := c.queue
	c.queue, c.queueBytes = nil, 0
	return batch
}

// close asks the connection's writer to send a close frame. It never blocks.
func (c *client) close(code websocket.StatusCode, reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.isClosing() {
		c.closeCode, c.closeText = code, reason
		close(c.closing)
	}
}

type room struct {
	clients []*client // in join order
	seeded  bool
	// seeder is the client expected to provide the initial content of a room that has none.
	seeder    *client
	updates   [][]byte
	bytes     int
	awareness map[*client][]byte
	title     *string

	// While a snapshot is pending, it will replace updates[:snapshotUpTo].
	snapshotFrom *client
	snapshotUpTo int
	// Raised after each compaction, so a document that is large by itself isn't compacted over and over.
	compactAtBytes int
}

// Hub manages one room per page that is being edited. It is safe for concurrent use.
type Hub struct {
	mu     sync.Mutex
	rooms  map[string]*room
	nextID uint64
	limits limits
}

func NewHub() *Hub {
	return &Hub{rooms: map[string]*room{}, limits: defaultLimits}
}

// Serve runs an accepted connection until it ends. authorize is called periodically (and after Recheck);
// returning false disconnects the client.
func (h *Hub) Serve(ctx context.Context, conn *websocket.Conn, pageID string, user User, authorize func(context.Context) bool) {
	conn.SetReadLimit(maxMessageBytes)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	c := &client{
		conn:    conn,
		wake:    make(chan struct{}, 1),
		recheck: make(chan struct{}, 1),
		closing: make(chan struct{}),
	}
	h.join(pageID, c, user)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer cancel()
		c.writeLoop(ctx)
	}()
	go func() {
		defer wg.Done()
		c.watch(ctx, h.limits.pingInterval, authorize)
	}()

	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			break
		}
		if kind == websocket.MessageBinary && len(data) > 0 {
			h.receive(pageID, c, data)
		}
	}
	h.leave(pageID, c)
	cancel()
	wg.Wait()
	_ = conn.CloseNow()
}

func (c *client) writeLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.closing:
			_ = c.conn.Close(c.closeCode, c.closeText)
			return
		case <-c.wake:
			for _, msg := range c.take() {
				wctx, cancel := context.WithTimeout(ctx, writeTimeout)
				err := c.conn.Write(wctx, websocket.MessageBinary, msg)
				cancel()
				if err != nil {
					return
				}
			}
		}
	}
}

// watch notices connections that died silently and users who lost access while connected.
func (c *client) watch(ctx context.Context, every time.Duration, authorize func(context.Context) bool) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.closing:
			return
		case <-c.recheck:
		case <-ticker.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.conn.Ping(pctx)
			cancel()
			if err != nil {
				c.close(websocket.StatusGoingAway, "connection lost")
				return
			}
		}
		if authorize != nil && !authorize(ctx) && ctx.Err() == nil {
			c.close(StatusRevoked, "access revoked")
			return
		}
	}
}

func (h *Hub) join(pageID string, c *client, user User) {
	h.mu.Lock()
	defer h.mu.Unlock()

	r := h.rooms[pageID]
	if r == nil {
		r = &room{awareness: map[*client][]byte{}, compactAtBytes: h.limits.compactBytes}
		h.rooms[pageID] = r
	}
	h.nextID++
	c.peer = Peer{ID: strconv.FormatUint(h.nextID, 10), UserID: user.ID, Name: user.Name, Color: r.pickColor(user.ID)}
	r.clients = append(r.clients, c)
	r.broadcast(c, encodeJSON(MsgPresence, presencePayload{Peers: r.peers()}))

	switch {
	case r.seeded:
		for _, u := range r.updates {
			c.send(frame(MsgSync, u))
		}
		for _, a := range r.awareness {
			c.send(frame(MsgAwareness, a))
		}
		r.markReady(c, true)
	case r.seeder == nil:
		h.assignSeeder(r, c)
	default:
		// Two clients that both start from the saved page would each insert its full content. This one waits
		// for the first client's version and gets its Ready message together with it.
		for _, a := range r.awareness {
			c.send(frame(MsgAwareness, a))
		}
		h.limitSeeding(r)
	}
}

func (h *Hub) assignSeeder(r *room, c *client) {
	r.seeder = c
	r.markReady(c, false)
	if len(r.clients) > 1 {
		h.limitSeeding(r)
	}
}

// limitSeeding makes sure that clients waiting for the seeder don't wait forever.
func (h *Hub) limitSeeding(r *room) {
	c := r.seeder
	time.AfterFunc(h.limits.seedTimeout, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if !r.seeded && r.seeder == c {
			c.close(websocket.StatusTryAgainLater, "no initial content received")
		}
	})
}

func (h *Hub) leave(pageID string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	r := h.rooms[pageID]
	if r == nil || !r.remove(c) { // the room was reset
		return
	}
	if len(r.clients) == 0 {
		delete(h.rooms, pageID)
		return
	}
	r.broadcast(nil, encodeJSON(MsgPresence, presencePayload{
		Peers:                    r.peers(),
		RemovedAwarenessClientID: c.peer.AwarenessClientID,
	}))
	if r.seeder == c && !r.seeded {
		h.assignSeeder(r, r.clients[0])
	}
}

func (h *Hub) receive(pageID string, c *client, data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()

	r := h.rooms[pageID]
	if r == nil || !r.has(c) || c.isClosing() {
		return
	}
	kind, payload := data[0], data[1:]
	switch kind {
	case MsgSync:
		// Updates sent before Ready would belong to a document that this room may not share.
		if !c.ready || len(payload) == 0 {
			return
		}
		r.updates = append(r.updates, payload)
		r.bytes += len(payload)
		r.broadcast(c, data)
		if !r.seeded {
			r.seeded, r.seeder = true, nil
			for _, other := range r.clients {
				if !other.ready {
					r.markReady(other, true)
				}
			}
		}
		h.compact(pageID, r, c)

	case MsgSnapshot:
		if r.snapshotFrom != c || len(payload) == 0 {
			return
		}
		// Messages arrive in order, so the sender had applied everything up to the request.
		rest := r.updates[r.snapshotUpTo:]
		r.updates = append([][]byte{payload}, rest...)
		r.bytes = 0
		for _, u := range r.updates {
			r.bytes += len(u)
		}
		r.compactAtBytes = max(h.limits.compactBytes, 2*len(payload))
		r.snapshotFrom = nil

	case MsgAwareness:
		if len(payload) == 0 {
			return
		}
		r.awareness[c] = payload
		r.broadcast(c, data)

	case MsgHello:
		var hello helloPayload
		if json.Unmarshal(payload, &hello) == nil {
			c.peer.AwarenessClientID = hello.AwarenessClientID
		}

	case MsgPageSaved:
		var saved savedPayload
		if json.Unmarshal(payload, &saved) != nil || saved.Version < 1 || len(saved.Title) > maxTitleBytes {
			return
		}
		saved.UpdatedBy = c.peer.Name
		r.title = &saved.Title
		r.broadcast(c, encodeJSON(MsgPageSaved, saved))

	case MsgTitleUpdate:
		var title titlePayload
		if json.Unmarshal(payload, &title) != nil || len(title.Title) > maxTitleBytes {
			return
		}
		r.title = &title.Title
		r.broadcast(c, encodeJSON(MsgTitleUpdate, title))
	}
}

// compact keeps the update log of a long session short with the help of the client that sent the last update.
func (h *Hub) compact(pageID string, r *room, c *client) {
	if r.bytes > h.limits.maxRoomBytes {
		h.closeRoom(pageID, websocket.StatusServiceRestart, "session restarted")
		return
	}
	if r.snapshotFrom != nil || (len(r.updates) <= h.limits.compactUpdates && r.bytes <= r.compactAtBytes) || len(r.updates) < 2 {
		return
	}
	r.snapshotFrom, r.snapshotUpTo = c, len(r.updates)
	c.send([]byte{MsgSnapshot})
}

// ResetRoom disconnects everyone from a page and forgets its unsaved state. Call it when the stored page was
// replaced or removed, which the live document knows nothing about.
func (h *Hub) ResetRoom(pageID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closeRoom(pageID, StatusReset, "page was reset")
}

func (h *Hub) closeRoom(pageID string, code websocket.StatusCode, reason string) {
	r := h.rooms[pageID]
	if r == nil {
		return
	}
	delete(h.rooms, pageID)
	for _, c := range r.clients {
		c.close(code, reason)
	}
}

// Recheck verifies the access of everyone on a page right away, after its permissions changed.
func (h *Hub) Recheck(pageID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.rooms[pageID]; r != nil {
		for _, c := range r.clients {
			select {
			case c.recheck <- struct{}{}:
			default:
			}
		}
	}
}

// Rooms returns the number of pages that are being edited.
func (h *Hub) Rooms() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}

func (r *room) has(c *client) bool {
	for _, other := range r.clients {
		if other == c {
			return true
		}
	}
	return false
}

func (r *room) remove(c *client) bool {
	for i, other := range r.clients {
		if other == c {
			r.clients = append(r.clients[:i:i], r.clients[i+1:]...)
			delete(r.awareness, c)
			if r.snapshotFrom == c {
				r.snapshotFrom = nil
			}
			return true
		}
	}
	return false
}

func (r *room) markReady(c *client, hasState bool) {
	c.ready = true
	c.send(encodeJSON(MsgReady, readyPayload{
		HasState: hasState,
		Self:     c.peer.ID,
		Color:    c.peer.Color,
		Peers:    r.peers(),
		Title:    r.title,
	}))
}

func (r *room) broadcast(except *client, msg []byte) {
	for _, c := range r.clients {
		if c != except {
			c.send(msg)
		}
	}
}

func (r *room) peers() []Peer {
	list := make([]Peer, len(r.clients))
	for i, c := range r.clients {
		list[i] = c.peer
	}
	return list
}

// pickColor starts at a position derived from the user, so people usually keep their colour, and takes the
// least used one from there on.
func (r *room) pickColor(userID string) string {
	used := map[string]int{}
	for _, c := range r.clients {
		used[c.peer.Color]++
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(userID))
	start := int(hash.Sum32() % uint32(len(palette)))
	best := palette[start]
	for i := range palette {
		if color := palette[(start+i)%len(palette)]; used[color] < used[best] {
			best = color
		}
	}
	return best
}

func frame(kind byte, payload []byte) []byte {
	msg := make([]byte, 0, len(payload)+1)
	return append(append(msg, kind), payload...)
}

func encodeJSON(kind byte, v any) []byte {
	payload, err := json.Marshal(v)
	if err != nil { // only plain structs are passed in
		panic(err)
	}
	return frame(kind, payload)
}
