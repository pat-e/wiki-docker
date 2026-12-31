package backup

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

const MaxUploadBytes = 512 << 20
const maxManifest = 64 << 10

var ErrTooLarge = errors.New("upload exceeds 512 MiB. Copy the file to the import directory instead")

type File struct {
	Filename   string    `json:"filename"`
	SizeBytes  int64     `json:"sizeBytes"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

type Source struct {
	Source      string `json:"source"`
	Filename    string `json:"filename"`
	UploadToken string `json:"uploadToken,omitempty"`
}

type Inspection struct {
	Source
	SizeBytes int64    `json:"sizeBytes"`
	Manifest  Manifest `json:"manifest"`
}

func fileInfo(i fs.FileInfo) File { return File{i.Name(), i.Size(), i.ModTime()} }

func validName(name string) bool {
	return name == filepath.Base(name) && !strings.Contains(name, "..") && !strings.ContainsAny(name, "\\\x00\r\n") && strings.EqualFold(filepath.Ext(name), ".7z")
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected a real data directory")
	}
	return nil
}

func (s *Service) Files(source string) ([]File, error) {
	files := []File{}
	if source != "backup" && source != "import" {
		return nil, ErrInvalid
	}
	info, err := os.Lstat(s.path(source))
	if errors.Is(err, fs.ErrNotExist) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrInvalid
	}
	entries, err := os.ReadDir(s.path(source))
	if errors.Is(err, fs.ErrNotExist) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !validName(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			files = append(files, fileInfo(info))
		}
	}
	slices.SortFunc(files, func(a, b File) int {
		if a.ModifiedAt.Equal(b.ModifiedAt) {
			return strings.Compare(b.Filename, a.Filename)
		}
		return b.ModifiedAt.Compare(a.ModifiedAt)
	})
	return files, nil
}

func (s *Service) Open(src Source) (*os.File, error) {
	if (src.Source != "backup" && src.Source != "import") || !validName(src.Filename) {
		return nil, ErrInvalid
	}
	dir := s.path(src.Source)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, ErrInvalid
	}
	f, err := os.OpenFile(filepath.Join(dir, src.Filename), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrInvalid
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, ErrInvalid
	}
	return f, nil
}

func (s *Service) Delete(ctx context.Context, name string) error {
	tx, finish, err := s.begin(ctx, "delete", pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer finish()
	f, err := s.Open(Source{Source: "backup", Filename: name})
	if err != nil {
		return err
	}
	defer f.Close()
	if err := os.Remove(f.Name()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type upload struct {
	path  string
	timer *time.Timer
}

func (s *Service) Close() {
	s.uploads.Range(func(key, value any) bool {
		if v, ok := s.uploads.LoadAndDelete(key); ok {
			u := v.(*upload)
			u.timer.Stop()
			os.Remove(u.path)
		}
		return true
	})
}

func (s *Service) Upload(ctx context.Context, name string, r io.Reader) (Inspection, error) {
	if !validName(name) {
		return Inspection{}, ErrInvalid
	}
	f, err := os.CreateTemp("", "wiki-restore-*.7z")
	if err != nil {
		return Inspection{}, err
	}
	defer f.Close()
	keep := false
	defer func() {
		if !keep {
			os.Remove(f.Name())
		}
	}()
	n, err := io.Copy(f, io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return Inspection{}, err
	}
	if n > MaxUploadBytes {
		return Inspection{}, ErrTooLarge
	}
	token := rand.Text()
	result, err := inspect(ctx, Source{Source: "upload", Filename: name, UploadToken: token}, f)
	if err != nil {
		return Inspection{}, err
	}
	u := &upload{path: f.Name()}
	u.timer = time.AfterFunc(time.Hour, func() {
		if _, ok := s.uploads.LoadAndDelete(token); ok {
			os.Remove(u.path)
		}
	})
	s.uploads.Store(token, u)
	keep = true
	return result, nil
}

func (s *Service) openRestore(src Source) (*os.File, error) {
	if src.Source != "upload" {
		return s.Open(src)
	}
	v, ok := s.uploads.LoadAndDelete(src.UploadToken)
	if !ok {
		return nil, ErrInvalid
	}
	u := v.(*upload)
	u.timer.Stop()
	defer os.Remove(u.path)
	return os.Open(u.path)
}

func seven(ctx context.Context, args ...string) *exec.Cmd {
	bin, err := exec.LookPath("7zz")
	if err != nil {
		bin = "7z"
	}
	return exec.CommandContext(ctx, bin, args...)
}

// Only read from the already-open descriptor. 7-Zip never gets to create
// paths or links on disk, even for an archive with a deceptive listing.
func stream(ctx context.Context, f *os.File, args []string, read func(io.Reader) error) error {
	cmd := seven(ctx, args...)
	cmd.ExtraFiles = []*os.File{f}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	err = read(stdout)
	if err != nil {
		_ = cmd.Process.Kill()
	}
	if waitErr := cmd.Wait(); err == nil && waitErr != nil {
		return ErrInvalid
	}
	return err
}

type entry struct {
	name string
	size int64
	crc  uint32
}

func entries(ctx context.Context, f *os.File) ([]entry, error) {
	var files []entry
	seen := map[string]bool{}
	err := stream(ctx, f, []string{"l", "-ba", "-slt", "-t7z", "/proc/self/fd/3"}, func(r io.Reader) error {
		scan := bufio.NewScanner(r)
		fields := map[string]string{}
		for scan.Scan() {
			line := scan.Text()
			if line != "" {
				key, value, ok := strings.Cut(line, " = ")
				if _, duplicate := fields[key]; !ok || duplicate || len(fields) > 32 {
					return ErrInvalid
				}
				fields[key] = value
				continue
			}
			if len(fields) == 0 {
				continue
			}
			name := fields["Path"]
			if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00\r\n") || seen[name] || fields["Encrypted"] != "-" {
				return ErrInvalid
			}
			seen[name] = true
			attr := strings.Fields(fields["Attributes"])
			dir := len(attr) > 0 && strings.Contains(attr[0], "D")
			if len(attr) > 1 && !(dir && strings.HasPrefix(attr[1], "d") || !dir && strings.HasPrefix(attr[1], "-")) {
				return ErrInvalid
			}
			if dir {
				if name != "uploads" && !strings.HasPrefix(name, "uploads/") {
					return ErrInvalid
				}
			} else {
				if name != "manifest.json" && name != "database.json" && !strings.HasPrefix(name, "uploads/") {
					return ErrInvalid
				}
				size, err := strconv.ParseInt(fields["Size"], 10, 64)
				if err != nil || size < 0 || name == "manifest.json" && size > maxManifest {
					return ErrInvalid
				}
				crc, err := strconv.ParseUint(fields["CRC"], 16, 32)
				if err != nil && size != 0 {
					return ErrInvalid
				}
				files = append(files, entry{name, size, uint32(crc)})
			}
			clear(fields)
		}
		if len(fields) != 0 || !seen["manifest.json"] || !seen["database.json"] {
			return ErrInvalid
		}
		return scan.Err()
	})
	return files, err
}

func parseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if len(data) > maxManifest || json.Unmarshal(data, &m) != nil || m.FormatVersion != 1 || m.CreatedAt.IsZero() || m.Stats.Users < 1 {
		return m, ErrInvalid
	}
	return m, nil
}

func (s *Service) Inspect(ctx context.Context, src Source) (Inspection, error) {
	f, err := s.Open(src)
	if err != nil {
		return Inspection{}, err
	}
	defer f.Close()
	src.UploadToken = ""
	return inspect(ctx, src, f)
}

func inspect(ctx context.Context, src Source, f *os.File) (Inspection, error) {
	info, err := f.Stat()
	if err != nil {
		return Inspection{}, err
	}
	result := Inspection{Source: src, SizeBytes: info.Size()}
	if _, err := entries(ctx, f); err != nil {
		return Inspection{}, err
	}
	err = stream(ctx, f, []string{"x", "-so", "-t7z", "/proc/self/fd/3", "manifest.json"}, func(r io.Reader) error {
		data, err := io.ReadAll(io.LimitReader(r, maxManifest+1))
		if err != nil {
			return err
		}
		result.Manifest, err = parseManifest(data)
		return err
	})
	return result, err
}

func extract(ctx context.Context, f *os.File, stage string) (Manifest, error) {
	files, err := entries(ctx, f)
	if err != nil {
		return Manifest{}, err
	}
	// Even a small compressed upload can expand past the available space.
	var disk syscall.Statfs_t
	if err := syscall.Statfs(stage, &disk); err != nil {
		return Manifest{}, err
	}
	available := disk.Bavail * uint64(disk.Bsize)
	for _, file := range files {
		if uint64(file.size) > available {
			return Manifest{}, errors.New("insufficient space to extract backup")
		}
		available -= uint64(file.size)
	}
	if err := os.Mkdir(filepath.Join(stage, "uploads"), 0700); err != nil {
		return Manifest{}, err
	}
	err = stream(ctx, f, []string{"x", "-so", "-t7z", "/proc/self/fd/3"}, func(r io.Reader) error {
		for _, file := range files {
			path := filepath.Join(stage, file.name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			sum := crc32.NewIEEE()
			if err := copyFile(path, io.TeeReader(r, sum), file.size); err != nil {
				return err
			}
			if sum.Sum32() != file.crc {
				return ErrInvalid
			}
		}
		if n, err := io.CopyN(io.Discard, r, 1); n != 0 || err != io.EOF {
			return ErrInvalid
		}
		return nil
	})
	if err != nil {
		return Manifest{}, err
	}
	data, err := os.ReadFile(filepath.Join(stage, "manifest.json"))
	if err != nil {
		return Manifest{}, err
	}
	m, err := parseManifest(data)
	if m.Stats.UploadFiles != len(files)-2 {
		return Manifest{}, ErrInvalid
	}
	return m, err
}
