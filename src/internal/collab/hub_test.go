package collab

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const testTimeout = 5 * time.Second

type testServer struct {
	*httptest.Server
	hub     *Hub
	allowed atomic.Bool
}

func newTestServer(t *testing.T, tweak func(*limits)) *testServer {
	t.Helper()
	s := &testServer{hub: NewHub()}
	s.allowed.Store(true)
	if tweak != nil {
		tweak(&s.hub.limits)
	}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		name := r.URL.Query().Get("user")
		s.hub.Serve(r.Context(), conn, strings.TrimPrefix(r.URL.Path, "/"), User{ID: "id-" + name, Name: name},
			func(context.Context) bool { return s.allowed.Load() })
	}))
	t.Cleanup(s.Close)
	return s
}

type testClient struct {
	t    *testing.T
	conn *websocket.Conn
}

func (s *testServer) connect(t *testing.T, page, user string) *testClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL, "http")+"/"+page+"?user="+user, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.SetReadLimit(maxMessageBytes)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return &testClient{t: t, conn: conn}
}

func (c *testClient) send(kind byte, payload []byte) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	if err := c.conn.Write(ctx, websocket.MessageBinary, frame(kind, payload)); err != nil {
		c.t.Fatalf("send 0x%02x: %v", kind, err)
	}
}

// expect reads the next message, which must have the given type.
func (c *testClient) expect(kind byte) []byte {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	typ, data, err := c.conn.Read(ctx)
	if err != nil {
		c.t.Fatalf("waiting for 0x%02x: %v", kind, err)
	}
	if typ != websocket.MessageBinary || len(data) == 0 {
		c.t.Fatalf("waiting for 0x%02x: got %v message with %d bytes", kind, typ, len(data))
	}
	if data[0] != kind {
		c.t.Fatalf("waiting for 0x%02x: got 0x%02x %q", kind, data[0], data[1:])
	}
	return data[1:]
}

func (c *testClient) expectBytes(kind byte, want string) {
	c.t.Helper()
	if got := c.expect(kind); string(got) != want {
		c.t.Fatalf("0x%02x payload = %q, want %q", kind, got, want)
	}
}

func (c *testClient) expectClose(code websocket.StatusCode) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	for {
		_, _, err := c.conn.Read(ctx)
		if err == nil {
			continue
		}
		if got := websocket.CloseStatus(err); got != code {
			c.t.Fatalf("close status = %v (%v), want %v", got, err, code)
		}
		return
	}
}

func expectJSON[T any](c *testClient, kind byte) T {
	c.t.Helper()
	var v T
	if err := json.Unmarshal(c.expect(kind), &v); err != nil {
		c.t.Fatalf("0x%02x payload: %v", kind, err)
	}
	return v
}

func (c *testClient) expectReady(hasState bool, peers ...string) readyPayload {
	c.t.Helper()
	ready := expectJSON[readyPayload](c, MsgReady)
	if ready.HasState != hasState {
		c.t.Fatalf("hasState = %v, want %v", ready.HasState, hasState)
	}
	expectPeers(c.t, ready.Peers, peers...)
	return ready
}

func (c *testClient) expectPresence(peers ...string) presencePayload {
	c.t.Helper()
	p := expectJSON[presencePayload](c, MsgPresence)
	expectPeers(c.t, p.Peers, peers...)
	return p
}

func expectPeers(t *testing.T, got []Peer, want ...string) {
	t.Helper()
	names := make([]string, len(got))
	for i, p := range got {
		names[i] = p.Name
	}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("peers = %v, want %v", names, want)
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(testTimeout); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

// seededPair returns two clients that share a room containing the update "seed".
func seededPair(t *testing.T, s *testServer) (a, b *testClient) {
	t.Helper()
	a = s.connect(t, "page", "ann")
	a.expectReady(false, "ann")
	a.send(MsgSync, []byte("seed"))
	eventually(t, "seed stored", func() bool {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		return s.hub.rooms["page"].seeded
	})
	b = s.connect(t, "page", "ben")
	b.expectBytes(MsgSync, "seed")
	b.expectReady(true, "ann", "ben")
	a.expectPresence("ann", "ben")
	return a, b
}

func TestSyncRelayAndReplay(t *testing.T) {
	s := newTestServer(t, nil)
	a, b := seededPair(t, s)

	a.send(MsgSync, []byte{0, 1, 0xff})
	b.expectBytes(MsgSync, "\x00\x01\xff")
	b.send(MsgSync, []byte("from ben"))
	a.expectBytes(MsgSync, "from ben") // and not an echo of its own update

	c := s.connect(t, "page", "cat")
	c.expectBytes(MsgSync, "seed")
	c.expectBytes(MsgSync, "\x00\x01\xff")
	c.expectBytes(MsgSync, "from ben")
	ready := c.expectReady(true, "ann", "ben", "cat")
	if ready.Self != ready.Peers[2].ID || ready.Color != ready.Peers[2].Color {
		t.Errorf("ready does not identify the client: %+v", ready)
	}

	other := s.connect(t, "other", "dan")
	other.expectReady(false, "dan")
	if n := s.hub.Rooms(); n != 2 {
		t.Errorf("rooms = %d, want 2", n)
	}
}

func TestPeersGetDistinctColors(t *testing.T) {
	s := newTestServer(t, nil)
	seen := map[string]bool{}
	for i := range palette {
		s.connect(t, "page", "ann")
		eventually(t, "joined", func() bool {
			s.hub.mu.Lock()
			defer s.hub.mu.Unlock()
			r := s.hub.rooms["page"]
			return r != nil && len(r.clients) == i+1
		})
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	for _, p := range s.hub.rooms["page"].peers() {
		if seen[p.Color] {
			t.Errorf("color %s assigned twice", p.Color)
		}
		seen[p.Color] = true
	}
}

func TestAwarenessRelayAndDisconnect(t *testing.T) {
	s := newTestServer(t, nil)
	a, b := seededPair(t, s)

	a.send(MsgHello, []byte(`{"awarenessClientId":4294967295}`))
	a.send(MsgAwareness, []byte("cursor 1"))
	a.send(MsgAwareness, []byte("cursor 2"))
	b.expectBytes(MsgAwareness, "cursor 1")
	b.expectBytes(MsgAwareness, "cursor 2")

	// Only the latest state is replayed.
	c := s.connect(t, "page", "cat")
	c.expectBytes(MsgSync, "seed")
	c.expectBytes(MsgAwareness, "cursor 2")
	c.expectReady(true, "ann", "ben", "cat")
	b.expectPresence("ann", "ben", "cat")

	_ = a.conn.Close(websocket.StatusNormalClosure, "")
	for _, peer := range []*testClient{b, c} {
		left := peer.expectPresence("ben", "cat")
		if left.RemovedAwarenessClientID == nil || *left.RemovedAwarenessClientID != 4294967295 {
			t.Errorf("removedAwarenessClientId = %v", left.RemovedAwarenessClientID)
		}
	}

	// Its cursor is gone for people who join later, too. An abrupt disconnect counts as leaving.
	_ = c.conn.CloseNow()
	if left := b.expectPresence("ben"); left.RemovedAwarenessClientID != nil {
		t.Errorf("client without hello reported awareness id %d", *left.RemovedAwarenessClientID)
	}
	d := s.connect(t, "page", "dan")
	d.expectBytes(MsgSync, "seed")
	d.expectReady(true, "ben", "dan")
}

func TestEmptyRoomIsRemoved(t *testing.T) {
	s := newTestServer(t, nil)
	a, b := seededPair(t, s)
	_ = a.conn.Close(websocket.StatusNormalClosure, "")
	_ = b.conn.Close(websocket.StatusNormalClosure, "")
	eventually(t, "room removed", func() bool { return s.hub.Rooms() == 0 })

	c := s.connect(t, "page", "cat")
	c.expectReady(false, "cat")
}

// Two people opening a page at the same moment must not both insert its content.
func TestSimultaneousJoinSeedsOnce(t *testing.T) {
	s := newTestServer(t, nil)
	a := s.connect(t, "page", "ann")
	a.expectReady(false, "ann")
	b := s.connect(t, "page", "ben")
	a.expectPresence("ann", "ben")
	c := s.connect(t, "page", "cat")
	a.expectPresence("ann", "ben", "cat")
	b.expectPresence("ann", "ben", "cat")

	// The first client leaves without having sent anything: the next one takes over.
	_ = a.conn.Close(websocket.StatusNormalClosure, "")
	b.expectPresence("ben", "cat")
	b.expectReady(false, "ben", "cat")
	c.expectPresence("ben", "cat")

	b.send(MsgSync, []byte("seed"))
	c.expectBytes(MsgSync, "seed")
	c.expectReady(true, "ben", "cat")
}

func TestUnresponsiveSeederIsReplaced(t *testing.T) {
	s := newTestServer(t, func(l *limits) { l.seedTimeout = 50 * time.Millisecond })
	a := s.connect(t, "page", "ann")
	a.expectReady(false, "ann")
	time.Sleep(100 * time.Millisecond) // being alone is no reason to be disconnected
	b := s.connect(t, "page", "ben")
	a.expectPresence("ann", "ben")
	a.expectClose(websocket.StatusTryAgainLater)
	b.expectPresence("ben")
	b.expectReady(false, "ben")
}

func TestSavedAndTitle(t *testing.T) {
	s := newTestServer(t, nil)
	a, b := seededPair(t, s)

	a.send(MsgTitleUpdate, []byte(`{"title":"Draft <title>"}`))
	if got := expectJSON[titlePayload](b, MsgTitleUpdate); got.Title != "Draft <title>" {
		t.Errorf("title = %q", got.Title)
	}
	c := s.connect(t, "page", "cat")
	c.expectBytes(MsgSync, "seed")
	if ready := c.expectReady(true, "ann", "ben", "cat"); ready.Title == nil || *ready.Title != "Draft <title>" {
		t.Errorf("ready title = %v", ready.Title)
	}
	b.expectPresence("ann", "ben", "cat")

	a.send(MsgPageSaved, []byte(`not json`))
	a.send(MsgPageSaved, []byte(`{"version":7,"title":"Final","updatedBy":"somebody else","updatedAt":"2026-01-02T03:04:05Z"}`))
	want := savedPayload{Version: 7, Title: "Final", UpdatedBy: "ann", UpdatedAt: "2026-01-02T03:04:05Z"}
	if got := expectJSON[savedPayload](b, MsgPageSaved); got != want {
		t.Errorf("saved = %+v, want %+v", got, want)
	}
}

func TestResetRoom(t *testing.T) {
	s := newTestServer(t, nil)
	a, b := seededPair(t, s)
	other := s.connect(t, "other", "cat")
	other.expectReady(false, "cat")

	s.hub.ResetRoom("page")
	s.hub.ResetRoom("no such page")
	a.expectClose(StatusReset)
	b.expectClose(StatusReset)

	// The old state is gone, and clients that are still disconnecting don't affect the new room.
	c := s.connect(t, "page", "cat")
	c.expectReady(false, "cat")
	c.send(MsgSync, []byte("restored"))
	d := s.connect(t, "page", "dan")
	d.expectBytes(MsgSync, "restored")
	d.expectReady(true, "cat", "dan")

	other.send(MsgSync, []byte("still here"))
	if n := s.hub.Rooms(); n != 2 {
		t.Errorf("rooms = %d, want 2", n)
	}
}

func TestCompaction(t *testing.T) {
	s := newTestServer(t, func(l *limits) { l.compactUpdates = 3 })
	a, b := seededPair(t, s)
	for i := range 3 {
		a.send(MsgSync, fmt.Appendf(nil, "u%d", i))
		b.expectBytes(MsgSync, fmt.Sprintf("u%d", i))
	}
	a.expectBytes(MsgSnapshot, "")

	// Updates that arrive before the snapshot are not covered by it. Unsolicited snapshots are ignored.
	b.send(MsgSnapshot, []byte("bogus"))
	b.send(MsgSync, []byte("later"))
	a.expectBytes(MsgSync, "later")
	a.send(MsgSnapshot, []byte("merged"))
	a.send(MsgSync, []byte("after"))
	b.expectBytes(MsgSync, "after")

	c := s.connect(t, "page", "cat")
	for _, want := range []string{"merged", "later", "after"} {
		c.expectBytes(MsgSync, want)
	}
	c.expectReady(true, "ann", "ben", "cat")
}

func TestOversizedRoomIsClosed(t *testing.T) {
	s := newTestServer(t, func(l *limits) { l.maxRoomBytes = 1 << 20 })
	a, b := seededPair(t, s)
	a.send(MsgSync, bytes.Repeat([]byte("x"), 1<<20))
	a.expectClose(websocket.StatusServiceRestart)
	b.expectClose(websocket.StatusServiceRestart)
	if n := s.hub.Rooms(); n != 0 {
		t.Errorf("rooms = %d, want 0", n)
	}
}

func TestAccessIsCheckedWhileConnected(t *testing.T) {
	s := newTestServer(t, func(l *limits) { l.pingInterval = time.Hour })
	a, b := seededPair(t, s)
	s.hub.Recheck("page")
	a.send(MsgTitleUpdate, []byte(`{"title":"allowed"}`))
	s.allowed.Store(false)
	s.hub.Recheck("page")
	a.expectClose(StatusRevoked)
	b.expectClose(StatusRevoked)
	eventually(t, "room removed", func() bool { return s.hub.Rooms() == 0 })

	s = newTestServer(t, func(l *limits) { l.pingInterval = 20 * time.Millisecond })
	a, _ = seededPair(t, s)
	s.allowed.Store(false)
	a.expectClose(StatusRevoked)
}

// Meant for the race detector: many clients talking, joining, leaving and being reset at once.
func TestConcurrentUse(t *testing.T) {
	s := newTestServer(t, func(l *limits) { l.compactUpdates = 10 })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				url := fmt.Sprintf("ws%s/page%d?user=u%d", strings.TrimPrefix(s.URL, "http"), i%2, i)
				conn, _, err := websocket.Dial(ctx, url, nil)
				if err != nil {
					t.Errorf("dial: %v", err)
					return
				}
				go func() {
					for range 20 {
						if conn.Write(ctx, websocket.MessageBinary, []byte{MsgSync, 1, 2, 3}) != nil {
							return
						}
					}
					_ = conn.Close(websocket.StatusNormalClosure, "")
				}()
				for {
					if _, _, err := conn.Read(ctx); err != nil {
						if errors.Is(err, context.DeadlineExceeded) {
							t.Error("connection hung")
						}
						break
					}
				}
			}
		}()
	}
	for range 10 {
		time.Sleep(5 * time.Millisecond)
		s.hub.ResetRoom("page0")
		s.hub.Recheck("page1")
	}
	wg.Wait()
	eventually(t, "rooms removed", func() bool { return s.hub.Rooms() == 0 })
}

func TestSameOrigin(t *testing.T) {
	tests := []struct {
		name, origin, host string
		headers            map[string]string
		appURL             string
		distrustProxy      bool
		want               bool
	}{
		{name: "no origin", host: "wiki:3006", want: true},
		{name: "lan", origin: "http://192.168.1.20:3006", host: "192.168.1.20:3006", want: true},
		{name: "ipv6", origin: "http://[fd00::1]:3006", host: "[fd00::1]:3006", want: true},
		{name: "default port", origin: "http://wiki", host: "wiki:80", want: true},
		{name: "case", origin: "https://Wiki.Example.com", host: "wiki.example.com", want: true},
		{name: "other site", origin: "https://evil.example", host: "wiki.example.com"},
		{name: "other port on the same machine", origin: "http://192.168.1.20:8080", host: "192.168.1.20:3006"},
		{name: "lookalike", origin: "https://wiki.example.com.evil.example", host: "wiki.example.com"},
		{name: "opaque origin", origin: "null", host: "wiki.example.com"},
		{name: "proxy keeps host", origin: "https://wiki.example.com", host: "wiki.example.com",
			headers: map[string]string{"X-Forwarded-Proto": "https"}, want: true},
		{name: "proxy omits the default port", origin: "https://wiki.example.com:443", host: "wiki.example.com",
			headers: map[string]string{"X-Forwarded-For": "10.0.0.1"}, want: true},
		{name: "proxied other port", origin: "https://wiki.example.com:8443", host: "wiki.example.com",
			headers: map[string]string{"X-Forwarded-For": "10.0.0.1", "X-Forwarded-Proto": "https"}},
		{name: "proxied other port via forwarded host", origin: "https://wiki.example.com:8443", host: "wiki-docker:8080",
			headers: map[string]string{"X-Forwarded-Host": "wiki.example.com"}},
		{name: "forwarded host keeps port", origin: "https://wiki.example.com:8443", host: "wiki-docker:8080",
			headers: map[string]string{"X-Forwarded-Host": "wiki.example.com:8443"}, want: true},
		{name: "proxy drops port, app url names it", origin: "https://wiki.example.com:8443", host: "wiki.example.com",
			headers: map[string]string{"X-Forwarded-Proto": "https"}, appURL: "https://wiki.example.com:8443", want: true},
		{name: "app url other port", origin: "https://wiki.example.com:8443", host: "wiki-docker:8080", appURL: "https://wiki.example.com"},
		{name: "proxy replaces host", origin: "https://wiki.example.com", host: "wiki-docker:8080",
			headers: map[string]string{"X-Forwarded-Host": "wiki.example.com, inner"}, want: true},
		{name: "untrusted proxy", origin: "https://wiki.example.com", host: "wiki-docker:8080",
			headers: map[string]string{"X-Forwarded-Host": "wiki.example.com"}, distrustProxy: true},
		{name: "proxied other site", origin: "https://evil.example", host: "wiki-docker:8080",
			headers: map[string]string{"X-Forwarded-Host": "wiki.example.com", "X-Forwarded-Proto": "https"}},
		{name: "app url", origin: "https://wiki.example.com", host: "wiki-docker:8080", appURL: "https://wiki.example.com", want: true},
		{name: "app url other scheme", origin: "http://wiki.example.com", host: "wiki-docker:8080", appURL: "https://wiki.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = tt.host
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			if got := SameOrigin(r, tt.appURL, !tt.distrustProxy); got != tt.want {
				t.Errorf("SameOrigin = %v, want %v", got, tt.want)
			}
		})
	}
}
