package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pat-e/wiki-docker/internal/config"
	"github.com/pat-e/wiki-docker/internal/db"
	"github.com/pat-e/wiki-docker/internal/handlers"
)

// These tests drive the whole API against a real PostgreSQL server. They are skipped unless TEST_DATABASE_URL points
// to one where the user may create databases; every test gets a database of its own.

type testWiki struct {
	t     *testing.T
	pool  *pgxpool.Pool
	cfg   config.Config
	url   string
	admin *testClient
	space string
}

type testClient struct {
	t    *testing.T
	url  string
	http *http.Client
}

func newTestWiki(t *testing.T) *testWiki {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	name := "wiki_test_" + hex.EncodeToString(suffix)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		_ = conn.Close(ctx)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{DataDir: t.TempDir(), MaxUploadBytes: 1 << 20, SessionDays: 1, SecureCookies: "false"}
	srv := httptest.NewServer(New(pool, cfg))
	t.Cleanup(srv.Close)

	wiki := &testWiki{t: t, pool: pool, cfg: cfg, url: srv.URL}
	wiki.admin = wiki.client()
	wiki.admin.ok("POST", "/auth/setup", map[string]any{"siteTitle": "Test", "username": "admin", "displayName": "Admin", "password": "x"})
	wiki.space = wiki.newSpace("Test space")
	return wiki
}

func (tw *testWiki) client() *testClient {
	jar, _ := cookiejar.New(nil)
	return &testClient{t: tw.t, url: tw.url, http: &http.Client{Jar: jar}}
}

func (tw *testWiki) editor(name string) *testClient {
	tw.t.Helper()
	tw.admin.ok("POST", "/users", map[string]any{"username": name, "displayName": name, "password": "x", "role": "editor"})
	c := tw.client()
	c.ok("POST", "/auth/login", map[string]any{"identifier": name, "password": "x"})
	return c
}

func (tw *testWiki) newSpace(name string) string {
	tw.t.Helper()
	return str(tw.admin.ok("POST", "/spaces", map[string]any{"name": name}), "space", "id")
}

func (tw *testWiki) count(sql string, args ...any) int {
	tw.t.Helper()
	var n int
	if err := tw.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		tw.t.Fatal(err)
	}
	return n
}

func (tw *testWiki) exec(sql string, args ...any) {
	tw.t.Helper()
	if _, err := tw.pool.Exec(context.Background(), sql, args...); err != nil {
		tw.t.Fatal(err)
	}
}

func (tw *testWiki) filesOnDisk() int {
	entries, _ := os.ReadDir(filepath.Join(tw.cfg.DataDir, "uploads"))
	return len(entries)
}

func (tw *testWiki) purge() int {
	tw.t.Helper()
	n, err := handlers.New(tw.pool, tw.cfg).PurgeExpiredTrash(context.Background())
	if err != nil {
		tw.t.Fatal(err)
	}
	return n
}

type object = map[string]any

func (c *testClient) do(method, path string, body any) (int, object) {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.url+"/api"+path, bytes.NewReader(raw))
	return c.send(req)
}

func (c *testClient) send(req *http.Request) (int, object) {
	c.t.Helper()
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	var out object
	_ = json.Unmarshal(data, &out)
	return res.StatusCode, out
}

func (c *testClient) ok(method, path string, body any) object {
	c.t.Helper()
	status, out := c.do(method, path, body)
	if status < 200 || status > 299 {
		c.t.Fatalf("%s %s: status %d %v", method, path, status, out)
	}
	return out
}

func (c *testClient) want(status int, method, path string, body any) {
	c.t.Helper()
	if got, out := c.do(method, path, body); got != status {
		c.t.Errorf("%s %s: status %d, want %d %v", method, path, got, status, out)
	}
}

// page creates a page and returns its ID and slug.
func (c *testClient) page(space, parent, title, visibility string) (id, slug string) {
	c.t.Helper()
	body := object{
		"spaceId": space, "title": title, "visibility": visibility,
		"contentHtml": "<p>findme " + title + "</p>", "contentText": "findme " + title,
	}
	if parent != "" {
		body["parentId"] = parent
	}
	out := c.ok("POST", "/pages", body)
	return str(out, "page", "id"), str(out, "page", "slug")
}

// attach uploads a file and returns its path below /api.
func (c *testClient) attach(pageID string) string {
	c.t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	_ = form.WriteField("pageId", pageID)
	part, _ := form.CreateFormFile("file", "note.txt")
	_, _ = part.Write([]byte("hello " + pageID))
	_ = form.Close()
	req, _ := http.NewRequest("POST", c.url+"/api/attachments", &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	status, out := c.send(req)
	if status != http.StatusCreated {
		c.t.Fatalf("upload: status %d %v", status, out)
	}
	return strings.TrimPrefix(str(out, "attachment", "url"), "/api")
}

type trashEntry struct {
	id, parentTitle string
	children        int
}

func (c *testClient) trash() []trashEntry {
	c.t.Helper()
	entries := []trashEntry{}
	for _, raw := range c.ok("GET", "/trash", nil)["items"].([]any) {
		item := raw.(object)
		parentTitle, _ := item["parentTitle"].(string)
		entries = append(entries, trashEntry{item["id"].(string), parentTitle, int(item["childCount"].(float64))})
	}
	return entries
}

func (c *testClient) wantTrash(want ...trashEntry) {
	c.t.Helper()
	if got := c.trash(); !slices.Equal(got, want) {
		c.t.Errorf("trash = %v, want %v", got, want)
	}
}

func str(o object, keys ...string) string {
	var v any = o
	for _, k := range keys {
		m, _ := v.(object)
		v = m[k]
	}
	s, _ := v.(string)
	return s
}

func TestMigrationAppliesToExistingPages(t *testing.T) {
	tw := newTestWiki(t)
	if n := tw.count(`SELECT count(*) FROM pg_constraint WHERE conname = 'pages_space_id_slug_key'`); n != 0 {
		t.Error("the old unique constraint must be gone")
	}
	tw.admin.page(tw.space, "", "Same", "public")
	if _, err := tw.pool.Exec(context.Background(), `INSERT INTO pages (space_id, slug, title) VALUES ($1, 'same', 'Same')`, tw.space); err == nil {
		t.Error("two active pages must not share a slug")
	}
}

func TestSoftDeleteHidesPageEverywhere(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	top, _ := a.page(tw.space, "", "Top", "public")
	parent, parentSlug := a.page(tw.space, top, "Parent", "public")
	child, _ := a.page(tw.space, parent, "Child", "public")
	other, _ := a.page(tw.space, "", "Other", "public")
	file := a.attach(child)
	guest := tw.client()
	guest.want(200, "GET", file, nil)
	a.ok("GET", "/pages/"+child, nil) // visited

	a.ok("DELETE", "/pages/"+parent, nil)

	for _, id := range []string{parent, child} {
		a.want(404, "GET", "/pages/"+id, nil)
		a.want(404, "PUT", "/pages/"+id, object{"title": "x"})
		a.want(404, "PUT", "/pages/"+id+"/permissions", object{"visibility": "public"})
		a.want(404, "POST", "/pages/"+id+"/move", object{"setParent": true})
		a.want(404, "DELETE", "/pages/"+id, nil)
		a.want(404, "GET", "/pages/"+id+"/children", nil)
		a.want(404, "GET", "/pages/"+id+"/revisions", nil)
		a.want(404, "GET", "/pages/"+id+"/revisions/1", nil)
		a.want(404, "POST", "/pages/"+id+"/revisions/1/restore", nil)
		a.want(404, "GET", "/export/page/"+id, nil)
		a.want(404, "GET", "/ws/pages/"+id, nil)
		a.want(400, "POST", "/pages", object{"spaceId": tw.space, "parentId": id, "title": "x"})
		a.want(400, "POST", "/pages/"+other+"/move", object{"setParent": true, "parentId": id})
	}
	a.want(404, "GET", "/pages/by-slug/test-space/"+parentSlug, nil)
	a.want(404, "GET", file, nil)
	guest.want(404, "GET", file, nil)
	a.want(403, "DELETE", strings.TrimSuffix(file, "/note.txt"), nil)
	if tw.filesOnDisk() != 1 {
		t.Error("the attachment must stay on disk")
	}

	for _, path := range []string{"/spaces/" + tw.space + "/tree", "/pages/" + top + "/children?depth=0", "/search?q=findme", "/recent"} {
		raw, _ := json.Marshal(a.ok("GET", path, nil))
		if strings.Contains(string(raw), child) || strings.Contains(string(raw), parent) {
			t.Errorf("%s still contains deleted pages: %s", path, raw)
		}
	}
	for _, raw := range a.ok("GET", "/spaces", nil)["spaces"].([]any) {
		if s := raw.(object); s["id"] == tw.space && s["pageCount"] != 2.0 {
			t.Errorf("page count = %v, want 2", s["pageCount"])
		}
	}
	res, err := a.http.Get(tw.url + "/api/export/space/" + tw.space)
	if err != nil {
		t.Fatal(err)
	}
	zip, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if !bytes.Contains(zip, []byte("top")) && !bytes.Contains(zip, []byte("Top")) {
		t.Error("the export must contain the active page")
	}
	if bytes.Contains(bytes.ToLower(zip), []byte("child")) || bytes.Contains(zip, []byte("note.txt")) {
		t.Error("the export must not contain deleted pages")
	}

	a.wantTrash(trashEntry{parent, "", 1})
	guest.want(401, "GET", "/trash", nil)
	guest.want(401, "DELETE", "/trash", nil)
	guest.want(401, "DELETE", "/trash/"+parent, nil)
	guest.want(401, "POST", "/trash/"+parent+"/restore", nil)
}

func TestRestoreBringsSubtreeBack(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	top, _ := a.page(tw.space, "", "Top", "public")
	parent, _ := a.page(tw.space, top, "Parent", "public")
	child, _ := a.page(tw.space, parent, "Child", "private")
	file := a.attach(child)
	a.ok("DELETE", "/pages/"+parent, nil)

	out := a.ok("POST", "/trash/"+parent+"/restore", nil)
	if str(out, "page", "id") != parent || str(out, "page", "slug") != "parent" || str(out, "page", "spaceSlug") != "test-space" ||
		str(out, "page", "parentId") != top || out["restored"] != 2.0 {
		t.Errorf("restore = %v", out)
	}
	page := a.ok("GET", "/pages/"+child, nil)
	if str(page, "page", "parentId") != parent || str(page, "page", "visibility") != "private" {
		t.Errorf("child = %v", page)
	}
	a.want(200, "GET", file, nil)
	a.wantTrash()
	a.want(404, "POST", "/trash/"+parent+"/restore", nil)
	a.want(404, "DELETE", "/trash/"+parent, nil) // an active page can't be purged
	a.want(404, "DELETE", "/trash/not-a-uuid", nil)
}

func TestRestoreResolvesSlugConflicts(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	parent, parentSlug := a.page(tw.space, "", "Notes", "public")
	child, _ := a.page(tw.space, parent, "Details", "public")
	a.ok("DELETE", "/pages/"+parent, nil)

	newParent, newSlug := a.page(tw.space, "", "Notes", "public")
	if newSlug != parentSlug {
		t.Errorf("a page in the recycle bin must not reserve its slug: got %q", newSlug)
	}
	a.page(tw.space, newParent, "Details", "public")

	if out := a.ok("POST", "/trash/"+parent+"/restore", nil); str(out, "page", "slug") != "notes-2" {
		t.Errorf("restored slug = %v, want notes-2", out)
	}
	if out := a.ok("GET", "/pages/"+child, nil); str(out, "page", "slug") != "details-2" {
		t.Errorf("restored child slug = %q, want details-2", str(out, "page", "slug"))
	}
	if out := a.ok("GET", "/pages/"+newParent, nil); str(out, "page", "slug") != "notes" {
		t.Error("the page that took the slug must keep it")
	}
}

func TestRestoreWithoutParent(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	parent, _ := a.page(tw.space, "", "Parent", "public")
	child, _ := a.page(tw.space, parent, "Child", "public")
	sibling, _ := a.page(tw.space, parent, "Sibling", "public")
	a.ok("DELETE", "/pages/"+child, nil)
	a.ok("DELETE", "/pages/"+parent, nil)
	a.wantTrash(trashEntry{parent, "", 2}, trashEntry{child, "Parent", 0})

	// The parent still is in the recycle bin. The same goes for a page that was deleted along with it.
	for _, id := range []string{child, sibling} {
		if out := a.ok("POST", "/trash/"+id+"/restore", nil); out["page"].(object)["parentId"] != nil {
			t.Errorf("restored page must be at the top of the space: %v", out)
		}
	}
	a.wantTrash(trashEntry{parent, "", 0})

	// Purging the old parent must not touch the restored pages.
	a.ok("DELETE", "/trash/"+parent, nil)
	a.want(200, "GET", "/pages/"+child, nil)
	a.want(200, "GET", "/pages/"+sibling, nil)
}

func TestRestoreFollowsMovedParent(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	parent, _ := a.page(tw.space, "", "Parent", "public")
	child, _ := a.page(tw.space, parent, "Child", "public")
	a.ok("DELETE", "/pages/"+child, nil)
	second := tw.newSpace("Second")
	a.page(second, "", "Child", "public")
	a.ok("POST", "/pages/"+parent+"/move", object{"spaceId": second})

	out := a.ok("POST", "/trash/"+child+"/restore", nil)
	if str(out, "page", "spaceId") != second || str(out, "page", "parentId") != parent || str(out, "page", "slug") != "child-2" {
		t.Errorf("restored = %v", out)
	}
}

func TestPermanentDelete(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	parent, _ := a.page(tw.space, "", "Parent", "public")
	child, _ := a.page(tw.space, parent, "Child", "public")
	keep, _ := a.page(tw.space, "", "Keep", "public")
	other, _ := a.page(tw.space, "", "Other", "public")
	a.attach(parent)
	a.attach(child)
	a.attach(other)
	kept := a.attach(keep)
	a.ok("DELETE", "/pages/"+parent, nil)
	a.ok("DELETE", "/pages/"+other, nil)
	if tw.filesOnDisk() != 4 {
		t.Fatal("deleting must not remove files")
	}

	a.ok("DELETE", "/trash/"+parent, nil)
	if n := tw.count(`SELECT count(*) FROM pages WHERE id = ANY($1)`, []string{parent, child}); n != 0 {
		t.Errorf("%d pages left", n)
	}
	if tw.filesOnDisk() != 2 || tw.count(`SELECT count(*) FROM attachments`) != 2 {
		t.Errorf("files = %d, want 2", tw.filesOnDisk())
	}
	a.wantTrash(trashEntry{other, "", 0})

	if out := a.ok("DELETE", "/trash", nil); out["deleted"] != 1.0 {
		t.Errorf("empty = %v", out)
	}
	a.wantTrash()
	if tw.filesOnDisk() != 1 || tw.count(`SELECT count(*) FROM attachments`) != 1 {
		t.Errorf("files = %d, want 1", tw.filesOnDisk())
	}
	a.want(200, "GET", kept, nil)
	a.ok("DELETE", "/trash", nil) // nothing left is fine
}

func TestTrashPermissions(t *testing.T) {
	tw := newTestWiki(t)
	ann, bob := tw.editor("ann"), tw.editor("bob")

	// Bob can't touch a shared page with a private subpage of Ann's in it.
	shared, _ := ann.page(tw.space, "", "Shared", "authenticated")
	private, _ := ann.page(tw.space, shared, "Private", "private")
	bob.want(403, "DELETE", "/pages/"+shared, nil)
	ann.ok("DELETE", "/pages/"+shared, nil)
	bob.wantTrash()
	bob.want(403, "POST", "/trash/"+shared+"/restore", nil)
	bob.want(403, "DELETE", "/trash/"+shared, nil)
	bob.want(403, "DELETE", "/trash/"+private, nil)
	if out := bob.ok("DELETE", "/trash", nil); out["deleted"] != 0.0 {
		t.Errorf("bob emptied %v pages", out["deleted"])
	}
	ann.wantTrash(trashEntry{shared, "", 1})
	tw.admin.wantTrash(trashEntry{shared, "", 1})
	ann.ok("POST", "/trash/"+shared+"/restore", nil)

	// Ann's private page is in the recycle bin already when Bob deletes its parent. Bob must not learn about it, and
	// can still manage what he deleted.
	ann.ok("DELETE", "/pages/"+private, nil)
	bob.ok("DELETE", "/pages/"+shared, nil)
	bob.wantTrash(trashEntry{shared, "", 0})
	ann.wantTrash(trashEntry{shared, "", 0}, trashEntry{private, "", 0})
	if out := bob.ok("DELETE", "/trash", nil); out["deleted"] != 1.0 {
		t.Errorf("bob emptied %v pages, want 1", out["deleted"])
	}
	ann.ok("POST", "/trash/"+private+"/restore", nil)
	ann.want(200, "GET", "/pages/"+private, nil)
}

func TestLinkSettings(t *testing.T) {
	a := newTestWiki(t).admin
	check := func(response object, internal, external bool) {
		t.Helper()
		s := response["settings"].(object)
		if s["openInternalLinksInNewTab"] != internal || s["openExternalLinksInNewTab"] != external {
			t.Fatalf("want internal=%t external=%t, got %v", internal, external, s)
		}
	}
	check(a.ok("GET", "/settings", nil), false, true)
	check(a.ok("PUT", "/settings", object{"openInternalLinksInNewTab": true, "openExternalLinksInNewTab": false}), true, false)
	check(a.ok("GET", "/settings", nil), true, false)
	check(a.ok("PUT", "/settings", object{"openInternalLinksInNewTab": false}), false, false)
}

func TestRetentionSetting(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	days := func() any { return a.ok("GET", "/settings", nil)["settings"].(object)["trashRetentionDays"] }
	if days() != 0.0 {
		t.Errorf("default retention = %v, want 0", days())
	}
	for _, n := range []int{-1, 3651} {
		a.want(400, "PATCH", "/settings", object{"trashRetentionDays": n})
	}
	tw.editor("ed").want(403, "PATCH", "/settings", object{"trashRetentionDays": 1})
	for _, n := range []int{1, 3650, 30, 0} {
		a.ok("PATCH", "/settings", object{"trashRetentionDays": n})
		if days() != float64(n) {
			t.Errorf("retention = %v, want %d", days(), n)
		}
	}
	a.ok("PATCH", "/settings", object{"trashRetentionDays": 30})
	a.ok("PATCH", "/settings", object{"siteTitle": "New"})
	if days() != 30.0 {
		t.Error("other settings must not reset the retention")
	}
	for _, broken := range []string{"-5", "99999", "soon", ""} {
		tw.exec(`UPDATE app_settings SET value = $1 WHERE key = 'trash_retention_days'`, broken)
		if days() != 0.0 {
			t.Errorf("stored value %q: retention = %v, want 0", broken, days())
		}
	}
}

func TestPurgeExpiredTrash(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	expired, _ := a.page(tw.space, "", "Expired", "public")
	child, _ := a.page(tw.space, expired, "Child", "public")
	recent, _ := a.page(tw.space, "", "Recent", "public")
	active, _ := a.page(tw.space, "", "Active", "public")
	for _, id := range []string{expired, child, recent, active} {
		a.attach(id)
	}
	a.ok("DELETE", "/pages/"+expired, nil)
	a.ok("DELETE", "/pages/"+recent, nil)
	age := func(days int, ids ...string) {
		tw.exec(`UPDATE pages SET deleted_at = NOW() - make_interval(days => $1) WHERE id = ANY($2)`, days, ids)
	}
	age(400, expired, child)
	age(29, recent)

	if n := tw.purge(); n != 0 || tw.filesOnDisk() != 4 {
		t.Fatalf("retention 0 must keep everything, purged %d", n)
	}
	a.ok("PATCH", "/settings", object{"trashRetentionDays": 30})
	if n := tw.purge(); n != 2 {
		t.Errorf("purged %d pages, want 2", n)
	}
	if tw.filesOnDisk() != 2 || tw.count(`SELECT count(*) FROM attachments`) != 2 {
		t.Errorf("files = %d, want 2", tw.filesOnDisk())
	}
	a.wantTrash(trashEntry{recent, "", 0})
	a.want(200, "GET", "/pages/"+active, nil)

	item := a.ok("GET", "/trash", nil)["items"].([]any)[0].(object)
	if item["expiresAt"] == nil || item["deletedByName"] != "Admin" {
		t.Errorf("item = %v", item)
	}
	age(31, recent)
	if n := tw.purge(); n != 1 {
		t.Errorf("purged %d pages, want 1", n)
	}
	if n := tw.purge(); n != 0 {
		t.Errorf("purged %d pages, want none", n)
	}
	a.ok("PATCH", "/settings", object{"trashRetentionDays": 0})
	if raw := fmt.Sprint(a.ok("GET", "/trash", nil)["retentionDays"]); raw != "0" {
		t.Errorf("retentionDays = %s", raw)
	}
}

func TestDeleteSpaceIncludesTrash(t *testing.T) {
	tw := newTestWiki(t)
	ann, bob := tw.editor("ann"), tw.editor("bob")
	space := str(bob.ok("POST", "/spaces", object{"name": "Bobs"}), "space", "id")
	private, _ := ann.page(space, "", "Private", "private")
	ann.attach(private)
	ann.ok("DELETE", "/pages/"+private, nil)
	bob.want(403, "DELETE", "/spaces/"+space, nil)
	tw.admin.ok("DELETE", "/spaces/"+space, nil)
	ann.wantTrash()
	if tw.filesOnDisk() != 0 {
		t.Error("files of deleted pages must go with the space")
	}
}
