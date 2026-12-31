package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func (h *Handler) AuthStatus(w http.ResponseWriter, r *http.Request) {
	var userCount int
	if err := h.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check setup state")
		return
	}
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	user := auth.UserFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"needsSetup": userCount == 0,
		"user":       user,
		"settings":   settings,
	})
}

func (h *Handler) AuthSetup(w http.ResponseWriter, r *http.Request) {
	var userCount int
	if err := h.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if userCount > 0 {
		writeError(w, http.StatusConflict, "setup already completed")
		return
	}

	var req struct {
		Username    string `json:"username"`
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		SiteTitle   string `json:"siteTitle"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	settings, _ := h.LoadSettings(r.Context())
	if req.Username == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	if err := validatePassword(req.Password, settings.PasswordMinLength, settings.PasswordRequireSpecial); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// The count above is only a shortcut: concurrent setups are serialised here and checked again.
	if err := advisoryXactLock(r.Context(), tx, lockSetup); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if userCount > 0 {
		writeError(w, http.StatusConflict, "setup already completed")
		return
	}

	var u models.User
	err = tx.QueryRow(r.Context(), `
		INSERT INTO users (username, email, display_name, password_hash, role)
		VALUES ($1, $2, $3, $4, 'admin')
		RETURNING id, username, email, display_name, role, created_at, updated_at
	`, req.Username, req.Email, req.DisplayName, hash).Scan(
		&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Role, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create admin user")
		return
	}

	if title := strings.TrimSpace(req.SiteTitle); title != "" {
		if _, err := tx.Exec(r.Context(),
			`INSERT INTO app_settings (key, value, updated_at) VALUES ('site_title', $1, NOW())
			 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`,
			title,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save site title")
			return
		}
	}

	// Create a default starter space + welcome page so the wiki feels immediately welcoming
	var spaceID string
	err = tx.QueryRow(r.Context(), `
		INSERT INTO spaces (slug, name, description, icon, sort_mode, created_by)
		VALUES ('general', 'General', 'Your personal knowledge base', '📘', 'alpha', $1)
		ON CONFLICT (slug) DO NOTHING
		RETURNING id
	`, u.ID).Scan(&spaceID)
	// ErrNoRows means a "general" space is already there, which leaves nothing to seed.
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "failed to create default space")
		return
	}
	if err == nil {
		welcomeJSON := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Welcome to your self-hosted wiki! Start typing, or use "},{"type":"text","marks":[{"type":"code"}],"text":"/"},{"type":"text","text":" or "},{"type":"text","marks":[{"type":"code"}],"text":"{"},{"type":"text","text":" to insert code blocks, callouts, tables, images, or a live subpages list."}]},{"type":"callout","attrs":{"variant":"info"},"content":[{"type":"paragraph","content":[{"type":"text","text":"Tip: Paste screenshots directly from your clipboard, drag and drop pages in the sidebar, and set per-page visibility (Public, Members, or Private) from the page header."}]}]},{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Subpages"}]},{"type":"childrenBlock","attrs":{"depth":1}}]}`
		welcomeHTML := `<p>Welcome to your self-hosted wiki! Start typing, or use <code>/</code> or <code>{</code> to insert code blocks, callouts, tables, images, or a live subpages list.</p><div data-type="callout" data-variant="info"><p>Tip: Paste screenshots directly from your clipboard, drag and drop pages in the sidebar, and set per-page visibility (Public, Members, or Private) from the page header.</p></div><h2>Subpages</h2><div data-type="children-block" data-depth="1"></div>`
		welcomeText := "Welcome to your self-hosted wiki! Start typing, or use / or { to insert code blocks, callouts, tables, images, or a live subpages list. Tip: Paste screenshots directly from your clipboard, drag and drop pages in the sidebar, and set per-page visibility (Public, Members, or Private) from the page header. Subpages"
		var pageID string
		err = tx.QueryRow(r.Context(), `
			INSERT INTO pages (space_id, slug, title, content_json, content_html, content_text, visibility, created_by, updated_by)
			VALUES ($1, 'welcome', 'Welcome', $2::jsonb, $3, $4, 'authenticated', $5, $5)
			RETURNING id
		`, spaceID, welcomeJSON, welcomeHTML, welcomeText, u.ID).Scan(&pageID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create welcome page")
			return
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO page_revisions (page_id, version, title, content_json, content_html, content_text, change_note, created_by)
			VALUES ($1, 1, 'Welcome', $2::jsonb, $3, $4, 'Initial welcome page', $5)
		`, pageID, welcomeJSON, welcomeHTML, welcomeText, u.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to record welcome page")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to complete setup")
		return
	}

	token, exp, err := auth.CreateSession(r.Context(), h.DB, u.ID, h.Cfg.SessionDays)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	auth.SetSessionCookie(w, r, h.Cfg, token, exp)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (h *Handler) AuthLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"` // email or username
		Password   string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	id := strings.ToLower(strings.TrimSpace(req.Identifier))
	if id == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username/email and password are required")
		return
	}

	var u models.User
	var passHash string
	err := h.DB.QueryRow(r.Context(), `
		SELECT id, username, email, display_name, role, password_hash, created_at, updated_at
		FROM users
		WHERE lower(username) = $1 OR (email <> '' AND lower(email) = $1)
	`, id).Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Role, &passHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) || !auth.VerifyPassword(passHash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}

	token, exp, err := auth.CreateSession(r.Context(), h.DB, u.ID, h.Cfg.SessionDays)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	auth.SetSessionCookie(w, r, h.Cfg, token, exp)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (h *Handler) AuthLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		_ = auth.DeleteSession(r.Context(), h.DB, c.Value)
	}
	auth.ClearSessionCookie(w, r, h.Cfg)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var req struct {
		DisplayName     *string `json:"displayName"`
		Email           *string `json:"email"`
		CurrentPassword string  `json:"currentPassword"`
		NewPassword     string  `json:"newPassword"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var newHash string
	if req.NewPassword != "" {
		settings, _ := h.LoadSettings(r.Context())
		if err := validatePassword(req.NewPassword, settings.PasswordMinLength, settings.PasswordRequireSpecial); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		var passHash string
		if err := h.DB.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id = $1`, user.ID).Scan(&passHash); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if !auth.VerifyPassword(passHash, req.CurrentPassword) {
			writeError(w, http.StatusBadRequest, "current password is incorrect")
			return
		}
		var err error
		newHash, err = auth.HashPassword(req.NewPassword)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}
	}

	displayName := user.DisplayName
	if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) != "" {
		displayName = strings.TrimSpace(*req.DisplayName)
	}
	email := user.Email
	if req.Email != nil {
		email = strings.ToLower(strings.TrimSpace(*req.Email))
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if newHash != "" {
		if err := setPassword(r.Context(), tx, user.ID, newHash, currentTokenHash(r)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update password")
			return
		}
	}

	var updated models.User
	err = tx.QueryRow(r.Context(), `
		UPDATE users SET display_name = $1, email = $2, updated_at = NOW()
		WHERE id = $3
		RETURNING id, username, email, display_name, role, created_at, updated_at
	`, displayName, email, user.ID).Scan(
		&updated.ID, &updated.Username, &updated.Email, &updated.DisplayName, &updated.Role, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusConflict, "email already in use or update failed")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": updated})
}

func currentTokenHash(r *http.Request) string {
	c, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		return ""
	}
	return auth.HashToken(c.Value)
}

// setPassword stores a new password and signs the user out everywhere except the session keepTokenHash.
func setPassword(ctx context.Context, tx pgx.Tx, userID, passwordHash, keepTokenHash string) error {
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`, passwordHash, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, userID, keepTokenHash)
	return err
}

// ListUsers returns all users (accessible to any authenticated user so they can pick accounts for Private pages).
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	rows, err := h.DB.Query(r.Context(), `
		SELECT id, username, email, display_name, role, created_at, updated_at
		FROM users
		ORDER BY lower(display_name), lower(username)
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	defer rows.Close()

	users := []models.User{}
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Role, &u.CreatedAt, &u.UpdatedAt); err != nil {
			continue
		}
		// Non-admins only need display info for sharing picker; hide email if not admin and not self
		if !user.IsAdmin() && u.ID != user.ID {
			u.Email = ""
		}
		users = append(users, u)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if !user.IsAdmin() {
		writeError(w, http.StatusForbidden, "admin access required")
		return
	}

	var req struct {
		Username    string `json:"username"`
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		Role        string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.DisplayName = strings.TrimSpace(req.DisplayName)
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}
	if req.Role != "admin" {
		req.Role = "editor"
	}
	settings, _ := h.LoadSettings(r.Context())
	if req.Username == "" {
		writeError(w, http.StatusBadRequest, "username is required")
		return
	}
	if err := validatePassword(req.Password, settings.PasswordMinLength, settings.PasswordRequireSpecial); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	var created models.User
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO users (username, email, display_name, password_hash, role)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, username, email, display_name, role, created_at, updated_at
	`, req.Username, req.Email, req.DisplayName, hash, req.Role).Scan(
		&created.ID, &created.Username, &created.Email, &created.DisplayName, &created.Role, &created.CreatedAt, &created.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusConflict, "username or email already exists")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": created})
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	actor := auth.UserFromContext(r.Context())
	if !actor.IsAdmin() {
		writeError(w, http.StatusForbidden, "admin access required")
		return
	}
	targetID := r.PathValue("id")

	var req struct {
		DisplayName *string `json:"displayName"`
		Email       *string `json:"email"`
		Role        *string `json:"role"`
		Password    *string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var cur models.User
	err := h.DB.QueryRow(r.Context(),
		`SELECT id, username, email, display_name, role, created_at, updated_at FROM users WHERE id = $1`,
		targetID,
	).Scan(&cur.ID, &cur.Username, &cur.Email, &cur.DisplayName, &cur.Role, &cur.CreatedAt, &cur.UpdatedAt)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	if req.DisplayName != nil && strings.TrimSpace(*req.DisplayName) != "" {
		cur.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.Email != nil {
		cur.Email = strings.ToLower(strings.TrimSpace(*req.Email))
	}
	if req.Role != nil && (*req.Role == "admin" || *req.Role == "editor") {
		if cur.ID == actor.ID && *req.Role != "admin" {
			writeError(w, http.StatusBadRequest, "cannot remove your own admin role")
			return
		}
		cur.Role = *req.Role
	}

	var newHash string
	if req.Password != nil && *req.Password != "" {
		settings, _ := h.LoadSettings(r.Context())
		if err := validatePassword(*req.Password, settings.PasswordMinLength, settings.PasswordRequireSpecial); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		newHash, err = auth.HashPassword(*req.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	if newHash != "" {
		// Admins who change their own password here stay signed in.
		keep := ""
		if cur.ID == actor.ID {
			keep = currentTokenHash(r)
		}
		if err := setPassword(r.Context(), tx, cur.ID, newHash, keep); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to update password")
			return
		}
	}

	err = tx.QueryRow(r.Context(), `
		UPDATE users SET display_name = $1, email = $2, role = $3, updated_at = NOW()
		WHERE id = $4
		RETURNING id, username, email, display_name, role, created_at, updated_at
	`, cur.DisplayName, cur.Email, cur.Role, targetID).Scan(
		&cur.ID, &cur.Username, &cur.Email, &cur.DisplayName, &cur.Role, &cur.CreatedAt, &cur.UpdatedAt,
	)
	if err != nil {
		writeError(w, http.StatusConflict, "failed to update user")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": cur})
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	actor := auth.UserFromContext(r.Context())
	if !actor.IsAdmin() {
		writeError(w, http.StatusForbidden, "admin access required")
		return
	}
	targetID := r.PathValue("id")
	if strings.EqualFold(targetID, actor.ID) {
		writeError(w, http.StatusBadRequest, "cannot delete your own account")
		return
	}
	ctx := r.Context()
	var pinned string
	err := pgx.BeginFunc(ctx, h.DB, func(tx pgx.Tx) error {
		// Lock in the same order as an upload and keep the filename before the cascade.
		if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", targetID).Scan(new(string)); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT storage_name FROM user_pinned_images WHERE user_id = $1", targetID).Scan(&pinned)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM users WHERE id = $1", targetID)
		return err
	})
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	h.removeUploadedFiles([]string{pinned})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
