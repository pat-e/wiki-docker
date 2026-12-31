package importer

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	pageexport "github.com/pat-e/wiki-docker/internal/export"
)

const sourceType = "confluence-html"

// newUUID returns a random (version 4) UUID. Pages and attachments get theirs before they are inserted, so that
// content can link to them.
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

func attachmentURL(id, filename string) string {
	return "/api/attachments/" + id + "/" + url.PathEscape(filename)
}

var displayableImages = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/avif": true,
	"image/bmp": true, "image/svg+xml": true, "image/x-icon": true, "image/vnd.microsoft.icon": true, "image/apng": true,
}

func mediaType(s string) string {
	t, _, err := mime.ParseMediaType(s)
	if err != nil {
		return ""
	}
	return t
}

// detectMime prefers what the content shows; for formats without a signature, what Confluence or the extension say.
func detectMime(head []byte, name, declared string) string {
	sniffed := http.DetectContentType(head)
	switch mediaType(sniffed) {
	case "application/octet-stream", "text/plain", "text/xml", "application/zip":
		if t := mediaType(declared); t != "" && t != "application/octet-stream" {
			return t
		}
		if byExt := mime.TypeByExtension(strings.ToLower(path.Ext(name))); byExt != "" {
			return byExt
		}
	}
	return sniffed
}

// safeExt is the extension a file keeps on disk.
func safeExt(name string) string {
	ext := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' {
			return r
		}
		return -1
	}, strings.ToLower(path.Ext(name)))
	if len(ext) > 12 {
		return ""
	}
	return ext
}

// diskWriter tells failures to write apart from failures to read the export.
type diskWriter struct {
	f   *os.File
	err error
}

func (w *diskWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	if err != nil {
		w.err = err
	}
	return n, err
}

type headWriter struct{ head []byte }

func (w *headWriter) Write(p []byte) (int, error) {
	if room := 512 - len(w.head); room > 0 {
		w.head = append(w.head, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// storeAttachment streams a file of the export into the uploads folder. A damaged entry is reported as
// entryError; other errors concern this server.
func (s *Service) storeAttachment(ctx context.Context, f *zip.File, a *attachment) error {
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	storage := hex.EncodeToString(random) + safeExt(a.Name)

	src, err := f.Open()
	if err != nil {
		return &entryError{err}
	}
	defer src.Close()

	target := filepath.Join(s.uploadsDir(), storage)
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	disk, head := &diskWriter{f: file}, &headWriter{}
	size, err := io.Copy(io.MultiWriter(disk, head), contextReader{ctx, src})
	closeErr := file.Close()
	switch {
	case disk.err != nil:
		err = disk.err
	case ctx.Err() != nil:
		err = ctx.Err()
	case err != nil:
		err = &entryError{err}
	default:
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(target)
		return err
	}
	a.ID, a.Storage, a.Size = newUUID(), storage, size
	a.Mime = detectMime(head.head, a.Name, a.Mime)
	return nil
}

type entryError struct{ err error }

func (e *entryError) Error() string { return e.err.Error() }
func (e *entryError) Unwrap() error { return e.err }

// run performs one import. Files are copied first; everything in the database then appears in one transaction, so
// that a failed import leaves nothing behind.
func (s *Service) run(ctx context.Context, job *job, src source, sum string, req StartRequest, userID string) (err error) {
	file, err := os.Open(src.path)
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer file.Close()
	x, size, err := readExport(file, src.filename)
	if err != nil {
		return err
	}
	p := buildPlan(x)
	tree := p.layout(req.UnwrapHome)

	type placed struct {
		page, parent *sourcePage
	}
	var pages []placed
	walk(tree.roots, func(page, parent *sourcePage) { pages = append(pages, placed{page, parent}) })

	job.update(func(j *JobState) {
		j.Phase = PhaseAttachments
		j.PagesTotal, j.AttachmentsTotal = len(pages), len(p.files)
	})

	if err := os.MkdirAll(s.uploadsDir(), 0o755); err != nil {
		return fmt.Errorf("prepare uploads directory: %w", err)
	}
	var stored []string
	committed := false
	defer func() {
		if !committed {
			for _, name := range stored {
				_ = os.Remove(filepath.Join(s.uploadsDir(), name))
			}
		}
	}()
	ownFiles := map[*sourcePage][]*attachment{}
	for _, a := range p.files {
		err := s.storeAttachment(ctx, x.files[a.Path], a)
		var damaged *entryError
		switch {
		case errors.As(err, &damaged):
			job.warn("attachment %q of page %q could not be read from the ZIP and was skipped: %v", a.Name, a.Owner.Title, err)
		case err != nil:
			return fmt.Errorf("store attachment %q: %w", a.Name, err)
		default:
			stored = append(stored, a.Storage)
			ownFiles[a.Owner] = append(ownFiles[a.Owner], a)
		}
		job.update(func(j *JobState) { j.AttachmentsDone++ })
	}

	job.update(func(j *JobState) { j.Phase = PhasePages })
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, s.opts.PageTreeLock); err != nil {
		return err
	}
	if !req.IgnoreDuplicate {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM import_history WHERE sha256 = $1)`, sum).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return &InputError{"this archive has already been imported"}
		}
	}

	spaceID, spaceSlug, spaceName, err := s.targetSpace(ctx, tx, x, req, userID)
	if err != nil {
		return err
	}
	job.update(func(j *JobState) { j.SpaceID, j.SpaceSlug, j.SpaceName = spaceID, spaceSlug, spaceName })

	slugs, err := takenSlugs(ctx, tx, spaceID)
	if err != nil {
		return err
	}
	var rootOrder int
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM pages WHERE space_id = $1 AND parent_id IS NULL`, spaceID,
	).Scan(&rootOrder); err != nil {
		return err
	}

	links := &pageLinks{
		plan: p, spaceURL: "/s/" + spaceSlug,
		byFile: map[string]string{}, byID: map[string]string{}, byTitle: map[string]string{},
	}
	if tree.skipped != nil {
		links.skipped = tree.skipped.File
	}
	ids := map[*sourcePage]string{}
	for _, pl := range pages {
		id := newUUID()
		ids[pl.page] = id
		links.byFile[pl.page.File] = id
		if pl.page.ID != "" {
			links.byID[pl.page.ID] = id
		}
		if title := strings.ToLower(pl.page.Title); links.byTitle[title] == "" {
			links.byTitle[title] = id
		}
	}

	imported, files := 0, 0
	nextOrder := map[*sourcePage]int{nil: rootOrder}
	for _, pl := range pages {
		page := pl.page
		main, _, _, err := x.pageContent(page)
		if err != nil {
			main = nil // already reported by buildPlan
		}
		doc := convertPage(main, p.resolverFor(page, links, job))
		contentJSON, err := json.Marshal(doc)
		if err != nil {
			return fmt.Errorf("page %q: %w", page.Title, err)
		}
		contentHTML := pageexport.SanitizeHTML(RenderHTML(doc))
		contentText := PlainText(doc)

		var parentID *string
		if pl.parent != nil {
			id := ids[pl.parent]
			parentID = &id
		}
		slug := uniqueSlug(slugs, s.opts.Slugify(page.Title))
		order := nextOrder[pl.parent]
		nextOrder[pl.parent] = order + 1

		if _, err := tx.Exec(ctx, `
			INSERT INTO pages (id, space_id, parent_id, slug, title, content_json, content_html, content_text, visibility, sort_order, version, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, $9, $10, 1, $11, $11)
		`, ids[page], spaceID, parentID, slug, page.Title, string(contentJSON), contentHTML, contentText, req.Visibility, order, userID); err != nil {
			return fmt.Errorf("create page %q: %w", page.Title, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, change_note, created_by)
			VALUES ($1, 1, $2, $3::jsonb, $4, $5, 'Imported from Confluence', $6)
		`, ids[page], page.Title, string(contentJSON), contentHTML, contentText, userID); err != nil {
			return fmt.Errorf("record revision of %q: %w", page.Title, err)
		}
		for _, a := range ownFiles[page] {
			if _, err := tx.Exec(ctx, `
				INSERT INTO attachments (id, page_id, filename, mime_type, size_bytes, storage_name, uploaded_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
			`, a.ID, ids[page], a.Name, a.Mime, a.Size, a.Storage, userID); err != nil {
				return fmt.Errorf("record attachment %q: %w", a.Name, err)
			}
			files++
		}
		imported++
		job.update(func(j *JobState) { j.PagesDone = imported })
	}

	job.update(func(j *JobState) { j.Phase = PhaseSaving })
	for _, w := range x.Warnings {
		job.warn("%s", w)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO import_history (source_type, filename, sha256, file_size_bytes, target_space_id, target_space_name, pages_imported, attachments_imported, imported_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, sourceType, src.filename, sum, size, spaceID, spaceName, imported, files, userID); err != nil {
		return fmt.Errorf("record import: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		// The server may have committed anyway; files must not vanish from under existing pages.
		committed = s.importExists(spaceID, sum)
		return fmt.Errorf("save import: %w", err)
	}
	committed = true
	log.Printf("import: %s: %d page(s) and %d attachment(s) into space %q", src.filename, imported, files, spaceName)
	return nil
}

func (s *Service) importExists(spaceID, sum string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var exists bool
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM import_history WHERE target_space_id = $1 AND sha256 = $2)`, spaceID, sum,
	).Scan(&exists)
	// If the database can't say, keeping the files is the harmless mistake.
	return err != nil || exists
}

func (p *plan) resolverFor(page *sourcePage, links *pageLinks, job *job) resolver {
	warn := func(format string, args ...any) {
		job.warn("page %q: %s", page.Title, fmt.Sprintf(format, args...))
	}
	children := map[string]bool{}
	for _, c := range page.Children {
		children[c.File] = true
	}
	return resolver{
		attachment: func(ref string) (fileRef, bool) {
			if base := p.baseURL; base != "" && strings.HasPrefix(ref, base+"/") {
				ref = strings.TrimPrefix(ref, base)
			}
			a := p.byPath[p.x.attachmentPath(ref, p.names)]
			if a == nil || a.ID == "" {
				return fileRef{}, false
			}
			return fileRef{URL: attachmentURL(a.ID, a.Name), Name: a.Name, Displayable: displayableImages[mediaType(a.Mime)]}, true
		},
		link: func(href string) (string, bool) { return links.link(href, warn) },
		ownChildren: func(hrefs []string) bool {
			for _, href := range hrefs {
				if !children[entryName(href)] {
					return false
				}
			}
			return true
		},
		warn: warn,
	}
}

// targetSpace creates the new space or checks the chosen one.
func (s *Service) targetSpace(ctx context.Context, tx pgx.Tx, x *export, req StartRequest, userID string) (id, slug, name string, err error) {
	if req.SpaceMode == "existing" {
		err = tx.QueryRow(ctx, `SELECT id, slug, name FROM spaces WHERE id = $1 FOR SHARE`, req.SpaceID).Scan(&id, &slug, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			err = &InputError{"the target space no longer exists"}
		}
		return id, slug, name, err
	}

	name = strings.TrimSpace(req.SpaceName)
	if name == "" {
		name = x.SpaceName
	}
	base := s.opts.Slugify(name)
	slug = base
	for i := 2; ; i++ {
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spaces WHERE slug = $1)`, slug).Scan(&taken); err != nil {
			return "", "", "", err
		}
		if !taken {
			break
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	// Manual order keeps the pages the way Confluence listed them.
	err = tx.QueryRow(ctx, `
		INSERT INTO spaces (slug, name, description, sort_mode, created_by)
		VALUES ($1, $2, $3, 'manual', $4)
		RETURNING id
	`, slug, name, x.Description, userID).Scan(&id)
	if err != nil {
		err = fmt.Errorf("create space: %w", err)
	}
	return id, slug, name, err
}

func takenSlugs(ctx context.Context, tx pgx.Tx, spaceID string) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT slug FROM pages WHERE space_id = $1 AND deleted_at IS NULL`, spaceID)
	if err != nil {
		return nil, err
	}
	slugs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	taken := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		taken[s] = true
	}
	return taken, nil
}

func uniqueSlug(taken map[string]bool, base string) string {
	slug := base
	for i := 2; taken[slug]; i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	taken[slug] = true
	return slug
}

// readExport opens the archive in file. filename names the space if the export doesn't.
func readExport(file *os.File, filename string) (*export, int64, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	zr, err := zip.NewReader(file, info.Size())
	if err != nil {
		return nil, 0, &InputError{"not a readable ZIP file (if it is still being copied, wait and try again)"}
	}
	x, err := openExport(zr, strings.TrimSuffix(filename, path.Ext(filename)))
	return x, info.Size(), err
}
