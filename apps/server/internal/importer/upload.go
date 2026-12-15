package importer

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// uploadKeep is how long an uploaded archive that no job used up stays on the disk.
const uploadKeep = 7 * 24 * time.Hour

// DefaultMaxUpload is the largest zip archive that may be uploaded (a Takeout part is 50 GiB at most).
const DefaultMaxUpload int64 = 256 << 30

var uploadIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// UploadInfo describes an uploaded archive waiting for an import.
type UploadInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// uploadsDir holds the uploaded archives: <state>/tmp/import/uploads/<id>/{archive.zip,meta.json}. It is under the
// state folder, never inside a space.
func (s *Service) uploadsDir() string {
	return filepath.Join(s.cfg.StateDir, "tmp", "import", "uploads")
}

// extractDir holds the archives of the running job, extracted: <state>/tmp/import/extract/<job>/<name>.
func (s *Service) extractDir(job string) string {
	return filepath.Join(s.cfg.StateDir, "tmp", "import", "extract", job)
}

func (s *Service) uploadPath(id string) (dir string, err error) {
	if !uploadIDRe.MatchString(id) {
		return "", fmt.Errorf("invalid upload id: %w", domain.ErrInvalid)
	}
	return filepath.Join(s.uploadsDir(), id), nil
}

func readUploadMeta(dir string) (UploadInfo, error) {
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return UploadInfo{}, err
	}
	var u UploadInfo
	if err := json.Unmarshal(b, &u); err != nil {
		return UploadInfo{}, err
	}
	return u, nil
}

// SaveUpload stores an archive streamed from body (size is the announced size, -1 when unknown) and returns its id,
// to use in SourceSpec.Uploads. The data is copied to disk as it arrives; it must be a zip archive. The free space is
// checked first when the size is known, and the size is bounded by MaxUpload.
func (s *Service) SaveUpload(ctx context.Context, name string, size int64, body io.Reader) (UploadInfo, error) {
	name = SanitizeName(filepath.Base(strings.ReplaceAll(name, `\`, "/")))
	if name == "" || name == "." {
		return UploadInfo{}, fmt.Errorf("the archive needs a name: %w", domain.ErrInvalid)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".zip") {
		return UploadInfo{}, fmt.Errorf("%q is not a .zip archive: %w", name, domain.ErrInvalid)
	}
	lim := s.cfg.MaxUpload
	if size > lim {
		return UploadInfo{}, fmt.Errorf("the archive is %d bytes and the limit is %d: %w", size, lim, domain.ErrInvalid)
	}
	s.pruneUploads()
	root := s.uploadsDir()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return UploadInfo{}, fmt.Errorf("create upload folder: %w", err)
	}
	if size > 0 {
		if avail, err := s.cfg.Free(root); err == nil && avail >= 0 && size+freeReserve > avail {
			return UploadInfo{}, fmt.Errorf("not enough room for the archive: %d bytes are needed and %d are free: %w", size+freeReserve, avail, domain.ErrConflict)
		}
	}
	id := newID()
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return UploadInfo{}, fmt.Errorf("create upload: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir)
		}
	}()
	dst := filepath.Join(dir, "archive.zip")
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return UploadInfo{}, fmt.Errorf("create archive file: %w", err)
	}
	n, err := copyCtx(ctx, f, io.LimitReader(body, lim+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return UploadInfo{}, fmt.Errorf("receive archive: %w", err)
	}
	if n > lim {
		return UploadInfo{}, fmt.Errorf("the archive is larger than %d bytes: %w", lim, domain.ErrInvalid)
	}
	if size >= 0 && n != size {
		return UploadInfo{}, fmt.Errorf("the archive is incomplete: %d of %d bytes received: %w", n, size, domain.ErrInvalid)
	}
	if err := checkZip(dst, n); err != nil {
		return UploadInfo{}, err
	}
	info := UploadInfo{ID: id, Name: name, Size: n, CreatedAt: s.cfg.Now().UTC()}
	meta, _ := json.Marshal(info)
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o600); err != nil {
		return UploadInfo{}, fmt.Errorf("store archive description: %w", err)
	}
	ok = true
	return info, nil
}

// checkZip makes sure p is a readable zip archive (its central directory parses).
func checkZip(p string, size int64) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := zip.NewReader(f, size); err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return fmt.Errorf("the file is not a readable zip archive: %w", domain.ErrInvalid)
	}
	return nil
}

// DeleteUpload removes an uploaded archive that was not imported. It is an error while a job runs on it.
func (s *Service) DeleteUpload(id string) error {
	dir, err := s.uploadPath(id)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("upload %s: %w", id, domain.ErrNotFound)
	}
	s.mu.Lock()
	busy := s.cur != nil && s.cur.uses[id]
	s.mu.Unlock()
	if busy {
		return fmt.Errorf("the archive is being imported: %w", domain.ErrConflict)
	}
	return os.RemoveAll(dir)
}

// pruneUploads removes the archives nobody imported in a while (an abandoned upload, a simulation never followed up).
func (s *Service) pruneUploads() {
	entries, err := os.ReadDir(s.uploadsDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) <= uploadKeep {
			continue
		}
		s.mu.Lock()
		busy := s.cur != nil && s.cur.uses[e.Name()]
		s.mu.Unlock()
		if !busy {
			_ = os.RemoveAll(filepath.Join(s.uploadsDir(), e.Name()))
		}
	}
}

// sweepExtracted removes the extracted archives a stopped server left behind: they are rebuilt when a job resumes.
func (s *Service) sweepExtracted() {
	_ = os.RemoveAll(filepath.Join(s.cfg.StateDir, "tmp", "import", "extract"))
}

// uploadSource extracts uploaded zip archives into folders of the state folder and hands them to the job as trees.
type uploadSource struct {
	s   *Service
	job string
}

func (u uploadSource) Acquire(ctx context.Context, spec SourceSpec, progress func(string, int64, int64)) ([]LocalArchive, error) {
	var out []LocalArchive
	seen := map[string]int{}
	for i, id := range spec.Uploads {
		dir, err := u.s.uploadPath(id)
		if err != nil {
			return nil, err
		}
		meta, err := readUploadMeta(dir)
		if err != nil {
			return nil, fmt.Errorf("the uploaded archive %d is gone (upload it again): %w", i+1, domain.ErrNotFound)
		}
		if progress != nil {
			progress(meta.Name, 0, meta.Size)
		}
		// The folder is named after the archive: a plain archive keeps its name as the top folder of its files.
		base := SanitizeName(strings.TrimSuffix(meta.Name, filepath.Ext(meta.Name)))
		if n := seen[base]; n > 0 {
			base = fmt.Sprintf("%s-%d", base, n+1)
		}
		seen[base]++
		dest := filepath.Join(u.s.extractDir(u.job), base)
		st, err := ExtractZip(ctx, filepath.Join(dir, "archive.zip"), dest, u.s.cfg.Limits, u.s.cfg.Free, freeReserve)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", meta.Name, err)
		}
		u.s.cfg.Log.Info("archive extracted", "job", u.job, "archive", meta.Name, "files", st.Files, "bytes", st.Bytes)
		out = append(out, LocalArchive{Name: meta.Name, Path: dest, Tree: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Release does nothing: Cleanup removes the files whatever the outcome of the job.
func (uploadSource) Release([]LocalArchive) {}

// cleanup removes what the job extracted and, unless keepUploads is set, the archives it was given.
func (u uploadSource) cleanup(spec SourceSpec, keepUploads bool) {
	if err := os.RemoveAll(u.s.extractDir(u.job)); err != nil {
		u.s.cfg.Log.Warn("cannot remove the extracted archives", "job", u.job, "err", err)
	}
	if keepUploads {
		return
	}
	for _, id := range spec.Uploads {
		if dir, err := u.s.uploadPath(id); err == nil {
			if err := os.RemoveAll(dir); err != nil {
				u.s.cfg.Log.Warn("cannot remove the uploaded archive", "upload", id, "err", err)
			}
		}
	}
}
