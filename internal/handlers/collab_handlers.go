package handlers

import (
	"context"
	"net/http"

	"github.com/coder/websocket"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/collab"
)

// CollabSocket joins the live editing session of a page. Everything is checked before the upgrade, so that
// failures are ordinary HTTP errors.
func (h *Handler) CollabSocket(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	pageID := r.PathValue("id")
	canView, canEdit, _, err := h.checkPageAccess(r.Context(), pageID, user, false)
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
	if !collab.SameOrigin(r, h.Cfg.AppURL, h.Cfg.TrustedProxies) {
		writeError(w, http.StatusForbidden, "cross-origin connection refused")
		return
	}
	// Postgres accepts several spellings of a UUID; the room needs exactly one.
	if err := h.DB.QueryRow(r.Context(), `SELECT id FROM pages WHERE id = $1 AND deleted_at IS NULL`, pageID).Scan(&pageID); err != nil {
		writeError(w, http.StatusNotFound, "page not found")
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // SameOrigin above also understands reverse proxies
	})
	if err != nil {
		return // Accept has already answered the request
	}

	// Sessions expire, accounts are removed and pages become private while people are connected.
	var guard reauthGuard
	authorize := func(ctx context.Context) bool {
		current, err := auth.UserFromRequest(ctx, h.DB, r)
		if err != nil {
			return guard.tolerate()
		}
		if current == nil {
			return false
		}
		canView, canEdit, _, err := h.checkPageAccess(ctx, pageID, current, false)
		if isNotFoundOrInvalidUUID(err) {
			return false
		}
		if err != nil {
			return guard.tolerate()
		}
		guard.reset()
		return canView && canEdit
	}

	name := user.DisplayName
	if name == "" {
		name = user.Username
	}
	h.Collab.Serve(r.Context(), conn, pageID, collab.User{ID: user.ID, Name: name}, authorize)
}

// maxReauthErrors is how many access checks in a row may fail on the database before a client is disconnected.
const maxReauthErrors = 3

// reauthGuard rides out a database hiccup without trusting a connection forever. It isn't safe for concurrent
// use; each connection has its own.
type reauthGuard struct{ errors int }

// tolerate records a failed check and reports whether the client may stay.
func (g *reauthGuard) tolerate() bool {
	g.errors++
	return g.errors < maxReauthErrors
}

func (g *reauthGuard) reset() { g.errors = 0 }
