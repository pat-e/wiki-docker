package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

// Deleting a page always takes its subpages along, and a page can't be created, moved or restored below a deleted
// one. Everything below a page in the recycle bin therefore is in the recycle bin as well.

// trashedPage is one deleted page, before groupTrash combines them into items.
type trashedPage struct {
	models.TrashItem
	parentID *string
	editable bool
}

// loadTrash returns every deleted page, most recently deleted first.
func loadTrash(ctx context.Context, q querier, user *models.User) ([]trashedPage, error) {
	editable, args := pageEditableSQL("p", user, 1)
	rows, err := q.Query(ctx, `
		SELECT p.id, p.space_id, s.name, s.icon, p.title, p.deleted_at, COALESCE(u.display_name, ''),
		       p.parent_id, (`+editable+`) IS TRUE
		FROM pages p
		JOIN spaces s ON s.id = p.space_id
		LEFT JOIN users u ON u.id = p.deleted_by
		WHERE p.deleted_at IS NOT NULL
		ORDER BY p.deleted_at DESC, lower(p.title), p.id
	`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (trashedPage, error) {
		var p trashedPage
		err := row.Scan(
			&p.ID, &p.SpaceID, &p.SpaceName, &p.SpaceIcon, &p.Title, &p.DeletedAt, &p.DeletedByName,
			&p.parentID, &p.editable,
		)
		return p, err
	})
}

// groupTrash returns what the recycle bin lists, and the IDs of all pages the user may restore or purge. A page is
// manageable when the user can edit it and everything below it. Subpages are folded into the page they were deleted
// with; one that was deleted earlier than its parent, or whose parent isn't manageable, is listed by itself.
func groupTrash(pages []trashedPage) (items []models.TrashItem, manageable []string) {
	byID := make(map[string]*trashedPage, len(pages))
	children := map[string][]string{}
	for i := range pages {
		p := &pages[i]
		byID[p.ID] = p
		if p.parentID != nil {
			children[*p.parentID] = append(children[*p.parentID], p.ID)
		}
	}

	type subtree struct {
		manageable bool
		below      int
	}
	seen := make(map[string]subtree, len(pages))
	var visit func(id string) subtree
	visit = func(id string) subtree {
		if s, ok := seen[id]; ok {
			return s
		}
		seen[id] = subtree{} // ends the recursion should the tree ever contain a cycle
		s := subtree{manageable: byID[id].editable}
		for _, child := range children[id] {
			c := visit(child)
			s.manageable = s.manageable && c.manageable
			s.below += 1 + c.below
		}
		seen[id] = s
		return s
	}

	items = []models.TrashItem{}
	manageable = []string{}
	for i := range pages {
		p := &pages[i]
		s := visit(p.ID)
		if !s.manageable {
			continue
		}
		manageable = append(manageable, p.ID)

		item := p.TrashItem
		item.ChildCount = s.below
		if p.parentID != nil {
			if parent, ok := byID[*p.parentID]; ok && visit(parent.ID).manageable {
				if parent.DeletedAt.Equal(p.DeletedAt) {
					continue
				}
				item.ParentTitle = parent.Title
			}
		}
		items = append(items, item)
	}
	return items, manageable
}

// trashExpiry is when a deleted page gets purged, or nil when it is kept forever.
func trashExpiry(deletedAt time.Time, retentionDays int) *time.Time {
	if retentionDays <= 0 {
		return nil
	}
	at := deletedAt.UTC().AddDate(0, 0, retentionDays)
	return &at
}

// detachForeignTrash prepares moving a page to the recycle bin whose subpages include deletedIDs, which are there
// already. Those the user may not edit are taken out from under it. Otherwise the user could no longer restore or
// purge their own page, because of pages they can't even see.
func detachForeignTrash(ctx context.Context, tx pgx.Tx, deletedIDs []string, user *models.User) error {
	if len(deletedIDs) == 0 {
		return nil
	}
	pageEditable, args := pageEditableSQL("p", user, 2)
	parentEditable, _ := pageEditableSQL("parent", user, 2) // same arguments
	_, err := tx.Exec(ctx, `
		UPDATE pages p SET parent_id = NULL
		FROM pages parent
		WHERE p.id = ANY($1) AND parent.id = p.parent_id
		  AND (`+pageEditable+`) IS NOT TRUE AND (`+parentEditable+`) IS TRUE
	`, append([]any{deletedIDs}, args...)...)
	return err
}

// purgePages deletes pages for good and returns the names of their files, for removeUploadedFiles once the
// transaction has committed.
func purgePages(ctx context.Context, tx pgx.Tx, ids []string) (files []string, err error) {
	// The foreign key cascades to subpages. Nothing that wasn't asked for may go down with them.
	if _, err := tx.Exec(ctx, `UPDATE pages SET parent_id = NULL WHERE parent_id = ANY($1) AND NOT (id = ANY($1))`, ids); err != nil {
		return nil, err
	}
	files, err = deleteAttachmentRows(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM pages WHERE id = ANY($1)`, ids)
	return files, err
}

func (h *Handler) ListTrash(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	pages, err := loadTrash(r.Context(), h.DB, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load recycle bin")
		return
	}
	items, _ := groupTrash(pages)
	for i := range items {
		items[i].ExpiresAt = trashExpiry(items[i].DeletedAt, settings.TrashRetentionDays)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":         items,
		"retentionDays": settings.TrashRetentionDays,
	})
}

// beginTrashChange starts a transaction holding the structure lock. On failure it answers the request and returns
// nil.
func (h *Handler) beginTrashChange(w http.ResponseWriter, r *http.Request) pgx.Tx {
	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return nil
	}
	if err := advisoryXactLock(r.Context(), tx, lockPageTree); err != nil {
		_ = tx.Rollback(r.Context())
		writeError(w, http.StatusInternalServerError, "database error")
		return nil
	}
	return tx
}

// lockTrashedSubtree loads a deleted page with everything below it and checks that the user may edit all of it. On
// failure it answers the request and returns a nil root.
func lockTrashedSubtree(w http.ResponseWriter, r *http.Request, tx pgx.Tx, user *models.User, action string) (pages []subtreePage, root *subtreePage) {
	pages, root, err := lockSubtree(r.Context(), tx, r.PathValue("id"))
	if isNotFoundOrInvalidUUID(err) || (err == nil && (root == nil || !root.deleted)) {
		writeError(w, http.StatusNotFound, "page not found in the recycle bin")
		return nil, nil
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return nil, nil
	}
	allowed, err := canEditAll(r.Context(), tx, subtreeIDs(pages), user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return nil, nil
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "you do not have permission to "+action+" this page or one of its subpages")
		return nil, nil
	}
	return pages, root
}

// RestoreTrashedPage brings a page back with all its deleted subpages. It returns to where it was, or to the top of
// its space when its parent is gone.
func (h *Handler) RestoreTrashedPage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	tx := h.beginTrashChange(w, r)
	if tx == nil {
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	pages, root := lockTrashedSubtree(w, r, tx, user, "restore")
	if root == nil {
		return
	}

	if _, err := tx.Exec(r.Context(), `
		UPDATE pages p SET parent_id = NULL
		WHERE p.id = $1 AND NOT EXISTS (
			SELECT 1 FROM pages parent
			WHERE parent.id = p.parent_id AND parent.space_id = p.space_id AND parent.deleted_at IS NULL
		)
	`, root.id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to restore page")
		return
	}

	slugs, err := activeSlugs(r.Context(), tx, root.spaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check slugs")
		return
	}
	restore := func(p subtreePage) error {
		_, err := tx.Exec(r.Context(),
			`UPDATE pages SET deleted_at = NULL, deleted_by = NULL, slug = $2 WHERE id = $1`, p.id, slugs.take(p.slug))
		return err
	}
	err = restore(*root) // first, so that it has the best chance to keep its address
	for _, p := range pages {
		if err == nil && p.id != root.id {
			err = restore(p)
		}
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to restore page")
		return
	}

	var ps models.PageSummary
	if err := tx.QueryRow(r.Context(), `
		SELECT p.id, p.space_id, s.slug, s.name, s.icon, p.parent_id, p.slug, p.title, p.visibility, p.sort_order,
		       p.version, p.created_by, p.updated_by, p.created_at, p.updated_at
		FROM pages p
		JOIN spaces s ON s.id = p.space_id
		WHERE p.id = $1
	`, root.id).Scan(
		&ps.ID, &ps.SpaceID, &ps.SpaceSlug, &ps.SpaceName, &ps.SpaceIcon, &ps.ParentID, &ps.Slug, &ps.Title, &ps.Visibility, &ps.SortOrder,
		&ps.Version, &ps.CreatedBy, &ps.UpdatedBy, &ps.CreatedAt, &ps.UpdatedAt,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load restored page")
		return
	}
	ps.HasChildren = len(pages) > 1

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to restore page")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"page": ps, "restored": len(pages)})
}

// DeleteTrashedPage permanently deletes a page in the recycle bin with everything below it.
func (h *Handler) DeleteTrashedPage(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	tx := h.beginTrashChange(w, r)
	if tx == nil {
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	pages, root := lockTrashedSubtree(w, r, tx, user, "delete")
	if root == nil {
		return
	}
	h.commitPurge(w, r, tx, subtreeIDs(pages))
}

// EmptyTrash permanently deletes every page in the recycle bin that the user may manage.
func (h *Handler) EmptyTrash(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	tx := h.beginTrashChange(w, r)
	if tx == nil {
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	pages, err := loadTrash(r.Context(), tx, user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load recycle bin")
		return
	}
	_, ids := groupTrash(pages)
	h.commitPurge(w, r, tx, ids)
}

// commitPurge deletes the pages, commits and answers the request.
func (h *Handler) commitPurge(w http.ResponseWriter, r *http.Request, tx pgx.Tx, ids []string) {
	files, err := purgePages(r.Context(), tx, ids)
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete permanently")
		return
	}
	// Only now that the rows are gone for good.
	h.removeUploadedFiles(files)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": len(ids)})
}

// PurgeExpiredTrash permanently deletes the pages that were in the recycle bin for longer than the configured
// retention, and returns how many. It does nothing when deleted pages are kept forever.
func (h *Handler) PurgeExpiredTrash(ctx context.Context) (int, error) {
	settings, err := h.LoadSettings(ctx)
	if err != nil || settings.TrashRetentionDays <= 0 {
		return 0, err
	}

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := advisoryXactLock(ctx, tx, lockPageTree); err != nil {
		return 0, err
	}

	rows, err := tx.Query(ctx, `SELECT id FROM pages WHERE deleted_at < NOW() - make_interval(days => $1)`, settings.TrashRetentionDays)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	files, err := purgePages(ctx, tx, ids)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	h.removeUploadedFiles(files)
	return len(ids), nil
}
