package export

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
)

var unsafeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

type ExportPage struct {
	ID          string
	ParentID    *string
	SpaceSlug   string
	SpaceName   string
	Slug        string
	Title       string
	ContentHTML string
	Visibility  string
}

type ExportAttachment struct {
	ID          string
	PageID      string
	Filename    string
	StoragePath string
}

func HTMLToMarkdown(title, contentHTML string) string {
	// Replace children-block placeholder with a readable markdown comment
	cleaned := strings.ReplaceAll(contentHTML, `data-type="children-block"`, `data-type="children-block"`)
	md, err := htmltomarkdown.ConvertString(cleaned)
	if err != nil {
		md = contentHTML
	}
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(strings.TrimSpace(md))
	b.WriteString("\n")
	return b.String()
}

func BuildZip(pages []ExportPage, attachments []ExportAttachment) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteZip(&buf, pages, attachments); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteZip streams the archive to w. Attachment files that can't be opened are left out; any other failure is
// returned, and what was written by then is not a complete archive.
func WriteZip(w io.Writer, pages []ExportPage, attachments []ExportAttachment) error {
	zw := zip.NewWriter(w)

	byID := make(map[string]ExportPage, len(pages))
	hasChildren := make(map[string]bool)
	for _, p := range pages {
		byID[p.ID] = p
		if p.ParentID != nil && *p.ParentID != "" {
			hasChildren[*p.ParentID] = true
		}
	}

	attByPage := make(map[string][]ExportAttachment)
	for _, a := range attachments {
		attByPage[a.PageID] = append(attByPage[a.PageID], a)
	}

	pagePath := func(p ExportPage) string {
		parts := []string{sanitize(p.Slug)}
		seen := map[string]bool{p.ID: true}
		cur := p
		for cur.ParentID != nil && *cur.ParentID != "" {
			parent, ok := byID[*cur.ParentID]
			if !ok || seen[parent.ID] {
				break
			}
			seen[parent.ID] = true
			parts = append([]string{sanitize(parent.Slug)}, parts...)
			cur = parent
		}
		prefix := sanitize(p.SpaceSlug)
		if hasChildren[p.ID] {
			return path.Join(append([]string{prefix}, append(parts, "index.md")...)...)
		}
		parts[len(parts)-1] = parts[len(parts)-1] + ".md"
		return path.Join(append([]string{prefix}, parts...)...)
	}

	usedPaths := map[string]bool{}
	for _, p := range pages {
		rel := pagePath(p)
		if usedPaths[rel] {
			rel = strings.TrimSuffix(rel, ".md") + "-" + p.ID[:8] + ".md"
		}
		usedPaths[rel] = true

		md := HTMLToMarkdown(p.Title, p.ContentHTML)
		entry, err := zw.Create(rel)
		if err != nil {
			return fmt.Errorf("create zip entry %s: %w", rel, err)
		}
		if _, err := io.WriteString(entry, md); err != nil {
			return fmt.Errorf("write zip entry %s: %w", rel, err)
		}

		// Include attachments for this page under attachments/<id>-<filename>
		for _, a := range attByPage[p.ID] {
			attZipPath := path.Join(sanitize(p.SpaceSlug), "attachments", a.ID[:8]+"-"+sanitize(a.Filename))
			if usedPaths[attZipPath] {
				continue
			}
			f, err := os.Open(filepath.Clean(a.StoragePath))
			if err != nil {
				continue
			}
			aw, err := zw.Create(attZipPath)
			if err == nil {
				_, err = io.Copy(aw, f)
			}
			_ = f.Close()
			if err != nil {
				return fmt.Errorf("write zip entry %s: %w", attZipPath, err)
			}
			usedPaths[attZipPath] = true
		}
	}

	return zw.Close()
}

func sanitize(s string) string {
	s = strings.TrimSpace(s)
	s = unsafeFilenameRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-.")
	if s == "" {
		return "untitled"
	}
	return s
}
