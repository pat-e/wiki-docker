package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/models"
)

func attachmentURL(id, filename string) string {
	return "/api/attachments/" + id + "/" + url.PathEscape(filename)
}

func (h *Handler) uploadsDir() string {
	return filepath.Join(h.Cfg.DataDir, "uploads")
}

func (h *Handler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.Cfg.MaxUploadBytes)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "file exceeds maximum upload size")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing 'file' field")
		return
	}
	defer file.Close()

	var pageID *string
	if pid := strings.TrimSpace(r.FormValue("pageId")); pid != "" {
		settings, _ := h.LoadSettings(r.Context())
		canView, canEdit, _, err := h.checkPageAccess(r.Context(), pid, user, settings.AllowAnonymousRead)
		if err != nil || !canView || !canEdit {
			writeError(w, http.StatusForbidden, "cannot attach file to this page")
			return
		}
		pageID = &pid
	}

	origName := filepath.Base(strings.TrimSpace(header.Filename))
	if origName == "" || origName == "." || origName == "/" {
		origName = "upload.bin"
	}

	// Sniff first 512 bytes for MIME type
	head := make([]byte, 512)
	n, readErr := file.Read(head)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		writeError(w, http.StatusBadRequest, "failed to read file")
		return
	}
	detectedMIME := http.DetectContentType(head[:n])
	ext := strings.ToLower(filepath.Ext(origName))
	if ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" && (detectedMIME == "application/octet-stream" || strings.HasPrefix(detectedMIME, "text/plain")) {
			detectedMIME = byExt
		}
	}
	if ext == "" && strings.HasPrefix(detectedMIME, "image/") {
		switch {
		case strings.Contains(detectedMIME, "png"):
			ext = ".png"
		case strings.Contains(detectedMIME, "jpeg"):
			ext = ".jpg"
		case strings.Contains(detectedMIME, "gif"):
			ext = ".gif"
		case strings.Contains(detectedMIME, "webp"):
			ext = ".webp"
		}
		if ext != "" && !strings.HasSuffix(strings.ToLower(origName), ext) {
			origName += ext
		}
	}

	// Sanitize extension for disk filename
	safeExt := ""
	for _, c := range ext {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' {
			safeExt += string(c)
		}
	}
	if len(safeExt) > 12 {
		safeExt = ""
	}

	randBytes := make([]byte, 16)
	_, _ = rand.Read(randBytes)
	storageName := hex.EncodeToString(randBytes) + safeExt

	if err := os.MkdirAll(h.uploadsDir(), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare uploads directory")
		return
	}
	destPath := filepath.Join(h.uploadsDir(), storageName)
	dst, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to store file on disk")
		return
	}

	writtenHead, err := dst.Write(head[:n])
	if err != nil {
		_ = dst.Close()
		_ = os.Remove(destPath)
		writeError(w, http.StatusInternalServerError, "failed to write file")
		return
	}
	writtenRest, err := io.Copy(dst, file)
	if err != nil {
		_ = dst.Close()
		_ = os.Remove(destPath)
		writeError(w, http.StatusInternalServerError, "failed to write file")
		return
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(destPath)
		writeError(w, http.StatusInternalServerError, "failed to finalize file")
		return
	}
	totalSize := int64(writtenHead) + writtenRest

	var att models.Attachment
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO attachments (page_id, filename, mime_type, size_bytes, storage_name, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, page_id, filename, mime_type, size_bytes, uploaded_by, created_at
	`, pageID, origName, detectedMIME, totalSize, storageName, user.ID).Scan(
		&att.ID, &att.PageID, &att.Filename, &att.MimeType, &att.SizeBytes, &att.UploadedBy, &att.CreatedAt,
	)
	if err != nil {
		_ = os.Remove(destPath)
		writeError(w, http.StatusInternalServerError, "failed to save attachment metadata")
		return
	}
	att.URL = attachmentURL(att.ID, att.Filename)
	att.IsImage = strings.HasPrefix(att.MimeType, "image/")
	att.UploadedName = user.DisplayName

	writeJSON(w, http.StatusCreated, map[string]any{"attachment": att})
}

func (h *Handler) ServeAttachment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var pageID, uploadedBy *string
	var filename, mimeType, storageName string
	err := h.DB.QueryRow(r.Context(), `
		SELECT page_id, uploaded_by, filename, mime_type, storage_name
		FROM attachments WHERE id = $1
	`, id).Scan(&pageID, &uploadedBy, &filename, &mimeType, &storageName)
	if isNotFoundOrInvalidUUID(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	user := auth.UserFromContext(r.Context())
	settings, _ := h.LoadSettings(r.Context())
	if pageID != nil && *pageID != "" {
		canView, _, _, err := h.checkPageAccess(r.Context(), *pageID, user, settings.AllowAnonymousRead)
		if err != nil || !canView {
			http.NotFound(w, r)
			return
		}
	} else if !canAccessUnattached(user, uploadedBy) {
		http.NotFound(w, r)
		return
	}

	fullPath := filepath.Join(h.uploadsDir(), filepath.Base(storageName))
	f, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", mimeType)
	// Always revalidate, so that a cached copy doesn't outlive the viewer's access.
	w.Header().Set("Cache-Control", "private, no-cache")

	// Inline only for safe raster images & PDF; force download for SVG/HTML/other to avoid XSS
	safeInline := map[string]bool{
		"image/png":       true,
		"image/jpeg":      true,
		"image/gif":       true,
		"image/webp":      true,
		"image/avif":      true,
		"application/pdf": true,
	}
	baseMime := strings.ToLower(strings.Split(mimeType, ";")[0])
	disposition := "attachment"
	if safeInline[baseMime] && r.URL.Query().Get("download") != "1" {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename=%q`, disposition, filename))
	http.ServeContent(w, r, filename, info.ModTime(), f)
}

func (h *Handler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	id := r.PathValue("id")

	var pageID, uploadedBy *string
	var storageName string
	err := h.DB.QueryRow(r.Context(), `SELECT page_id, uploaded_by, storage_name FROM attachments WHERE id = $1`, id).Scan(&pageID, &uploadedBy, &storageName)
	if isNotFoundOrInvalidUUID(err) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	if pageID != nil && *pageID != "" {
		settings, _ := h.LoadSettings(r.Context())
		canView, canEdit, _, err := h.checkPageAccess(r.Context(), *pageID, user, settings.AllowAnonymousRead)
		if err != nil || !canView || !canEdit {
			writeError(w, http.StatusForbidden, "permission denied")
			return
		}
	} else if !canAccessUnattached(user, uploadedBy) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}

	if _, err := h.DB.Exec(r.Context(), `DELETE FROM attachments WHERE id = $1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to delete attachment")
		return
	}
	_ = os.Remove(filepath.Join(h.uploadsDir(), filepath.Base(storageName)))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// canAccessUnattached covers files that belong to no page: only their uploader and admins may touch them.
func canAccessUnattached(user *models.User, uploadedBy *string) bool {
	return user.IsAdmin() || (user != nil && uploadedBy != nil && *uploadedBy == user.ID)
}

// deleteAttachmentRows deletes the attachment records of the pages and returns the names of their files, for
// removeUploadedFiles once the transaction has committed.
func deleteAttachmentRows(ctx context.Context, tx pgx.Tx, pageIDs []string) ([]string, error) {
	rows, err := tx.Query(ctx, `DELETE FROM attachments WHERE page_id = ANY($1) RETURNING storage_name`, pageIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (h *Handler) removeUploadedFiles(storageNames []string) {
	for _, name := range storageNames {
		if name != "" {
			_ = os.Remove(filepath.Join(h.uploadsDir(), filepath.Base(name)))
		}
	}
}
