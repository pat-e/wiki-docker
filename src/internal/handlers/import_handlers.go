package handlers

import (
	"errors"
	"io"
	"log"
	"mime"
	"net/http"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/importer"
	"github.com/pat-e/wiki-docker/internal/models"
)

func requireAdmin(w http.ResponseWriter, r *http.Request) *models.User {
	user := auth.UserFromContext(r.Context())
	if user == nil {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return nil
	}
	if !user.IsAdmin() {
		writeError(w, http.StatusForbidden, "admin access required")
		return nil
	}
	return user
}

func writeImportError(w http.ResponseWriter, err error) {
	var input *importer.InputError
	var duplicate *importer.DuplicateError
	var busy *importer.BusyError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &duplicate):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": duplicate.Error(), "code": "already_imported", "previousImport": duplicate.Previous,
		})
	case errors.As(err, &busy):
		writeJSON(w, http.StatusConflict, map[string]any{"error": busy.Error(), "code": "job_running", "jobId": busy.JobID})
	case errors.As(err, &input):
		writeError(w, http.StatusBadRequest, input.Message)
	case errors.Is(err, importer.ErrNotFound):
		writeError(w, http.StatusNotFound, "file not found in the import folder")
	case errors.Is(err, importer.ErrTooLarge), errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "the archive is too large to upload; copy it into the import folder instead")
	default:
		log.Printf("import: %v", err)
		writeError(w, http.StatusInternalServerError, "import failed: see the server log")
	}
}

// ListImportFiles lists the archives in the import folder and the latest imports.
func (h *Handler) ListImportFiles(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	files, err := h.Imports.Files(r.Context())
	if err != nil {
		writeImportError(w, err)
		return
	}
	history, err := h.Imports.History(r.Context(), 20)
	if err != nil {
		writeImportError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"directory":      h.Imports.Dir(),
		"files":          files,
		"history":        history,
		"maxUploadBytes": importer.MaxUploadBytes,
		"activeJobId":    h.Imports.ActiveJob(),
	})
}

// InspectConfluenceImport describes an archive named in JSON, or one uploaded as multipart "file".
func (h *Handler) InspectConfluenceImport(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	var source, filename, token string
	uploaded := false
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind == "multipart/form-data" {
		var err error
		if token, err = h.receiveArchive(w, r); err != nil {
			writeImportError(w, err)
			return
		}
		source, uploaded = "upload", true
	} else {
		var req struct {
			Source      string `json:"source"`
			Filename    string `json:"filename"`
			UploadToken string `json:"uploadToken"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeDecodeError(w, err)
			return
		}
		source, filename, token = req.Source, req.Filename, req.UploadToken
	}

	inspection, err := h.Imports.Inspect(r.Context(), source, filename, token)
	if err != nil {
		if uploaded {
			h.Imports.Discard(token)
		}
		writeImportError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inspection)
}

// receiveArchive streams the uploaded file to disk without buffering it.
func (h *Handler) receiveArchive(w http.ResponseWriter, r *http.Request) (string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxUploadBytes+1<<20)
	parts, err := r.MultipartReader()
	if err != nil {
		return "", &importer.InputError{Message: "invalid upload"}
	}
	for {
		part, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			return "", &importer.InputError{Message: "missing 'file' field"}
		}
		if err != nil {
			return "", err
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return h.Imports.Upload(part.FileName(), part)
		}
	}
}

func (h *Handler) StartConfluenceImport(w http.ResponseWriter, r *http.Request) {
	user := requireAdmin(w, r)
	if user == nil {
		return
	}
	var req importer.StartRequest
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	id, err := h.Imports.Start(r.Context(), req, user.ID)
	if err != nil {
		writeImportError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"jobId": id})
}

func (h *Handler) GetImportJob(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	job, ok := h.Imports.Job(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "import job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}
