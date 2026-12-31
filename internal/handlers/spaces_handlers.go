package handlers

import (
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func (h *Handler) ListSpaces(w http.ResponseWriter, r *http.Request) {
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

	visWhere, args := pageVisibilitySQL("p", user, settings.AllowAnonymousRead, 1)

	// Authenticated users see all spaces; anonymous users only see spaces that have at least one public page
	havingClause := ""
	if user == nil {
		havingClause = "HAVING COUNT(p.id) > 0"
	}

	query := `
		SELECT s.id, s.slug, s.name, s.description, s.icon, s.sort_mode, s.created_by, s.created_at, s.updated_at,
		       COUNT(p.id) AS page_count
		FROM spaces s
		LEFT JOIN pages p ON p.space_id = s.id AND p.deleted_at IS NULL AND (` + visWhere + `)
		GROUP BY s.id
		` + havingClause + `
		ORDER BY lower(s.name), s.created_at
	`
	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list spaces")
		return
	}
	defer rows.Close()

	spaces := []models.Space{}
	for rows.Next() {
		var sp models.Space
		if err := rows.Scan(
			&sp.ID, &sp.Slug, &sp.Name, &sp.Description, &sp.Icon, &sp.SortMode,
			&sp.CreatedBy, &sp.CreatedAt, &sp.UpdatedAt, &sp.PageCount,
		); err != nil {
			continue
		}
		spaces = append(spaces, sp)
	}
	writeJSON(w, http.StatusOK, map[string]any{"spaces": spaces})
}

func (h *Handler) CreateSpace(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
		SortMode    string `json:"sortMode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "space name is required")
		return
	}
	if strings.TrimSpace(req.Icon) == "" {
		req.Icon = "📚"
	}
	if !isValidSortMode(req.SortMode) {
		req.SortMode = "alpha"
	}

	slug, err := h.uniqueSpaceSlug(r.Context(), req.Name, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate slug")
		return
	}

	var sp models.Space
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO spaces (slug, name, description, icon, sort_mode, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, slug, name, description, icon, sort_mode, created_by, created_at, updated_at
	`, slug, req.Name, strings.TrimSpace(req.Description), strings.TrimSpace(req.Icon), req.SortMode, user.ID).Scan(
		&sp.ID, &sp.Slug, &sp.Name, &sp.Description, &sp.Icon, &sp.SortMode,
		&sp.CreatedBy, &sp.CreatedAt, &sp.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create space")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"space": sp})
}

func (h *Handler) UpdateSpace(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	spaceID := r.PathValue("id")

	var cur models.Space
	err := h.DB.QueryRow(r.Context(), `
		SELECT id, slug, name, description, icon, sort_mode, created_by, created_at, updated_at
		FROM spaces WHERE id = $1
	`, spaceID).Scan(
		&cur.ID, &cur.Slug, &cur.Name, &cur.Description, &cur.Icon, &cur.SortMode,
		&cur.CreatedBy, &cur.CreatedAt, &cur.UpdatedAt,
	)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Icon        *string `json:"icon"`
		SortMode    *string `json:"sortMode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		cur.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		cur.Description = strings.TrimSpace(*req.Description)
	}
	if req.Icon != nil && strings.TrimSpace(*req.Icon) != "" {
		cur.Icon = strings.TrimSpace(*req.Icon)
	}
	if req.SortMode != nil {
		if !isValidSortMode(*req.SortMode) {
			writeError(w, http.StatusBadRequest, "sortMode must be 'alpha' or 'manual'")
			return
		}
		cur.SortMode = *req.SortMode
	}

	err = h.DB.QueryRow(r.Context(), `
		UPDATE spaces SET name = $1, description = $2, icon = $3, sort_mode = $4, updated_at = NOW()
		WHERE id = $5
		RETURNING id, slug, name, description, icon, sort_mode, created_by, created_at, updated_at
	`, cur.Name, cur.Description, cur.Icon, cur.SortMode, spaceID).Scan(
		&cur.ID, &cur.Slug, &cur.Name, &cur.Description, &cur.Icon, &cur.SortMode,
		&cur.CreatedBy, &cur.CreatedAt, &cur.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update space")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"space": cur})
}

func (h *Handler) DeleteSpace(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	spaceID := r.PathValue("id")

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// No pages may appear in or leave the space between the checks and the delete.
	if err := advisoryXactLock(r.Context(), tx, lockPageTree); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var createdBy *string
	err = tx.QueryRow(r.Context(), `SELECT created_by FROM spaces WHERE id = $1 FOR UPDATE`, spaceID).Scan(&createdBy)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !user.IsAdmin() && (createdBy == nil || *createdBy != user.ID) {
		writeError(w, http.StatusForbidden, "only an admin or the space creator can delete this space")
		return
	}

	// Pages in the recycle bin go with the space, so they are checked and cleaned up like all others.
	// Lock the pages, so their access settings can't change under the check below
	rows, err := tx.Query(r.Context(), `SELECT id FROM pages WHERE space_id = $1 FOR UPDATE`, spaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	pageIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	if !user.IsAdmin() {
		var hasOtherPrivate bool
		if err := tx.QueryRow(r.Context(), `
			SELECT EXISTS(
				SELECT 1 FROM pages
				WHERE space_id = $1 AND visibility = 'private' AND (created_by IS NULL OR created_by <> $2)
			)
		`, spaceID, user.ID).Scan(&hasOtherPrivate); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if hasOtherPrivate {
			writeError(w, http.StatusForbidden, "space (or its recycle bin) contains private pages belonging to other users")
			return
		}
	}

	files, err := deleteAttachmentRows(r.Context(), tx, pageIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete attachments")
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM spaces WHERE id = $1`, spaceID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete space")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete space")
		return
	}

	h.removeUploadedFiles(files)
	for _, id := range pageIDs {
		h.Collab.ResetRoom(id)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) GetSpaceTree(w http.ResponseWriter, r *http.Request) {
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

	spaceID := r.PathValue("id")
	var sortMode string
	err = h.DB.QueryRow(r.Context(), `SELECT sort_mode FROM spaces WHERE id = $1`, spaceID).Scan(&sortMode)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "space not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	// Optional override via query param (?sort=alpha|manual)
	if q := r.URL.Query().Get("sort"); isValidSortMode(q) {
		sortMode = q
	}

	visWhere, visArgs := pageVisibilitySQL("p", user, settings.AllowAnonymousRead, 2)
	args := append([]any{spaceID}, visArgs...)

	rows, err := h.DB.Query(r.Context(), `
		SELECT p.id, p.space_id, p.parent_id, p.slug, p.title, p.visibility, p.sort_order, p.updated_at
		FROM pages p
		WHERE p.space_id = $1 AND p.deleted_at IS NULL AND (`+visWhere+`)
	`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load page tree")
		return
	}
	defer rows.Close()

	nodes := make(map[string]*models.PageTreeNode)
	order := make([]*models.PageTreeNode, 0)
	for rows.Next() {
		n := &models.PageTreeNode{Children: []*models.PageTreeNode{}}
		if err := rows.Scan(&n.ID, &n.SpaceID, &n.ParentID, &n.Slug, &n.Title, &n.Visibility, &n.SortOrder, &n.UpdatedAt); err != nil {
			continue
		}
		nodes[n.ID] = n
		order = append(order, n)
	}

	roots := []*models.PageTreeNode{}
	for _, n := range order {
		if n.ParentID != nil {
			if parent, ok := nodes[*n.ParentID]; ok {
				parent.Children = append(parent.Children, n)
				continue
			}
		}
		n.ParentID = nil // a hidden parent's ID is not the viewer's business
		roots = append(roots, n)
	}

	sortTreeNodes(roots, sortMode)
	writeJSON(w, http.StatusOK, map[string]any{
		"sortMode": sortMode,
		"tree":     roots,
	})
}

func sortTreeNodes(nodes []*models.PageTreeNode, sortMode string) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if sortMode == "manual" {
			if nodes[i].SortOrder != nodes[j].SortOrder {
				return nodes[i].SortOrder < nodes[j].SortOrder
			}
		}
		li, lj := strings.ToLower(nodes[i].Title), strings.ToLower(nodes[j].Title)
		if li != lj {
			return li < lj
		}
		return nodes[i].ID < nodes[j].ID
	})
	for _, n := range nodes {
		if len(n.Children) > 0 {
			sortTreeNodes(n.Children, sortMode)
		}
	}
}
