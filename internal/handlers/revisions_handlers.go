package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func (h *Handler) ListRevisions(w http.ResponseWriter, r *http.Request) {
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

	rows, err := h.DB.Query(r.Context(), `
		SELECT r.id, r.page_id, r.version, r.title, r.change_note, r.created_by, COALESCE(u.display_name, ''), r.created_at
		FROM page_revisions r
		LEFT JOIN users u ON u.id = r.created_by
		WHERE r.page_id = $1
		ORDER BY r.version DESC
		LIMIT 100
	`, pageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load revisions")
		return
	}
	defer rows.Close()

	revs := []models.PageRevision{}
	for rows.Next() {
		var rev models.PageRevision
		if err := rows.Scan(&rev.ID, &rev.PageID, &rev.Version, &rev.Title, &rev.ChangeNote, &rev.CreatedBy, &rev.CreatedByName, &rev.CreatedAt); err == nil {
			revs = append(revs, rev)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"revisions": revs})
}

func (h *Handler) GetRevision(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	settings, _ := h.LoadSettings(r.Context())
	pageID := r.PathValue("id")
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 {
		writeError(w, http.StatusBadRequest, "invalid version number")
		return
	}

	canView, _, _, err := h.checkPageAccess(r.Context(), pageID, user, settings.AllowAnonymousRead)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil || !canView {
		writeError(w, http.StatusForbidden, "access denied")
		return
	}

	var rev models.PageRevision
	var rawJSON []byte
	err = h.DB.QueryRow(r.Context(), `
		SELECT r.id, r.page_id, r.version, r.title, r.content_json, r.content_html, r.content_text,
		       r.change_note, r.created_by, COALESCE(u.display_name, ''), r.created_at
		FROM page_revisions r
		LEFT JOIN users u ON u.id = r.created_by
		WHERE r.page_id = $1 AND r.version = $2
	`, pageID, version).Scan(
		&rev.ID, &rev.PageID, &rev.Version, &rev.Title, &rawJSON, &rev.ContentHTML, &rev.ContentText,
		&rev.ChangeNote, &rev.CreatedBy, &rev.CreatedByName, &rev.CreatedAt,
	)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "revision not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	rev.ContentJSON = json.RawMessage(rawJSON)
	writeJSON(w, http.StatusOK, map[string]any{"revision": rev})
}

func (h *Handler) RestoreRevision(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	settings, _ := h.LoadSettings(r.Context())
	pageID := r.PathValue("id")
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version < 1 {
		writeError(w, http.StatusBadRequest, "invalid version number")
		return
	}

	canView, canEdit, canManage, err := h.checkPageAccess(r.Context(), pageID, user, settings.AllowAnonymousRead)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil || !canView || !canEdit {
		writeError(w, http.StatusForbidden, "edit permission required")
		return
	}

	var revTitle, revHTML, revText string
	var revJSON []byte
	err = h.DB.QueryRow(r.Context(), `
		SELECT title, content_json, content_html, content_text
		FROM page_revisions
		WHERE page_id = $1 AND version = $2
	`, pageID, version).Scan(&revTitle, &revJSON, &revHTML, &revText)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "revision not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var curVersion int
	if err := h.DB.QueryRow(r.Context(), `SELECT version FROM pages WHERE id = $1`, pageID).Scan(&curVersion); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	nextVersion := curVersion + 1

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	tag, err := tx.Exec(r.Context(), `
		UPDATE pages
		SET title = $1, content_json = $2::jsonb, content_html = $3, content_text = $4,
		    version = $5, updated_by = $6, updated_at = NOW()
		WHERE id = $7 AND deleted_at IS NULL
	`, revTitle, string(revJSON), revHTML, revText, nextVersion, user.ID, pageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to restore page")
		return
	}
	if tag.RowsAffected() == 0 { // moved to the recycle bin since the check above
		writeError(w, http.StatusNotFound, "page not found")
		return
	}

	note := fmt.Sprintf("Restored from v%d", version)
	_, err = tx.Exec(r.Context(), `
		INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, change_note, created_by)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8)
	`, pageID, nextVersion, revTitle, string(revJSON), revHTML, revText, note, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to record restored revision")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit restore")
		return
	}
	h.Collab.ResetRoom(pageID)

	page, err := h.loadFullPage(r.Context(), pageID, user, settings.AllowAnonymousRead, true, canManage)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload page")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": page})
}
