package server

import (
	"archive/zip"
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func exportPage(title, body string, attachments ...string) string {
	footer := ""
	if len(attachments) > 0 {
		footer = `<div class="pageSection group"><div class="pageSectionHeader"><h2 id="attachments" class="pageSectionTitle">Attachments:</h2></div><div class="greybox">`
		for i := 0; i+1 < len(attachments); i += 2 {
			footer += `<a href="` + attachments[i] + `">` + attachments[i+1] + `</a> (application/octet-stream)<br/>`
		}
		footer += `</div></div>`
	}
	return `<html><body><h1><span id="title-text">Docs : ` + title + `</span></h1><div id="main-content" class="wiki-content group">` +
		body + `</div>` + footer + `</body></html>`
}

// testExport is a small Confluence HTML export. Its home page holds nothing but widgets.
func testExport(t *testing.T) []byte {
	t.Helper()
	files := map[string]string{
		"DOC/index.html": `<html><head><title>DOC (Docs)</title></head><body><div id="main-content" class="pageSection">
			<table class="confluenceTable"><tr><th>Key</th><td>DOC</td></tr><tr><th>Name</th><td>Docs</td></tr></table></div>
			<div class="pageSection"><div class="pageSectionHeader"><h2 class="pageSectionTitle">Available Pages:</h2></div>
			<ul><li><a href="1.html">Docs Home</a> <img src="images/icons/contenttypes/home_page_16.png"/>
				<ul><li><a href="Zebra_2.html">Zebra</a><ul><li><a href="Child_3.html">Child</a></li></ul></li></ul>
				<ul><li><a href="Apple_4.html">Apple</a></li></ul>
			</li></ul></div></body></html>`,
		"DOC/1.html": exportPage("Docs Home", `<ul class="childpages-macro"><li><a href="Zebra_2.html">Zebra</a></li></ul>
			<h2>Recent space activity</h2><div class="recently-updated">noise</div>`),
		"DOC/Zebra_2.html": exportPage("Zebra", `<p><ul class="childpages-macro"><li><a href="Child_3.html">Child</a></li></ul></p>
			<p><a href="Apple_4.html#Apple-Top">to apple</a> <a href="1.html">home</a> <a href="/pages/viewpage.action?pageId=3">by id</a>
			<a href="Gone_99.html">gone</a> <a href="javascript:alert(1)">bad</a></p>
			<p><img src="attachments/2/21.png" data-linked-resource-default-alias="shot one.png"/></p>`,
			"attachments/2/21.png", "shot one.png", "attachments/2/22.zip", "tools.zip"),
		"DOC/Child_3.html": exportPage("Child", `<p>unicornword <a href="attachments/2/22.zip">the tools</a></p>`),
		"DOC/Apple_4.html": exportPage("Apple", `<p>apple <a href="Zebra_2.html">zebra</a></p>`),

		"DOC/attachments/2/21.png": "\x89PNG\r\n\x1a\nnot really a picture",
		"DOC/attachments/2/22.zip": "PK\x03\x04 pretend",
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, content)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (tw *testWiki) putImportFile(name string, data []byte) string {
	tw.t.Helper()
	dir := filepath.Join(tw.cfg.DataDir, "import")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		tw.t.Fatal(err)
	}
	full := filepath.Join(dir, name)
	if err := os.WriteFile(full, data, 0o644); err != nil {
		tw.t.Fatal(err)
	}
	return full
}

func (c *testClient) upload(name string, data []byte) (int, object) {
	c.t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = part.Write(data)
	_ = form.Close()
	req, _ := http.NewRequest("POST", c.url+"/api/admin/import/confluence/inspect", &buf)
	req.Header.Set("Content-Type", form.FormDataContentType())
	return c.send(req)
}

// finish waits for an import job.
func (c *testClient) finish(jobID string) object {
	c.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		job := c.ok("GET", "/admin/import/jobs/"+jobID, nil)
		if job["status"] != "running" {
			return job
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.t.Fatal("import did not finish")
	return nil
}

func start(extra object) object {
	body := object{"source": "server", "filename": "docs.zip", "spaceMode": "new", "visibility": "authenticated", "unwrapHome": true}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func TestImportRequiresAdmin(t *testing.T) {
	tw := newTestWiki(t)
	editor, guest := tw.editor("ed"), tw.client()
	for _, req := range []struct{ method, path string }{
		{"GET", "/admin/import/files"},
		{"POST", "/admin/import/confluence/inspect"},
		{"POST", "/admin/import/confluence/start"},
		{"GET", "/admin/import/jobs/x"},
	} {
		guest.want(401, req.method, req.path, object{})
		editor.want(403, req.method, req.path, object{})
	}
	if status, _ := editor.upload("docs.zip", testExport(t)); status != 403 {
		t.Errorf("editor upload: %d", status)
	}
}

func TestImportRejectsPaths(t *testing.T) {
	tw := newTestWiki(t)
	data := testExport(t)
	tw.putImportFile("docs.zip", data)
	// A valid export outside the import folder, and a link to it from inside.
	outside := filepath.Join(tw.cfg.DataDir, "secret.zip")
	if err := os.WriteFile(outside, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(tw.cfg.DataDir, "import", "link.zip")); err != nil {
		t.Fatal(err)
	}
	tw.putImportFile(".upload-hidden.zip", data)
	tw.putImportFile("notes.txt", []byte("x"))

	for _, name := range []string{"../secret.zip", "..", "/etc/passwd", outside, "sub/docs.zip", ".upload-hidden.zip", "notes.txt", "link.zip", "missing.zip"} {
		for _, path := range []string{"inspect", "start"} {
			status, out := tw.admin.do("POST", "/admin/import/confluence/"+path, start(object{"filename": name}))
			if status != 400 && status != 404 {
				t.Errorf("%s %q: status %d %v", path, name, status, out)
			}
		}
	}
	files := tw.admin.ok("GET", "/admin/import/files", nil)["files"].([]any)
	if len(files) != 1 || files[0].(object)["filename"] != "docs.zip" {
		t.Errorf("listed %v", files)
	}

	tw.putImportFile("broken.zip", []byte("not a zip"))
	tw.admin.want(400, "POST", "/admin/import/confluence/inspect", object{"source": "server", "filename": "broken.zip"})
	tw.admin.want(400, "POST", "/admin/import/confluence/start", start(object{"filename": "broken.zip"}))
	tw.admin.want(400, "POST", "/admin/import/confluence/start", start(object{"visibility": "everyone"}))
	tw.admin.want(400, "POST", "/admin/import/confluence/start", start(object{"spaceMode": "existing", "spaceId": "nope"}))
}

func TestImportConfluenceExport(t *testing.T) {
	tw := newTestWiki(t)
	archive := testExport(t)
	stored := tw.putImportFile("docs.zip", archive)

	found := tw.admin.ok("POST", "/admin/import/confluence/inspect", object{"source": "server", "filename": "docs.zip"})
	for key, want := range map[string]any{
		"spaceName": "Docs", "spaceKey": "DOC", "pageCount": 4.0, "attachmentCount": 2.0,
		"homePageTitle": "Docs Home", "homePageEmpty": true, "previousImport": nil,
	} {
		if found[key] != want {
			t.Errorf("inspect %s = %v, want %v", key, found[key], want)
		}
	}

	job := tw.admin.finish(str(tw.admin.ok("POST", "/admin/import/confluence/start", start(nil)), "jobId"))
	if job["status"] != "completed" || job["pagesDone"] != 3.0 || job["pagesTotal"] != 3.0 || job["attachmentsDone"] != 2.0 {
		t.Fatalf("job %v", job)
	}
	space := job["spaceId"].(string)

	// The home page is gone and its children are roots, in the order of the export rather than by name.
	tree := tw.admin.ok("GET", "/spaces/"+space+"/tree", nil)["tree"].([]any)
	if len(tree) != 2 || tree[0].(object)["title"] != "Zebra" || tree[1].(object)["title"] != "Apple" {
		t.Fatalf("roots %v", tree)
	}
	zebra, apple := tree[0].(object), tree[1].(object)
	child := zebra["children"].([]any)[0].(object)

	page := tw.admin.ok("GET", "/pages/"+zebra["id"].(string), nil)["page"].(object)
	html := page["contentHtml"].(string)
	for _, want := range []string{
		`data-type="children-block"`,
		`href="/p/` + apple["id"].(string) + `#Apple-Top"`,
		`href="/s/docs" rel="noopener noreferrer">home<`,
		`href="/p/` + child["id"].(string) + `" rel="noopener noreferrer">by id<`,
		"gone bad",
		`alt="shot one"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("zebra lacks %s:\n%s", want, html)
		}
	}
	if strings.Contains(html, ".html") || strings.Contains(html, "javascript:") {
		t.Errorf("unwanted links:\n%s", html)
	}
	attachments := page["attachments"].([]any)
	if len(attachments) != 2 {
		t.Fatalf("attachments %v", attachments)
	}
	for _, a := range attachments {
		att := a.(object)
		res, err := tw.admin.http.Get(tw.url + att["url"].(string))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || len(body) != int(att["sizeBytes"].(float64)) {
			t.Errorf("download %v: %d, %d bytes", att["filename"], res.StatusCode, len(body))
		}
		if att["filename"] == "shot one.png" {
			if att["mimeType"] != "image/png" || !strings.Contains(html, att["url"].(string)) {
				t.Errorf("image %v", att)
			}
			continue
		}
		// The child links to a file that belongs to its parent.
		childHTML := str(tw.admin.ok("GET", "/pages/"+child["id"].(string), nil), "page", "contentHtml")
		if !strings.Contains(childHTML, att["url"].(string)) {
			t.Errorf("child lacks %v: %s", att["url"], childHTML)
		}
	}
	if len(tw.admin.ok("GET", "/search?q=unicornword", nil)["results"].([]any)) != 1 {
		t.Error("imported text is not searchable")
	}
	if n := tw.count(`SELECT COUNT(*) FROM page_revisions r JOIN pages p ON p.id = r.page_id
		WHERE p.space_id = $1 AND r.version = 1 AND r.change_note = 'Imported from Confluence'`, space); n != 3 {
		t.Errorf("%d revisions", n)
	}
	if _, err := os.Stat(stored); err != nil {
		t.Error("the archive was removed:", err)
	}

	// The same content under another name is recognised.
	if err := os.Rename(stored, filepath.Join(filepath.Dir(stored), "renamed.zip")); err != nil {
		t.Fatal(err)
	}
	again := tw.admin.ok("POST", "/admin/import/confluence/inspect", object{"source": "server", "filename": "renamed.zip"})
	if str(again, "previousImport", "filename") != "docs.zip" || str(again, "previousImport", "targetSpaceName") != "Docs" {
		t.Errorf("previous import %v", again["previousImport"])
	}
	listing := tw.admin.ok("GET", "/admin/import/files", nil)
	if listing["files"].([]any)[0].(object)["previousImport"] == nil || len(listing["history"].([]any)) != 1 {
		t.Errorf("listing %v", listing)
	}
	status, out := tw.admin.do("POST", "/admin/import/confluence/start", start(object{"filename": "renamed.zip"}))
	if status != 409 || out["code"] != "already_imported" || str(out, "previousImport", "filename") != "docs.zip" {
		t.Fatalf("duplicate: %d %v", status, out)
	}

	// Confirmed, into the existing space, keeping the home page: slugs stay unique and order follows the old pages.
	job = tw.admin.finish(str(tw.admin.ok("POST", "/admin/import/confluence/start", start(object{
		"filename": "renamed.zip", "ignoreDuplicate": true, "spaceMode": "existing", "spaceId": space,
		"unwrapHome": false, "visibility": "private",
	})), "jobId"))
	if job["status"] != "completed" || job["pagesDone"] != 4.0 {
		t.Fatalf("second job %v", job)
	}
	tree = tw.admin.ok("GET", "/spaces/"+space+"/tree", nil)["tree"].([]any)
	if len(tree) != 3 || tree[2].(object)["title"] != "Docs Home" || len(tree[2].(object)["children"].([]any)) != 2 {
		t.Fatalf("roots %v", tree)
	}
	if n := tw.count(`SELECT COUNT(DISTINCT slug) FROM pages WHERE space_id = $1`, space); n != 7 {
		t.Errorf("%d distinct slugs", n)
	}
	if n := tw.filesOnDisk(); n != 4 {
		t.Errorf("%d files on disk", n)
	}
}

func TestImportUploadAndRollback(t *testing.T) {
	tw := newTestWiki(t)
	if status, out := tw.admin.upload("notes.txt", []byte("x")); status != 400 {
		t.Errorf("upload txt: %d %v", status, out)
	}
	if status, out := tw.admin.upload("bad.zip", []byte("x")); status != 400 {
		t.Errorf("upload broken: %d %v", status, out)
	}
	status, found := tw.admin.upload("docs.zip", testExport(t))
	if status != 200 || found["source"] != "upload" || found["uploadToken"] == "" {
		t.Fatalf("upload: %d %v", status, found)
	}
	temporary := func() int {
		names, _ := filepath.Glob(filepath.Join(tw.cfg.DataDir, "import", ".upload-*"))
		return len(names)
	}
	if temporary() != 1 {
		t.Fatalf("%d temporary files", temporary())
	}
	request := object{
		"source": "upload", "uploadToken": found["uploadToken"], "spaceMode": "new", "spaceName": "Sent", "visibility": "public",
	}

	// A failure in the database leaves neither pages nor files, and the upload can be tried again.
	before := tw.count(`SELECT COUNT(*) FROM pages`)
	tw.exec(`ALTER TABLE import_history ADD CONSTRAINT fail CHECK (false)`)
	job := tw.admin.finish(str(tw.admin.ok("POST", "/admin/import/confluence/start", request), "jobId"))
	if job["status"] != "failed" || job["error"] == "" {
		t.Fatalf("job %v", job)
	}
	if pages, atts, files := tw.count(`SELECT COUNT(*) FROM pages`)-before, tw.count(`SELECT COUNT(*) FROM attachments`), tw.filesOnDisk(); pages+atts+files != 0 {
		t.Errorf("left behind: %d pages, %d attachments, %d files", pages, atts, files)
	}
	if n := tw.count(`SELECT COUNT(*) FROM spaces WHERE name = 'Sent'`); n != 0 || temporary() != 1 {
		t.Errorf("space left: %d, temporary files: %d", n, temporary())
	}

	tw.exec(`ALTER TABLE import_history DROP CONSTRAINT fail`)
	job = tw.admin.finish(str(tw.admin.ok("POST", "/admin/import/confluence/start", request), "jobId"))
	if job["status"] != "completed" || job["pagesDone"] != 4.0 || job["spaceName"] != "Sent" {
		t.Fatalf("job %v", job)
	}
	if temporary() != 0 {
		t.Error("the upload was not removed")
	}
	tw.admin.want(400, "POST", "/admin/import/confluence/start", request)
}
