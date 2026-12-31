package handlers

import (
	"errors"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/backup"
)

func backupError(w http.ResponseWriter, err error) {
	var limit *http.MaxBytesError
	switch {
	case errors.Is(err, backup.ErrInvalid):
		writeError(w, 400, backup.ErrInvalid.Error())
	case errors.Is(err, backup.ErrSettings):
		writeError(w, 400, backup.ErrSettings.Error())
	case errors.Is(err, backup.ErrSetup):
		writeError(w, 403, backup.ErrSetup.Error())
	case errors.Is(err, backup.ErrBusy):
		writeError(w, 409, backup.ErrBusy.Error())
	case errors.Is(err, backup.ErrTooLarge), errors.As(err, &limit):
		writeError(w, 413, backup.ErrTooLarge.Error())
	default:
		log.Printf("backup: %v", err)
		writeError(w, 500, "backup operation failed. Check the server log")
	}
}

func (h *Handler) backupAccess(w http.ResponseWriter, r *http.Request) (setup, ok bool) {
	if !strings.HasPrefix(r.URL.Path, "/api/setup/") {
		return false, requireAdmin(w, r) != nil
	}
	var exists bool
	if err := h.DB.QueryRow(r.Context(), "SELECT EXISTS(SELECT FROM users)").Scan(&exists); err != nil {
		backupError(w, err)
		return true, false
	}
	if exists {
		backupError(w, backup.ErrSetup)
		return true, false
	}
	return true, true
}

func (h *Handler) BackupStatus(w http.ResponseWriter, r *http.Request) {
	setup, ok := h.backupAccess(w, r)
	if !ok {
		return
	}
	files, err := h.Backups.Files("backup")
	if err != nil {
		backupError(w, err)
		return
	}
	imports, err := h.Backups.Files("import")
	if err != nil {
		backupError(w, err)
		return
	}
	out := map[string]any{"backups": files, "importFiles": imports}
	if !setup {
		settings, status, err := h.Backups.Settings(r.Context())
		if err != nil {
			backupError(w, err)
			return
		}
		out["settings"], out["status"], out["serverTimezone"] = settings, status, time.Now().Location().String()
	}
	writeJSON(w, 200, out)
}

func (h *Handler) BackupSettings(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	var settings backup.BackupSettings
	if err := decodeJSON(r, &settings); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := h.Backups.Save(r.Context(), settings); err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"settings": settings})
}

func (h *Handler) RunBackup(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	file, err := h.Backups.Run(r.Context())
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, 200, file)
}

func (h *Handler) BackupFile(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	name := r.PathValue("filename")
	if r.Method == "DELETE" {
		if err := h.Backups.Delete(r.Context(), name); err != nil {
			backupError(w, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	file, err := h.Backups.Open(backup.Source{Source: "backup", Filename: name})
	if err != nil {
		writeError(w, 404, "backup not found")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		backupError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-7z-compressed")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

func (h *Handler) InspectBackup(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.backupAccess(w, r); !ok {
		return
	}
	var result backup.Inspection
	var err error
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind == "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, backup.MaxUploadBytes+1<<20)
		parts, e := r.MultipartReader()
		if e != nil {
			backupError(w, backup.ErrInvalid)
			return
		}
		part, e := parts.NextPart()
		if e != nil || part.FormName() != "file" {
			backupError(w, backup.ErrInvalid)
			return
		}
		_, params, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		result, err = h.Backups.Upload(r.Context(), params["filename"], part)
	} else {
		var src backup.Source
		if err := decodeJSON(r, &src); err != nil {
			writeDecodeError(w, err)
			return
		}
		result, err = h.Backups.Inspect(r.Context(), src)
	}
	if err != nil {
		backupError(w, err)
		return
	}
	writeJSON(w, 200, result)
}

func (h *Handler) RestoreBackup(w http.ResponseWriter, r *http.Request) {
	setup, ok := h.backupAccess(w, r)
	if !ok {
		return
	}
	var req struct {
		backup.Source
		Mode string `json:"mode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if setup {
		req.Mode = "overwrite"
	}
	if !h.RestoreGate.TryLock() {
		writeError(w, 409, "the wiki is busy. Try again shortly")
		return
	}
	defer h.RestoreGate.Unlock()
	// A previous overwrite can invalidate a request while its body is arriving.
	if !setup {
		user, err := auth.UserFromRequest(r.Context(), h.DB, r)
		if err != nil {
			backupError(w, err)
			return
		}
		if !user.IsAdmin() {
			writeError(w, http.StatusForbidden, "admin access required")
			return
		}
	}
	if h.Imports.ActiveJob() != "" {
		writeError(w, 409, "wait for the running import to finish")
		return
	}
	summary, err := h.Backups.Restore(r.Context(), req.Source, req.Mode, setup)
	if err != nil {
		backupError(w, err)
		return
	}
	if summary.ReloginRequired {
		auth.ClearSessionCookie(w, r, h.Cfg)
	}
	writeJSON(w, 200, summary)
}
