package handlers

import (
	"fmt"
	stdhtml "html"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/export"
	"github.com/pat-e/wiki-docker/internal/models"
)

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	if user == nil && !settings.AllowAnonymousRead {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"results": []models.SearchResult{}})
		return
	}
	spaceID := strings.TrimSpace(r.URL.Query().Get("spaceId"))

	// $1 = q, $2 = like pattern, optional space filter, then visibility args
	args := []any{q, "%" + q + "%"}
	extraWhere := ""
	nextArg := 3
	if spaceID != "" {
		extraWhere = fmt.Sprintf(" AND p.space_id = $%d", nextArg)
		args = append(args, spaceID)
		nextArg++
	}
	visWhere, visArgs := pageVisibilitySQL("p", user, settings.AllowAnonymousRead, nextArg)
	args = append(args, visArgs...)

	query := `
		SELECT p.id, p.space_id, s.slug, s.name, s.icon, p.slug, p.title, p.visibility,
		       ts_headline('simple', COALESCE(p.content_text, ''), websearch_to_tsquery('simple', $1),
		           'StartSel=<mark>, StopSel=</mark>, MaxWords=26, MinWords=10, MaxFragments=1') AS snippet,
		       p.updated_at
		FROM pages p
		JOIN spaces s ON s.id = p.space_id
		WHERE p.deleted_at IS NULL AND (` + visWhere + `)` + extraWhere + `
		  AND (
		      p.search_tsv @@ websearch_to_tsquery('simple', $1)
		      OR p.title ILIKE $2
		      OR p.content_text ILIKE $2
		      OR similarity(p.title, $1) > 0.25
		  )
		ORDER BY
		    (CASE WHEN lower(p.title) = lower($1) THEN 4 WHEN p.title ILIKE $2 THEN 2 ELSE 0 END)
		    + ts_rank(p.search_tsv, websearch_to_tsquery('simple', $1))
		    + similarity(p.title, $1) DESC,
		    p.updated_at DESC
		LIMIT 25
	`

	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "search query failed")
		return
	}
	defer rows.Close()

	results := []models.SearchResult{}
	for rows.Next() {
		var sr models.SearchResult
		if err := rows.Scan(
			&sr.ID, &sr.SpaceID, &sr.SpaceSlug, &sr.SpaceName, &sr.SpaceIcon,
			&sr.Slug, &sr.Title, &sr.Visibility, &sr.Snippet, &sr.UpdatedAt,
		); err == nil {
			results = append(results, sr)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (h *Handler) ExportPage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	settings, _ := h.LoadSettings(r.Context())
	pageID := r.PathValue("id")

	canView, _, _, err := h.checkPageAccess(r.Context(), pageID, user, settings.AllowAnonymousRead)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil || !canView {
		writeError(w, http.StatusForbidden, "access denied")
		return
	}

	var slug, title, html string
	err = h.DB.QueryRow(r.Context(), `SELECT slug, title, content_html FROM pages WHERE id = $1 AND deleted_at IS NULL`, pageID).Scan(&slug, &title, &html)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load page")
		return
	}

	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "html" {
		escapedTitle := stdhtml.EscapeString(title)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.html"`, slug))
		_, _ = fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>%s</title></head><body><h1>%s</h1>%s</body></html>\n", escapedTitle, escapedTitle, export.SanitizeHTML(html))
		return
	}

	md := export.HTMLToMarkdown(title, html)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.md"`, slug))
	_, _ = w.Write([]byte(md))
}

func (h *Handler) ExportSpace(w http.ResponseWriter, r *http.Request) {
	h.exportZip(w, r, r.PathValue("id"))
}

func (h *Handler) ExportAll(w http.ResponseWriter, r *http.Request) {
	h.exportZip(w, r, "")
}

func (h *Handler) exportZip(w http.ResponseWriter, r *http.Request, spaceID string) {
	user := auth.UserFromContext(r.Context())
	settings, _ := h.LoadSettings(r.Context())
	if user == nil && !settings.AllowAnonymousRead {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	args := []any{}
	whereParts := []string{"p.deleted_at IS NULL"}
	nextArg := 1
	if spaceID != "" {
		whereParts = append(whereParts, fmt.Sprintf("p.space_id = $%d", nextArg))
		args = append(args, spaceID)
		nextArg++
	}
	visWhere, visArgs := pageVisibilitySQL("p", user, settings.AllowAnonymousRead, nextArg)
	whereParts = append(whereParts, "("+visWhere+")")
	args = append(args, visArgs...)

	rows, err := h.DB.Query(r.Context(), `
		SELECT p.id, p.parent_id, s.slug, s.name, p.slug, p.title, p.content_html, p.visibility
		FROM pages p
		JOIN spaces s ON s.id = p.space_id
		WHERE `+strings.Join(whereParts, " AND ")+`
		ORDER BY s.slug, lower(p.title)
	`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load pages for export")
		return
	}
	defer rows.Close()

	pages := []export.ExportPage{}
	pageIDs := []string{}
	for rows.Next() {
		var ep export.ExportPage
		if err := rows.Scan(&ep.ID, &ep.ParentID, &ep.SpaceSlug, &ep.SpaceName, &ep.Slug, &ep.Title, &ep.ContentHTML, &ep.Visibility); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load pages for export")
			return
		}
		pages = append(pages, ep)
		pageIDs = append(pageIDs, ep.ID)
	}
	// Nothing can be reported once the archive has started, so every query has to succeed first.
	if rows.Err() != nil {
		writeError(w, http.StatusInternalServerError, "failed to load pages for export")
		return
	}

	attachments := []export.ExportAttachment{}
	if len(pageIDs) > 0 {
		attRows, err := h.DB.Query(r.Context(), `
			SELECT id, page_id, filename, storage_name
			FROM attachments
			WHERE page_id = ANY($1)
		`, pageIDs)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load attachments for export")
			return
		}
		defer attRows.Close()
		for attRows.Next() {
			var ea export.ExportAttachment
			var storageName string
			if err := attRows.Scan(&ea.ID, &ea.PageID, &ea.Filename, &storageName); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to load attachments for export")
				return
			}
			ea.StoragePath = filepath.Join(h.uploadsDir(), filepath.Base(storageName))
			attachments = append(attachments, ea)
		}
		if attRows.Err() != nil {
			writeError(w, http.StatusInternalServerError, "failed to load attachments for export")
			return
		}
	}

	name := fmt.Sprintf("wiki-export-%s.zip", time.Now().Format("20060102-150405"))
	if spaceID != "" && len(pages) > 0 {
		name = fmt.Sprintf("%s-%s.zip", pages[0].SpaceSlug, time.Now().Format("20060102"))
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	if err := export.WriteZip(w, pages, attachments); err != nil {
		log.Printf("zip export failed: %v", err)
		// Cut the connection, so that a partial archive doesn't pass for a finished download.
		panic(http.ErrAbortHandler)
	}
}
