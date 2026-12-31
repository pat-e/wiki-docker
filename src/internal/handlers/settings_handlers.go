package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pat-e/wiki-docker/internal/auth"
)

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.DB.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "error",
			"db":     "unreachable",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"db":     "ok",
	})
}

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	user := auth.UserFromContext(r.Context())
	if !user.IsAdmin() {
		writeError(w, http.StatusForbidden, "admin access required")
		return
	}

	var req struct {
		SiteTitle                 *string `json:"siteTitle"`
		AllowAnonymousRead        *bool   `json:"allowAnonymousRead"`
		DefaultVisibility         *string `json:"defaultVisibility"`
		PasswordMinLength         *int    `json:"passwordMinLength"`
		PasswordRequireSpecial    *bool   `json:"passwordRequireSpecial"`
		OpenInternalLinksInNewTab *bool   `json:"openInternalLinksInNewTab"`
		OpenExternalLinksInNewTab *bool   `json:"openExternalLinksInNewTab"`
		TrashRetentionDays        *int    `json:"trashRetentionDays"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	upsert := func(k, v string) error {
		_, err := h.DB.Exec(r.Context(), `
			INSERT INTO app_settings (key, value, updated_at) VALUES ($1, $2, NOW())
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
		`, k, v)
		return err
	}

	if req.SiteTitle != nil && strings.TrimSpace(*req.SiteTitle) != "" {
		if err := upsert("site_title", strings.TrimSpace(*req.SiteTitle)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save site title")
			return
		}
	}
	if req.AllowAnonymousRead != nil {
		val := "false"
		if *req.AllowAnonymousRead {
			val = "true"
		}
		if err := upsert("allow_anonymous_read", val); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save anonymous read setting")
			return
		}
	}
	if req.DefaultVisibility != nil {
		if !isValidVisibility(*req.DefaultVisibility) {
			writeError(w, http.StatusBadRequest, "invalid default visibility")
			return
		}
		if err := upsert("default_visibility", *req.DefaultVisibility); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save default visibility")
			return
		}
	}
	if req.PasswordMinLength != nil {
		if *req.PasswordMinLength < 1 || *req.PasswordMinLength > maxPasswordBytes {
			writeError(w, http.StatusBadRequest, "password minimum length must be between 1 and 72")
			return
		}
		if err := upsert("password_min_length", strconv.Itoa(*req.PasswordMinLength)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save password minimum length")
			return
		}
	}
	if req.PasswordRequireSpecial != nil {
		val := "false"
		if *req.PasswordRequireSpecial {
			val = "true"
		}
		if err := upsert("password_require_special", val); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save special character setting")
			return
		}
	}
	if req.TrashRetentionDays != nil {
		if !isValidTrashRetention(*req.TrashRetentionDays) {
			writeError(w, http.StatusBadRequest, "recycle bin retention must be 0 (forever) or between 1 and 3650 days")
			return
		}
		if err := upsert("trash_retention_days", strconv.Itoa(*req.TrashRetentionDays)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save recycle bin retention")
			return
		}
	}
	if req.OpenInternalLinksInNewTab != nil {
		if err := upsert("open_internal_links_in_new_tab", strconv.FormatBool(*req.OpenInternalLinksInNewTab)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save internal link setting")
			return
		}
	}
	if req.OpenExternalLinksInNewTab != nil {
		if err := upsert("open_external_links_in_new_tab", strconv.FormatBool(*req.OpenExternalLinksInNewTab)); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to save external link setting")
			return
		}
	}

	settings, err := h.LoadSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}
