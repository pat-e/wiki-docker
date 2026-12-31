package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pat-e/wiki-docker/internal/backup"
	"github.com/pat-e/wiki-docker/internal/collab"
	"github.com/pat-e/wiki-docker/internal/config"
	"github.com/pat-e/wiki-docker/internal/importer"
	"github.com/pat-e/wiki-docker/internal/models"
)

type Handler struct {
	DB          *pgxpool.Pool
	Cfg         config.Config
	Collab      *collab.Hub
	Imports     *importer.Service
	Backups     *backup.Service
	RestoreGate sync.RWMutex
}

func New(pool *pgxpool.Pool, cfg config.Config) *Handler {
	imports := importer.NewService(pool, cfg.DataDir, importer.Options{Slugify: slugify, PageTreeLock: lockPageTree})
	return &Handler{DB: pool, Cfg: cfg, Collab: collab.NewHub(), Imports: imports, Backups: backup.New(pool, cfg.DataDir, lockSetup, lockPageTree)}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// maxJSONBytes caps request bodies; files are uploaded as multipart and have their own limit.
const maxJSONBytes = 10 << 20

func decodeJSON(r *http.Request, dst any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxJSONBytes)).Decode(dst)
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid request body")
}

func (h *Handler) LoadSettings(ctx context.Context) (models.AppSettings, error) {
	s := models.AppSettings{
		SiteTitle:                 "Wiki",
		AllowAnonymousRead:        true,
		DefaultVisibility:         "authenticated",
		PasswordMinLength:         1,
		PasswordRequireSpecial:    false,
		OpenInternalLinksInNewTab: false,
		OpenExternalLinksInNewTab: true,
		TrashRetentionDays:        0,
	}
	rows, err := h.DB.Query(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		switch k {
		case "site_title":
			if v != "" {
				s.SiteTitle = v
			}
		case "allow_anonymous_read":
			s.AllowAnonymousRead = v == "true" || v == "1"
		case "default_visibility":
			if isValidVisibility(v) {
				s.DefaultVisibility = v
			}
		case "password_min_length":
			// Older versions allowed up to 128; clamp rather than falling back to the weaker default.
			if n, err := strconv.Atoi(v); err == nil && n >= 1 {
				s.PasswordMinLength = min(n, maxPasswordBytes)
			}
		case "password_require_special":
			s.PasswordRequireSpecial = v == "true" || v == "1"
		case "open_internal_links_in_new_tab":
			s.OpenInternalLinksInNewTab = v == "true" || v == "1"
		case "open_external_links_in_new_tab":
			s.OpenExternalLinksInNewTab = v == "true" || v == "1"
		case "trash_retention_days":
			// Anything unusable means "keep forever"; it must never cause a page to be purged.
			if n, err := strconv.Atoi(v); err == nil && isValidTrashRetention(n) {
				s.TrashRetentionDays = n
			}
		}
	}
	return s, nil
}

// maxPasswordBytes is the most bcrypt can hash.
const maxPasswordBytes = 72

func validatePassword(password string, minLength int, requireSpecial bool) error {
	minLength = max(1, min(minLength, maxPasswordBytes))
	if password == "" {
		return errors.New("password is required")
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("password must be at most %d bytes (accented characters and emoji count as several)", maxPasswordBytes)
	}
	if utf8.RuneCountInString(password) < minLength {
		return fmt.Errorf("password must be at least %d characters", minLength)
	}
	if requireSpecial {
		hasSpecial := false
		for _, r := range password {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r) {
				hasSpecial = true
				break
			}
		}
		if !hasSpecial {
			return errors.New("password must include at least one special character")
		}
	}
	return nil
}

// maxTrashRetentionDays is ten years; 0 keeps deleted pages forever.
const maxTrashRetentionDays = 3650

func isValidTrashRetention(days int) bool {
	return days >= 0 && days <= maxTrashRetentionDays
}

func isValidVisibility(v string) bool {
	return v == "public" || v == "authenticated" || v == "private"
}

func isValidSortMode(v string) bool {
	return v == "alpha" || v == "manual"
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	// Basic German / European transliteration for clean URLs
	replacer := strings.NewReplacer(
		"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
		"á", "a", "à", "a", "â", "a", "é", "e", "è", "e", "ê", "e",
		"í", "i", "ó", "o", "ú", "u", "ñ", "n",
	)
	s = replacer.Replace(s)
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == ' ' || r == '_' {
			b.WriteRune(r)
		}
	}
	out := nonSlugRe.ReplaceAllString(b.String(), "-")
	out = strings.Trim(out, "-")
	if out == "" {
		return "page"
	}
	if len(out) > 80 {
		out = strings.TrimRight(out[:80], "-")
	}
	return out
}

// querier is what the pool and a transaction have in common. Inside a transaction every query has to go
// through it: taking a second pool connection while holding one can exhaust the pool.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Keys of the PostgreSQL advisory locks.
const (
	lockPageTree int64 = 88421001 // creating, moving, deleting and restoring pages
	lockSetup    int64 = 88421002 // first-run setup
)

// advisoryXactLock blocks until the lock is free; it is released when the transaction ends.
func advisoryXactLock(ctx context.Context, tx pgx.Tx, key int64) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, key)
	return err
}

// uniquePageSlug finds a slug no active page of the space uses. Pages in the recycle bin don't count; they get a
// new slug on restore if theirs was taken meanwhile.
func uniquePageSlug(ctx context.Context, q querier, spaceID, base, excludePageID string) (string, error) {
	candidate := slugify(base)
	for i := 0; i < 50; i++ {
		trySlug := candidate
		if i > 0 {
			trySlug = fmt.Sprintf("%s-%d", candidate, i+1)
		}
		var existingID string
		err := q.QueryRow(ctx,
			`SELECT id FROM pages WHERE space_id = $1 AND slug = $2 AND deleted_at IS NULL`,
			spaceID, trySlug,
		).Scan(&existingID)
		if errors.Is(err, pgx.ErrNoRows) || existingID == excludePageID {
			return trySlug, nil
		}
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%s-%d", candidate, 999), nil
}

func (h *Handler) uniqueSpaceSlug(ctx context.Context, base, excludeID string) (string, error) {
	candidate := slugify(base)
	for i := 0; i < 50; i++ {
		trySlug := candidate
		if i > 0 {
			trySlug = fmt.Sprintf("%s-%d", candidate, i+1)
		}
		var existingID string
		err := h.DB.QueryRow(ctx, `SELECT id FROM spaces WHERE slug = $1`, trySlug).Scan(&existingID)
		if errors.Is(err, pgx.ErrNoRows) || existingID == excludeID {
			return trySlug, nil
		}
		if err != nil {
			return "", err
		}
	}
	return candidate + "-space", nil
}

// pageVisibilitySQL returns a SQL WHERE clause (referencing table alias `alias`)
// plus any arguments to append starting at argStart (1-indexed).
func pageVisibilitySQL(alias string, user *models.User, allowAnonymous bool, argStart int) (string, []any) {
	if user == nil {
		if !allowAnonymous {
			return "FALSE", nil
		}
		return fmt.Sprintf("%s.visibility = 'public'", alias), nil
	}
	if user.IsAdmin() {
		return "TRUE", nil
	}
	clause := fmt.Sprintf(`(
		%s.visibility IN ('public', 'authenticated')
		OR %s.created_by = $%d
		OR EXISTS (SELECT 1 FROM page_permissions pp WHERE pp.page_id = %s.id AND pp.user_id = $%d)
	)`, alias, alias, argStart, alias, argStart)
	return clause, []any{user.ID}
}

// pageEditableSQL is the edit counterpart of pageVisibilitySQL. The clause can evaluate to NULL (pages without
// an owner), so negate it with IS NOT TRUE rather than NOT.
func pageEditableSQL(alias string, user *models.User, argStart int) (string, []any) {
	if user == nil {
		return "FALSE", nil
	}
	if user.IsAdmin() {
		return "TRUE", nil
	}
	clause := fmt.Sprintf(`(
		%s.visibility IN ('public', 'authenticated')
		OR %s.created_by = $%d
		OR EXISTS (SELECT 1 FROM page_permissions pp WHERE pp.page_id = %s.id AND pp.user_id = $%d AND pp.can_edit)
	)`, alias, alias, argStart, alias, argStart)
	return clause, []any{user.ID}
}

func isNotFoundOrInvalidUUID(err error) bool {
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22P02"
}

// checkPageAccess reports pages in the recycle bin as missing (pgx.ErrNoRows).
func (h *Handler) checkPageAccess(ctx context.Context, pageID string, user *models.User, allowAnon bool) (canView, canEdit, canManage bool, err error) {
	return checkPageAccessOn(ctx, h.DB, pageID, user, allowAnon, "")
}

// checkPageAccessOn is checkPageAccess inside a transaction. With rowLock ("FOR SHARE" or "FOR UPDATE") the
// page's access settings can't change until the transaction ends.
func checkPageAccessOn(ctx context.Context, q querier, pageID string, user *models.User, allowAnon bool, rowLock string) (canView, canEdit, canManage bool, err error) {
	var vis string
	var createdBy *string
	err = q.QueryRow(ctx, `SELECT visibility, created_by FROM pages WHERE id = $1 AND deleted_at IS NULL `+rowLock, pageID).Scan(&vis, &createdBy)
	if err != nil {
		return false, false, false, err
	}

	if user == nil {
		if allowAnon && vis == "public" {
			return true, false, false, nil
		}
		return false, false, false, nil
	}

	if user.IsAdmin() {
		return true, true, true, nil
	}

	isOwner := createdBy != nil && *createdBy == user.ID
	canManageOwned := isOwner || createdBy == nil
	switch vis {
	case "public", "authenticated":
		return true, true, canManageOwned, nil
	case "private":
		if isOwner {
			return true, true, true, nil
		}
		var permCanEdit bool
		err = q.QueryRow(ctx,
			`SELECT can_edit FROM page_permissions WHERE page_id = $1 AND user_id = $2`,
			pageID, user.ID,
		).Scan(&permCanEdit)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, false, false, nil
		}
		if err != nil {
			return false, false, false, err
		}
		return true, permCanEdit, false, nil
	default:
		return false, false, false, nil
	}
}
