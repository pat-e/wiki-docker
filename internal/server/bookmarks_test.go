package server

import (
	"net/http"
	"slices"
	"testing"
)

// recent returns the page titles of one list of /recent. Unless atField is empty, every entry must have it set.
func (c *testClient) recent(list, atField string) []string {
	c.t.Helper()
	raw, ok := c.ok("GET", "/recent", nil)[list].([]any)
	if !ok {
		c.t.Fatalf("%s is not an array", list)
	}
	titles := []string{}
	for _, item := range raw {
		page := item.(object)
		if atField != "" && str(page, atField) == "" {
			c.t.Errorf("%s: %q has no %s", list, page["title"], atField)
		}
		titles = append(titles, str(page, "title"))
	}
	return titles
}

func (c *testClient) wantRecent(list, atField string, want ...string) {
	c.t.Helper()
	if got := c.recent(list, atField); !slices.Equal(got, want) {
		c.t.Errorf("%s = %q, want %q", list, got, want)
	}
}

func (c *testClient) wantBookmarked(pageID string, want bool) {
	c.t.Helper()
	page := c.ok("GET", "/pages/"+pageID, nil)["page"].(object)
	if page["bookmarked"] != want {
		c.t.Errorf("bookmarked = %v, want %v", page["bookmarked"], want)
	}
}

func TestBookmarkAddAndRemove(t *testing.T) {
	tw := newTestWiki(t)
	a, bob, guest := tw.admin, tw.editor("bob"), tw.client()
	one, _ := a.page(tw.space, "", "One", "public")
	two, _ := a.page(tw.space, "", "Two", "public")

	a.wantBookmarked(one, false)
	a.wantRecent("savedForLater", "bookmarkedAt")
	for range 2 { // saving twice is fine
		if out := a.ok("POST", "/pages/"+one+"/bookmark", nil); out["bookmarked"] != true {
			t.Errorf("bookmark: %v", out)
		}
	}
	a.ok("POST", "/pages/"+two+"/bookmark", nil)
	a.wantBookmarked(one, true)
	a.wantRecent("savedForLater", "bookmarkedAt", "Two", "One")

	// Saving again keeps the original date, and thereby the order.
	a.ok("POST", "/pages/"+one+"/bookmark", nil)
	a.wantRecent("savedForLater", "bookmarkedAt", "Two", "One")

	// Bookmarks are personal.
	bob.wantBookmarked(one, false)
	bob.wantRecent("savedForLater", "bookmarkedAt")
	bob.ok("DELETE", "/pages/"+one+"/bookmark", nil)
	a.wantBookmarked(one, true)

	for range 2 { // and so is removing twice
		if out := a.ok("DELETE", "/pages/"+one+"/bookmark", nil); out["bookmarked"] != false {
			t.Errorf("remove bookmark: %v", out)
		}
	}
	a.wantBookmarked(one, false)
	a.wantRecent("savedForLater", "bookmarkedAt", "Two")

	guest.want(http.StatusUnauthorized, "POST", "/pages/"+one+"/bookmark", nil)
	guest.want(http.StatusUnauthorized, "DELETE", "/pages/"+one+"/bookmark", nil)
	guest.wantBookmarked(one, false)
	for _, list := range []string{"savedForLater", "recentlyWorkedOn", "recentlyVisited"} {
		guest.wantRecent(list, "")
	}
	guest.wantRecent("recentlyUpdated", "updatedAt", "Two", "One")
}

func TestBookmarkVisibility(t *testing.T) {
	tw := newTestWiki(t)
	a, bob := tw.admin, tw.editor("bob")
	bobID := str(bob.ok("GET", "/auth/status", nil), "user", "id")
	secret, _ := a.page(tw.space, "", "Secret", "private")
	shared, _ := a.page(tw.space, "", "Shared", "authenticated")
	bookmarks := func() int { return tw.count(`SELECT count(*) FROM page_bookmarks`) }

	bob.want(http.StatusForbidden, "POST", "/pages/"+secret+"/bookmark", nil)
	bob.want(http.StatusNotFound, "POST", "/pages/00000000-0000-0000-0000-000000000000/bookmark", nil)
	bob.want(http.StatusNotFound, "POST", "/pages/nonsense/bookmark", nil)
	bob.want(http.StatusNotFound, "DELETE", "/pages/nonsense/bookmark", nil)
	if n := bookmarks(); n != 0 {
		t.Fatalf("%d bookmarks after refused requests", n)
	}

	bob.ok("POST", "/pages/"+shared+"/bookmark", nil)
	bob.ok("PUT", "/pages/"+shared, object{"title": "Shared", "contentHtml": "<p>bob</p>"})
	bob.wantRecent("savedForLater", "bookmarkedAt", "Shared")
	bob.wantRecent("recentlyWorkedOn", "workedAt", "Shared")

	// Losing access hides the page, getting it back brings the bookmark back.
	a.ok("PUT", "/pages/"+shared+"/permissions", object{"visibility": "private"})
	bob.wantRecent("savedForLater", "bookmarkedAt")
	bob.wantRecent("recentlyWorkedOn", "workedAt")
	a.ok("PUT", "/pages/"+shared+"/permissions", object{
		"visibility": "private", "permissions": []object{{"userId": bobID, "canEdit": false}},
	})
	bob.wantRecent("savedForLater", "bookmarkedAt", "Shared")

	// The same goes for the recycle bin.
	a.ok("DELETE", "/pages/"+shared, nil)
	bob.wantRecent("savedForLater", "bookmarkedAt")
	bob.wantRecent("recentlyWorkedOn", "workedAt")
	a.want(http.StatusNotFound, "POST", "/pages/"+shared+"/bookmark", nil)
	a.ok("POST", "/trash/"+shared+"/restore", nil)
	bob.wantRecent("savedForLater", "bookmarkedAt", "Shared")

	// A bookmark can be removed without access to the page.
	a.ok("PUT", "/pages/"+shared+"/permissions", object{"visibility": "private"})
	bob.ok("DELETE", "/pages/"+shared+"/bookmark", nil)
	if n := bookmarks(); n != 0 {
		t.Errorf("%d bookmarks left", n)
	}

	// Purging a page takes its bookmarks along.
	a.ok("POST", "/pages/"+shared+"/bookmark", nil)
	a.ok("DELETE", "/pages/"+shared, nil)
	a.ok("DELETE", "/trash/"+shared, nil)
	if n := bookmarks(); n != 0 {
		t.Errorf("%d bookmarks left after purging", n)
	}
}

func TestRecentlyWorkedOn(t *testing.T) {
	tw := newTestWiki(t)
	a, bob := tw.admin, tw.editor("bob")
	tw.exec(`DELETE FROM pages`) // the welcome page
	one, _ := a.page(tw.space, "", "One", "authenticated")
	two, _ := a.page(tw.space, "", "Two", "authenticated")
	a.page(tw.space, "", "Three", "authenticated")
	edit := func(c *testClient, id, text string) {
		t.Helper()
		c.ok("PUT", "/pages/"+id, object{"contentHtml": "<p>" + text + "</p>", "contentText": text})
	}

	a.wantRecent("recentlyWorkedOn", "workedAt", "Three", "Two", "One")
	bob.wantRecent("recentlyWorkedOn", "workedAt")

	// Every page is listed once, by the user's own last edit.
	edit(a, one, "a1")
	edit(a, one, "a2")
	a.wantRecent("recentlyWorkedOn", "workedAt", "One", "Three", "Two")
	edit(bob, two, "b1")
	bob.wantRecent("recentlyWorkedOn", "workedAt", "Two")
	a.wantRecent("recentlyWorkedOn", "workedAt", "One", "Three", "Two")

	// Reading is not working on a page.
	bob.ok("GET", "/pages/"+one, nil)
	bob.wantRecent("recentlyWorkedOn", "workedAt", "Two")
	bob.wantRecent("recentlyVisited", "viewedAt", "One")

	// Restoring an old version is.
	a.ok("POST", "/pages/"+two+"/revisions/1/restore", nil)
	a.wantRecent("recentlyWorkedOn", "workedAt", "Two", "One", "Three")
}

func TestRecentHoldsAHundredPages(t *testing.T) {
	tw := newTestWiki(t)
	a := tw.admin
	tw.exec(`DELETE FROM pages`) // the welcome page
	tw.exec(`INSERT INTO pages (space_id, slug, title) SELECT $1, 'p' || n, 'P' || n FROM generate_series(1, 120) n`, tw.space)
	for _, table := range []string{"page_views (user_id, page_id)", "page_bookmarks (user_id, page_id)"} {
		tw.exec(`INSERT INTO ` + table + ` SELECT u.id, p.id FROM users u, pages p`)
	}
	tw.exec(`INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, created_by)
		SELECT p.id, 1, p.title, p.content_json, '', '', u.id FROM users u, pages p`)
	for _, list := range []string{"recentlyUpdated", "recentlyVisited", "recentlyWorkedOn", "savedForLater"} {
		if n := len(a.recent(list, "")); n != 100 {
			t.Errorf("%s has %d pages, want 100", list, n)
		}
	}
}

func TestBookmarkMigrationIndexes(t *testing.T) {
	tw := newTestWiki(t)
	for _, name := range []string{"idx_page_bookmarks_user_created", "idx_page_revisions_author_created"} {
		if n := tw.count(`SELECT count(*) FROM pg_indexes WHERE indexname = $1`, name); n != 1 {
			t.Errorf("index %s is missing", name)
		}
	}
}
