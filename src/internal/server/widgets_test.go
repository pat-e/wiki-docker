package server

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWidgetsRequireLogin(t *testing.T) {
	guest := newTestWiki(t).client()
	for method, paths := range map[string][]string{
		"GET": {"activity", "scratchpad", "pinned-image", "pinned-image/file"},
		"PUT": {"scratchpad"}, "POST": {"pinned-image"}, "PATCH": {"pinned-image"}, "DELETE": {"pinned-image"},
	} {
		for _, path := range paths {
			guest.want(401, method, "/widgets/"+path, nil)
		}
	}
}

func TestWidgetActivity(t *testing.T) {
	tw := newTestWiki(t)
	a, bob := tw.admin, tw.editor("bob")
	tw.exec("DELETE FROM pages")
	a.page(tw.space, "", "Secret", "private")
	gone, _ := bob.page(tw.space, "", "Gone", "authenticated")
	a.ok("DELETE", "/pages/"+gone, nil)
	shared, _ := a.page(tw.space, "", "Shared", "authenticated")
	bob.ok("PUT", "/pages/"+shared, object{"contentText": "revision", "contentHtml": "<p>revision</p>"})
	old, _ := a.page(tw.space, "", "Old", "public")
	tw.exec("UPDATE page_revisions SET created_at='2000-02-29 12:00' WHERE page_id=$1", old)
	const path = "/widgets/activity"
	all := bob.ok("GET", path, nil)
	if all["total"] != 2.0 || all["scope"] != "all" || all["year"] != "rolling" || len(all["years"].([]any)) != 2 {
		t.Fatalf("all edits: %v", all)
	}
	day := all["recent"].([]any)[0].(object)
	pages := day["pages"].([]any)
	if day["count"] != 2.0 || len(pages) != 1 || str(pages[0].(object), "id") != shared || str(pages[0].(object), "spaceSlug") != "test-space" {
		t.Errorf("recent: %v", day)
	}
	if mine := bob.ok("GET", path+"?scope=mine", nil); mine["total"] != 1.0 || len(mine["years"].([]any)) != 1 {
		t.Errorf("mine: %v", mine)
	}
	past := bob.ok("GET", path+"?year=2000", nil)
	if past["total"] != 1.0 || str(past["days"].([]any)[0].(object), "date") != "2000-02-29" {
		t.Errorf("year: %v", past)
	}
	a.ok("PUT", "/pages/"+shared+"/permissions", object{"visibility": "private"})
	if now := bob.ok("GET", path+"?scope=mine", nil); now["total"] != 0.0 || len(now["years"].([]any))+len(now["recent"].([]any))+len(now["days"].([]any)) != 0 {
		t.Errorf("lost access: %v", now)
	}
	bob.want(400, "GET", path+"?year=99", nil)
	bob.want(400, "GET", path+"?scope=admin", nil)
}

func TestWidgetActivityLimits(t *testing.T) {
	tw := newTestWiki(t)
	tw.exec("DELETE FROM pages")
	tw.exec(`INSERT INTO pages (space_id, slug, title) SELECT $1, 'p'||n, 'P'||n FROM generate_series(1,7) n`, tw.space)
	tw.exec(`INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, created_at)
		SELECT id, n, title, content_json, '', '', current_date - n FROM pages, generate_series(1,7) n`)
	got := tw.admin.ok("GET", "/widgets/activity", nil)
	recent := got["recent"].([]any)
	if got["total"] != 49.0 || len(recent) != 5 || len(got["days"].([]any)) != 7 {
		t.Fatalf("activity limits: %v", got)
	}
	for i, entry := range recent {
		d := entry.(object)
		if d["count"] != 7.0 || len(d["pages"].([]any)) != 5 || d["date"] != got["days"].([]any)[6-i].(object)["date"] {
			t.Errorf("recent day %d: %v", i, d)
		}
	}
}

func TestWidgetRollingWindow(t *testing.T) {
	tw := newTestWiki(t)
	tw.exec("DELETE FROM pages")
	id, _ := tw.admin.page(tw.space, "", "Window", "public")
	tw.exec(`UPDATE page_revisions SET created_at = CURRENT_DATE - 364 WHERE page_id = $1`, id)
	if result := tw.admin.ok("GET", "/widgets/activity", nil); result["total"] != 1.0 {
		t.Errorf("missing first day of rolling year: %v", result)
	}
	tw.exec(`UPDATE page_revisions SET created_at = CURRENT_DATE - 365 WHERE page_id = $1`, id)
	if result := tw.admin.ok("GET", "/widgets/activity", nil); result["total"] != 0.0 {
		t.Errorf("included day before rolling year: %v", result)
	}
}

func TestWidgetScratchpad(t *testing.T) {
	tw := newTestWiki(t)
	a, bob := tw.admin, tw.editor("bob")
	const path = "/widgets/scratchpad"
	note := strings.Repeat("ü", 100<<10)
	saved := bob.ok("PUT", path, object{"content": note})
	if saved["content"] != note || saved["updatedAt"] == nil {
		t.Error("did not return saved note")
	}
	bob.want(413, "PUT", path, object{"content": note + "x"})
	bob.want(400, "PUT", path, object{})
	if a.ok("GET", path, nil)["content"] != "" || bob.ok("GET", path, nil)["content"] != note {
		t.Error("unexpected scratchpad contents")
	}
	bob.ok("PUT", path, object{"content": ""})
	if bob.ok("GET", path, nil)["content"] != "" {
		t.Error("failed to clear scratchpad")
	}
}

func TestWidgetPinnedImage(t *testing.T) {
	tw := newTestWiki(t)
	a, bob := tw.admin, tw.editor("bob")
	const path = "/widgets/pinned-image"
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	upload := func(data []byte, want int) object {
		t.Helper()
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		_ = form.WriteField("caption", "Diagram")
		part, _ := form.CreateFormFile("file", "claimed.png")
		_, _ = part.Write(data)
		_ = form.Close()
		req, _ := http.NewRequest("POST", bob.url+"/api"+path, &buf)
		req.Header.Set("Content-Type", form.FormDataContentType())
		status, out := bob.send(req)
		if status != want {
			t.Fatalf("upload: %d %v, want %d", status, out, want)
		}
		return out
	}
	first := upload(png, 201)
	url := str(first, "image", "url")
	if !strings.HasPrefix(url, "/api"+path+"/file?v=") || str(first, "image", "caption") != "Diagram" {
		t.Fatalf("metadata: %v", first)
	}
	dir := filepath.Join(tw.cfg.DataDir, "uploads")
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("uploaded files: %v %v", files, err)
	}
	upload([]byte("<svg></svg>"), 400)
	upload([]byte("<html>hello"), 400)
	upload([]byte("plain text"), 400)
	upload(make([]byte, tw.cfg.MaxUploadBytes+1), 413)
	if a.ok("GET", path, nil)["image"] != nil {
		t.Error("another user's metadata visible")
	}
	a.want(404, "GET", strings.TrimPrefix(url, "/api"), nil)
	a.want(404, "PATCH", path, object{"caption": "other"})
	a.ok("DELETE", path, nil)
	res, err := bob.http.Get(bob.url + url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || !bytes.Equal(body, png) || res.Header.Get("Content-Type") != "image/png" ||
		res.Header.Get("Content-Disposition") != "inline" || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
		res.Header.Get("Cache-Control") != "private, no-cache" {
		t.Errorf("file response: %v %v", res.Header, err)
	}
	// Force a database failure after writing the new file.
	tw.exec("ALTER TABLE user_pinned_images ADD CONSTRAINT reject_upload CHECK (false) NOT VALID")
	upload(png, 500)
	tw.exec("ALTER TABLE user_pinned_images DROP CONSTRAINT reject_upload")
	if tw.filesOnDisk() != 1 || str(bob.ok("GET", path, nil), "image", "url") != url {
		t.Error("failed replacement did not preserve the previous image")
	}
	replaced := upload(png, 201)
	if _, err := os.Stat(filepath.Join(dir, files[0].Name())); !os.IsNotExist(err) || tw.filesOnDisk() != 1 || str(replaced, "image", "url") == url {
		t.Error("replacement did not retire the old file and URL")
	}
	caption := strings.Repeat("ü", 300)
	bob.ok("PATCH", path, object{"caption": caption})
	bob.want(400, "PATCH", path, object{"caption": caption + "x"})
	if str(bob.ok("GET", path, nil), "image", "caption") != caption {
		t.Error("caption not saved")
	}
	bob.ok("DELETE", path, nil)
	bob.want(404, "GET", path+"/file", nil)
	if tw.filesOnDisk() != 0 || bob.ok("GET", path, nil)["image"] != nil {
		t.Error("delete left a file or metadata")
	}
	upload(png, 201)
	a.ok("DELETE", "/users/"+str(bob.ok("GET", "/auth/status", nil), "user", "id"), nil)
	if tw.filesOnDisk() != 0 {
		t.Error("deleting account left a file")
	}
}
