package importer

import (
	"fmt"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"
)

// attachment is a file of the export that becomes an attachment of one page.
type attachment struct {
	Path  string // name in the export
	Name  string
	Mime  string // as Confluence declared it, then as detected
	Owner *sourcePage
	Size  int64

	// Set once the file is in the uploads folder.
	ID      string
	Storage string
}

// plan is what an export holds and what importing it would create.
type plan struct {
	x       *export
	pages   []*sourcePage
	files   []*attachment // in page order
	byPath  map[string]*attachment
	names   map[string]string // "<page ID>/<file name>" to the export's file
	baseURL string            // of the Confluence the export came from
}

func buildPlan(x *export) *plan {
	p := &plan{x: x, pages: x.pages(), byPath: map[string]*attachment{}, names: map[string]string{}}
	byConfluenceID := map[string]*sourcePage{}
	for _, page := range p.pages {
		if page.ID != "" {
			byConfluenceID[page.ID] = page
		}
	}

	add := func(m fileMention, owner *sourcePage) {
		a := p.byPath[m.Path]
		if a == nil {
			f := x.files[m.Path]
			if f == nil {
				return
			}
			a = &attachment{Path: m.Path, Owner: owner, Size: int64(f.UncompressedSize64)}
			p.byPath[m.Path] = a
			p.files = append(p.files, a)
		}
		if name := strings.TrimSpace(m.Name); name != "" {
			if a.Name == "" {
				a.Name = cleanFilename(name)
			}
			if dir := path.Base(path.Dir(m.Path)); dir != "" {
				p.names[dir+"/"+name] = m.Path
			}
		}
		if a.Mime == "" {
			a.Mime = m.Mime
		}
	}

	// First the lists below the pages: they say which page a file belongs to and what it is called.
	withComments := 0
	for _, page := range p.pages {
		main, listed, comments, err := x.pageContent(page)
		if err != nil {
			x.Warnings = append(x.Warnings, fmt.Sprintf("page %q could not be read and will be empty: %v", page.Title, err))
			continue
		}
		if comments {
			withComments++
		}
		for _, m := range listed {
			if x.files[m.Path] == nil {
				x.Warnings = append(x.Warnings, fmt.Sprintf("attachment %q of page %q is missing from the export", m.Name, page.Title))
				continue
			}
			add(m, page)
		}
		if p.baseURL == "" {
			if n := findFirst(main, func(n *html.Node) bool { return attr(n, "data-base-url") != "" }); n != nil {
				p.baseURL = strings.TrimRight(externalURL(attr(n, "data-base-url")), "/")
			}
		}
	}

	// Then the content, which may use files the lists don't mention.
	for _, page := range p.pages {
		main, _, _, err := x.pageContent(page)
		if err != nil {
			continue
		}
		for _, m := range x.bodyMentions(main, p.names) {
			owner := byConfluenceID[path.Base(path.Dir(m.Path))]
			if owner == nil {
				owner = page
			}
			add(m, owner)
		}
	}

	for _, a := range p.files {
		if a.Name == "" {
			a.Name = cleanFilename(path.Base(a.Path))
		}
	}
	unused := 0
	for name := range x.files {
		// Confluence renders thumbnails and previews into folders of their own.
		if strings.HasPrefix(name, "attachments/") && p.byPath[name] == nil {
			unused++
		}
	}
	if unused > 0 {
		x.Warnings = append(x.Warnings, fmt.Sprintf("%d file(s) in the attachments folder are not used by any page and were skipped", unused))
	}
	if withComments > 0 {
		x.Warnings = append(x.Warnings, fmt.Sprintf("comments on %d page(s) are not imported", withComments))
	}
	return p
}

func (p *plan) owns(page *sourcePage) bool {
	for _, a := range p.files {
		if a.Owner == page {
			return true
		}
	}
	return false
}

// macroOnly reports whether a page has nothing to say: only subpage lists, widgets and the headings above them.
func (p *plan) macroOnly(page *sourcePage) bool {
	main, _, _, err := p.x.pageContent(page)
	if err != nil {
		return false
	}
	doc := convertPage(main, resolver{})
	macro := findFirst(main, func(n *html.Node) bool { return isNoise(n) || hasClass(n, "childpages-macro") }) != nil
	for _, block := range doc.Content {
		switch {
		case block.Type == "childrenBlock", block.Type == "horizontalRule", emptyParagraph(block):
		case block.Type == "heading" && macro:
		default:
			return false
		}
	}
	return true
}

// layout is the page tree as it will be created.
type layout struct {
	roots   []*sourcePage
	skipped *sourcePage // the home page, if it was left out
}

// layout applies the choice to unwrap the home page: its subpages move to the top level, and the page itself
// stays only if it has content or files of its own.
func (p *plan) layout(unwrapHome bool) layout {
	home := p.x.home()
	if !unwrapHome || home == nil {
		return layout{roots: p.x.Roots}
	}
	if p.macroOnly(home) && !p.owns(home) {
		return layout{roots: home.Children, skipped: home}
	}
	children := home.Children
	home.Children = nil
	return layout{roots: append([]*sourcePage{home}, children...)}
}

// pageLinks resolves links between the pages of one import.
type pageLinks struct {
	plan     *plan
	spaceURL string
	byFile   map[string]string // export file to new page ID
	byID     map[string]string // Confluence page ID to new page ID
	byTitle  map[string]string // lower-cased title to new page ID
	skipped  string            // file of the home page, if left out
}

// link implements resolver.link.
func (l *pageLinks) link(href string, warn func(string, ...any)) (string, bool) {
	rest, ownServer := href, false
	if base := l.plan.baseURL; base != "" && strings.HasPrefix(href, base+"/") {
		rest, ownServer = strings.TrimPrefix(href, base), true
	}
	if strings.HasPrefix(strings.ToLower(rest), "www.") {
		return "", false
	}
	u, err := url.Parse(rest)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "", false
	}
	page := func(id string) (string, bool) {
		target := "/p/" + id
		if u.Fragment != "" {
			target += "#" + u.EscapedFragment()
		}
		return target, true
	}

	if !strings.HasPrefix(u.Path, "/") {
		name := strings.TrimPrefix(u.Path, "./")
		if id, ok := l.byFile[name]; ok {
			return page(id)
		}
		if name == "index.html" || (name != "" && name == l.skipped) {
			return l.spaceURL, true
		}
		if strings.HasSuffix(name, ".html") {
			warn("a link to %q was removed: that page is not part of the export", name)
		}
		return "", true
	}

	// Addresses on the Confluence server.
	query := u.Query()
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	if strings.HasSuffix(u.Path, "/viewpage.action") {
		if id, ok := l.byID[query.Get("pageId")]; ok {
			return page(id)
		}
	}
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "pages" {
			if id, ok := l.byID[parts[i+1]]; ok {
				return page(id)
			}
		}
	}
	if len(parts) == 3 && parts[0] == "display" && parts[1] == l.plan.x.SpaceKey {
		if title, err := url.QueryUnescape(parts[2]); err == nil {
			if id, ok := l.byTitle[strings.ToLower(title)]; ok {
				return page(id)
			}
		}
	}
	switch {
	case len(parts) > 1 && parts[0] == "display" && strings.HasPrefix(parts[1], "~"):
		return "", true // user profiles
	case ownServer:
		return href, true
	case l.plan.baseURL != "":
		return l.plan.baseURL + rest, true
	}
	return "", true
}
