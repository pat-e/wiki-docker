package server

import (
	"context"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pat-e/wiki-docker/internal/auth"
	"github.com/pat-e/wiki-docker/internal/config"
	"github.com/pat-e/wiki-docker/internal/handlers"
	"github.com/pat-e/wiki-docker/internal/web"
)

// Server is the wiki's HTTP handler together with the work it runs in the background.
type Server struct {
	http.Handler
	handlers *handlers.Handler
}

// Close stops background imports and waits for them.
func (s *Server) Close() { s.handlers.Imports.Close(); s.handlers.Backups.Close() }

func (s *Server) StartScheduler(ctx context.Context) { s.handlers.Backups.StartScheduler(ctx) }

func (s *Server) PurgeExpiredTrash(ctx context.Context) (int, error) {
	s.handlers.RestoreGate.RLock()
	defer s.handlers.RestoreGate.RUnlock()
	return s.handlers.PurgeExpiredTrash(ctx)
}

func New(pool *pgxpool.Pool, cfg config.Config) *Server {
	h := handlers.New(pool, cfg)
	h.Imports.RemoveLeftovers()
	mux := http.NewServeMux()

	// Health & Settings
	mux.HandleFunc("GET /api/health", h.Health)
	mux.HandleFunc("GET /api/settings", h.GetSettings)
	mux.HandleFunc("PUT /api/settings", h.UpdateSettings)
	mux.HandleFunc("PATCH /api/settings", h.UpdateSettings)

	// Auth & Users
	mux.HandleFunc("GET /api/auth/status", h.AuthStatus)
	mux.HandleFunc("POST /api/auth/setup", h.AuthSetup)
	mux.HandleFunc("POST /api/auth/login", h.AuthLogin)
	mux.HandleFunc("POST /api/auth/logout", h.AuthLogout)
	mux.HandleFunc("PATCH /api/auth/me", h.UpdateMe)
	mux.HandleFunc("GET /api/users", h.ListUsers)
	mux.HandleFunc("POST /api/users", h.CreateUser)
	mux.HandleFunc("PATCH /api/users/{id}", h.UpdateUser)
	mux.HandleFunc("DELETE /api/users/{id}", h.DeleteUser)

	// Spaces
	mux.HandleFunc("GET /api/spaces", h.ListSpaces)
	mux.HandleFunc("POST /api/spaces", h.CreateSpace)
	mux.HandleFunc("PATCH /api/spaces/{id}", h.UpdateSpace)
	mux.HandleFunc("DELETE /api/spaces/{id}", h.DeleteSpace)
	mux.HandleFunc("GET /api/spaces/{id}/tree", h.GetSpaceTree)

	// Pages & Activity
	mux.HandleFunc("GET /api/recent", h.GetRecent)
	mux.HandleFunc("POST /api/pages", h.CreatePage)
	mux.HandleFunc("GET /api/pages/{id}", h.GetPage)
	mux.HandleFunc("PUT /api/pages/{id}", h.UpdatePage)
	mux.HandleFunc("DELETE /api/pages/{id}", h.DeletePage)
	mux.HandleFunc("POST /api/pages/{id}/move", h.MovePage)
	mux.HandleFunc("GET /api/pages/{id}/children", h.GetPageChildren)
	mux.HandleFunc("PUT /api/pages/{id}/permissions", h.UpdatePagePermissions)
	mux.HandleFunc("POST /api/pages/{id}/bookmark", h.BookmarkPage)
	mux.HandleFunc("DELETE /api/pages/{id}/bookmark", h.UnbookmarkPage)

	// Personal home widgets
	mux.HandleFunc("GET /api/widgets/activity", handlers.Widget(h.WidgetActivity))
	mux.HandleFunc("GET /api/widgets/scratchpad", handlers.Widget(h.GetScratchpad))
	mux.HandleFunc("PUT /api/widgets/scratchpad", handlers.Widget(h.PutScratchpad))
	mux.HandleFunc("GET /api/widgets/pinned-image", handlers.Widget(h.GetPinnedImage))
	mux.HandleFunc("POST /api/widgets/pinned-image", handlers.Widget(h.UploadPinnedImage))
	mux.HandleFunc("PATCH /api/widgets/pinned-image", handlers.Widget(h.UpdatePinnedImage))
	mux.HandleFunc("GET /api/widgets/pinned-image/file", handlers.Widget(h.ServePinnedImage))
	mux.HandleFunc("DELETE /api/widgets/pinned-image", handlers.Widget(h.DeletePinnedImage))

	// Recycle bin
	mux.HandleFunc("GET /api/trash", h.ListTrash)
	mux.HandleFunc("DELETE /api/trash", h.EmptyTrash)
	mux.HandleFunc("POST /api/trash/{id}/restore", h.RestoreTrashedPage)
	mux.HandleFunc("DELETE /api/trash/{id}", h.DeleteTrashedPage)

	// Live editing
	mux.HandleFunc("GET /api/ws/pages/{id}", h.CollabSocket)

	// Revisions & Slug lookup (combined to avoid Go ServeMux overlapping wildcard conflict)
	mux.HandleFunc("GET /api/pages/{id}/revisions", h.ListRevisions)
	mux.HandleFunc("GET /api/pages/{id}/{section}/{item}", func(w http.ResponseWriter, r *http.Request) {
		id, section, item := r.PathValue("id"), r.PathValue("section"), r.PathValue("item")
		switch {
		case id == "by-slug":
			r.SetPathValue("spaceSlug", section)
			r.SetPathValue("pageSlug", item)
			h.GetPageBySlug(w, r)
		case section == "revisions":
			r.SetPathValue("version", item)
			h.GetRevision(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("POST /api/pages/{id}/revisions/{version}/restore", h.RestoreRevision)

	// Attachments
	mux.HandleFunc("POST /api/attachments", h.UploadAttachment)
	mux.HandleFunc("GET /api/attachments/{id}/{filename...}", h.ServeAttachment)
	mux.HandleFunc("DELETE /api/attachments/{id}", h.DeleteAttachment)

	// Search & Export
	mux.HandleFunc("GET /api/search", h.Search)
	mux.HandleFunc("GET /api/export/page/{id}", h.ExportPage)
	mux.HandleFunc("GET /api/export/space/{id}", h.ExportSpace)
	mux.HandleFunc("GET /api/export/all", h.ExportAll)

	// Imports (admins only)
	mux.HandleFunc("GET /api/admin/import/files", h.ListImportFiles)
	mux.HandleFunc("POST /api/admin/import/confluence/inspect", h.InspectConfluenceImport)
	mux.HandleFunc("POST /api/admin/import/confluence/start", h.StartConfluenceImport)
	mux.HandleFunc("GET /api/admin/import/jobs/{id}", h.GetImportJob)

	// Full-wiki backups and recovery
	mux.HandleFunc("GET /api/admin/backup/status", h.BackupStatus)
	mux.HandleFunc("PUT /api/admin/backup/settings", h.BackupSettings)
	mux.HandleFunc("POST /api/admin/backup/run", h.RunBackup)
	mux.HandleFunc("GET /api/admin/backup/files/{filename}", h.BackupFile)
	mux.HandleFunc("DELETE /api/admin/backup/files/{filename}", h.BackupFile)
	mux.HandleFunc("POST /api/admin/backup/restore/inspect", h.InspectBackup)
	mux.HandleFunc("POST /api/admin/backup/restore/start", h.RestoreBackup)
	mux.HandleFunc("GET /api/setup/backups", h.BackupStatus)
	mux.HandleFunc("POST /api/setup/restore/inspect", h.InspectBackup)
	mux.HandleFunc("POST /api/setup/restore", h.RestoreBackup)

	// Embedded SPA frontend
	distFS, err := web.DistFS()
	if err == nil {
		mux.Handle("/", spaHandler(distFS))
	}

	// An upload writes its file before inserting metadata. Keep writes (including
	// authentication) clear of the interval when restore swaps the uploads tree.
	handler := auth.Middleware(pool)(mux)
	guarded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" && r.URL.Path != "/api/setup/restore" && r.URL.Path != "/api/admin/backup/restore/start" {
			h.RestoreGate.RLock()
			defer h.RestoreGate.RUnlock()
		}
		handler.ServeHTTP(w, r)
	})
	return &Server{Handler: securityHeaders(guarded), handlers: h}
}

func spaHandler(distFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(distFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if f, err := distFS.Open(clean); err == nil {
			_ = f.Close()
			if strings.HasPrefix(clean, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		// Fallback to index.html for client-side routes
		indexBytes, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			http.Error(w, "frontend build not embedded", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(indexBytes)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
