package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/pat-e/wiki-docker/internal/config"
	"github.com/pat-e/wiki-docker/internal/db"
	"github.com/pat-e/wiki-docker/internal/server"
)

func main() {
	cfg := config.Load()

	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "uploads"), 0o755); err != nil {
		log.Fatalf("failed to create uploads directory under %s: %v", cfg.DataDir, err)
	}
	for _, dir := range []string{"import", "backup"} {
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, dir), 0o755); err != nil {
			log.Printf("warning: cannot create %s directory under %s: %v", dir, cfg.DataDir, err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	app := server.New(pool, cfg)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           app,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("wiki-docker listening on :%s (data dir: %s)", cfg.Port, cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	var background sync.WaitGroup
	background.Add(2)
	go func() { defer background.Done(); app.StartScheduler(ctx) }()
	go func() {
		defer background.Done()
		purgeTrash(ctx, app)
	}()

	<-ctx.Done()
	log.Println("shutting down gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	// An unfinished import is rolled back and removes its files.
	app.Close()
	// A purge that has just committed still has files to remove.
	background.Wait()
}

// purgeTrash empties the recycle bin of expired pages, once after startup and then every hour until ctx ends.
func purgeTrash(ctx context.Context, h *server.Server) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		n, err := h.PurgeExpiredTrash(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			log.Printf("recycle bin cleanup failed: %v", err)
		case n > 0:
			log.Printf("recycle bin cleanup: permanently deleted %d expired page(s)", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
