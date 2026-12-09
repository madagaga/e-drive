package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// SnapshotInfo is one complete snapshot of the destination.
type SnapshotInfo struct {
	Name   string
	At     time.Time
	Latest bool
}

// SnapshotSpace is a space present in a snapshot.
type SnapshotSpace struct {
	ID   string
	Name string // the current name of the space, the id when the space no longer exists
}

// savedDestination returns the destination of the saved configuration.
func (s *Service) savedDestination(ctx context.Context) (destination, Config, error) {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return nil, cfg, err
	}
	if cfg.Dest == "" {
		return nil, cfg, fmt.Errorf("no backup destination is configured: %w", domain.ErrNotFound)
	}
	d, err := s.destination(ctx, cfg)
	return d, cfg, err
}

// Snapshots lists the complete snapshots of the destination, newest first.
func (s *Service) Snapshots(ctx context.Context) ([]SnapshotInfo, error) {
	d, _, err := s.savedDestination(ctx)
	if err != nil {
		return nil, err
	}
	names, err := completeSnapshots(ctx, d)
	if err != nil {
		return nil, err
	}
	latest, _ := d.ReadFile(ctx, "latest")
	out := make([]SnapshotInfo, 0, len(names))
	for i := len(names) - 1; i >= 0; i-- {
		at, _ := ParseSnapshotName(names[i])
		out = append(out, SnapshotInfo{Name: names[i], At: at, Latest: names[i] == latest})
	}
	return out, nil
}

func checkSnapshot(name string) error {
	if !IsSnapshotName(name) {
		return invalid("invalid snapshot name %q", name)
	}
	return nil
}

// SnapshotSpaces lists the spaces a snapshot holds.
func (s *Service) SnapshotSpaces(ctx context.Context, snapshot string) ([]SnapshotSpace, error) {
	if err := checkSnapshot(snapshot); err != nil {
		return nil, err
	}
	d, _, err := s.savedDestination(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := d.ListDir(ctx, "snapshots/"+snapshot+"/spaces")
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	if spaces, err := s.cfg.Spaces.List(ctx); err == nil {
		for _, sp := range spaces {
			names[sp.ID] = sp.Name
		}
	}
	var out []SnapshotSpace
	for _, e := range entries {
		if !e.Dir || ValidateID(e.Name) != nil {
			continue
		}
		n := names[e.Name]
		if n == "" {
			n = e.Name
		}
		out = append(out, SnapshotSpace{ID: e.Name, Name: n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func snapshotPath(snapshot, spaceID, rel string) (string, error) {
	if err := checkSnapshot(snapshot); err != nil {
		return "", err
	}
	if err := ValidateID(spaceID); err != nil {
		return "", err
	}
	rel, err := cleanRel(rel)
	if err != nil {
		return "", err
	}
	p := "snapshots/" + snapshot + "/spaces/" + spaceID
	if rel != "" {
		p += "/" + rel
	}
	return p, nil
}

// Browse lists a folder of a space inside a snapshot: folders first, then files by name.
func (s *Service) Browse(ctx context.Context, snapshot, spaceID, rel string) ([]Entry, error) {
	p, err := snapshotPath(snapshot, spaceID, rel)
	if err != nil {
		return nil, err
	}
	d, _, err := s.savedDestination(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := d.ListDir(ctx, p)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

// RestoreResult is the outcome of Restore.
type RestoreResult struct {
	// Folder is the folder of the space the items were restored into ("Restored 2026-12-08").
	Folder  string
	Files   int
	Bytes   int64
	Skipped int // links and entries whose name the space refuses
}

// maxRestoreFiles bounds one restore, so that a request cannot run for hours.
const maxRestoreFiles = 50_000

// Restore copies a file or folder of a snapshot into the space under a new folder "Restored <date of the
// snapshot>". It never overwrites: an existing name gets a numeric suffix. The space must be writable.
func (s *Service) Restore(ctx context.Context, snapshot, spaceID, rel string) (RestoreResult, error) {
	var res RestoreResult
	p, err := snapshotPath(snapshot, spaceID, rel)
	if err != nil {
		return res, err
	}
	if s.cfg.Writer == nil {
		return res, fmt.Errorf("restoring is not available: %w", domain.ErrConflict)
	}
	d, _, err := s.savedDestination(ctx)
	if err != nil {
		return res, err
	}
	spaces, err := s.cfg.Spaces.List(ctx)
	if err != nil {
		return res, err
	}
	var sp *domain.Space
	for i := range spaces {
		if spaces[i].ID == spaceID {
			sp = &spaces[i]
		}
	}
	if sp == nil {
		return res, fmt.Errorf("space %s: %w", spaceID, domain.ErrNotFound)
	}
	if sp.Status != domain.SpaceActive {
		return res, fmt.Errorf("space %q is not available: %w", sp.Name, domain.ErrConflict)
	}
	if sp.IsReadOnly() {
		return res, fmt.Errorf("space %q is read-only: %w", sp.Name, domain.ErrReadOnly)
	}
	at, _ := ParseSnapshotName(snapshot)
	res.Folder = "Restored " + at.Format("2006-01-02")
	crel, _ := cleanRel(rel)
	base := path.Base(crel)
	if crel == "" {
		base = sp.Name
	}

	srcPath, consume, cleanup, err := s.fetch(ctx, d, p)
	if err != nil {
		return res, err
	}
	defer cleanup()
	fi, err := os.Lstat(srcPath)
	if err != nil {
		return res, fmt.Errorf("%s is not in this snapshot: %w", rel, domain.ErrNotFound)
	}
	if err := s.ensureDir(ctx, spaceID, "", res.Folder); err != nil {
		return res, err
	}
	tmp := filepath.Join(s.cfg.StateDir, "tmp", "restore")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return res, err
	}
	w := &walker{s: s, spaceID: spaceID, tmp: tmp, consume: consume, res: &res}
	return res, w.walk(ctx, srcPath, fi, res.Folder, base)
}

// fetch makes the item readable on this machine: the local snapshot itself (read in place), or a copy brought by
// rsync into a temporary folder (consumed as it is restored).
func (s *Service) fetch(ctx context.Context, d destination, rel string) (srcPath string, consume bool, cleanup func(), err error) {
	if ld, ok := d.(localDest); ok {
		p, err := ld.resolve(rel)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, func() {}, fmt.Errorf("not in this snapshot: %w", domain.ErrNotFound)
		}
		return p, false, func() {}, err
	}
	if err := os.MkdirAll(filepath.Join(s.cfg.StateDir, "tmp", "backup"), 0o700); err != nil {
		return "", false, nil, err
	}
	stage, err := os.MkdirTemp(filepath.Join(s.cfg.StateDir, "tmp", "backup"), "restore-*")
	if err != nil {
		return "", false, nil, err
	}
	cleanup = func() { _ = os.RemoveAll(stage) }
	// Without a trailing slash rsync creates <stage>/<name>, for a file as for a folder.
	job := rsyncJob{src: d.Target(rel), dst: filepath.ToSlash(stage) + "/", rsh: d.RSH()}
	if stderr, err := s.cfg.Runner.Run(ctx, "rsync", job.args(), nil); err != nil && exitCode(err) != 24 {
		cleanup()
		return "", false, nil, fmt.Errorf("fetch from the backup: %w: %s", err, stderr)
	}
	return filepath.Join(stage, path.Base(rel)), true, cleanup, nil
}

func (s *Service) ensureDir(ctx context.Context, spaceID, parent, name string) error {
	err := s.cfg.Writer.Mkdir(ctx, spaceID, parent, name)
	if err == nil || errors.Is(err, domain.ErrReadOnly) {
		return err
	}
	if errors.Is(err, domain.ErrConflict) { // exists (or differs only by case): use it
		return nil
	}
	return err
}

type walker struct {
	s       *Service
	spaceID string
	tmp     string
	consume bool
	res     *RestoreResult
}

func (w *walker) walk(ctx context.Context, src string, fi os.FileInfo, parent, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		w.res.Skipped++
		return nil
	case fi.IsDir():
		if err := w.s.ensureDir(ctx, w.spaceID, parent, name); err != nil {
			if errors.Is(err, domain.ErrInvalid) {
				w.res.Skipped++
				return nil
			}
			return err
		}
		des, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range des {
			cfi, err := os.Lstat(filepath.Join(src, de.Name()))
			if err != nil {
				continue
			}
			if err := w.walk(ctx, filepath.Join(src, de.Name()), cfi, path.Join(parent, name), de.Name()); err != nil {
				return err
			}
		}
		return nil
	case fi.Mode().IsRegular():
		if w.res.Files >= maxRestoreFiles {
			return fmt.Errorf("too many files for one restore (limit %d), restore a smaller folder: %w", maxRestoreFiles, domain.ErrInvalid)
		}
		in := src
		if !w.consume {
			c, err := copyToTemp(src, w.tmp)
			if err != nil {
				return err
			}
			in = c
		}
		err := w.s.cfg.Writer.Ingest(ctx, w.spaceID, path.Join(parent), name, in)
		if err != nil {
			_ = os.Remove(in) // not consumed
			if errors.Is(err, domain.ErrInvalid) {
				w.res.Skipped++
				return nil
			}
			return err
		}
		w.res.Files++
		w.res.Bytes += fi.Size()
	}
	return nil
}

func copyToTemp(src, dir string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, "item-*")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(out.Name())
		return "", err
	}
	if err := out.Close(); err != nil {
		os.Remove(out.Name())
		return "", err
	}
	return out.Name(), nil
}
