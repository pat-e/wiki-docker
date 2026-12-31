package export

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// blockedElements run or load code, or make the parser read what follows differently from how it is written out
// again (raw text and foreign content), which can bring markup back to life. They are removed with their content.
var blockedElements = map[string]bool{
	"script": true, "iframe": true, "object": true, "embed": true, "style": true,
	"applet": true, "base": true, "frame": true, "frameset": true, "link": true, "meta": true,
	"math": true, "svg": true, "noembed": true, "noframes": true, "noscript": true, "plaintext": true,
	"template": true, "xmp": true,
}

// urlAttributes hold an address the browser may follow or load.
var urlAttributes = map[string]bool{
	"action": true, "background": true, "cite": true, "data": true, "formaction": true, "href": true,
	"poster": true, "src": true, "srcset": true,
}

// SanitizeHTML makes a page's stored HTML safe to open as a file of its own. The HTML comes from clients, so
// nothing guarantees that the editor produced it.
func SanitizeHTML(fragment string) string {
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), body)
	if err != nil {
		return html.EscapeString(fragment)
	}
	var b strings.Builder
	for _, n := range nodes {
		if !clean(n) {
			continue
		}
		if err := html.Render(&b, n); err != nil {
			return html.EscapeString(fragment)
		}
	}
	return b.String()
}

// clean strips the node's subtree in place and reports whether the node itself may stay.
func clean(n *html.Node) bool {
	switch n.Type {
	case html.TextNode:
		return true
	case html.ElementNode:
	default: // comments and doctypes
		return false
	}
	if n.Namespace != "" || blockedElements[strings.ToLower(n.Data)] {
		return false
	}
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
		key := strings.ToLower(a.Key)
		return strings.HasPrefix(key, "on") || key == "srcdoc" || (urlAttributes[key] && unsafeURL(a.Val))
	})
	for child := n.FirstChild; child != nil; {
		next := child.NextSibling
		if !clean(child) {
			n.RemoveChild(child)
		}
		child = next
	}
	return true
}

func unsafeURL(value string) bool {
	// Browsers ignore whitespace and control characters in and around the scheme.
	v := strings.ToLower(strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, value))
	if strings.HasPrefix(v, "javascript:") || strings.HasPrefix(v, "vbscript:") {
		return true
	}
	// Of the data: URLs only images are wanted; text/html and friends are documents that can run scripts.
	return strings.HasPrefix(v, "data:") && !strings.HasPrefix(v, "data:image/")
}
