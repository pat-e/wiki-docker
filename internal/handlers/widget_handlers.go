package handlers

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func Widget(next func(http.ResponseWriter, *http.Request, *models.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-cache")
		user := auth.UserFromContext(r.Context())
		if user == nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r, user)
	}
}

func (h *Handler) WidgetActivity(w http.ResponseWriter, r *http.Request, user *models.User) {
	query := r.URL.Query()
	year, scope := query.Get("year"), query.Get("scope")
	if year == "" {
		year = "rolling"
	}
	var selectedYear *int
	if year != "rolling" {
		n, err := strconv.Atoi(year)
		if err != nil || len(year) != 4 || year[0] == '+' || n < 1 {
			writeError(w, http.StatusBadRequest, "expected rolling or a four-digit year")
			return
		}
		selectedYear = &n
	}
	if scope == "" {
		scope = "all"
	}
	if scope != "all" && scope != "mine" {
		writeError(w, http.StatusBadRequest, "expected all or mine")
		return
	}
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	where, visArgs := pageVisibilitySQL("p", user, settings.AllowAnonymousRead, 2)
	args := append([]any{selectedYear}, visArgs...)
	if scope == "mine" {
		where += fmt.Sprintf(" AND r.created_by = $%d", len(args)+1)
		args = append(args, user.ID)
	}

	// Use the database calendar for both day boundaries and today's date. Only
	// visible edits contribute to the year picker, even outside the window.
	var days, recent json.RawMessage
	var years []int
	var today string
	var total int
	err = h.DB.QueryRow(r.Context(), `
		WITH edits AS (
			SELECT r.created_at::date AS day, r.created_at, r.page_id
			FROM page_revisions r
			JOIN pages p ON p.id = r.page_id JOIN spaces s ON s.id = p.space_id
			WHERE p.deleted_at IS NULL AND `+where+`
		), daily AS (
			SELECT day AS date, count(*) AS count FROM edits
			WHERE day BETWEEN COALESCE(make_date($1, 1, 1), CURRENT_DATE - 364)
			              AND COALESCE(make_date($1, 12, 31), CURRENT_DATE)
			GROUP BY day
		), latest AS (
			SELECT date, count, (
				SELECT json_agg(json_build_object(
					'id', p.id, 'spaceSlug', s.slug, 'slug', p.slug, 'title', p.title
				) ORDER BY last_edit DESC, p.id)
				FROM (
					SELECT page_id, max(created_at) AS last_edit FROM edits
					WHERE day = d.date GROUP BY page_id
					ORDER BY last_edit DESC, page_id LIMIT 5
				) e
				JOIN pages p ON p.id = e.page_id JOIN spaces s ON s.id = p.space_id
			) AS pages
			FROM (SELECT * FROM daily ORDER BY date DESC LIMIT 5) d
		)
		SELECT CURRENT_DATE::text,
		       ARRAY(SELECT DISTINCT EXTRACT(year FROM day)::int FROM edits ORDER BY 1 DESC),
		       COALESCE(sum(count), 0)::bigint, COALESCE(json_agg(daily ORDER BY date), '[]'),
		       (SELECT COALESCE(json_agg(latest ORDER BY date DESC), '[]') FROM latest)
		FROM daily`, args...).Scan(&today, &years, &total, &days, &recent)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load activity")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"year": year, "scope": scope, "today": today, "total": total, "years": years, "days": days, "recent": recent,
	})
}

type scratchpad struct {
	Content   string     `json:"content"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

func (h *Handler) GetScratchpad(w http.ResponseWriter, r *http.Request, user *models.User) {
	var pad scratchpad
	err := h.DB.QueryRow(r.Context(), `SELECT content, updated_at FROM user_scratchpads WHERE user_id = $1`, user.ID).Scan(&pad.Content, &pad.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "failed to load scratchpad")
		return
	}
	writeJSON(w, http.StatusOK, pad)
}

func (h *Handler) PutScratchpad(w http.ResponseWriter, r *http.Request, user *models.User) {
	var req struct {
		Content *string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Content == nil {
		writeError(w, http.StatusBadRequest, "content is required")
		return
	}
	if len(*req.Content) > 200<<10 {
		writeError(w, http.StatusRequestEntityTooLarge, "scratchpad exceeds 200 KiB")
		return
	}
	pad := scratchpad{Content: *req.Content}
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO user_scratchpads (user_id, content) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET content = EXCLUDED.content, updated_at = NOW()
		RETURNING updated_at`, user.ID, pad.Content).Scan(&pad.UpdatedAt)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save scratchpad")
		return
	}
	writeJSON(w, http.StatusOK, pad)
}

type pinnedImage struct {
	Filename  string    `json:"filename"`
	MimeType  string    `json:"mimeType"`
	SizeBytes int64     `json:"sizeBytes"`
	Caption   string    `json:"caption"`
	UpdatedAt time.Time `json:"updatedAt"`
	URL       string    `json:"url"`
}

func writePinnedImage(w http.ResponseWriter, status int, img *pinnedImage) {
	if img != nil {
		img.URL = fmt.Sprintf("/api/widgets/pinned-image/file?v=%d", img.UpdatedAt.UnixNano())
	}
	writeJSON(w, status, map[string]any{"image": img})
}

func (h *Handler) GetPinnedImage(w http.ResponseWriter, r *http.Request, user *models.User) {
	var img pinnedImage
	err := h.DB.QueryRow(r.Context(), `
		SELECT filename, mime_type, size_bytes, caption, updated_at FROM user_pinned_images WHERE user_id = $1
	`, user.ID).Scan(&img.Filename, &img.MimeType, &img.SizeBytes, &img.Caption, &img.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		writePinnedImage(w, http.StatusOK, nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load pinned image")
		return
	}
	writePinnedImage(w, http.StatusOK, &img)
}

func (h *Handler) UpdatePinnedImage(w http.ResponseWriter, r *http.Request, user *models.User) {
	var req struct {
		Caption *string `json:"caption"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Caption == nil || utf8.RuneCountInString(*req.Caption) > 300 {
		writeError(w, http.StatusBadRequest, "expected a caption of up to 300 characters")
		return
	}
	var img pinnedImage
	err := h.DB.QueryRow(r.Context(), `
		UPDATE user_pinned_images SET caption = $2, updated_at = NOW() WHERE user_id = $1
		RETURNING filename, mime_type, size_bytes, caption, updated_at
	`, user.ID, *req.Caption).Scan(&img.Filename, &img.MimeType, &img.SizeBytes, &img.Caption, &img.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "no pinned image")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save caption")
		return
	}
	writePinnedImage(w, http.StatusOK, &img)
}

var pinnedExtensions = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/avif": ".avif",
}

func pinnedMIME(head []byte) string {
	detected := http.DetectContentType(head)
	// DetectContentType doesn't recognize AVIF. Check the ISO BMFF file type
	// box for an AVIF major or compatible brand, skipping the minor version.
	if len(head) >= 16 && string(head[4:8]) == "ftyp" {
		size := int(binary.BigEndian.Uint32(head))
		if size >= 16 && size <= len(head) && size%4 == 0 {
			for i := 8; i < size; i += 4 {
				if i != 12 && (string(head[i:i+4]) == "avif" || string(head[i:i+4]) == "avis") {
					return "image/avif"
				}
			}
		}
	}
	return detected
}

func (h *Handler) UploadPinnedImage(w http.ResponseWriter, r *http.Request, user *models.User) {
	r.Body = http.MaxBytesReader(w, r.Body, h.Cfg.MaxUploadBytes)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "file exceeds maximum upload size")
		} else {
			writeError(w, http.StatusBadRequest, "invalid image upload")
		}
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer file.Close()
	img := pinnedImage{Filename: filepath.Base(header.Filename), Caption: r.PostFormValue("caption")}
	if utf8.RuneCountInString(img.Caption) > 300 {
		writeError(w, http.StatusBadRequest, "caption exceeds 300 characters")
		return
	}
	head, err := io.ReadAll(io.LimitReader(file, 512))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read image")
		return
	}
	img.MimeType = pinnedMIME(head)
	ext := pinnedExtensions[img.MimeType]
	if ext == "" {
		writeError(w, http.StatusBadRequest, "choose a PNG, JPEG, GIF, WebP or AVIF image")
		return
	}

	var token [16]byte
	rand.Read(token[:])
	name := hex.EncodeToString(token[:]) + ext
	if err := os.MkdirAll(h.uploadsDir(), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare uploads directory")
		return
	}
	path := filepath.Join(h.uploadsDir(), name)
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store image")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(path)
		}
	}()
	_, err = file.Seek(0, io.SeekStart)
	if err == nil {
		img.SizeBytes, err = io.Copy(dst, file)
	}
	if closeErr := dst.Close(); err != nil || closeErr != nil {
		writeError(w, http.StatusInternalServerError, "failed to write image")
		return
	}

	ctx := r.Context()
	var old string
	err = pgx.BeginFunc(ctx, h.DB, func(tx pgx.Tx) error {
		// Serialize even the first two uploads, when no image row exists yet.
		if _, err := tx.Exec(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", user.ID); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT storage_name FROM user_pinned_images WHERE user_id = $1 FOR UPDATE", user.ID).Scan(&old)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO user_pinned_images (user_id, filename, mime_type, size_bytes, storage_name, caption)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (user_id) DO UPDATE SET filename = EXCLUDED.filename, mime_type = EXCLUDED.mime_type,
				size_bytes = EXCLUDED.size_bytes, storage_name = EXCLUDED.storage_name, caption = EXCLUDED.caption, updated_at = NOW()
			RETURNING updated_at`, user.ID, img.Filename, img.MimeType, img.SizeBytes, name, img.Caption).Scan(&img.UpdatedAt)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to pin image")
		return
	}
	committed = true
	h.removeUploadedFiles([]string{old})
	writePinnedImage(w, http.StatusCreated, &img)
}

func (h *Handler) ServePinnedImage(w http.ResponseWriter, r *http.Request, user *models.User) {
	var name, mimeType string
	err := h.DB.QueryRow(r.Context(), `
		SELECT storage_name, mime_type FROM user_pinned_images WHERE user_id = $1
	`, user.ID).Scan(&name, &mimeType)
	if err != nil || pinnedExtensions[mimeType] == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(h.uploadsDir(), filepath.Base(name)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("ETag", strconv.Quote(name))
	http.ServeContent(w, r, name, time.Time{}, f)
}

func (h *Handler) DeletePinnedImage(w http.ResponseWriter, r *http.Request, user *models.User) {
	var name string
	// Scan waits for the single DELETE statement's implicit transaction to commit.
	err := h.DB.QueryRow(r.Context(), "DELETE FROM user_pinned_images WHERE user_id = $1 RETURNING storage_name", user.ID).Scan(&name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, "failed to remove pinned image")
		return
	}
	h.removeUploadedFiles([]string{name})
	writePinnedImage(w, http.StatusOK, nil)
}
