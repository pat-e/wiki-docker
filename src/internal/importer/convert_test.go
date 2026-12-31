package importer

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var blockTypes = []string{
	"paragraph", "heading", "blockquote", "horizontalRule", "bulletList", "orderedList", "taskList", "codeBlock",
	"callout", "childrenBlock", "table", "image",
}

// checkSchema repeats the content rules of the editor's schema, which would reject a document breaking them.
func checkSchema(t *testing.T, n *Node) {
	t.Helper()
	types := func(allowed ...string) {
		for _, c := range n.Content {
			if !slices.Contains(allowed, c.Type) {
				t.Errorf("%s may not contain %s", n.Type, c.Type)
			}
		}
	}
	atLeast := func() {
		if len(n.Content) == 0 {
			t.Errorf("%s needs content", n.Type)
		}
	}
	switch n.Type {
	case "doc", "blockquote", "callout", "tableCell", "tableHeader":
		atLeast()
		types(blockTypes...)
	case "paragraph", "heading":
		types("text", "hardBreak")
	case "codeBlock":
		types("text")
		for _, c := range n.Content {
			if len(c.Marks) > 0 {
				t.Error("code blocks take no marks")
			}
		}
	case "bulletList", "orderedList":
		atLeast()
		types("listItem")
	case "taskList":
		atLeast()
		types("taskItem")
	case "listItem", "taskItem":
		types(blockTypes...)
		if len(n.Content) == 0 || n.Content[0].Type != "paragraph" {
			t.Errorf("%s must start with a paragraph", n.Type)
		}
	case "table":
		atLeast()
		types("tableRow")
	case "tableRow":
		types("tableCell", "tableHeader")
	case "text":
		if n.Text == "" {
			t.Error("empty text node")
		}
		seen := map[string]bool{}
		for _, m := range n.Marks {
			if seen[m.Type] {
				t.Errorf("mark %s twice", m.Type)
			}
			seen[m.Type] = true
		}
		if seen["code"] && len(n.Marks) > 1 {
			t.Errorf("code combined with other marks: %v", n.Marks)
		}
	case "hardBreak", "horizontalRule", "image", "childrenBlock":
		types()
	default:
		t.Errorf("unknown node type %q", n.Type)
	}
	for _, c := range n.Content {
		checkSchema(t, c)
	}
}

func convertString(t *testing.T, body string, r resolver) (*Node, string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(`<div id="main-content">` + body + `</div>`))
	if err != nil {
		t.Fatal(err)
	}
	out := convertPage(findFirst(doc, byID("main-content")), r)
	checkSchema(t, out)
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return out, string(data)
}

func TestConvert(t *testing.T) {
	r := resolver{
		attachment: func(ref string) (fileRef, bool) {
			switch ref {
			case "attachments/1/2.png":
				return fileRef{URL: "/api/attachments/x/shot.png", Name: "shot.png", Displayable: true}, true
			case "attachments/1/3.tif":
				return fileRef{URL: "/api/attachments/y/scan.tif", Name: "scan.tif"}, true
			}
			return fileRef{}, false
		},
		link: func(href string) (string, bool) {
			if href == "Other_7.html#a" {
				return "/p/other#a", true
			}
			return "", false
		},
	}
	cases := []struct {
		name, in, want string // want is the HTML rendering
	}{
		{"empty page", "  \n ", "<p></p>"},
		{"white space", "<p>  one\n  <strong>two </strong> three </p>", "<p>one <strong>two </strong>three</p>"},
		{"blank lines collapse", "<p>a</p><p><br/></p><p><br/></p><p>b</p><p><br/></p>", "<p>a</p><p></p><p>b</p>"},
		{"trailing breaks", "<p>a:<br/><br/></p>", "<p>a:</p>"},
		{"heading", `<h3 id="x"> Title <em>here</em> </h3><h2></h2>`, "<h3>Title <em>here</em></h3>"},
		{"code wins over bold", "<p><strong><code>ls</code></strong></p>", "<p><code>ls</code></p>"},
		{"link wins over code", `<p><a href="https://e.com"><code>x</code></a></p>`, `<p><a href="https://e.com" rel="noopener noreferrer">x</a></p>`},
		{"script links", `<p><a href="javascript:alert(1)">a</a> <a href=" jAva&#09;script:x">b</a> <a href="data:text/html,x">c</a> <a href="vbscript:x">d</a></p>`, "<p>a b c d</p>"},
		{"anchors and users", `<p><a href="#top">top</a> <a class="confluence-userlink" href="/display/~admin">admin</a></p>`, "<p>top admin</p>"},
		{"page link", `<p><a href="Other_7.html#a">see</a></p>`, `<p><a href="/p/other#a" rel="noopener noreferrer">see</a></p>`},
		{
			"code panel", `<div class="code panel"><div class="codeHeader panelHeader"><b>Run it</b></div><div class="codeContent panelContent">` +
				`<pre class="syntaxhighlighter-pre" data-syntaxhighlighter-params="brush: bash; gutter: false">a&nbsp;&amp;&amp; b` + "\nc\n" + `</pre></div></div>`,
			"<p><strong>Run it</strong></p><pre><code class=\"language-bash\">a &amp;&amp; b\nc</code></pre>",
		},
		{"powershell alias", `<pre class="brush: ps">x</pre>`, `<pre><code class="language-powershell">x</code></pre>`},
		{"unknown language", `<pre data-syntaxhighlighter-params="brush: cobol">x</pre>`, `<pre><code>x</code></pre>`},
		{
			"highlighter table", `<div class="syntaxhighlighter bash"><table><tr><td class="gutter"><div class="line">1</div></td>` +
				`<td class="code"><div class="line">echo</div><div class="line">exit</div></td></tr></table></div>`,
			"<pre><code class=\"language-bash\">echo\nexit</code></pre>",
		},
		{"command listing", `<ul class="prefixed"><li class="line">a</li><li class="line">b</li></ul>`, "<pre><code>a\nb</code></pre>"},
		{
			"callouts", `<div class="confluence-information-macro confluence-information-macro-note"><span class="aui-icon confluence-information-macro-icon">i</span>` +
				`<div class="confluence-information-macro-body">careful</div></div>`,
			`<div data-type="callout" data-variant="warning"><p>careful</p></div>`,
		},
		{"children", `<p><ul class="childpages-macro"><li><a href="a.html">A</a></li></ul></p>`, `<div data-type="children-block" data-depth="1"></div>`},
		{
			"tasks", `<ul class="inline-task-list"><li data-inline-task-id="1" class="checked">done</li><li data-inline-task-id="2">open</li></ul>`,
			`<ul data-type="taskList"><li data-type="taskItem" data-checked="true"><label><input type="checkbox" checked disabled><span></span></label><div><p>done</p></div></li>` +
				`<li data-type="taskItem" data-checked="false"><label><input type="checkbox" disabled><span></span></label><div><p>open</p></div></li></ul>`,
		},
		{"list starting with code", `<ul><li><pre>x</pre></li></ul>`, "<ul><li><p></p><pre><code>x</code></pre></li></ul>"},
		{"indented sublist", `<ul><li>a</li><li style="list-style-type: none"><ul><li>b</li></ul></li></ul>`, "<ul><li><p>a</p><ul><li><p>b</p></li></ul></li></ul>"},
		{"stray content in list", `<ol start="3"><li>a</li><pre>x</pre></ol>`, `<ol start="3"><li><p>a</p><pre><code>x</code></pre></li></ol>`},
		{
			"image splits paragraph", `<p>before <span><img src="attachments/1/2.png" width="300"/></span> after</p>`,
			`<p>before</p><img src="/api/attachments/x/shot.png" alt="shot" style="width: 300px"><p>after</p>`,
		},
		{"tiff becomes a link", `<p><img src="attachments/1/3.tif"/></p>`, `<p><a href="/api/attachments/y/scan.tif" rel="noopener noreferrer">scan.tif</a></p>`},
		{"emoticon", `<p>hi <img class="emoticon" data-emoji-id="1f604" src="plugins/x"/></p>`, "<p>hi 😄</p>"},
		{
			"noise", `<div class="plugin_attachments_container"><table><tr><td>x</td></tr></table></div><div class="search-macro">s</div>` +
				`<div class="recently-updated">r</div><div class="toc-macro">t</div><script>alert(1)</script><p>kept</p>`,
			"<p>kept</p>",
		},
		{
			"ragged table", `<table><tbody><tr><th colspan="2">h</th></tr><tr><td></td></tr></tbody></table>`,
			`<table><tbody><tr><th colspan="2"><p>h</p></th></tr><tr><td><p></p></td><td><p></p></td></tr></tbody></table>`,
		},
		{
			"rowspan past the end", `<table><tr><td rowspan="9">a</td><td>b</td></tr><tr><td>c</td></tr></table>`,
			`<table><tbody><tr><td rowspan="2"><p>a</p></td><td><p>b</p></td></tr><tr><td><p>c</p></td></tr></tbody></table>`,
		},
		{"empty containers", `<blockquote></blockquote><ul></ul><table></table><pre></pre><a href="https://e.com"></a>`, "<p></p>"},
		{"iframe", `<iframe src="//www.youtube.com/embed/x"></iframe>`, `<p><a href="https://www.youtube.com/embed/x" rel="noopener noreferrer">https://www.youtube.com/embed/x</a></p>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := convertString(t, tc.in, r)
			if got := RenderHTML(doc); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

// Whatever the nesting, the result has to satisfy the schema.
func TestConvertHostileNesting(t *testing.T) {
	tags := []string{"p", "div", "ul", "li", "ol", "table", "tr", "td", "h1", "blockquote", "pre", "code", "a", "strong", "span"}
	for _, outer := range tags {
		for _, inner := range tags {
			body := "<" + outer + "><" + inner + `>x<img src="https://e.com/i.png"><br>y</` + inner + "></" + outer + ">"
			convertString(t, body+"<ul><"+outer+">z</"+outer+"></ul>", resolver{})
		}
	}
	convertString(t, strings.Repeat("<div><ul><li>", 160)+"deep", resolver{})
}

func TestPlainText(t *testing.T) {
	doc, _ := convertString(t, "<h1>T</h1><p>a<br/>b</p><table><tr><td>c</td></tr></table><pre>d\n\ne</pre>", resolver{})
	if got, want := PlainText(doc), "T\na\nb\nc\nd\ne"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"export.zip": true, "Confluence space (1).ZIP": true,
		"": false, ".zip": false, ".hidden.zip": false, "a.tar": false, "zip": false, "..": false, "../a.zip": false,
		"a/../b.zip": false, "/etc/a.zip": false, "sub/a.zip": false, "a..zip": false, "a\x00.zip": false,
	} {
		if got := validName(name); got != want {
			t.Errorf("validName(%q) = %v", name, got)
		}
	}
}

func TestCleanFilename(t *testing.T) {
	long := strings.Repeat("ü", 300) + ".pdf"
	if got := cleanFilename(long); len(got) > 240 || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("long name became %q", got)
	}
	for in, want := range map[string]string{"../../etc/passwd": ".._.._etc_passwd", "a\nb.txt": "ab.txt", "..": "attachment.bin", "": "attachment.bin"} {
		if got := cleanFilename(in); got != want {
			t.Errorf("cleanFilename(%q) = %q, want %q", in, got, want)
		}
	}
}
