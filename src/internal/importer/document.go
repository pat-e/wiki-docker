package importer

import (
	"fmt"
	"html"
	"strings"
)

// Node is a ProseMirror node in the JSON form the editor stores. Only types and attributes of the schema in
// src/frontend/src/editor/extensions.ts may be produced.
type Node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []*Node        `json:"content,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
	Text    string         `json:"text,omitempty"`
}

// Mark is an inline format of a text node.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

func node(kind string, content ...*Node) *Node { return &Node{Type: kind, Content: content} }

func paragraph(content ...*Node) *Node { return node("paragraph", content...) }

func textNode(text string, marks ...Mark) *Node { return &Node{Type: "text", Text: text, Marks: marks} }

// emptyParagraph reports whether n is a paragraph without content.
func emptyParagraph(n *Node) bool { return n.Type == "paragraph" && len(n.Content) == 0 }

func attrString(attrs map[string]any, key string) string {
	s, _ := attrs[key].(string)
	return s
}

func attrInt(attrs map[string]any, key string, fallback int) int {
	if n, ok := attrs[key].(int); ok {
		return n
	}
	return fallback
}

// RenderHTML writes the document the way the editor's own HTML output looks.
func RenderHTML(doc *Node) string {
	var b strings.Builder
	for _, n := range doc.Content {
		renderHTML(&b, n)
	}
	return b.String()
}

var markTags = map[string]string{
	"bold": "strong", "italic": "em", "underline": "u", "strike": "s", "code": "code", "highlight": "mark",
}

func renderHTML(b *strings.Builder, n *Node) {
	wrap := func(open, close string) {
		b.WriteString(open)
		for _, c := range n.Content {
			renderHTML(b, c)
		}
		b.WriteString(close)
	}
	esc := html.EscapeString
	switch n.Type {
	case "text":
		var closing []string
		for _, m := range n.Marks {
			if m.Type == "link" {
				fmt.Fprintf(b, `<a href="%s" rel="noopener noreferrer">`, esc(attrString(m.Attrs, "href")))
				closing = append(closing, "</a>")
			} else if tag := markTags[m.Type]; tag != "" {
				b.WriteString("<" + tag + ">")
				closing = append(closing, "</"+tag+">")
			}
		}
		b.WriteString(esc(n.Text))
		for i := len(closing) - 1; i >= 0; i-- {
			b.WriteString(closing[i])
		}
	case "paragraph":
		wrap("<p>", "</p>")
	case "heading":
		level := attrInt(n.Attrs, "level", 1)
		wrap(fmt.Sprintf("<h%d>", level), fmt.Sprintf("</h%d>", level))
	case "blockquote":
		wrap("<blockquote>", "</blockquote>")
	case "horizontalRule":
		b.WriteString("<hr>")
	case "hardBreak":
		b.WriteString("<br>")
	case "bulletList":
		wrap("<ul>", "</ul>")
	case "orderedList":
		open := "<ol>"
		if start := attrInt(n.Attrs, "start", 1); start != 1 {
			open = fmt.Sprintf(`<ol start="%d">`, start)
		}
		wrap(open, "</ol>")
	case "listItem":
		wrap("<li>", "</li>")
	case "taskList":
		wrap(`<ul data-type="taskList">`, "</ul>")
	case "taskItem":
		checked, attr := "false", ""
		if v, _ := n.Attrs["checked"].(bool); v {
			checked, attr = "true", " checked"
		}
		wrap(fmt.Sprintf(`<li data-type="taskItem" data-checked="%s"><label><input type="checkbox"%s disabled><span></span></label><div>`, checked, attr), "</div></li>")
	case "codeBlock":
		open := "<pre><code>"
		if lang := attrString(n.Attrs, "language"); lang != "" {
			open = `<pre><code class="language-` + esc(lang) + `">`
		}
		wrap(open, "</code></pre>")
	case "callout":
		wrap(`<div data-type="callout" data-variant="`+esc(attrString(n.Attrs, "variant"))+`">`, "</div>")
	case "childrenBlock":
		fmt.Fprintf(b, `<div data-type="children-block" data-depth="%d"></div>`, attrInt(n.Attrs, "depth", 1))
	case "table":
		wrap("<table><tbody>", "</tbody></table>")
	case "tableRow":
		wrap("<tr>", "</tr>")
	case "tableHeader", "tableCell":
		tag := "td"
		if n.Type == "tableHeader" {
			tag = "th"
		}
		open := "<" + tag
		for _, key := range []string{"colspan", "rowspan"} {
			if v := attrInt(n.Attrs, key, 1); v > 1 {
				open += fmt.Sprintf(` %s="%d"`, key, v)
			}
		}
		wrap(open+">", "</"+tag+">")
	case "image":
		b.WriteString(`<img src="` + esc(attrString(n.Attrs, "src")) + `"`)
		for _, key := range []string{"alt", "title"} {
			if v := attrString(n.Attrs, key); v != "" {
				b.WriteString(" " + key + `="` + esc(v) + `"`)
			}
		}
		if width := attrString(n.Attrs, "width"); width != "" {
			b.WriteString(` style="width: ` + esc(width) + `"`)
		}
		b.WriteString(">")
	default:
		wrap("", "")
	}
}

// PlainText is the searchable text of the document, one line per text block.
func PlainText(doc *Node) string {
	var lines []string
	var walk func(*Node)
	walk = func(n *Node) {
		switch n.Type {
		case "paragraph", "heading", "codeBlock":
			var b strings.Builder
			for _, c := range n.Content {
				if c.Type == "hardBreak" {
					b.WriteByte('\n')
				} else {
					b.WriteString(c.Text)
				}
			}
			for _, line := range strings.Split(b.String(), "\n") {
				if strings.TrimSpace(line) != "" {
					lines = append(lines, line)
				}
			}
		default:
			for _, c := range n.Content {
				walk(c)
			}
		}
	}
	walk(doc)
	return strings.Join(lines, "\n")
}
