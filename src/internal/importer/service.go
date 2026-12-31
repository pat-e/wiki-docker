// Package importer brings content from other wikis into this one.
package importer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// MaxUploadBytes caps archives sent through the browser. Larger ones belong in the import folder.
	MaxUploadBytes int64 = 512 << 20

	uploadLifetime = time.Hour
	uploadPrefix   = ".upload-"
	keptJobs       = 20
	maxWarnings    = 200
)

// Job states and phases.
const (
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"

	PhaseReading     = "reading"
	PhaseAttachments = "attachments"
	PhasePages       = "pages"
	PhaseSaving      = "saving"
	PhaseDone        = "done"
)

// Options are what the importer shares with the rest of the server.
type Options struct {
	Slugify      func(string) string
	PageTreeLock int64 // advisory lock held while pages are created or moved
}

// Service runs imports from DataDir/import, one at a time.
type Service struct {
	db      *pgxpool.Pool
	dataDir string
	opts    Options

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	jobs    []*job // oldest first
	uploads map[string]*upload

	hashMu sync.Mutex // one archive is hashed at a time
	hashes map[hashKey]string
}

type hashKey struct {
	name    string
	size    int64
	modTime int64
}

type upload struct {
	path, filename, sha256 string
	inUse                  bool
}

func NewService(db *pgxpool.Pool, dataDir string, opts Options) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		db: db, dataDir: dataDir, opts: opts, ctx: ctx, cancel: cancel,
		uploads: map[string]*upload{}, hashes: map[hashKey]string{},
	}
}

// Dir is the folder that archives can be copied into.
func (s *Service) Dir() string { return filepath.Join(s.dataDir, "import") }

func (s *Service) uploadsDir() string { return filepath.Join(s.dataDir, "uploads") }

// Close stops a running import, which leaves nothing behind, and waits for it.
func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

// RemoveLeftovers deletes browser uploads of an earlier run of the server.
func (s *Service) RemoveLeftovers() {
	names, _ := filepath.Glob(filepath.Join(s.Dir(), uploadPrefix+"*.zip"))
	for _, name := range names {
		_ = os.Remove(name)
	}
}

// validName reports whether name is a ZIP directly inside the import folder.
func validName(name string) bool {
	return name != "" && name == filepath.Base(name) && !strings.ContainsAny(name, "/\x00") &&
		!strings.Contains(name, "..") && !strings.HasPrefix(name, ".") && strings.EqualFold(filepath.Ext(name), ".zip")
}

// PreviousImport is an earlier import of the same file content.
type PreviousImport struct {
	ID                  string    `json:"id"`
	Filename            string    `json:"filename"`
	TargetSpaceName     string    `json:"targetSpaceName"`
	PagesImported       int       `json:"pagesImported"`
	AttachmentsImported int       `json:"attachmentsImported"`
	ImportedAt          time.Time `json:"importedAt"`
}

// Previous returns the latest import of the content with this hash, or nil.
func (s *Service) Previous(ctx context.Context, sum string) (*PreviousImport, error) {
	var p PreviousImport
	err := s.db.QueryRow(ctx, `
		SELECT id, filename, target_space_name, pages_imported, attachments_imported, imported_at
		FROM import_history WHERE sha256 = $1 ORDER BY imported_at DESC LIMIT 1
	`, sum).Scan(&p.ID, &p.Filename, &p.TargetSpaceName, &p.PagesImported, &p.AttachmentsImported, &p.ImportedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// HistoryEntry is one completed import.
type HistoryEntry struct {
	PreviousImport
	SourceType    string  `json:"sourceType"`
	SHA256        string  `json:"sha256"`
	FileSizeBytes int64   `json:"fileSizeBytes"`
	TargetSpaceID *string `json:"targetSpaceId"`
	// TargetSpaceSlug is null once the space is gone.
	TargetSpaceSlug *string `json:"targetSpaceSlug"`
}

// History lists the latest imports, newest first.
func (s *Service) History(ctx context.Context, limit int) ([]HistoryEntry, error) {
	rows, err := s.db.Query(ctx, `
		SELECT h.id, h.filename, h.target_space_name, h.pages_imported, h.attachments_imported, h.imported_at,
		       h.source_type, h.sha256, h.file_size_bytes, h.target_space_id, s.slug
		FROM import_history h
		LEFT JOIN spaces s ON s.id = h.target_space_id
		ORDER BY h.imported_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryEntry{}
	for rows.Next() {
		var e HistoryEntry
		if err := rows.Scan(&e.ID, &e.Filename, &e.TargetSpaceName, &e.PagesImported, &e.AttachmentsImported, &e.ImportedAt,
			&e.SourceType, &e.SHA256, &e.FileSizeBytes, &e.TargetSpaceID, &e.TargetSpaceSlug); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// hash returns the SHA-256 of an open file, remembering it by name, size and modification time.
func (s *Service) hash(ctx context.Context, f *os.File) (sum string, size int64, err error) {
	s.hashMu.Lock()
	defer s.hashMu.Unlock()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	key := hashKey{f.Name(), info.Size(), info.ModTime().UnixNano()}
	if sum, ok := s.hashes[key]; ok {
		return sum, info.Size(), nil
	}
	h := sha256.New()
	// SectionReader leaves the file offset alone.
	if _, err := io.CopyBuffer(h, contextReader{ctx, io.NewSectionReader(f, 0, info.Size())}, make([]byte, 32<<10)); err != nil {
		return "", 0, err
	}
	sum = hex.EncodeToString(h.Sum(nil))
	for old := range s.hashes {
		if old.name == key.name {
			delete(s.hashes, old)
		}
	}
	s.hashes[key] = sum
	return sum, info.Size(), nil
}

// ServerFile is an archive waiting in the import folder.
type ServerFile struct {
	Filename       string          `json:"filename"`
	SizeBytes      int64           `json:"sizeBytes"`
	ModifiedAt     time.Time       `json:"modifiedAt"`
	SHA256         string          `json:"sha256"`
	PreviousImport *PreviousImport `json:"previousImport"`
}

// Files lists the archives in the import folder.
func (s *Service) Files(ctx context.Context) ([]ServerFile, error) {
	entries, err := os.ReadDir(s.Dir())
	if errors.Is(err, fs.ErrNotExist) {
		return []ServerFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []ServerFile{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !validName(entry.Name()) {
			continue
		}
		f, err := os.Open(filepath.Join(s.Dir(), entry.Name()))
		if err != nil {
			log.Printf("import: %v", err)
			continue
		}
		info, statErr := f.Stat()
		sum, size, hashErr := s.hash(ctx, f)
		_ = f.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err := errors.Join(statErr, hashErr); err != nil {
			log.Printf("import: %s: %v", entry.Name(), err)
			continue
		}
		previous, err := s.Previous(ctx, sum)
		if err != nil {
			return nil, err
		}
		out = append(out, ServerFile{
			Filename: entry.Name(), SizeBytes: size, ModifiedAt: info.ModTime(), SHA256: sum, PreviousImport: previous,
		})
	}
	slices.SortFunc(out, func(a, b ServerFile) int { return b.ModifiedAt.Compare(a.ModifiedAt) })
	return out, nil
}

var (
	// ErrNotFound means the named file or upload does not exist.
	ErrNotFound = errors.New("archive not found")
	// ErrTooLarge means a browser upload exceeded MaxUploadBytes.
	ErrTooLarge = errors.New("archive is too large to upload")
)

// Upload stores an archive sent through the browser and returns its token. It is deleted once imported, or after
// an hour.
func (s *Service) Upload(filename string, r io.Reader) (string, error) {
	filename = cleanFilename(filepath.Base(filename))
	if !strings.EqualFold(filepath.Ext(filename), ".zip") {
		return "", &InputError{"choose a .zip file"}
	}
	if err := os.MkdirAll(s.Dir(), 0o755); err != nil {
		return "", err
	}
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	token := hex.EncodeToString(random)
	target := filepath.Join(s.Dir(), uploadPrefix+token+".zip")
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.CopyBuffer(io.MultiWriter(f, h), io.LimitReader(r, MaxUploadBytes+1), make([]byte, 32<<10))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > MaxUploadBytes {
		err = ErrTooLarge
	}
	if err != nil {
		_ = os.Remove(target)
		return "", err
	}
	s.mu.Lock()
	s.uploads[token] = &upload{path: target, filename: filename, sha256: hex.EncodeToString(h.Sum(nil))}
	s.mu.Unlock()
	time.AfterFunc(uploadLifetime, func() { s.expire(token) })
	return token, nil
}

func (s *Service) expire(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.uploads[token]
	switch {
	case u == nil:
	case u.inUse:
		time.AfterFunc(uploadLifetime, func() { s.expire(token) })
	default:
		s.discardLocked(token)
	}
}

func (s *Service) discardLocked(token string) {
	if u := s.uploads[token]; u != nil {
		_ = os.Remove(u.path)
		delete(s.uploads, token)
	}
}

// Discard removes a browser upload that will not be imported.
func (s *Service) Discard(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.uploads[token]; u != nil && !u.inUse {
		s.discardLocked(token)
	}
}

// source is the archive a request is about.
type source struct {
	kind     string // "server" or "upload"
	filename string
	path     string
	token    string
}

func (s *Service) source(kind, filename, token string) (source, error) {
	switch kind {
	case "server":
		if !validName(filename) {
			return source{}, &InputError{"invalid file name"}
		}
		full := filepath.Join(s.Dir(), filename)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
			return source{}, ErrNotFound
		}
		if err != nil {
			return source{}, err
		}
		return source{kind: kind, filename: filename, path: full}, nil
	case "upload":
		s.mu.Lock()
		defer s.mu.Unlock()
		u := s.uploads[token]
		if u == nil {
			return source{}, &InputError{"the upload has expired; choose the file again"}
		}
		return source{kind: kind, filename: u.filename, path: u.path, token: token}, nil
	default:
		return source{}, &InputError{"source must be 'server' or 'upload'"}
	}
}

func (s *Service) sum(ctx context.Context, src source) (string, int64, error) {
	f, err := os.Open(src.path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	if src.kind == "upload" {
		s.mu.Lock()
		u := s.uploads[src.token]
		s.mu.Unlock()
		info, err := f.Stat()
		if err != nil || u == nil {
			return "", 0, errors.Join(err, ErrNotFound)
		}
		return u.sha256, info.Size(), nil
	}
	return s.hash(ctx, f)
}

// Inspection describes an archive before it is imported.
type Inspection struct {
	Source          string `json:"source"`
	Filename        string `json:"filename"`
	UploadToken     string `json:"uploadToken,omitempty"`
	SizeBytes       int64  `json:"sizeBytes"`
	SHA256          string `json:"sha256"`
	SpaceName       string `json:"spaceName"`
	SpaceKey        string `json:"spaceKey"`
	PageCount       int    `json:"pageCount"`
	AttachmentCount int    `json:"attachmentCount"`
	HomePageTitle   string `json:"homePageTitle,omitempty"`
	// HomePageEmpty says that unwrapping drops the home page, as it has no content of its own.
	HomePageEmpty  bool            `json:"homePageEmpty"`
	Warnings       []string        `json:"warnings"`
	PreviousImport *PreviousImport `json:"previousImport"`
}

// Inspect reads an archive. kind is "server" (with filename) or "upload" (with token).
func (s *Service) Inspect(ctx context.Context, kind, filename, token string) (*Inspection, error) {
	src, err := s.source(kind, filename, token)
	if err != nil {
		return nil, err
	}
	sum, size, err := s.sum(ctx, src)
	if err != nil {
		return nil, err
	}
	previous, err := s.Previous(ctx, sum)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(src.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	x, _, err := readExport(f, src.filename)
	if err != nil {
		return nil, err
	}
	p := buildPlan(x)
	out := &Inspection{
		Source: src.kind, Filename: src.filename, UploadToken: src.token, SizeBytes: size, SHA256: sum,
		SpaceName: x.SpaceName, SpaceKey: x.SpaceKey, PageCount: len(p.pages), AttachmentCount: len(p.files),
		PreviousImport: previous,
	}
	if home := x.home(); home != nil {
		out.HomePageTitle = home.Title
		out.HomePageEmpty = p.macroOnly(home) && !p.owns(home)
	}
	out.Warnings = slices.Clone(x.Warnings[:min(len(x.Warnings), maxWarnings)])
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	return out, nil
}

// StartRequest chooses what to import and where to.
type StartRequest struct {
	Source          string `json:"source"`
	Filename        string `json:"filename"`
	UploadToken     string `json:"uploadToken"`
	SpaceMode       string `json:"spaceMode"` // "new" or "existing"
	SpaceName       string `json:"spaceName"`
	SpaceID         string `json:"spaceId"`
	Visibility      string `json:"visibility"`
	UnwrapHome      bool   `json:"unwrapHome"`
	IgnoreDuplicate bool   `json:"ignoreDuplicate"`
}

// DuplicateError refuses a repeated import that wasn't confirmed.
type DuplicateError struct{ Previous *PreviousImport }

func (e *DuplicateError) Error() string { return "this archive has already been imported" }

// BusyError means another import is running.
type BusyError struct{ JobID string }

func (e *BusyError) Error() string { return "another import is running; wait for it to finish" }

// Start checks the request and begins the import in the background.
func (s *Service) Start(ctx context.Context, req StartRequest, userID string) (jobID string, err error) {
	switch req.Visibility {
	case "public", "authenticated", "private":
	default:
		return "", &InputError{"visibility must be 'public', 'authenticated' or 'private'"}
	}
	switch req.SpaceMode {
	case "new":
		if len([]rune(req.SpaceName)) > 200 || strings.ContainsRune(req.SpaceName, 0) {
			return "", &InputError{"space name is not valid"}
		}
	case "existing":
		var exists bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spaces WHERE id::text = $1)`, req.SpaceID).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return "", &InputError{"target space not found"}
		}
	default:
		return "", &InputError{"spaceMode must be 'new' or 'existing'"}
	}
	src, err := s.source(req.Source, req.Filename, req.UploadToken)
	if err != nil {
		return "", err
	}
	if id := s.ActiveJob(); id != "" {
		return "", &BusyError{id}
	}
	sum, _, err := s.sum(ctx, src)
	if err != nil {
		return "", err
	}
	if !req.IgnoreDuplicate {
		previous, err := s.Previous(ctx, sum)
		if err != nil {
			return "", err
		}
		if previous != nil {
			return "", &DuplicateError{previous}
		}
	}
	// Fail now, not in the background, if the archive is not an export.
	f, err := os.Open(src.path)
	if err != nil {
		return "", err
	}
	_, _, err = readExport(f, src.filename)
	_ = f.Close()
	if err != nil {
		return "", err
	}

	j := &job{state: JobState{
		ID: newUUID(), Status: StatusRunning, Phase: PhaseReading, Source: src.kind, Filename: src.filename, Warnings: []string{},
	}}
	s.mu.Lock()
	defer s.mu.Unlock()
	if id := s.activeLocked(); id != "" {
		return "", &BusyError{id}
	}
	if src.kind == "upload" {
		u := s.uploads[src.token]
		if u == nil {
			return "", &InputError{"the upload has expired; choose the file again"}
		}
		u.inUse = true
	}
	s.jobs = append(s.jobs, j)
	if len(s.jobs) > keptJobs {
		s.jobs = slices.Delete(s.jobs, 0, len(s.jobs)-keptJobs)
	}
	s.wg.Add(1)
	go s.work(j, src, sum, req, userID)
	return j.state.ID, nil
}

func (s *Service) work(j *job, src source, sum string, req StartRequest, userID string) {
	defer s.wg.Done()
	var err error
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("unexpected error: %v", r)
		}
		if src.kind == "upload" {
			s.mu.Lock()
			if err == nil {
				s.discardLocked(src.token)
			} else if u := s.uploads[src.token]; u != nil {
				u.inUse = false // kept for another try
			}
			s.mu.Unlock()
		}
		j.update(func(state *JobState) {
			if err != nil {
				log.Printf("import: %s failed: %v", src.filename, err)
				state.Status, state.Error = StatusFailed, err.Error()
				state.SpaceID, state.SpaceSlug = "", "" // rolled back
				return
			}
			state.Status, state.Phase = StatusCompleted, PhaseDone
		})
	}()
	err = s.run(s.ctx, j, src, sum, req, userID)
}

// JobState is the progress of an import.
type JobState struct {
	ID               string   `json:"id"`
	Status           string   `json:"status"`
	Phase            string   `json:"phase"`
	Source           string   `json:"source"`
	Filename         string   `json:"filename"`
	PagesTotal       int      `json:"pagesTotal"`
	PagesDone        int      `json:"pagesDone"`
	AttachmentsTotal int      `json:"attachmentsTotal"`
	AttachmentsDone  int      `json:"attachmentsDone"`
	SpaceID          string   `json:"spaceId"`
	SpaceSlug        string   `json:"spaceSlug"`
	SpaceName        string   `json:"spaceName"`
	Warnings         []string `json:"warnings"`
	Error            string   `json:"error"`
}

type job struct {
	mu      sync.Mutex
	state   JobState
	dropped int // warnings beyond maxWarnings
}

func (j *job) update(change func(*JobState)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	change(&j.state)
}

func (j *job) warn(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	j.mu.Lock()
	defer j.mu.Unlock()
	switch {
	case slices.Contains(j.state.Warnings, message):
	case len(j.state.Warnings) < maxWarnings:
		j.state.Warnings = append(j.state.Warnings, message)
	default:
		j.dropped++
	}
}

func (j *job) snapshot() JobState {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := j.state
	out.Warnings = slices.Clone(j.state.Warnings)
	if j.dropped > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf("and %d more warning(s)", j.dropped))
	}
	return out
}

// Job returns the state of a recent import.
func (s *Service) Job(id string) (JobState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if state := j.snapshot(); state.ID == id {
			return state, true
		}
	}
	return JobState{}, false
}

// ActiveJob is the ID of the running import, or "".
func (s *Service) ActiveJob() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeLocked()
}

func (s *Service) activeLocked() string {
	for _, j := range s.jobs {
		if state := j.snapshot(); state.Status == StatusRunning {
			return state.ID
		}
	}
	return ""
}
