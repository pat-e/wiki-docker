package importer

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// fileRef is an imported file as page content refers to it.
type fileRef struct {
	URL  string
	Name string
	// Displayable reports whether a browser can show the file in an <img>.
	Displayable bool
}

// resolver maps the references of one exported page to their places in the wiki.
type resolver struct {
	// attachment resolves a reference to a file of the export.
	attachment func(ref string) (fileRef, bool)
	// link resolves a reference that only means something inside Confluence or the export. handled is false for
	// ordinary addresses; a handled reference with an empty target loses its link.
	link func(href string) (target string, handled bool)
	// ownChildren reports whether all of the referenced pages are subpages of the page being converted.
	ownChildren func(hrefs []string) bool
	warn        func(format string, args ...any)
}

// maxDepth bounds the recursion over pathological markup; deeper content is kept as text.
const maxDepth = 150

type converter struct{ resolver }

// convertPage turns the content element of an exported page into an editor document.
func convertPage(main *html.Node, r resolver) *Node {
	if r.attachment == nil {
		r.attachment = func(string) (fileRef, bool) { return fileRef{}, false }
	}
	if r.link == nil {
		r.link = func(string) (string, bool) { return "", false }
	}
	if r.ownChildren == nil {
		r.ownChildren = func([]string) bool { return true }
	}
	if r.warn == nil {
		r.warn = func(string, ...any) {}
	}
	c := &converter{r}
	var blocks []*Node
	if main != nil {
		blocks = c.blocks(main, nil, 0)
	}
	return node("doc", atLeastOne(blocks)...)
}

// atLeastOne satisfies the editor's "block+": an empty container gets an empty paragraph.
func atLeastOne(blocks []*Node) []*Node {
	if len(blocks) == 0 {
		return []*Node{paragraph()}
	}
	return blocks
}

// tidy drops empty lines at the edges and collapses runs of them.
func tidy(blocks []*Node) []*Node {
	out := blocks[:0]
	for _, b := range blocks {
		if emptyParagraph(b) && (len(out) == 0 || emptyParagraph(out[len(out)-1])) {
			continue
		}
		out = append(out, b)
	}
	for len(out) > 0 && emptyParagraph(out[len(out)-1]) {
		out = out[:len(out)-1]
	}
	return out
}

// flow collects blocks, gathering loose inline content into paragraphs.
type flow struct {
	c      *converter
	out    []*Node
	inline []*Node
}

// blocks converts the children of n.
func (c *converter) blocks(n *html.Node, marks []Mark, depth int) []*Node {
	f := &flow{c: c}
	f.children(n, marks, depth)
	f.flush()
	return tidy(f.out)
}

func (f *flow) children(n *html.Node, marks []Mark, depth int) {
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		f.walk(child, marks, depth+1)
	}
}

func (f *flow) flush() {
	if content := normalizeInline(f.inline); len(content) > 0 {
		f.out = append(f.out, paragraph(content...))
	}
	f.inline = nil
}

func (f *flow) add(blocks ...*Node) {
	f.flush()
	f.out = append(f.out, blocks...)
}

func (f *flow) text(s string, marks []Mark) {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
	if s != "" {
		f.inline = append(f.inline, textNode(s, validMarks(marks)...))
	}
}

// validMarks keeps the combinations the schema allows: code excludes every other mark. A link is worth more than
// the code look, so code is what gives way there.
func validMarks(marks []Mark) []Mark {
	code := slices.IndexFunc(marks, func(m Mark) bool { return m.Type == "code" })
	if code < 0 || len(marks) == 1 {
		return slices.Clone(marks)
	}
	if slices.ContainsFunc(marks, func(m Mark) bool { return m.Type == "link" }) {
		return slices.DeleteFunc(slices.Clone(marks), func(m Mark) bool { return m.Type == "code" })
	}
	return []Mark{marks[code]}
}

func withMark(marks []Mark, m Mark) []Mark {
	out := slices.DeleteFunc(slices.Clone(marks), func(x Mark) bool { return x.Type == m.Type })
	return append(out, m)
}

func isHTMLSpace(r rune) bool { return r == ' ' || r == '\n' || r == '\t' || r == '\r' || r == '\f' }

// collapseSpace shows runs of white space as one space, as a browser would.
func collapseSpace(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if isHTMLSpace(r) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

func sameMarks(a, b []Mark) bool {
	return slices.EqualFunc(a, b, func(x, y Mark) bool {
		return x.Type == y.Type && attrString(x.Attrs, "href") == attrString(y.Attrs, "href")
	})
}

// normalizeInline applies HTML's white space rules to a paragraph's content and merges equal neighbours. It never
// returns empty text nodes, and nothing at all for content without anything visible.
func normalizeInline(in []*Node) []*Node {
	var out []*Node
	// trimEnd removes trailing spaces before a line break or the end of the block.
	trimEnd := func() {
		for len(out) > 0 && out[len(out)-1].Type == "text" {
			last := out[len(out)-1]
			last.Text = strings.TrimRight(last.Text, " ")
			if last.Text != "" {
				return
			}
			out = out[:len(out)-1]
		}
	}
	atStart := true // at the start of a line or after a space
	for _, n := range in {
		if n.Type != "text" {
			trimEnd()
			out = append(out, n)
			atStart = true
			continue
		}
		s := collapseSpace(n.Text)
		if atStart {
			s = strings.TrimLeft(s, " ")
		}
		if s == "" {
			continue
		}
		atStart = strings.HasSuffix(s, " ")
		out = append(out, textNode(s, n.Marks...))
	}
	trimEnd()

	for len(out) > 0 && out[len(out)-1].Type == "hardBreak" {
		out = out[:len(out)-1]
		trimEnd()
	}
	for len(out) > 0 && out[0].Type == "hardBreak" {
		out = out[1:]
	}

	merged := out[:0]
	visible := false
	for _, n := range out {
		if n.Type == "text" {
			n.Text = strings.ReplaceAll(n.Text, "\u00a0", " ")
			visible = visible || strings.TrimSpace(strings.ReplaceAll(n.Text, "\u200b", "")) != ""
			if k := len(merged); k > 0 && merged[k-1].Type == "text" && sameMarks(merged[k-1].Marks, n.Marks) {
				merged[k-1].Text += n.Text
				continue
			}
		} else if n.Type != "hardBreak" {
			visible = true
		}
		merged = append(merged, n)
	}
	if !visible {
		return nil
	}
	return merged
}

// noiseClasses mark Confluence widgets and page chrome, which have no meaning outside Confluence.
var noiseClasses = []string{
	"plugin_attachments_container", "plugin-attachments-container", "attachments-macro", "search-macro",
	"recently-updated", "toc-macro", "hidden", "aui-icon", "confluence-information-macro-icon",
	"expand-control-icon", "plugin_pagetree", "page-metadata", "gutter",
}

func isNoise(n *html.Node) bool {
	return slices.ContainsFunc(strings.Fields(attr(n, "class")), func(c string) bool { return slices.Contains(noiseClasses, c) })
}

func styleOf(n *html.Node) map[string]string {
	raw := attr(n, "style")
	if raw == "" {
		return nil
	}
	out := map[string]string{}
	for _, declaration := range strings.Split(raw, ";") {
		if key, value, ok := strings.Cut(declaration, ":"); ok {
			out[strings.ToLower(strings.TrimSpace(key))] = strings.ToLower(strings.TrimSpace(value))
		}
	}
	return out
}

var tagMarks = map[string]string{
	"strong": "bold", "b": "bold", "em": "italic", "i": "italic", "cite": "italic", "var": "italic", "dfn": "italic",
	"u": "underline", "ins": "underline", "s": "strike", "strike": "strike", "del": "strike",
	"code": "code", "tt": "code", "kbd": "code", "samp": "code", "mark": "highlight",
}

// elementMarks adds the formats an element gives its content.
func elementMarks(n *html.Node, marks []Mark) []Mark {
	style := styleOf(n)
	weight := style["font-weight"]
	if mark := tagMarks[n.Data]; mark != "" && !(mark == "bold" && weight == "normal") {
		marks = withMark(marks, Mark{Type: mark})
	}
	if weight == "bold" || weight == "bolder" || weight == "700" || weight == "800" || weight == "900" {
		marks = withMark(marks, Mark{Type: "bold"})
	}
	if style["font-style"] == "italic" {
		marks = withMark(marks, Mark{Type: "italic"})
	}
	decoration := style["text-decoration"] + " " + style["text-decoration-line"]
	if strings.Contains(decoration, "underline") && n.Data != "a" || hasClass(n, "wysiwyg-underline") {
		marks = withMark(marks, Mark{Type: "underline"})
	}
	if strings.Contains(decoration, "line-through") {
		marks = withMark(marks, Mark{Type: "strike"})
	}
	if n.Data == "span" && hasClass(n, "highlight") {
		marks = withMark(marks, Mark{Type: "highlight"})
	}
	if hasClass(n, "status-macro") {
		marks = withMark(marks, Mark{Type: "bold"})
	}
	return marks
}

var blockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "body": true, "caption": true, "center": true, "dd": true,
	"details": true, "dialog": true, "div": true, "dl": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "header": true, "li": true, "main": true, "nav": true, "section": true,
	"summary": true, "tbody": true, "td": true, "tfoot": true, "th": true, "thead": true, "tr": true,
}

var skippedTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "template": true, "input": true, "button": true,
	"select": true, "textarea": true, "svg": true, "math": true, "head": true, "meta": true, "link": true,
	"colgroup": true, "col": true,
}

func (f *flow) walk(n *html.Node, marks []Mark, depth int) {
	switch n.Type {
	case html.TextNode:
		f.text(n.Data, marks)
		return
	case html.ElementNode:
	default:
		return
	}
	c := f.c
	if skippedTags[n.Data] || isNoise(n) || styleOf(n)["display"] == "none" {
		return
	}
	if depth > maxDepth {
		f.text(textContent(n), marks)
		return
	}

	switch {
	case hasClass(n, "code") && hasClass(n, "panel"):
		f.add(c.codePanel(n, depth)...)
		return
	case hasClass(n, "confluence-information-macro"):
		f.add(c.callout(n, marks, depth))
		return
	case hasClass(n, "expand-container"):
		f.titled(n, byClass("expand-control-text"), byClass("expand-content"), marks, depth)
		return
	case hasClass(n, "panel") && n.Data == "div":
		f.titled(n, byClass("panelHeader"), byClass("panelContent"), marks, depth)
		return
	case hasClass(n, "syntaxhighlighter") && n.Data != "pre":
		f.add(codeBlock(highlighterText(n), codeLanguage(n)))
		return
	}

	marks = elementMarks(n, marks)
	switch n.Data {
	case "p":
		f.flush()
		before := len(f.out)
		f.children(n, marks, depth)
		f.flush()
		// An explicitly blank line.
		if len(f.out) == before && findFirst(n, byTag("br")) != nil {
			f.out = append(f.out, paragraph())
		}
	case "br":
		f.inline = append(f.inline, node("hardBreak"))
	case "h1", "h2", "h3", "h4", "h5", "h6":
		f.add(c.heading(n, int(n.Data[1]-'0'), marks, depth)...)
	case "ul", "ol":
		f.add(c.list(n, marks, depth)...)
	case "blockquote":
		if blocks := c.blocks(n, marks, depth); len(blocks) > 0 {
			f.add(node("blockquote", blocks...))
		}
	case "pre":
		if text := codeText(n); text != "" {
			f.add(codeBlock(text, codeLanguage(n)))
		}
	case "table":
		f.add(c.table(n, marks, depth)...)
	case "hr":
		f.add(node("horizontalRule"))
	case "img":
		f.image(n, marks)
	case "a":
		f.anchor(n, marks, depth)
	case "iframe", "video", "audio", "embed", "object":
		f.embed(n, marks)
	case "dt":
		f.add(c.blocks(n, withMark(marks, Mark{Type: "bold"}), depth)...)
	default:
		if blockTags[n.Data] {
			f.flush()
			f.children(n, marks, depth)
			f.flush()
			return
		}
		f.children(n, marks, depth)
	}
}

// titled converts a panel: its title as a bold line above its content.
func (f *flow) titled(n *html.Node, title, body func(*html.Node) bool, marks []Mark, depth int) {
	f.flush()
	head := findFirst(n, title)
	if head != nil {
		if s := label(head); s != "" {
			f.add(paragraph(textNode(s, Mark{Type: "bold"})))
		}
	}
	if content := findFirst(n, body); content != nil {
		f.add(f.c.blocks(content, marks, depth)...)
		return
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child != head {
			f.walk(child, marks, depth+1)
		}
	}
	f.flush()
}

func (c *converter) codePanel(n *html.Node, depth int) []*Node {
	var out []*Node
	if head := findFirst(n, func(x *html.Node) bool { return hasClass(x, "codeHeader") || hasClass(x, "panelHeader") }); head != nil {
		if s := label(head); s != "" {
			out = append(out, paragraph(textNode(s, Mark{Type: "bold"})))
		}
	}
	found := false
	for _, pre := range findAll(n, func(x *html.Node) bool { return x.Data == "pre" || hasClass(x, "syntaxhighlighter") }) {
		text, language := "", codeLanguage(pre)
		if pre.Data == "pre" {
			text = codeText(pre)
		} else {
			text = highlighterText(pre)
		}
		if text != "" {
			out = append(out, codeBlock(text, language))
			found = true
		}
	}
	if !found {
		if body := findFirst(n, byClass("codeContent")); body != nil {
			if text := codeText(body); text != "" {
				out = append(out, codeBlock(text, codeLanguage(body)))
			}
		}
	}
	return out
}

func (c *converter) callout(n *html.Node, marks []Mark, depth int) *Node {
	variant := "info"
	switch {
	case hasClass(n, "confluence-information-macro-tip"):
		variant = "tip"
	case hasClass(n, "confluence-information-macro-note"):
		variant = "warning"
	case hasClass(n, "confluence-information-macro-warning"):
		variant = "danger"
	}
	var blocks []*Node
	if title := findFirst(n, byClass("title")); title != nil {
		if s := label(title); s != "" {
			blocks = append(blocks, paragraph(textNode(s, Mark{Type: "bold"})))
		}
	}
	body := findFirst(n, byClass("confluence-information-macro-body"))
	if body == nil {
		body = n
	}
	blocks = append(blocks, c.blocks(body, marks, depth)...)
	out := node("callout", atLeastOne(blocks)...)
	out.Attrs = map[string]any{"variant": variant}
	return out
}

func (c *converter) heading(n *html.Node, level int, marks []Mark, depth int) []*Node {
	blocks := c.blocks(n, marks, depth)
	for _, b := range blocks {
		if b.Type == "paragraph" && len(b.Content) > 0 {
			b.Type = "heading"
			b.Attrs = map[string]any{"level": level}
		}
	}
	return slices.DeleteFunc(blocks, emptyParagraph)
}

func isList(n *Node) bool {
	return n.Type == "bulletList" || n.Type == "orderedList" || n.Type == "taskList"
}

// listItemContent satisfies the editor's "paragraph block*".
func listItemContent(blocks []*Node) []*Node {
	if len(blocks) == 0 || blocks[0].Type != "paragraph" {
		return append([]*Node{paragraph()}, blocks...)
	}
	return blocks
}

func (c *converter) list(n *html.Node, marks []Mark, depth int) []*Node {
	if hasClass(n, "childpages-macro") {
		var hrefs []string
		for _, a := range findAll(n, byTag("a")) {
			hrefs = append(hrefs, attr(a, "href"))
		}
		// {children:page=Other} lists someone else's subpages; that stays a list of links.
		if c.ownChildren(hrefs) {
			levels := 1
			if findFirst(n, func(x *html.Node) bool { return x != n && x.Data == "ul" }) != nil {
				levels = 0
			}
			block := node("childrenBlock")
			block.Attrs = map[string]any{"depth": levels}
			return []*Node{block}
		}
	}

	items := childElements(n, "li")
	// Command listings copied from web pages are lists of lines.
	lines := len(items) > 0 && (hasClass(n, "linenums") ||
		hasClass(n, "prefixed") && !slices.ContainsFunc(items, func(li *html.Node) bool { return !hasClass(li, "line") }))
	if lines {
		text := make([]string, len(items))
		for i, li := range items {
			text[i] = codeText(li)
		}
		return []*Node{codeBlock(cleanCode(strings.Join(text, "\n")), codeLanguage(n))}
	}

	task := hasClass(n, "inline-task-list")
	kind, itemKind := "bulletList", "listItem"
	switch {
	case task:
		kind, itemKind = "taskList", "taskItem"
	case n.Data == "ol":
		kind = "orderedList"
	}

	var out []*Node
	appendToLast := func(blocks []*Node) {
		if len(blocks) == 0 {
			return
		}
		if len(out) == 0 {
			item := node(itemKind, listItemContent(blocks)...)
			if task {
				item.Attrs = map[string]any{"checked": false}
			}
			out = append(out, item)
			return
		}
		last := out[len(out)-1]
		last.Content = append(last.Content, blocks...)
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode || child.Data != "li" {
			// Lists and code placed directly in a list belong to the item above.
			f := &flow{c: c}
			f.walk(child, marks, depth+1)
			f.flush()
			appendToLast(tidy(f.out))
			continue
		}
		blocks := c.blocks(child, elementMarks(child, marks), depth)
		// An item holding only a list is Confluence's way of indenting below the previous item.
		if len(out) > 0 && len(blocks) > 0 && !slices.ContainsFunc(blocks, func(b *Node) bool { return !isList(b) }) {
			appendToLast(blocks)
			continue
		}
		item := node(itemKind, listItemContent(blocks)...)
		if task {
			item.Attrs = map[string]any{"checked": hasClass(child, "checked")}
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	list := node(kind, out...)
	if kind == "orderedList" {
		if start, err := strconv.Atoi(attr(n, "start")); err == nil && start != 1 && start >= 0 {
			list.Attrs = map[string]any{"start": start}
		}
	}
	return []*Node{list}
}

const (
	maxColumns = 100
	maxSpan    = 100
)

func span(n *html.Node, key string) int {
	v, err := strconv.Atoi(strings.TrimSpace(attr(n, key)))
	if err != nil || v < 1 {
		return 1
	}
	return min(v, maxSpan)
}

func (c *converter) table(n *html.Node, marks []Mark, depth int) []*Node {
	// A SyntaxHighlighter table is code with a gutter, not a table.
	if hasClass(n, "syntaxhighlighter") {
		return []*Node{codeBlock(highlighterText(n), codeLanguage(n))}
	}
	var out []*Node
	var rows []*html.Node
	for _, child := range childElements(n, "caption", "thead", "tbody", "tfoot", "tr") {
		switch child.Data {
		case "caption":
			out = append(out, c.blocks(child, marks, depth)...)
		case "tr":
			rows = append(rows, child)
		default:
			rows = append(rows, childElements(child, "tr")...)
		}
	}
	rows = slices.DeleteFunc(rows, func(tr *html.Node) bool { return len(childElements(tr, "td", "th")) == 0 })
	if len(rows) == 0 {
		return out
	}

	// The editor expects a rectangle: keep track of the occupied grid cells and fill the gaps.
	occupied := make([]map[int]bool, len(rows))
	for i := range occupied {
		occupied[i] = map[int]bool{}
	}
	width := 0
	table := node("table")
	for r, tr := range rows {
		row := node("tableRow")
		col := 0
		for _, cell := range childElements(tr, "td", "th") {
			for occupied[r][col] {
				col++
			}
			colspan := span(cell, "colspan")
			for i := 1; i < colspan; i++ {
				if occupied[r][col+i] || col+i >= maxColumns {
					colspan = i
					break
				}
			}
			rowspan := min(span(cell, "rowspan"), len(rows)-r)
			for y := r; y < r+rowspan; y++ {
				for x := col; x < col+colspan; x++ {
					occupied[y][x] = true
				}
			}
			col += colspan
			width = max(width, col)

			kind := "tableCell"
			if cell.Data == "th" {
				kind = "tableHeader"
			}
			converted := node(kind, atLeastOne(c.blocks(cell, elementMarks(cell, marks), depth))...)
			converted.Attrs = map[string]any{"colspan": colspan, "rowspan": rowspan}
			row.Content = append(row.Content, converted)
		}
		table.Content = append(table.Content, row)
	}
	for r, row := range table.Content {
		for x := 0; x < width; x++ {
			if !occupied[r][x] {
				filler := node("tableCell", paragraph())
				filler.Attrs = map[string]any{"colspan": 1, "rowspan": 1}
				row.Content = append(row.Content, filler)
			}
		}
	}
	return append(out, table)
}

var linkSchemes = map[string]bool{
	"http": true, "https": true, "ftp": true, "ftps": true, "mailto": true, "tel": true, "sms": true,
	"xmpp": true, "callto": true, "cid": true,
}

// cleanURL removes the white space and control characters browsers ignore inside addresses.
func cleanURL(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
}

// externalURL returns the address if it is one a link may point to, else "".
func externalURL(s string) string {
	s = cleanURL(s)
	switch {
	case strings.HasPrefix(s, "//"):
		return "https:" + s
	case strings.HasPrefix(strings.ToLower(s), "www."):
		return "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		// Addresses with stray percent signs still work in browsers.
		scheme, _, ok := strings.Cut(s, ":")
		if ok && linkSchemes[strings.ToLower(scheme)] {
			return s
		}
		return ""
	}
	if !linkSchemes[strings.ToLower(u.Scheme)] {
		return ""
	}
	return s
}

// href is where a link of the export should point to in the wiki, "" for nowhere.
func (c *converter) href(raw string) string {
	raw = cleanURL(raw)
	if raw == "" || strings.HasPrefix(raw, "#") {
		return ""
	}
	if file, ok := c.attachment(raw); ok {
		return file.URL
	}
	if target, handled := c.link(raw); handled {
		return target
	}
	return externalURL(raw)
}

func linkMark(href string) Mark { return Mark{Type: "link", Attrs: map[string]any{"href": href}} }

func (f *flow) anchor(n *html.Node, marks []Mark, depth int) {
	raw := attr(n, "href")
	// A thumbnail standing in for a file (PDF, video, ...) becomes a link to the file.
	if hasClass(n, "confluence-embedded-file") {
		if file, ok := f.c.attachment(cleanURL(raw)); ok && !file.Displayable {
			f.add(paragraph(textNode(file.Name, linkMark(file.URL))))
			return
		}
	}
	// User profiles don't exist here; the name stays as text.
	href := ""
	if !hasClass(n, "confluence-userlink") {
		href = f.c.href(raw)
	}
	inner := marks
	if href != "" {
		inner = withMark(marks, linkMark(href))
	}
	outBefore, inlineBefore := len(f.out), len(f.inline)
	f.children(n, inner, depth)

	// An image can't carry a link, so an address it pointed to is kept as a line of its own.
	if href == "" || len(f.out) == outBefore {
		return
	}
	var image *Node
	hasText := func(nodes []*Node) bool {
		return slices.ContainsFunc(nodes, func(x *Node) bool { return x.Type == "text" && strings.TrimSpace(x.Text) != "" })
	}
	for _, b := range f.out[outBefore:] {
		if b.Type == "image" {
			image = b
		}
		if hasText(b.Content) {
			return
		}
	}
	if image == nil || hasText(f.inline[min(inlineBefore, len(f.inline)):]) || attrString(image.Attrs, "src") == href ||
		strings.HasPrefix(href, "/api/attachments/") {
		return
	}
	f.add(paragraph(textNode(href, linkMark(href))))
}

func (f *flow) embed(n *html.Node, marks []Mark) {
	raw := attr(n, "src")
	if raw == "" {
		raw = attr(n, "data")
	}
	if href := f.c.href(raw); href != "" {
		f.add(paragraph(textNode(href, withMark(marks, linkMark(href))...)))
		return
	}
	// <video><source src="..."></video> and fallback content.
	for _, source := range findAll(n, byTag("source")) {
		if href := f.c.href(attr(source, "src")); href != "" {
			f.add(paragraph(textNode(href, withMark(marks, linkMark(href))...)))
			return
		}
	}
}

var emoticons = map[string]string{
	"smile": "🙂", "sad": "🙁", "tongue": "😛", "cheeky": "😛", "biggrin": "😀", "laugh": "😀", "wink": "😉",
	"thumbs_up": "👍", "thumbs-up": "👍", "thumbs_down": "👎", "thumbs-down": "👎", "information": "ℹ️",
	"check": "✅", "tick": "✅", "error": "❌", "cross": "❌", "warning": "⚠️", "add": "➕", "plus": "➕",
	"forbidden": "⛔", "minus": "➖", "help_16": "❓", "question": "❓", "lightbulb": "💡", "lightbulb_on": "💡",
	"light-on": "💡", "light-off": "💡", "star_yellow": "⭐", "star_red": "⭐", "star_green": "⭐",
	"star_blue": "⭐", "yellow-star": "⭐", "red-star": "⭐", "green-star": "⭐", "blue-star": "⭐",
	"heart": "❤️", "broken-heart": "💔",
}

// emoticon is the character for one of Confluence's smiley images, or "" if n is not one.
func emoticon(n *html.Node) string {
	src := attr(n, "src")
	if !hasClass(n, "emoticon") && !strings.Contains(src, "images/icons/emoticons/") {
		return ""
	}
	if ids := attr(n, "data-emoji-id"); ids != "" {
		var out []rune
		for _, id := range strings.Split(ids, "-") {
			v, err := strconv.ParseInt(id, 16, 32)
			if err != nil || v <= 0 || v > unicode.MaxRune {
				out = nil
				break
			}
			out = append(out, rune(v))
		}
		if len(out) > 0 {
			return string(out)
		}
	}
	name := src[strings.LastIndex(src, "/")+1:]
	name, _, _ = strings.Cut(name, ".")
	if e := emoticons[name]; e != "" {
		return e
	}
	for _, class := range strings.Fields(attr(n, "class")) {
		if e := emoticons[strings.TrimPrefix(class, "emoticon-")]; e != "" {
			return e
		}
	}
	return attr(n, "alt")
}

func isDigits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// imageWidth keeps a size chosen in Confluence.
func imageWidth(n *html.Node) any {
	raw := strings.TrimSuffix(strings.TrimSpace(attr(n, "width")), "px")
	if !isDigits(raw) {
		raw = strings.TrimSuffix(styleOf(n)["width"], "px")
	}
	if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 4000 && isDigits(raw) {
		return fmt.Sprintf("%dpx", v)
	}
	return nil
}

func imageNode(src, alt, title string, width any) *Node {
	n := node("image")
	n.Attrs = map[string]any{"src": src, "alt": nil, "title": nil, "width": width}
	if alt != "" {
		n.Attrs["alt"] = alt
	}
	if title != "" {
		n.Attrs["title"] = title
	}
	return n
}

func (f *flow) image(n *html.Node, marks []Mark) {
	if e := emoticon(n); e != "" {
		f.text(e, marks)
		return
	}
	src := cleanURL(attr(n, "src"))
	if src == "" {
		src = cleanURL(attr(n, "data-image-src"))
	}
	alt, title := attr(n, "alt"), attr(n, "title")

	if file, ok := f.c.attachment(src); ok {
		if !file.Displayable {
			f.add(paragraph(textNode(file.Name, linkMark(file.URL))))
			return
		}
		if alt == "" {
			// The editor's convention for uploads: the file name without its extension.
			alt = file.Name
			if i := strings.LastIndex(alt, "."); i > 0 {
				alt = alt[:i]
			}
		}
		f.add(imageNode(file.URL, alt, title, imageWidth(n)))
		return
	}
	lower := strings.ToLower(src)
	switch {
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"), strings.HasPrefix(src, "//"):
		f.add(imageNode(externalURL(src), alt, title, imageWidth(n)))
	case strings.HasPrefix(src, "images/icons/"), strings.Contains(src, "/images/icons/"):
		// Confluence's own icons.
	default:
		shown := src
		if len(shown) > 80 {
			shown = strings.ToValidUTF8(shown[:80], "") + "…"
		}
		f.c.warn("image %q is not part of the export and was left out", shown)
		f.text(alt, marks)
	}
}
