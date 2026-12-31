package backup

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Stats struct {
	Users       int `json:"users"`
	Spaces      int `json:"spaces"`
	Pages       int `json:"pages"`
	Revisions   int `json:"revisions"`
	Attachments int `json:"attachments"`
	UploadFiles int `json:"uploadFiles"`
}
type Manifest struct {
	FormatVersion int       `json:"formatVersion"`
	CreatedAt     time.Time `json:"createdAt"`
	Fingerprint   string    `json:"fingerprint"`
	Stats         Stats     `json:"stats"`
}

// Only these trusted table names are interpolated into SQL. Sessions and
// page_views belong to the running instance, never to the archive.
var tables = []string{"users", "app_settings", "spaces", "pages", "page_revisions", "page_permissions", "attachments", "page_bookmarks", "user_scratchpads", "user_pinned_images", "import_history"}

// ComputeFingerprint reads metadata only, avoiding large document and file
// contents. Include row identities so replacing one row needn't change the count.
func (s *Service) ComputeFingerprint(ctx context.Context, tx pgx.Tx) (string, error) {
	h := sha256.New()
	// The XOR includes every identity and timestamp, catching replacements
	// and edits even when the most recent timestamp belongs to another row.
	for _, state := range []struct{ table, keys, metrics string }{
		{"users", "id,updated_at", "max(updated_at)"},
		{"spaces", "id,updated_at", "max(updated_at)"},
		{"pages", "id,updated_at,version,deleted_at,parent_id,sort_order", "max(updated_at),sum(version)"},
		{"page_revisions", "id,created_at,version", "max(created_at),sum(version)"},
		{"page_permissions", "page_id,user_id,can_edit,created_at", "max(created_at)"},
		{"attachments", "id,page_id,created_at", "max(created_at)"},
		{"page_bookmarks", "page_id,user_id,created_at", "max(created_at)"},
		{"user_scratchpads", "user_id,updated_at", "max(updated_at)"},
		{"user_pinned_images", "user_id,updated_at,storage_name", "max(updated_at)"},
		{"import_history", "id,imported_at", "max(imported_at)"},
		{"app_settings", "key,value,updated_at", "max(updated_at)"},
	} {
		query := "SELECT row(count(*)," + state.metrics + ",bit_xor(hashtextextended(row(" + state.keys + ")::text,0)))::text FROM " + state.table
		if state.table == "app_settings" {
			query += " WHERE NOT starts_with(key,'backup_')"
		}
		var digest string
		if err := tx.QueryRow(ctx, query).Scan(&digest); err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %s\n", state.table, digest)
	}
	err := walkFiles(s.path("uploads"), func(name string, info fs.FileInfo) error {
		fmt.Fprintf(h, "%q %d %d\n", name, info.Size(), info.ModTime().UnixNano())
		return ctx.Err()
	})
	return hex.EncodeToString(h.Sum(nil)), err
}

func walkFiles(dir string, visit func(string, fs.FileInfo) error) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		return visit(name, info)
	})
}

func (s *Service) Run(ctx context.Context) (File, error) { return s.run(ctx, time.Now(), false) }

func (s *Service) run(ctx context.Context, now time.Time, scheduled bool) (File, error) {
	tx, finish, err := s.begin(ctx, "backup", pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return File{}, err
	}
	defer finish()
	b, st, err := s.load(ctx, tx)
	if err != nil {
		return File{}, err
	}
	status := map[string]any{"backup_last_run_at": now.Format(time.RFC3339)}
	if scheduled {
		period := b.due(now, st.LastPeriod)
		if period == "" {
			return File{}, nil
		}
		status["backup_last_period"] = period
	}
	// A failed snapshot can still record its error and the attempted period.
	snap, err := tx.Begin(ctx)
	if err != nil {
		return File{}, err
	}
	file, fp, runErr := s.create(ctx, snap, now, scheduled && b.SkipIfUnchanged, st)
	if err := snap.Rollback(ctx); err != nil {
		return File{}, err
	}
	switch {
	case runErr != nil:
		status["backup_last_status"] = "error"
		status["backup_last_message"] = "Backup failed. Check the server log and available disk space."
	case file.Filename == "":
		status["backup_last_status"] = "skipped"
		status["backup_last_message"] = "No changes since last backup"
	default:
		status["backup_last_file"] = file.Filename
		status["backup_last_fingerprint"] = fp
		status["backup_last_status"] = "ok"
		status["backup_last_message"] = "Backup created"
		if err := s.prune(b.RetainCount, file.Filename); err != nil {
			status["backup_last_status"] = "error"
			status["backup_last_message"] = "Backup created, but old backups could not be removed"
			runErr = err
		}
	}
	if _, err := tx.Exec(ctx, upsert, status); err != nil {
		return file, err
	}
	return file, errors.Join(runErr, tx.Commit(ctx))
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, now time.Time, skip bool, last Status) (File, string, error) {
	for _, name := range []string{"uploads", "backup"} {
		if err := ensureDir(s.path(name)); err != nil {
			return File{}, "", err
		}
	}
	fp, err := s.ComputeFingerprint(ctx, tx)
	if err != nil {
		return File{}, "", err
	}
	if skip && fp == last.LastFingerprint {
		files, err := s.managed()
		if err != nil || len(files) > 0 {
			return File{}, "", err
		}
	}
	work, err := os.MkdirTemp(s.path("backup"), ".creating-")
	if err != nil {
		return File{}, "", err
	}
	defer os.RemoveAll(work)
	stage := filepath.Join(work, "wiki")
	uploads := filepath.Join(stage, "uploads")
	if err := os.MkdirAll(uploads, 0700); err != nil {
		return File{}, "", err
	}
	stats, err := dump(ctx, tx, filepath.Join(stage, "database.json"))
	if err != nil {
		return File{}, "", err
	}
	err = walkFiles(s.path("uploads"), func(name string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dst := filepath.Join(uploads, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return err
		}
		src, err := os.OpenInRoot(s.path("uploads"), name)
		if err != nil {
			return err
		}
		defer src.Close()
		if current, err := src.Stat(); err != nil || !os.SameFile(info, current) {
			return errors.New("upload changed while staging backup")
		}
		if err := copyFile(dst, src, info.Size()); err != nil {
			return err
		}
		stats.UploadFiles++
		return os.Chtimes(dst, info.ModTime(), info.ModTime())
	})
	if err != nil {
		return File{}, "", err
	}
	if err = checkStorage(ctx, tx, "", uploads); err != nil {
		return File{}, "", err
	}
	data, err := json.Marshal(Manifest{1, now, fp, stats})
	if err != nil {
		return File{}, "", err
	}
	if err = os.WriteFile(filepath.Join(stage, "manifest.json"), data, 0600); err != nil {
		return File{}, "", err
	}
	tmp, err := filepath.Abs(filepath.Join(work, "backup.7z"))
	if err != nil {
		return File{}, "", err
	}
	cmd := seven(ctx, "a", "-t7z", "-mx=5", "-md=8m", "-mmt=2", "-y", tmp, ".")
	cmd.Dir = stage
	if err = cmd.Run(); err != nil {
		return File{}, "", fmt.Errorf("compress: %w", err)
	}
	if err = seven(ctx, "t", tmp).Run(); err != nil {
		return File{}, "", fmt.Errorf("verify: %w", err)
	}
	// Only publish an archive our restore reader accepts.
	archive, err := os.Open(tmp)
	if err != nil {
		return File{}, "", err
	}
	_, err = entries(ctx, archive)
	archive.Close()
	if err != nil {
		return File{}, "", err
	}
	if err = os.Chmod(tmp, 0600); err != nil {
		return File{}, "", err
	}
	// A burst of manual backups or a repeated DST hour can share a timestamp.
	const pattern = "wiki-backup-2006-01-02-150405"
	stamp := now
	if previous, err := time.ParseInLocation(pattern, strings.TrimSuffix(last.LastFile, ".7z"), now.Location()); err == nil && !previous.Before(now.Truncate(time.Second)) && previous.Sub(now) < time.Minute {
		stamp = previous.Add(time.Second)
	}
	for ; ; stamp = stamp.Add(time.Second) {
		name := stamp.Format(pattern) + ".7z"
		dst := filepath.Join(s.path("backup"), name)
		if _, err := os.Lstat(dst); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return File{}, "", err
		}
		if err = os.Rename(tmp, dst); err != nil {
			return File{}, "", err
		}
		info, err := os.Stat(dst)
		if err != nil {
			return File{}, "", err
		}
		return fileInfo(info), fp, nil
	}
}

func (s *Service) managed() ([]File, error) {
	files, err := s.Files("backup")
	out := files[:0]
	for _, f := range files {
		if strings.HasPrefix(f.Filename, "wiki-backup-") && strings.HasSuffix(f.Filename, ".7z") {
			out = append(out, f)
		}
	}
	return out, err
}

func (s *Service) prune(keep int, created string) error {
	files, err := s.managed()
	if err != nil {
		return err
	}
	// Always keep the just-created archive even when an existing file is dated in the future.
	for _, file := range files {
		if file.Filename == created {
			continue
		}
		keep--
		if keep < 1 {
			if err := os.Remove(filepath.Join(s.path("backup"), file.Filename)); err != nil {
				return err
			}
		}
	}
	return nil
}

// Stream rows, including revisions, without materialising a whole wiki in RAM.
func dump(ctx context.Context, tx pgx.Tx, path string) (Stats, error) {
	var stats Stats
	counts := map[string]*int{"users": &stats.Users, "spaces": &stats.Spaces, "pages": &stats.Pages, "page_revisions": &stats.Revisions, "attachments": &stats.Attachments}
	file, err := os.Create(path)
	if err != nil {
		return stats, err
	}
	defer file.Close()
	out := bufio.NewWriter(file)
	out.WriteByte('{')
	for i, table := range tables {
		if i > 0 {
			out.WriteByte(',')
		}
		fmt.Fprintf(out, "%q:[", table)
		query := "SELECT to_jsonb(t) FROM " + table + " t"
		if table == "pages" {
			query = "SELECT to_jsonb(t)-'search_tsv' FROM pages t"
		}
		if table == "app_settings" {
			query += " WHERE NOT starts_with(key,'backup_last_')"
		}
		rows, err := tx.Query(ctx, query)
		if err != nil {
			return stats, err
		}
		n := 0
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return stats, err
			}
			if n > 0 {
				out.WriteByte(',')
			}
			if _, err := out.Write(raw); err != nil {
				rows.Close()
				return stats, err
			}
			n++
		}
		if err := rows.Err(); err != nil {
			return stats, err
		}
		if count := counts[table]; count != nil {
			*count = n
		}
		out.WriteByte(']')
	}
	out.WriteByte('}')
	if err := out.Flush(); err != nil {
		return stats, err
	}
	return stats, file.Close()
}

func copyFile(dst string, r io.Reader, size int64) error {
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.CopyN(f, r, size)
	return errors.Join(err, f.Close())
}
