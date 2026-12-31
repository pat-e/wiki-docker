package importer

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	// maxPageBytes bounds one HTML file, which is parsed in memory.
	maxPageBytes = 20 << 20
	maxEntries   = 200_000
)

var errNotConfluence = &InputError{"this ZIP is not a Confluence HTML export: it has no index.html with a page list"}

// InputError is a problem with what the caller supplied; its message is meant for them.
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

// sourcePage is one page of the export.
type sourcePage struct {
	// File is the page's HTML file, relative to the export's folder.
	File     string
	ID       string // Confluence's page ID, if the file name carries it
	Title    string
	HomeIcon bool
	Children []*sourcePage
}

// export is an opened Confluence HTML export.
type export struct {
	files  map[string]*zip.File // by name relative to the export's folder
	folder string

	SpaceName   string
	SpaceKey    string
	Description string
	Roots       []*sourcePage
	Warnings    []string
}

// walk visits the pages parents first, in the order of the export.
func walk(pages []*sourcePage, visit func(page, parent *sourcePage)) {
	var down func([]*sourcePage, *sourcePage)
	down = func(list []*sourcePage, parent *sourcePage) {
		for _, p := range list {
			visit(p, parent)
			down(p.Children, p)
		}
	}
	down(pages, nil)
}

func (x *export) pages() []*sourcePage {
	var out []*sourcePage
	walk(x.Roots, func(p, _ *sourcePage) { out = append(out, p) })
	return out
}

// home is the single page that wraps the whole space, if there is one.
func (x *export) home() *sourcePage {
	if len(x.Roots) == 1 && len(x.Roots[0].Children) > 0 {
		return x.Roots[0]
	}
	return nil
}

func (x *export) read(name string) ([]byte, error) {
	f := x.files[name]
	if f == nil {
		return nil, fmt.Errorf("%s is missing", name)
	}
	if f.UncompressedSize64 > maxPageBytes {
		return nil, fmt.Errorf("%s is larger than %d MB", name, maxPageBytes>>20)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxPageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPageBytes {
		return nil, fmt.Errorf("%s is larger than %d MB", name, maxPageBytes>>20)
	}
	return data, nil
}

func (x *export) parse(name string) (*html.Node, error) {
	data, err := x.read(name)
	if err != nil {
		return nil, err
	}
	return html.Parse(strings.NewReader(strings.ToValidUTF8(string(data), "\uFFFD")))
}

func byID(id string) func(*html.Node) bool {
	return func(n *html.Node) bool { return attr(n, "id") == id }
}

// pageList is the "Available Pages" list of an index page.
func pageList(doc *html.Node) *html.Node {
	var fallback *html.Node
	for _, section := range findAll(doc, byClass("pageSection")) {
		link := findFirst(section, func(n *html.Node) bool {
			return n.Data == "a" && strings.HasSuffix(attr(n, "href"), ".html") && findAncestor(n, section, byTag("ul")) != nil
		})
		if link == nil {
			continue
		}
		heading := findFirst(section, byTag("h2"))
		if heading != nil && strings.Contains(label(heading), "Available Pages") {
			return section
		}
		if fallback == nil {
			fallback = section
		}
	}
	return fallback
}

// openExport reads the index of the export. fallbackName names the space if the export doesn't.
func openExport(zr *zip.Reader, fallbackName string) (*export, error) {
	if len(zr.File) > maxEntries {
		return nil, &InputError{"this ZIP has too many files"}
	}

	// The export's folder is the one holding the outermost index.html.
	var indexes []string
	for _, f := range zr.File {
		if path.Base(f.Name) == "index.html" {
			indexes = append(indexes, f.Name)
		}
	}
	slices.SortStableFunc(indexes, func(a, b string) int { return strings.Count(a, "/") - strings.Count(b, "/") })

	for _, index := range indexes {
		prefix := strings.TrimSuffix(index, "index.html")
		x := &export{files: map[string]*zip.File{}, folder: strings.Trim(prefix, "/")}
		for _, f := range zr.File {
			if rel, ok := strings.CutPrefix(f.Name, prefix); ok && rel != "" && !strings.HasSuffix(rel, "/") && f.Mode().IsRegular() {
				x.files[rel] = f
			}
		}
		doc, err := x.parse("index.html")
		if err != nil {
			return nil, &InputError{"cannot read index.html: " + err.Error()}
		}
		list := pageList(doc)
		if list == nil {
			continue
		}
		x.readSpaceDetails(doc, fallbackName)
		if err := x.readTree(list); err != nil {
			return nil, err
		}
		if len(x.Roots) == 0 {
			return nil, &InputError{"this export contains no pages"}
		}
		return x, nil
	}
	return nil, errNotConfluence
}

var indexTitleRe = regexp.MustCompile(`^(\S+) \((.*)\)$`)

func (x *export) readSpaceDetails(doc *html.Node, fallbackName string) {
	if table := findFirst(doc, byClass("confluenceTable")); table != nil {
		for _, row := range findAll(table, byTag("tr")) {
			th, td := findFirst(row, byTag("th")), findFirst(row, byTag("td"))
			if th == nil || td == nil {
				continue
			}
			switch label(th) {
			case "Key":
				x.SpaceKey = label(td)
			case "Name":
				x.SpaceName = label(td)
			case "Description":
				x.Description = label(td)
			}
		}
	}
	if title := findFirst(doc, byTag("title")); title != nil && (x.SpaceName == "" || x.SpaceKey == "") {
		if m := indexTitleRe.FindStringSubmatch(label(title)); m != nil {
			if x.SpaceKey == "" {
				x.SpaceKey = m[1]
			}
			if x.SpaceName == "" {
				x.SpaceName = m[2]
			}
		}
	}
	if x.SpaceName == "" {
		x.SpaceName = x.folder
	}
	if x.SpaceName == "" {
		x.SpaceName = fallbackName
	}
}

var pageIDRe = regexp.MustCompile(`(?:^|_)(\d+)\.html$`)

func pageID(file string) string {
	if m := pageIDRe.FindStringSubmatch(path.Base(file)); m != nil {
		return m[1]
	}
	return ""
}

// entryName turns a relative reference into the name of a file of the export, without query and fragment.
func entryName(ref string) string {
	u, err := url.Parse(ref)
	if err != nil {
		ref, _, _ = strings.Cut(ref, "#")
		return strings.TrimPrefix(ref, "./")
	}
	if u.Scheme != "" || u.Host != "" || strings.HasPrefix(u.Path, "/") {
		return ""
	}
	return strings.TrimPrefix(u.Path, "./")
}

const maxTreeDepth = 100

func (x *export) readTree(section *html.Node) error {
	seen := map[string]bool{"index.html": true}
	// read converts the <li> elements of the lists directly below n. Confluence puts one <ul> per child.
	var read func(n *html.Node, depth int) []*sourcePage
	read = func(n *html.Node, depth int) []*sourcePage {
		var out []*sourcePage
		for _, list := range childElements(n, "ul") {
			for _, item := range childElements(list, "li") {
				var link, icon *html.Node
				for _, c := range childElements(item, "a", "img") {
					if c.Data == "a" && link == nil {
						link = c
					}
					if c.Data == "img" && strings.Contains(attr(c, "src"), "home_page") {
						icon = c
					}
				}
				var children []*sourcePage
				if depth < maxTreeDepth {
					children = read(item, depth+1)
				}
				if link == nil {
					out = append(out, children...)
					continue
				}
				file := entryName(attr(link, "href"))
				if x.files[file] == nil || seen[file] {
					if !seen[file] {
						x.Warnings = append(x.Warnings, fmt.Sprintf("page %q is listed but its file is missing", label(link)))
					}
					out = append(out, children...)
					continue
				}
				seen[file] = true
				out = append(out, &sourcePage{
					File: file, ID: pageID(file), Title: cleanTitle(label(link)), HomeIcon: icon != nil, Children: children,
				})
			}
		}
		return out
	}
	x.Roots = read(section, 0)

	// Exports of a selection of pages may hold files the list doesn't mention.
	var orphans []string
	for name := range x.files {
		if !seen[name] && !strings.Contains(name, "/") && strings.HasSuffix(name, ".html") {
			orphans = append(orphans, name)
		}
	}
	slices.Sort(orphans)
	for _, name := range orphans {
		doc, err := x.parse(name)
		if err != nil {
			x.Warnings = append(x.Warnings, fmt.Sprintf("%s could not be read: %v", name, err))
			continue
		}
		title := findFirst(doc, byID("title-text"))
		if title == nil || findFirst(doc, byID("main-content")) == nil {
			continue
		}
		t := label(title)
		t = strings.TrimPrefix(t, x.SpaceName+" : ")
		x.Roots = append(x.Roots, &sourcePage{File: name, ID: pageID(name), Title: cleanTitle(t)})
		x.Warnings = append(x.Warnings, fmt.Sprintf("page %q is not in the export's page list; it was added at the top level", t))
	}
	return nil
}

const maxTitleRunes = 500

func cleanTitle(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	if utf8.RuneCountInString(s) > maxTitleRunes {
		s = string([]rune(s)[:maxTitleRunes])
	}
	if s == "" {
		return "Untitled"
	}
	return s
}

// pageContent returns the body of a page and the files listed below it.
func (x *export) pageContent(p *sourcePage) (main *html.Node, listed []fileMention, comments bool, err error) {
	doc, err := x.parse(p.File)
	if err != nil {
		return nil, nil, false, err
	}
	main = findFirst(doc, byID("main-content"))
	if main == nil {
		return nil, nil, false, errors.New("the page has no content section")
	}
	if heading := findFirst(doc, byID("attachments")); heading != nil {
		section := heading
		for section.Parent != nil && !hasClass(section, "pageSection") {
			section = section.Parent
		}
		for _, a := range findAll(section, byTag("a")) {
			name := entryName(attr(a, "href"))
			if !strings.HasPrefix(name, "attachments/") {
				continue
			}
			mention := fileMention{Path: name, Name: label(a)}
			// The type follows the link: <a ...>name</a> (image/png)
			if next := a.NextSibling; next != nil && next.Type == html.TextNode {
				if t := strings.TrimSpace(next.Data); strings.HasPrefix(t, "(") {
					mention.Mime, _, _ = strings.Cut(t[1:], ")")
				}
			}
			listed = append(listed, mention)
		}
	}
	comments = findFirst(doc, byID("comments")) != nil
	return main, listed, comments, nil
}

// fileMention is one reference to a file below attachments/.
type fileMention struct {
	Path string // name in the export
	Name string // original file name, if the reference tells it
	Mime string
}

// attachmentPath returns the export's file for a reference to an attachment, or "".
func (x *export) attachmentPath(ref string, names map[string]string) string {
	if name := entryName(ref); strings.HasPrefix(name, "attachments/") {
		if x.files[name] != nil {
			return name
		}
		return ""
	}
	// Server paths: /download/attachments/<page>/<name>?...
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	for _, marker := range []string{"/download/attachments/", "/download/thumbnails/"} {
		if _, rest, ok := strings.Cut(u.Path, marker); ok {
			return names[rest]
		}
	}
	return ""
}

// bodyMentions lists the attachments referenced in a page's content.
func (x *export) bodyMentions(main *html.Node, names map[string]string) []fileMention {
	var out []fileMention
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if isNoise(n) {
				return
			}
			for _, key := range []string{"src", "href", "data-image-src"} {
				value := attr(n, key)
				if value == "" {
					continue
				}
				if p := x.attachmentPath(cleanURL(value), names); p != "" {
					out = append(out, fileMention{
						Path: p, Name: attr(n, "data-linked-resource-default-alias"), Mime: attr(n, "data-linked-resource-content-type"),
					})
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(main)
	return out
}

func cleanFilename(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		if r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, strings.ToValidUTF8(name, "_"))
	name = strings.TrimSpace(name)
	for len(name) > 240 {
		// Shorten the stem, keeping the extension.
		ext := path.Ext(name)
		if len(ext) > 20 {
			ext = ""
		}
		stem := []rune(strings.TrimSuffix(name, ext))
		name = string(stem[:len(stem)*3/4]) + ext
	}
	if name == "" || name == "." || name == ".." {
		return "attachment.bin"
	}
	return name
}
