package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func (h *Handler) GetPage(w http.ResponseWriter, r *http.Request) {
	h.servePageByID(w, r, r.PathValue("id"))
}

func (h *Handler) GetPageBySlug(w http.ResponseWriter, r *http.Request) {
	spaceSlug := r.PathValue("spaceSlug")
	pageSlug := r.PathValue("pageSlug")
	var pageID string
	err := h.DB.QueryRow(r.Context(), `
		SELECT p.id
		FROM pages p
		JOIN spaces s ON s.id = p.space_id
		WHERE s.slug = $1 AND p.slug = $2 AND p.deleted_at IS NULL
	`, spaceSlug, pageSlug).Scan(&pageID)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	h.servePageByID(w, r, pageID)
}

func (h *Handler) servePageByID(w http.ResponseWriter, r *http.Request, pageID string) {
	user := auth.UserFromContext(r.Context())
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}

	canView, canEdit, canManage, err := h.checkPageAccess(r.Context(), pageID, user, settings.AllowAnonymousRead)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !canView {
		if user == nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		writeError(w, http.StatusForbidden, "you do not have access to this page")
		return
	}

	p, err := h.loadFullPage(r.Context(), pageID, user, settings.AllowAnonymousRead, canEdit, canManage)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load page")
		return
	}

	// Track recently visited for authenticated users
	if user != nil {
		_, _ = h.DB.Exec(r.Context(), `
			INSERT INTO page_views (user_id, page_id, viewed_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (user_id, page_id) DO UPDATE SET viewed_at = NOW()
		`, user.ID, pageID)
	}

	writeJSON(w, http.StatusOK, map[string]any{"page": p})
}

func (h *Handler) loadFullPage(ctx context.Context, pageID string, user *models.User, allowAnon, canEdit, canManage bool) (*models.Page, error) {
	var p models.Page
	var contentJSON []byte
	err := h.DB.QueryRow(ctx, `
		SELECT p.id, p.space_id, s.slug, s.name, s.icon, p.parent_id, p.slug, p.title,
		       p.content_json, p.content_html, p.content_text, p.visibility, p.sort_order, p.version,
		       p.created_by, COALESCE(cu.display_name, ''), p.updated_by, COALESCE(uu.display_name, ''),
		       p.created_at, p.updated_at
		FROM pages p
		JOIN spaces s ON s.id = p.space_id
		LEFT JOIN users cu ON cu.id = p.created_by
		LEFT JOIN users uu ON uu.id = p.updated_by
		WHERE p.id = $1 AND p.deleted_at IS NULL
	`, pageID).Scan(
		&p.ID, &p.SpaceID, &p.SpaceSlug, &p.SpaceName, &p.SpaceIcon, &p.ParentID, &p.Slug, &p.Title,
		&contentJSON, &p.ContentHTML, &p.ContentText, &p.Visibility, &p.SortOrder, &p.Version,
		&p.CreatedBy, &p.CreatedByName, &p.UpdatedBy, &p.UpdatedByName,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.ContentJSON = json.RawMessage(contentJSON)
	p.CanEdit = canEdit
	p.CanManagePerm = canManage
	if user != nil {
		err := h.DB.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM page_bookmarks WHERE user_id = $1 AND page_id = $2)`, user.ID, pageID,
		).Scan(&p.Bookmarked)
		if err != nil {
			return nil, err
		}
	}

	// Breadcrumbs via recursive CTE (only including ancestors the viewer is allowed to see)
	visWhere, visArgs := pageVisibilitySQL("p", user, allowAnon, 2)
	bcArgs := append([]any{pageID}, visArgs...)
	bcRows, err := h.DB.Query(ctx, `
		WITH RECURSIVE anc AS (
			SELECT id, parent_id, slug, title, 0 AS depth, ARRAY[id] AS path
			FROM pages
			WHERE id = $1
			UNION ALL
			SELECT p.id, p.parent_id, p.slug, p.title, anc.depth + 1, anc.path || p.id
			FROM pages p
			JOIN anc ON p.id = anc.parent_id
			WHERE NOT (p.id = ANY(anc.path)) AND p.deleted_at IS NULL AND (`+visWhere+`)
		)
		SELECT id, slug, title FROM anc ORDER BY depth DESC
	`, bcArgs...)
	if err == nil {
		defer bcRows.Close()
		for bcRows.Next() {
			var b models.Breadcrumb
			if err := bcRows.Scan(&b.ID, &b.Slug, &b.Title); err == nil {
				p.Breadcrumbs = append(p.Breadcrumbs, b)
			}
		}
	}
	if p.Breadcrumbs == nil {
		p.Breadcrumbs = []models.Breadcrumb{}
	}
	// Don't reveal the ID of a parent the viewer can't see.
	if p.ParentID != nil && !slices.ContainsFunc(p.Breadcrumbs, func(b models.Breadcrumb) bool { return b.ID == *p.ParentID }) {
		p.ParentID = nil
	}

	// Load permissions if user can manage them (or is authenticated)
	if canManage {
		permRows, err := h.DB.Query(ctx, `
			SELECT pp.user_id, u.username, u.display_name, u.email, pp.can_edit
			FROM page_permissions pp
			JOIN users u ON u.id = pp.user_id
			WHERE pp.page_id = $1
			ORDER BY lower(u.display_name)
		`, pageID)
		if err == nil {
			defer permRows.Close()
			for permRows.Next() {
				var perm models.PagePermission
				if err := permRows.Scan(&perm.UserID, &perm.Username, &perm.DisplayName, &perm.Email, &perm.CanEdit); err == nil {
					if user != nil && !user.IsAdmin() && perm.UserID != user.ID {
						perm.Email = ""
					}
					p.Permissions = append(p.Permissions, perm)
				}
			}
		}
	}
	if p.Permissions == nil {
		p.Permissions = []models.PagePermission{}
	}

	// Load attachments for this page
	attRows, err := h.DB.Query(ctx, `
		SELECT a.id, a.page_id, a.filename, a.mime_type, a.size_bytes, a.uploaded_by, COALESCE(u.display_name, ''), a.created_at
		FROM attachments a
		LEFT JOIN users u ON u.id = a.uploaded_by
		WHERE a.page_id = $1
		ORDER BY a.created_at DESC
	`, pageID)
	if err == nil {
		defer attRows.Close()
		for attRows.Next() {
			var a models.Attachment
			if err := attRows.Scan(&a.ID, &a.PageID, &a.Filename, &a.MimeType, &a.SizeBytes, &a.UploadedBy, &a.UploadedName, &a.CreatedAt); err == nil {
				a.URL = attachmentURL(a.ID, a.Filename)
				a.IsImage = strings.HasPrefix(a.MimeType, "image/")
				p.Attachments = append(p.Attachments, a)
			}
		}
	}
	if p.Attachments == nil {
		p.Attachments = []models.Attachment{}
	}

	return &p, nil
}

func (h *Handler) CreatePage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	settings, _ := h.LoadSettings(r.Context())

	var req struct {
		SpaceID     string                  `json:"spaceId"`
		ParentID    *string                 `json:"parentId"`
		Title       string                  `json:"title"`
		ContentJSON json.RawMessage         `json:"contentJson"`
		ContentHTML string                  `json:"contentHtml"`
		ContentText string                  `json:"contentText"`
		Visibility  string                  `json:"visibility"`
		Permissions []models.PagePermission `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		req.Title = "Untitled"
	}
	if req.SpaceID == "" {
		writeError(w, http.StatusBadRequest, "spaceId is required")
		return
	}
	if req.ParentID != nil && *req.ParentID == "" {
		req.ParentID = nil
	}

	if !isValidVisibility(req.Visibility) {
		req.Visibility = settings.DefaultVisibility
		if !isValidVisibility(req.Visibility) {
			req.Visibility = "authenticated"
		}
	}
	if len(req.ContentJSON) == 0 {
		req.ContentJSON = json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	}
	if req.ContentHTML == "" {
		req.ContentHTML = "<p></p>"
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// Keeps the parent from being moved or deleted until the new page is in place.
	if err := advisoryXactLock(r.Context(), tx, lockPageTree); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	// The parent must be editable by the user and belong to the same space
	if req.ParentID != nil {
		canView, canEdit, _, err := checkPageAccessOn(r.Context(), tx, *req.ParentID, user, settings.AllowAnonymousRead, "FOR SHARE")
		if isNotFoundOrInvalidUUID(err) {
			writeError(w, http.StatusBadRequest, "invalid parent page")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if !canView || !canEdit {
			writeError(w, http.StatusForbidden, "you do not have permission to add pages under this parent")
			return
		}
		var sameSpace bool
		if err := tx.QueryRow(r.Context(), `SELECT space_id = $2 FROM pages WHERE id = $1`, *req.ParentID, req.SpaceID).Scan(&sameSpace); err != nil || !sameSpace {
			writeError(w, http.StatusBadRequest, "invalid parent page")
			return
		}
	}

	slug, err := uniquePageSlug(r.Context(), tx, req.SpaceID, req.Title, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate slug")
		return
	}

	var maxOrder int
	if err := tx.QueryRow(r.Context(),
		`SELECT COALESCE(MAX(sort_order), -1) FROM pages WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2`,
		req.SpaceID, req.ParentID,
	).Scan(&maxOrder); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var pageID string
	err = tx.QueryRow(r.Context(), `
		INSERT INTO pages (space_id, parent_id, slug, title, content_json, content_html, content_text, visibility, sort_order, version, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, $9, 1, $10, $10)
		RETURNING id
	`, req.SpaceID, req.ParentID, slug, req.Title, string(req.ContentJSON), req.ContentHTML, req.ContentText, req.Visibility, maxOrder+1, user.ID).Scan(&pageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create page")
		return
	}

	_, err = tx.Exec(r.Context(), `
		INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, change_note, created_by)
		VALUES ($1, 1, $2, $3::jsonb, $4, $5, 'Created page', $6)
	`, pageID, req.Title, string(req.ContentJSON), req.ContentHTML, req.ContentText, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to record initial revision")
		return
	}

	if req.Visibility == "private" && len(req.Permissions) > 0 {
		for _, perm := range req.Permissions {
			if perm.UserID == "" || perm.UserID == user.ID {
				continue
			}
			_, _ = tx.Exec(r.Context(), `
				INSERT INTO page_permissions (page_id, user_id, can_edit)
				VALUES ($1, $2, $3)
				ON CONFLICT (page_id, user_id) DO UPDATE SET can_edit = EXCLUDED.can_edit
			`, pageID, perm.UserID, perm.CanEdit)
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit page")
		return
	}

	page, err := h.loadFullPage(r.Context(), pageID, user, settings.AllowAnonymousRead, true, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load created page")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"page": page})
}

func (h *Handler) UpdatePage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	pageID := r.PathValue("id")
	settings, _ := h.LoadSettings(r.Context())

	var req struct {
		Title       *string                  `json:"title"`
		ContentJSON json.RawMessage          `json:"contentJson"`
		ContentHTML *string                  `json:"contentHtml"`
		ContentText *string                  `json:"contentText"`
		Visibility  *string                  `json:"visibility"`
		Permissions *[]models.PagePermission `json:"permissions"`
		ChangeNote  string                   `json:"changeNote"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// The row lock makes a concurrent permission change wait, or makes this save see it.
	canView, canEdit, canManage, err := checkPageAccessOn(r.Context(), tx, pageID, user, settings.AllowAnonymousRead, "FOR UPDATE")
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !canView || !canEdit {
		writeError(w, http.StatusForbidden, "you do not have permission to edit this page")
		return
	}

	var curSpaceID, curSlug, curTitle, curHTML, curText, curVis string
	var curJSON []byte
	var curVersion int
	var curCreatedBy *string
	// id is read back because collaboration rooms are keyed by its canonical spelling.
	err = tx.QueryRow(r.Context(), `
		SELECT id, space_id, slug, title, content_json, content_html, content_text, visibility, version, created_by
		FROM pages WHERE id = $1
	`, pageID).Scan(&pageID, &curSpaceID, &curSlug, &curTitle, &curJSON, &curHTML, &curText, &curVis, &curVersion, &curCreatedBy)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load page")
		return
	}

	newTitle := curTitle
	if req.Title != nil && strings.TrimSpace(*req.Title) != "" {
		newTitle = strings.TrimSpace(*req.Title)
	}
	newJSON := string(curJSON)
	if len(req.ContentJSON) > 0 {
		newJSON = string(req.ContentJSON)
	}
	newHTML := curHTML
	if req.ContentHTML != nil {
		newHTML = *req.ContentHTML
	}
	newText := curText
	if req.ContentText != nil {
		newText = *req.ContentText
	}

	newVis := curVis
	if req.Visibility != nil {
		if !canManage {
			writeError(w, http.StatusForbidden, "only the page owner or an admin can change visibility")
			return
		}
		if !isValidVisibility(*req.Visibility) {
			writeError(w, http.StatusBadRequest, "invalid visibility value")
			return
		}
		newVis = *req.Visibility
	}

	newSlug := curSlug
	if newTitle != curTitle {
		newSlug, err = uniquePageSlug(r.Context(), tx, curSpaceID, newTitle, pageID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to generate slug")
			return
		}
	}

	contentChanged := newTitle != curTitle || newHTML != curHTML || newJSON != string(curJSON)
	newVersion := curVersion
	if contentChanged {
		newVersion = curVersion + 1
	}

	_, err = tx.Exec(r.Context(), `
		UPDATE pages
		SET title = $1, slug = $2, content_json = $3::jsonb, content_html = $4, content_text = $5,
		    visibility = $6, version = $7, updated_by = $8, updated_at = NOW()
		WHERE id = $9
	`, newTitle, newSlug, newJSON, newHTML, newText, newVis, newVersion, user.ID, pageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update page")
		return
	}

	if contentChanged {
		_, err = tx.Exec(r.Context(), `
			INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, change_note, created_by)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8)
		`, pageID, newVersion, newTitle, newJSON, newHTML, newText, strings.TrimSpace(req.ChangeNote), user.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save revision")
			return
		}
	}

	if req.Permissions != nil && canManage {
		if _, err := tx.Exec(r.Context(), `DELETE FROM page_permissions WHERE page_id = $1`, pageID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update permissions")
			return
		}
		for _, perm := range *req.Permissions {
			if perm.UserID == "" {
				continue
			}
			_, _ = tx.Exec(r.Context(), `
				INSERT INTO page_permissions (page_id, user_id, can_edit)
				VALUES ($1, $2, $3)
				ON CONFLICT (page_id, user_id) DO UPDATE SET can_edit = EXCLUDED.can_edit
			`, pageID, perm.UserID, perm.CanEdit)
		}
	}

	// Prevent self-lockout if a non-admin non-creator changes visibility to private
	if newVis == "private" && !user.IsAdmin() && (curCreatedBy == nil || *curCreatedBy != user.ID) {
		_, _ = tx.Exec(r.Context(), `
			INSERT INTO page_permissions (page_id, user_id, can_edit)
			VALUES ($1, $2, TRUE)
			ON CONFLICT (page_id, user_id) DO UPDATE SET can_edit = TRUE
		`, pageID, user.ID)
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit update")
		return
	}
	if req.Visibility != nil || req.Permissions != nil {
		h.Collab.Recheck(pageID)
	}

	page, err := h.loadFullPage(r.Context(), pageID, user, settings.AllowAnonymousRead, true, canManage)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load updated page")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": page})
}

func (h *Handler) UpdatePagePermissions(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	pageID := r.PathValue("id")
	settings, _ := h.LoadSettings(r.Context())

	var req struct {
		Visibility  string                  `json:"visibility"`
		Permissions []models.PagePermission `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !isValidVisibility(req.Visibility) {
		writeError(w, http.StatusBadRequest, "invalid visibility")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// With the row locked, the page can't move to the recycle bin before its access settings are saved.
	canView, _, canManage, err := checkPageAccessOn(r.Context(), tx, pageID, user, settings.AllowAnonymousRead, "FOR UPDATE")
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !canView || !canManage {
		writeError(w, http.StatusForbidden, "you do not have permission to change access settings")
		return
	}

	var createdBy *string
	if err := tx.QueryRow(r.Context(), `SELECT created_by FROM pages WHERE id = $1`, pageID).Scan(&createdBy); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	if _, err := tx.Exec(r.Context(), `UPDATE pages SET visibility = $1, updated_at = NOW() WHERE id = $2`, req.Visibility, pageID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update visibility")
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM page_permissions WHERE page_id = $1`, pageID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reset permissions")
		return
	}
	if req.Visibility == "private" {
		for _, perm := range req.Permissions {
			if perm.UserID == "" {
				continue
			}
			_, _ = tx.Exec(r.Context(), `
				INSERT INTO page_permissions (page_id, user_id, can_edit)
				VALUES ($1, $2, $3)
				ON CONFLICT (page_id, user_id) DO UPDATE SET can_edit = EXCLUDED.can_edit
			`, pageID, perm.UserID, perm.CanEdit)
		}
		if !user.IsAdmin() && (createdBy == nil || *createdBy != user.ID) {
			_, _ = tx.Exec(r.Context(), `
				INSERT INTO page_permissions (page_id, user_id, can_edit)
				VALUES ($1, $2, TRUE)
				ON CONFLICT (page_id, user_id) DO UPDATE SET can_edit = TRUE
			`, pageID, user.ID)
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit permissions")
		return
	}
	h.Collab.Recheck(pageID)

	page, err := h.loadFullPage(r.Context(), pageID, user, settings.AllowAnonymousRead, true, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load page")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": page})
}

type subtreePage struct {
	id, slug, spaceID string
	parentID          *string
	deleted           bool // in the recycle bin
}

// lockSubtree returns the page and everything below it, row-locked until the transaction ends. Pages in the
// recycle bin are included, so callers have to look at deleted. root is nil when the page doesn't exist. The path
// guard keeps a corrupted (cyclic) tree from recursing forever.
func lockSubtree(ctx context.Context, tx pgx.Tx, pageID string) (pages []subtreePage, root *subtreePage, err error) {
	rows, err := tx.Query(ctx, `
		WITH RECURSIVE subtree AS (
			SELECT id, ARRAY[id] AS path FROM pages WHERE id = $1
			UNION ALL
			SELECT p.id, s.path || p.id FROM pages p JOIN subtree s ON p.parent_id = s.id
			WHERE NOT (p.id = ANY(s.path))
		)
		SELECT p.id, p.slug, p.space_id, p.parent_id, p.deleted_at IS NOT NULL, p.id = $1
		FROM pages p
		WHERE p.id IN (SELECT id FROM subtree)
		FOR UPDATE OF p
	`, pageID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p subtreePage
		var isRoot bool
		if err := rows.Scan(&p.id, &p.slug, &p.spaceID, &p.parentID, &p.deleted, &isRoot); err != nil {
			return nil, nil, err
		}
		pages = append(pages, p)
		if isRoot {
			found := p
			root = &found
		}
	}
	return pages, root, rows.Err()
}

func subtreeIDs(pages []subtreePage) []string {
	ids := make([]string, len(pages))
	for i, p := range pages {
		ids[i] = p.id
	}
	return ids
}

// splitDeleted separates the active pages of a subtree from those that already are in the recycle bin.
func splitDeleted(pages []subtreePage) (active, deleted []subtreePage) {
	for _, p := range pages {
		if p.deleted {
			deleted = append(deleted, p)
		} else {
			active = append(active, p)
		}
	}
	return active, deleted
}

// canEditAll reports whether the user may edit every one of the pages. The rows must already be locked.
func canEditAll(ctx context.Context, tx pgx.Tx, pageIDs []string, user *models.User) (bool, error) {
	clause, args := pageEditableSQL("p", user, 2)
	var blocked bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM pages p WHERE p.id = ANY($1) AND (`+clause+`) IS NOT TRUE)`,
		append([]any{pageIDs}, args...)...,
	).Scan(&blocked)
	return !blocked, err
}

// DeletePage moves a page with all its subpages to the recycle bin, which needs edit access to every one of them.
// Attachments stay on disk, so that restoring brings everything back.
func (h *Handler) DeletePage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if err := advisoryXactLock(r.Context(), tx, lockPageTree); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	pages, root, err := lockSubtree(r.Context(), tx, r.PathValue("id"))
	if isNotFoundOrInvalidUUID(err) || (err == nil && (root == nil || root.deleted)) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	active, deleted := splitDeleted(pages)
	ids := subtreeIDs(active)
	allowed, err := canEditAll(r.Context(), tx, ids, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "you do not have permission to delete this page or one of its subpages")
		return
	}

	if err := detachForeignTrash(r.Context(), tx, subtreeIDs(deleted), user); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete page")
		return
	}
	if _, err := tx.Exec(r.Context(), `UPDATE pages SET deleted_at = NOW(), deleted_by = $2 WHERE id = ANY($1)`, ids, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete page")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete page")
		return
	}

	for _, id := range ids {
		h.Collab.ResetRoom(id)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// slugSet holds the slugs in use within a space.
type slugSet map[string]bool

func activeSlugs(ctx context.Context, tx pgx.Tx, spaceID string) (slugSet, error) {
	rows, err := tx.Query(ctx, `SELECT slug FROM pages WHERE space_id = $1 AND deleted_at IS NULL`, spaceID)
	if err != nil {
		return nil, err
	}
	used, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	set := make(slugSet, len(used))
	for _, slug := range used {
		set[slug] = true
	}
	return set, nil
}

// take reserves the slug, or the first free one of slug-2, slug-3 and so on, and returns it.
func (s slugSet) take(slug string) string {
	if slug == "" {
		slug = "page"
	}
	chosen := slug
	for i := 2; s[chosen]; i++ {
		chosen = fmt.Sprintf("%s-%d", slug, i)
	}
	s[chosen] = true
	return chosen
}

// MovePage reparents and/or reorders a page within its space (or across spaces). Moving needs edit access to the
// page, all its subpages and the new parent.
// If orderedSiblingIds is provided, it assigns sequential sort_order values and switches the space to manual sort mode.
func (h *Handler) MovePage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	settings, _ := h.LoadSettings(r.Context())

	var req struct {
		SpaceID           *string  `json:"spaceId"`
		ParentID          *string  `json:"parentId"`
		SetParent         bool     `json:"setParent"`
		OrderedSiblingIDs []string `json:"orderedSiblingIds"`
		SwitchToManual    bool     `json:"switchToManual"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// One structural change at a time, so two moves can't build a cycle between them.
	if err := advisoryXactLock(r.Context(), tx, lockPageTree); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	pages, root, err := lockSubtree(r.Context(), tx, r.PathValue("id"))
	if isNotFoundOrInvalidUUID(err) || (err == nil && (root == nil || root.deleted)) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	active, deleted := splitDeleted(pages)
	ids := subtreeIDs(active)
	allowed, err := canEditAll(r.Context(), tx, ids, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "you do not have permission to move this page or one of its subpages")
		return
	}

	targetSpaceID := root.spaceID
	if req.SpaceID != nil && *req.SpaceID != "" {
		err := tx.QueryRow(r.Context(), `SELECT id FROM spaces WHERE id = $1`, *req.SpaceID).Scan(&targetSpaceID)
		if isNotFoundOrInvalidUUID(err) {
			writeError(w, http.StatusBadRequest, "target space not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
	}

	targetParentID := root.parentID
	switch {
	case req.SetParent && req.ParentID != nil && *req.ParentID != "":
		// IDs are compared as the database spells them; a client may send a UUID in another spelling.
		var parentID, parentSpace string
		err := tx.QueryRow(r.Context(), `SELECT id, space_id FROM pages WHERE id = $1 AND deleted_at IS NULL`, *req.ParentID).Scan(&parentID, &parentSpace)
		if isNotFoundOrInvalidUUID(err) {
			writeError(w, http.StatusBadRequest, "target parent not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if parentID == root.id {
			writeError(w, http.StatusBadRequest, "a page cannot be its own parent")
			return
		}
		if slices.Contains(ids, parentID) {
			writeError(w, http.StatusBadRequest, "cannot move a page inside its own descendant")
			return
		}
		canView, canEdit, _, err := checkPageAccessOn(r.Context(), tx, parentID, user, settings.AllowAnonymousRead, "FOR SHARE")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if !canView || !canEdit {
			writeError(w, http.StatusForbidden, "you do not have permission to move pages under this parent")
			return
		}
		targetSpaceID = parentSpace
		targetParentID = &parentID
	case req.SetParent, targetSpaceID != root.spaceID:
		// The old parent stays behind when only the space changes.
		targetParentID = nil
	}

	// If changing space, move the entire subtree and ensure every page gets a unique slug in targetSpaceID
	if targetSpaceID != root.spaceID {
		usedSlugs, err := activeSlugs(r.Context(), tx, targetSpaceID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to check target space slugs")
			return
		}
		for _, sn := range active {
			if _, err := tx.Exec(r.Context(), `UPDATE pages SET space_id = $1, slug = $2 WHERE id = $3`, targetSpaceID, usedSlugs.take(sn.slug), sn.id); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to move page across spaces")
				return
			}
		}
		// Subpages in the recycle bin follow their parent, so that a restore puts them back below it.
		if _, err := tx.Exec(r.Context(), `UPDATE pages SET space_id = $1 WHERE id = ANY($2)`, targetSpaceID, subtreeIDs(deleted)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to move page across spaces")
			return
		}
	}

	_, err = tx.Exec(r.Context(), `UPDATE pages SET parent_id = $1, updated_at = NOW() WHERE id = $2`, targetParentID, root.id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to move page")
		return
	}

	if len(req.OrderedSiblingIDs) > 0 {
		// Siblings the user can't edit keep their position.
		editable, editableArgs := pageEditableSQL("p", user, 5)
		query := `UPDATE pages p SET sort_order = $1
			WHERE p.id = $2 AND p.space_id = $3 AND p.parent_id IS NOT DISTINCT FROM $4
			  AND p.deleted_at IS NULL AND (` + editable + `)`
		for idx, sibID := range req.OrderedSiblingIDs {
			args := append([]any{idx, sibID, targetSpaceID, targetParentID}, editableArgs...)
			if _, err := tx.Exec(r.Context(), query, args...); err != nil {
				writeError(w, http.StatusBadRequest, "invalid sibling order")
				return
			}
		}
		if req.SwitchToManual {
			if _, err := tx.Exec(r.Context(), `UPDATE spaces SET sort_mode = 'manual', updated_at = NOW() WHERE id = $1`, targetSpaceID); err != nil {
				writeError(w, http.StatusInternalServerError, "failed to switch sort mode")
				return
			}
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to commit move")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GetPageChildren powers the live auto-updating {children} / /children block.
func (h *Handler) GetPageChildren(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}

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

	depth := 1
	if d, err := strconv.Atoi(r.URL.Query().Get("depth")); err == nil {
		if d == 0 {
			depth = 10 // 0 means all levels (capped at 10)
		} else if d > 0 && d <= 10 {
			depth = d
		}
	}

	var sortMode string
	_ = h.DB.QueryRow(r.Context(), `
		SELECT s.sort_mode FROM pages p JOIN spaces s ON s.id = p.space_id WHERE p.id = $1
	`, pageID).Scan(&sortMode)
	if !isValidSortMode(sortMode) {
		sortMode = "alpha"
	}

	visWhere, visArgs := pageVisibilitySQL("p", user, settings.AllowAnonymousRead, 3)
	args := append([]any{pageID, depth}, visArgs...)

	rows, err := h.DB.Query(r.Context(), `
		WITH RECURSIVE kids AS (
			SELECT p.id, p.space_id, p.parent_id, p.slug, p.title, p.visibility, p.sort_order, p.updated_at, 1 AS lvl,
			       ARRAY[$1::uuid, p.id] AS path
			FROM pages p
			WHERE p.parent_id = $1 AND p.id <> $1 AND p.deleted_at IS NULL AND (`+visWhere+`)
			UNION ALL
			SELECT p.id, p.space_id, p.parent_id, p.slug, p.title, p.visibility, p.sort_order, p.updated_at, k.lvl + 1,
			       k.path || p.id
			FROM pages p
			JOIN kids k ON p.parent_id = k.id
			WHERE k.lvl < $2 AND NOT (p.id = ANY(k.path)) AND p.deleted_at IS NULL AND (`+visWhere+`)
		)
		SELECT id, space_id, parent_id, slug, title, visibility, sort_order, updated_at
		FROM kids
	`, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load children")
		return
	}
	defer rows.Close()

	nodeMap := map[string]*models.PageTreeNode{}
	all := []*models.PageTreeNode{}
	for rows.Next() {
		n := &models.PageTreeNode{Children: []*models.PageTreeNode{}}
		if err := rows.Scan(&n.ID, &n.SpaceID, &n.ParentID, &n.Slug, &n.Title, &n.Visibility, &n.SortOrder, &n.UpdatedAt); err != nil {
			continue
		}
		nodeMap[n.ID] = n
		all = append(all, n)
	}

	top := []*models.PageTreeNode{}
	for _, n := range all {
		if n.ParentID != nil && *n.ParentID != pageID {
			if parent, ok := nodeMap[*n.ParentID]; ok {
				parent.Children = append(parent.Children, n)
				continue
			}
		}
		top = append(top, n)
	}
	sortTreeNodes(top, sortMode)

	writeJSON(w, http.StatusOK, map[string]any{
		"children": top,
		"sortMode": sortMode,
	})
}

// visibleParentSQL selects p.parent_id, or NULL when the parent (alias pa in parentWhere) is hidden from the viewer.
func visibleParentSQL(parentWhere string) string {
	return `CASE WHEN EXISTS (SELECT 1 FROM pages pa WHERE pa.id = p.parent_id AND pa.deleted_at IS NULL AND (` + parentWhere + `)) THEN p.parent_id END`
}

// maxRecent is how many pages each list of GetRecent holds. The home page filters within them.
const maxRecent = 100

// recentPages lists the active pages the viewer may see, newest first by the timestamp at. source is the FROM clause
// providing the pages as p; args are its parameters, starting at $1. The timestamp of each page is passed to set.
func (h *Handler) recentPages(
	ctx context.Context, user *models.User, allowAnon bool,
	source, at string, args []any, set func(ps *models.PageSummary, at time.Time),
) ([]models.PageSummary, error) {
	visWhere, visArgs := pageVisibilitySQL("p", user, allowAnon, len(args)+1)
	parentWhere, _ := pageVisibilitySQL("pa", user, allowAnon, len(args)+1) // same arguments as visWhere
	rows, err := h.DB.Query(ctx, `
		SELECT p.id, p.space_id, s.slug, s.name, s.icon, `+visibleParentSQL(parentWhere)+`, p.slug, p.title,
		       p.visibility, p.sort_order, p.version, p.created_by, p.updated_by,
		       COALESCE(u.display_name, ''), p.created_at, p.updated_at, `+at+`
		FROM `+source+`
		JOIN spaces s ON s.id = p.space_id
		LEFT JOIN users u ON u.id = p.updated_by
		WHERE p.deleted_at IS NULL AND (`+visWhere+`)
		ORDER BY `+at+` DESC
		LIMIT `+strconv.Itoa(maxRecent), slices.Concat(args, visArgs)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.PageSummary{}
	for rows.Next() {
		var ps models.PageSummary
		var t time.Time
		if err := rows.Scan(
			&ps.ID, &ps.SpaceID, &ps.SpaceSlug, &ps.SpaceName, &ps.SpaceIcon, &ps.ParentID,
			&ps.Slug, &ps.Title, &ps.Visibility, &ps.SortOrder, &ps.Version,
			&ps.CreatedBy, &ps.UpdatedBy, &ps.UpdatedByName, &ps.CreatedAt, &ps.UpdatedAt, &t,
		); err != nil {
			return nil, err
		}
		set(&ps, t)
		list = append(list, ps)
	}
	return list, rows.Err()
}

// GetRecent returns the lists of the home page. Guests only get recentlyUpdated; the others are empty for them.
func (h *Handler) GetRecent(w http.ResponseWriter, r *http.Request) {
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

	lists := []struct {
		key, source, at string
		personal        bool
		set             func(ps *models.PageSummary, at time.Time)
	}{
		{
			key: "recentlyUpdated", source: `pages p`, at: `p.updated_at`,
			set: func(*models.PageSummary, time.Time) {},
		},
		{
			key: "recentlyVisited", personal: true, at: `pv.viewed_at`,
			source: `page_views pv JOIN pages p ON p.id = pv.page_id AND pv.user_id = $1`,
			set:    func(ps *models.PageSummary, at time.Time) { ps.ViewedAt = &at },
		},
		{
			key: "recentlyWorkedOn", personal: true, at: `w.worked_at`,
			source: `(
				SELECT page_id, MAX(created_at) AS worked_at FROM page_revisions WHERE created_by = $1 GROUP BY page_id
			) w JOIN pages p ON p.id = w.page_id`,
			set: func(ps *models.PageSummary, at time.Time) { ps.WorkedAt = &at },
		},
		{
			key: "savedForLater", personal: true, at: `pb.created_at`,
			source: `page_bookmarks pb JOIN pages p ON p.id = pb.page_id AND pb.user_id = $1`,
			set:    func(ps *models.PageSummary, at time.Time) { ps.BookmarkedAt = &at },
		},
	}
	out := make(map[string][]models.PageSummary, len(lists))
	for _, l := range lists {
		var args []any
		if l.personal {
			if user == nil {
				out[l.key] = []models.PageSummary{}
				continue
			}
			args = []any{user.ID}
		}
		out[l.key], err = h.recentPages(r.Context(), user, settings.AllowAnonymousRead, l.source, l.at, args, l.set)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load recent pages")
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// BookmarkPage saves a page for later. Bookmarks are personal and only need view access.
func (h *Handler) BookmarkPage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	pageID := r.PathValue("id")
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	canView, _, _, err := h.checkPageAccess(r.Context(), pageID, user, settings.AllowAnonymousRead)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !canView {
		writeError(w, http.StatusForbidden, "you do not have access to this page")
		return
	}
	if _, err := h.DB.Exec(r.Context(), `
		INSERT INTO page_bookmarks (user_id, page_id) VALUES ($1, $2)
		ON CONFLICT (user_id, page_id) DO NOTHING
	`, user.ID, pageID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save page for later")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"bookmarked": true})
}

// UnbookmarkPage works without access to the page, so that nobody is stuck with a bookmark.
func (h *Handler) UnbookmarkPage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	_, err := h.DB.Exec(r.Context(), `DELETE FROM page_bookmarks WHERE user_id = $1 AND page_id = $2`, user.ID, r.PathValue("id"))
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove bookmark")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"bookmarked": false})
}
