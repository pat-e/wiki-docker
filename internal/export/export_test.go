package export

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestHTMLToMarkdown(t *testing.T) {
	md := HTMLToMarkdown("My Page", `<h2>Section</h2><p>Some <strong>bold</strong> and <em>italic</em> text with a <a href="https://example.com">link</a>.</p><ul><li>one</li><li>two</li></ul><pre><code>go test ./...</code></pre>`)

	if !strings.HasPrefix(md, "# My Page\n\n") {
		t.Errorf("missing title heading: %q", md)
	}
	if !strings.HasSuffix(md, "\n") || strings.HasSuffix(md, "\n\n") {
		t.Errorf("want exactly one trailing newline: %q", md)
	}
	for _, want := range []string{"## Section", "**bold**", "*italic*", "[link](https://example.com)", "- one", "- two", "go test ./..."} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown is missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "<p>") || strings.Contains(md, "<strong>") {
		t.Errorf("markdown still contains HTML tags:\n%s", md)
	}
}

func readZip(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		if _, dup := files[f.Name]; dup {
			t.Errorf("duplicate zip entry %q", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open entry %s: %v", f.Name, err)
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read entry %s: %v", f.Name, err)
		}
		files[f.Name] = string(content)
	}
	return files
}

func names(files map[string]string) []string {
	out := make([]string, 0, len(files))
	for name := range files {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func ptr(s string) *string { return &s }

func TestBuildZipNestedPaths(t *testing.T) {
	const (
		guide   = "11111111-guide"
		install = "22222222-install"
		linux   = "33333333-linux"
		about   = "44444444-about"
	)
	// Children are listed before their parents on purpose: order must not matter.
	pages := []ExportPage{
		{ID: linux, ParentID: ptr(install), SpaceSlug: "docs", Slug: "linux", Title: "Linux", ContentHTML: "<p>penguin</p>"},
		{ID: install, ParentID: ptr(guide), SpaceSlug: "docs", Slug: "install", Title: "Install"},
		{ID: guide, SpaceSlug: "docs", Slug: "guide", Title: "Guide"},
		{ID: about, ParentID: ptr(""), SpaceSlug: "docs", Slug: "about", Title: "About"},
	}

	data, err := BuildZip(pages, nil)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	files := readZip(t, data)

	want := []string{
		"docs/about.md",
		"docs/guide/index.md",
		"docs/guide/install/index.md",
		"docs/guide/install/linux.md",
	}
	if got := names(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if got := files["docs/guide/install/linux.md"]; got != "# Linux\n\npenguin\n" {
		t.Errorf("linux.md = %q", got)
	}
}

func TestBuildZipIncludesAttachments(t *testing.T) {
	stored := filepath.Join(t.TempDir(), "stored.bin")
	if err := os.WriteFile(stored, []byte("attachment body"), 0o600); err != nil {
		t.Fatal(err)
	}

	pages := []ExportPage{{ID: "11111111-page", SpaceSlug: "docs", Slug: "page", Title: "Page"}}
	attachments := []ExportAttachment{
		{ID: "aaaaaaaa-1", PageID: "11111111-page", Filename: "my report.txt", StoragePath: stored},
		{ID: "bbbbbbbb-2", PageID: "11111111-page", Filename: "gone.txt", StoragePath: stored + ".missing"},
		{ID: "cccccccc-3", PageID: "not-exported", Filename: "other.txt", StoragePath: stored},
	}

	data, err := BuildZip(pages, attachments)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	files := readZip(t, data)

	// The missing file and the attachment of a page outside the export are skipped.
	want := []string{"docs/attachments/aaaaaaaa-my-report.txt", "docs/page.md"}
	if got := names(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if got := files["docs/attachments/aaaaaaaa-my-report.txt"]; got != "attachment body" {
		t.Errorf("attachment content = %q", got)
	}
}

func TestBuildZipSanitizesAndDeduplicatesPaths(t *testing.T) {
	pages := []ExportPage{
		{ID: "11111111-a", SpaceSlug: "../../etc", Slug: "../passwd", Title: "A"},
		{ID: "22222222-b", SpaceSlug: "../../etc", Slug: "passwd", Title: "B"},
	}

	data, err := BuildZip(pages, nil)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}

	want := []string{"etc/passwd-22222222.md", "etc/passwd.md"}
	if got := names(readZip(t, data)); !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestBuildZipEmpty(t *testing.T) {
	data, err := BuildZip(nil, nil)
	if err != nil {
		t.Fatalf("BuildZip: %v", err)
	}
	if files := readZip(t, data); len(files) != 0 {
		t.Errorf("expected an empty archive, got %v", names(files))
	}
}

func TestSanitizeHTMLRemovesActiveContent(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"script", `<p>a</p><script>alert(1)</script>`, `<p>a</p>`},
		{"nested script", `<div><p><SCRIPT src=x></SCRIPT>b</p></div>`, `<div><p>b</p></div>`},
		{"iframe", `<iframe src="https://evil.example"></iframe>ok`, `ok`},
		{"object and embed", `<object data="x.swf"><p>in</p></object><embed src="x">ok`, `ok`},
		{"style element", `<style>body{display:none}</style><p>x</p>`, `<p>x</p>`},
		{"meta refresh and base", `<meta http-equiv="refresh" content="0;url=//evil"><base href="//evil">ok`, `ok`},
		{"event handlers", `<img src="/a.png" onerror="alert(1)" ONLOAD="x()">`, `<img src="/a.png"/>`},
		{"javascript link", `<a href="javascript:alert(1)">x</a>`, `<a>x</a>`},
		{"obfuscated scheme", `<a href=" JaVa&#x09;Script&colon;alert(1)">x</a>`, `<a>x</a>`},
		{"vbscript", `<a href="vbscript:msgbox">x</a>`, `<a>x</a>`},
		{"data html", `<a href="data:text/html,&lt;script&gt;alert(1)&lt;/script&gt;">x</a>`, `<a>x</a>`},
		{"form action", `<form action="javascript:alert(1)"><button formaction="javascript:alert(2)">go</button></form>`, `<form><button>go</button></form>`},
		{"svg", `<svg><a xlink:href="javascript:alert(1)"><text>t</text></a></svg>ok`, `ok`},
		{"raw text smuggling", `<noscript><p title="</noscript><img src=x onerror=alert(1)>">`, `<img src="x"/>&#34;&gt;`},
		{"comment", `<!--[if IE]><script>x</script><![endif]-->ok`, `ok`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SanitizeHTML(tt.in)
			for _, bad := range []string{"<script", "<iframe", "<object", "<embed", "<style", "<svg", "onerror", "onload", "javascript:", "vbscript:", "data:text"} {
				if strings.Contains(strings.ToLower(got), bad) {
					t.Errorf("SanitizeHTML(%q) = %q, still contains %q", tt.in, got, bad)
				}
			}
			// What a parser makes of raw text depends on its scripting flag; only the safety of it matters.
			if tt.name != "raw text smuggling" && got != tt.want {
				t.Errorf("SanitizeHTML(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSanitizeHTMLKeepsEditorContent(t *testing.T) {
	for _, in := range []string{
		`<h2 id="s">Section</h2><p style="text-align: center"><strong>bold</strong> <a href="https://example.com" rel="noopener">link</a></p>`,
		`<div data-type="callout" data-variant="info"><p>javascript: is a language prefix in this text</p></div>`,
		`<pre><code class="language-go">if a &lt; b {}</code></pre>`,
		`<table><tbody><tr><td colspan="2"><p>cell</p></td></tr></tbody></table>`,
		`<img src="/api/attachments/1/a.png" width="200" alt="a"/><img src="data:image/png;base64,AAAA"/>`,
		`<ul data-type="taskList"><li data-checked="true"><label><input type="checkbox" checked=""/></label><div><p>done</p></div></li></ul>`,
		`<a href="/s/general/welcome">relative</a><a href="mailto:a@example.com">mail</a>`,
	} {
		if got := SanitizeHTML(in); got != in {
			t.Errorf("SanitizeHTML changed editor content:\n in: %s\nout: %s", in, got)
		}
	}
}

func TestWriteZipStreams(t *testing.T) {
	stored := filepath.Join(t.TempDir(), "stored.bin")
	body := strings.Repeat("attachment body ", 1<<16)
	if err := os.WriteFile(stored, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	pages := []ExportPage{{ID: "11111111-page", SpaceSlug: "docs", Slug: "page", Title: "Page", ContentHTML: "<p>hi</p>"}}
	attachments := []ExportAttachment{{ID: "aaaaaaaa-1", PageID: "11111111-page", Filename: "big.txt", StoragePath: stored}}

	var buf bytes.Buffer
	if err := WriteZip(&buf, pages, attachments); err != nil {
		t.Fatalf("WriteZip: %v", err)
	}
	files := readZip(t, buf.Bytes())
	want := []string{"docs/attachments/aaaaaaaa-big.txt", "docs/page.md"}
	if got := names(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if files["docs/attachments/aaaaaaaa-big.txt"] != body {
		t.Error("attachment content differs")
	}
}

type failingWriter struct{ remaining int }

var errDisconnected = errors.New("client went away")

func (w *failingWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, errDisconnected
	}
	w.remaining -= len(p)
	return len(p), nil
}

func TestWriteZipReportsWriteErrors(t *testing.T) {
	stored := filepath.Join(t.TempDir(), "stored.bin")
	if err := os.WriteFile(stored, []byte(strings.Repeat("0123456789", 1<<16)), 0o600); err != nil {
		t.Fatal(err)
	}
	pages := []ExportPage{{ID: "11111111-page", SpaceSlug: "docs", Slug: "page", Title: "Page"}}
	attachments := []ExportAttachment{{ID: "aaaaaaaa-1", PageID: "11111111-page", Filename: "big.txt", StoragePath: stored}}

	for _, limit := range []int{0, 10, 200} {
		if err := WriteZip(&failingWriter{remaining: limit}, pages, attachments); !errors.Is(err, errDisconnected) {
			t.Errorf("limit %d: err = %v, want %v", limit, err, errDisconnected)
		}
	}
}
