package server

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pat-e/wiki-docker/internal/backup"
)

const backups = "/admin/backup"

func sevenZip(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"7zz", "7z"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skip("requires 7-Zip")
	return ""
}

func TestBackupPermissions(t *testing.T) {
	tw := newTestWiki(t)
	guest, editor := tw.client(), tw.editor("writer")
	for method, paths := range map[string][]string{"GET": {"/status", "/files/a.7z"}, "PUT": {"/settings"}, "POST": {"/run", "/restore/inspect", "/restore/start"}, "DELETE": {"/files/a.7z"}} {
		for _, path := range paths {
			guest.want(401, method, backups+path, nil)
			editor.want(403, method, backups+path, nil)
		}
	}
	guest.want(403, "GET", "/setup/backups", nil)
	guest.want(403, "POST", "/setup/restore/inspect", nil)
	guest.want(403, "POST", "/setup/restore", nil)
	for _, name := range []string{"..", "../note.7z", "folder/file.7z", "dir\\file.7z", "a.zip", "file..7z"} {
		tw.admin.want(400, "POST", backups+"/restore/inspect", object{"source": "backup", "filename": name})
	}
}

func TestBackupRotationAndSchedule(t *testing.T) {
	sevenZip(t)
	tw := newTestWiki(t)
	a := tw.admin
	status := func() object { return a.ok("GET", backups+"/status", nil) }
	settings := status()["settings"].(object)
	if settings["retainCount"] != 7.0 || settings["time"] != "03:10" || settings["schedule"] != "off" || settings["skipIfUnchanged"] != true {
		t.Fatal(settings)
	}
	for key, v := range (object{"retainCount": 366, "schedule": "yearly", "time": "1:15", "weekday": 7, "monthday": 29}) {
		orig := settings[key]
		settings[key] = v
		a.want(400, "PUT", backups+"/settings", settings)
		settings[key] = orig
	}
	settings["retainCount"] = 2
	a.ok("PUT", backups+"/settings", settings)
	page, _ := a.page(tw.space, "", "Before", "public")
	var names []string
	for range 4 {
		names = append(names, str(a.ok("POST", backups+"/run", nil), "filename"))
	}
	for i := 1; i < len(names); i++ {
		if names[i] <= names[i-1] {
			t.Fatalf("reused a backup name after pruning: %v", names)
		}
	}
	files := status()["backups"].([]any)
	if len(files) != 2 || str(files[0].(object), "filename") != names[3] || str(files[1].(object), "filename") != names[2] {
		t.Fatal(files, names)
	}
	settings["schedule"] = "daily"
	settings["retainCount"] = 1
	a.ok("PUT", backups+"/settings", settings)
	a.ok("GET", "/pages/"+page, nil)
	service := backup.New(tw.pool, tw.cfg.DataDir, 0, 0)
	day := time.Date(2026, 12, 31, 4, 0, 0, 0, time.Local)
	check := func(day time.Time, want string, n int) {
		t.Helper()
		if err := service.CheckSchedule(t.Context(), day); err != nil {
			t.Fatal(err)
		}
		st := status()
		if str(st, "status", "lastStatus") != want || len(st["backups"].([]any)) != n {
			t.Fatal(st)
		}
	}
	check(day, "skipped", 2)
	a.ok("PUT", "/pages/"+page, object{"title": "After"})
	check(day, "skipped", 2)
	check(day.AddDate(0, 0, 1), "ok", 1)
	name := str(status(), "status", "lastFile")
	a.ok("DELETE", backups+"/files/"+name, nil)
	check(day.AddDate(0, 0, 2), "ok", 1)
}

func TestBackupMergeAndOverwrite(t *testing.T) {
	seven := sevenZip(t)
	tw := newTestWiki(t)
	a := tw.admin
	id, _ := a.page(tw.space, "", "Original", "public")
	child, _ := a.page(tw.space, id, "Child", "private")
	file := "/api" + a.attach(id)
	a.ok("PUT", "/pages/"+child, object{"contentJson": object{"type": "doc", "href": "/p/" + id, "src": file}, "contentHtml": "<a href=\"/p/" + id + "\"><img src=\"" + file + "\"></a>"})
	a.ok("POST", "/pages/"+id+"/bookmark", nil)
	a.ok("PUT", "/widgets/scratchpad", object{"content": "saved"})
	name := str(a.ok("POST", backups+"/run", nil), "filename")
	path := filepath.Join(tw.cfg.DataDir, "backup", name)
	if out, err := exec.Command(seven, "t", path).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	res, err := a.http.Get(tw.url + "/api" + backups + "/files/" + name)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") || len(archive) == 0 {
		t.Fatal(err, res)
	}
	src := object{"source": "backup", "filename": name, "mode": "merge"}
	a.ok("POST", backups+"/restore/inspect", src)
	a.ok("PUT", "/pages/"+id, object{"title": "Live"})
	a.ok("PUT", "/widgets/scratchpad", object{"content": "live"})
	a.ok("DELETE", "/pages/"+child, nil)
	a.ok("DELETE", "/trash/"+child, nil)
	result := a.ok("POST", backups+"/restore/start", src)
	if result["pagesRenamed"] != 2.0 || result["reloginRequired"] != false || tw.filesOnDisk() != 2 {
		t.Fatal(result)
	}
	if tw.count("SELECT count(*) FROM pages WHERE id=$1 AND title='Live'", id) != 1 || tw.count("SELECT count(*) FROM user_scratchpads WHERE content='live'") != 1 {
		t.Fatal("merge changed live data")
	}
	if tw.count(`SELECT count(*) FROM pages c JOIN pages p ON p.id=c.parent_id JOIN attachments a ON a.page_id=p.id
 WHERE c.id=$1 AND c.title='Child' AND p.title='Original (restored)'
 AND c.content_json->>'href'='/p/'||p.id AND c.content_json->>'src'='/api/attachments/'||a.id||'/note.txt'
 AND strpos(c.content_html,p.id::text)>0 AND strpos(c.content_html,a.id::text)>0
 AND p.search_tsv @@ plainto_tsquery('simple','original')`, child) != 1 {
		t.Fatal("lost remapped parent, links, search or attachment")
	}
	a.ok("POST", backups+"/restore/start", src)
	if tw.count("SELECT count(*) FROM pages WHERE title='Original (restored 2)'") != 1 {
		t.Fatal("second merge suffix")
	}
	src["mode"] = "overwrite"
	if a.ok("POST", backups+"/restore/start", src)["reloginRequired"] != true {
		t.Fatal("expected login")
	}
	a.want(401, "GET", backups+"/status", nil)
	a.ok("POST", "/auth/login", object{"identifier": "admin", "password": "x"})
	if tw.count("SELECT count(*) FROM pages WHERE title='Original' AND id=$1", id) != 1 || tw.filesOnDisk() != 1 || tw.count("SELECT count(*) FROM user_scratchpads WHERE content='saved'") != 1 || tw.count("SELECT count(*) FROM page_bookmarks") != 1 {
		t.Fatal("incomplete overwrite")
	}
	a.want(200, "GET", strings.TrimPrefix(file, "/api"), nil)

	fresh := newTestWiki(t)
	fresh.exec("TRUNCATE users,spaces CASCADE")
	fresh.putImportFile(name, archive)
	guest := fresh.client()
	guest.ok("GET", "/setup/backups", nil)
	guest.ok("POST", "/setup/restore/inspect", object{"source": "import", "filename": name})
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, _ := writer.CreateFormFile("file", "copy.7z")
	_, _ = part.Write(archive)
	writer.Close()
	req, _ := http.NewRequest("POST", fresh.url+"/api/setup/restore/inspect", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	code, info := guest.send(req)
	if code != 200 || str(info, "uploadToken") == "" {
		t.Fatal(code, info)
	}
	guest.ok("POST", "/setup/restore", object{"source": "upload", "uploadToken": info["uploadToken"]})
	guest.want(403, "POST", "/setup/restore", src)
	guest.ok("POST", "/auth/login", object{"identifier": "admin", "password": "x"})
	guest.want(200, "GET", strings.TrimPrefix(file, "/api"), nil)
}

func TestBackupRejectsUnsafeArchives(t *testing.T) {
	seven := sevenZip(t)
	tw := newTestWiki(t)
	stage := t.TempDir()
	if err := os.Mkdir(filepath.Join(stage, "uploads"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"database.json": "{}", "manifest.json": `{"formatVersion":1,"createdAt":"2026-01-01T12:00:00+01:00","stats":{"users":1,"uploadFiles":1}}`} {
		if err := os.WriteFile(filepath.Join(stage, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(stage, "uploads", "link")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "unsafe.7z")
	cmd := exec.Command(seven, "a", "-snl", path, ".")
	cmd.Dir = stage
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dest := tw.putImportFile("unsafe.7z", data)
	if err := os.Symlink(dest, filepath.Join(filepath.Dir(dest), "link.7z")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unsafe.7z", "link.7z"} {
		for _, op := range []string{"inspect", "start"} {
			tw.admin.want(400, "POST", backups+"/restore/"+op, object{"source": "import", "filename": name, "mode": "overwrite"})
		}
	}
}

func TestBackupRollbackOnCommitFailure(t *testing.T) {
	sevenZip(t)
	tw := newTestWiki(t)
	id, _ := tw.admin.page(tw.space, "", "Before", "public")
	tw.admin.attach(id)
	file := str(tw.admin.ok("POST", backups+"/run", nil), "filename")
	tw.admin.ok("PUT", "/pages/"+id, object{"title": "After"})
	live := tw.admin.attach(id)
	tw.exec(`CREATE FUNCTION reject_restore() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN RAISE EXCEPTION 'injected commit failure'; END $$;
 CREATE CONSTRAINT TRIGGER reject_restore AFTER INSERT ON pages DEFERRABLE INITIALLY DEFERRED
 FOR EACH ROW EXECUTE FUNCTION reject_restore()`)
	for _, mode := range []string{"merge", "overwrite"} {
		tw.admin.want(500, "POST", backups+"/restore/start", object{"source": "backup", "filename": file, "mode": mode})
		if tw.filesOnDisk() != 2 || tw.count("SELECT count(*) FROM pages WHERE id=$1 AND title='After'", id) != 1 {
			t.Fatal("failed restore affected live data")
		}
		tw.admin.want(200, "GET", live, nil)
		if leftovers, _ := filepath.Glob(filepath.Join(tw.cfg.DataDir, ".restoring-*")); len(leftovers) > 0 {
			t.Fatal(leftovers)
		}
	}
}

func TestBackupMergeIntoDifferentWiki(t *testing.T) {
	sevenZip(t)
	source, target := newTestWiki(t), newTestWiki(t)
	source.editor("extra")
	source.admin.ok("PUT", "/widgets/scratchpad", object{"content": "from backup"})
	target.admin.ok("PUT", "/widgets/scratchpad", object{"content": "keep me"})
	first, _ := source.admin.page(source.space, "", "Unique", "public")
	source.admin.page(source.space, "", "Overlap", "public")
	target.admin.page(target.space, "", "overlap", "public")
	target.exec("UPDATE pages SET slug='different' WHERE title='overlap'")
	target.exec("UPDATE users SET display_name='Live Admin'")
	source.exec("INSERT INTO page_permissions(page_id,user_id) SELECT $1,id FROM users WHERE username='extra'", first)
	source.exec("INSERT INTO import_history(source_type,filename,sha256,target_space_id,imported_by) SELECT 'test','a','hash',$1,id FROM users WHERE username='admin'", source.space)
	name := str(source.admin.ok("POST", backups+"/run", nil), "filename")
	data, err := os.ReadFile(filepath.Join(source.cfg.DataDir, "backup", name))
	if err != nil {
		t.Fatal(err)
	}
	target.putImportFile(name, data)
	target.admin.ok("POST", backups+"/restore/start", object{"source": "import", "filename": name, "mode": "merge"})
	for _, query := range []string{
		"SELECT count(*) FROM users WHERE username='admin' AND display_name='Live Admin'",
		"SELECT count(*) FROM users WHERE username='extra'",
		"SELECT count(*) FROM pages WHERE title='Overlap (restored)'",
		"SELECT count(*) FROM user_scratchpads WHERE content='keep me'",
		"SELECT count(*) FROM page_permissions p JOIN users u ON u.id=p.user_id WHERE u.username='extra'",
	} {
		if target.count(query) != 1 {
			t.Fatal(query)
		}
	}
	if target.count("SELECT count(*) FROM pages p JOIN users u ON u.id=p.created_by WHERE p.id=$1 AND p.title='Unique' AND p.space_id=$2 AND u.username='admin'", first, target.space) != 1 ||
		target.count("SELECT count(*) FROM import_history WHERE target_space_id=$1", target.space) != 1 {
		t.Fatal("space or user ID mapping failed")
	}
}

func TestBackupPathTraversal(t *testing.T) {
	seven := sevenZip(t)
	tw := newTestWiki(t)
	id, _ := tw.admin.page(tw.space, "", "Traversal", "public")
	tw.admin.attach(id)
	name := str(tw.admin.ok("POST", backups+"/run", nil), "filename")
	disk, err := os.ReadDir(filepath.Join(tw.cfg.DataDir, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tw.cfg.DataDir, "backup", name)
	if out, err := exec.Command(seven, "rn", path, "uploads/"+disk[0].Name(), "../outside").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	for _, op := range []string{"inspect", "start"} {
		tw.admin.want(400, "POST", backups+"/restore/"+op, object{"source": "backup", "filename": name, "mode": "overwrite"})
	}
	if _, err := os.Stat(filepath.Join(tw.cfg.DataDir, "outside")); !os.IsNotExist(err) {
		t.Fatal("archive escaped staging directory")
	}
}

func TestBackupFileChangesAndFailure(t *testing.T) {
	sevenZip(t)
	tw := newTestWiki(t)
	id, _ := tw.admin.page(tw.space, "", "Files", "public")
	tw.admin.attach(id)
	dir := filepath.Join(tw.cfg.DataDir, "uploads")
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	storage := filepath.Join(dir, files[0].Name())
	svc := backup.New(tw.pool, tw.cfg.DataDir, 0, 0)
	ctx := t.Context()
	if err := svc.Save(ctx, backup.BackupSettings{Schedule: "daily", Time: "00:00", Monthday: 1, RetainCount: 1, SkipIfUnchanged: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Run(ctx); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dir, "extra")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "empty"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	day := time.Now()
	if err := svc.CheckSchedule(ctx, day); err != nil {
		t.Fatal(err)
	}
	_, status, err := svc.Settings(ctx)
	if err != nil || status.LastStatus != "ok" {
		t.Fatal(status, err)
	}
	if err := os.Remove(storage); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckSchedule(ctx, day.AddDate(0, 0, 1)); err == nil {
		t.Fatal("missing attachment should fail backup")
	}
	_, failed, err := svc.Settings(ctx)
	if err != nil || failed.LastStatus != "error" || failed.LastFile != status.LastFile || failed.LastPeriod == status.LastPeriod {
		t.Fatal(failed, err)
	}
	entries, err := os.ReadDir(filepath.Join(tw.cfg.DataDir, "backup"))
	if err != nil || len(entries) != 1 || entries[0].Name() != status.LastFile {
		t.Fatal("expected only the previous backup", entries, err)
	}
	tw.admin.ok("POST", backups+"/restore/start", object{"source": "backup", "filename": status.LastFile, "mode": "overwrite"})
	for _, path := range []string{storage, filepath.Join(nested, "empty")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}
