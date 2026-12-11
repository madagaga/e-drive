package federation

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"

	"lukechampine.com/blake3"

	"e-drive/internal/domain"
)

// Copy job states.
const (
	CopyRunning  = "running"
	CopyDone     = "done"
	CopyFailed   = "failed"
	CopyCanceled = "canceled"
)

// maxJobsKept is how many finished copy jobs stay in memory.
const maxJobsKept = 20

// CopyJob is the progress of a "Copy to my e-drive".
type CopyJob struct {
	ID       string     `json:"id"`
	DiskID   string     `json:"disk_id"`
	SpaceID  string     `json:"space_id"`
	DestPath string     `json:"dest_path"`
	State    string     `json:"state"`
	Files    int        `json:"files"`   // files copied
	Skipped  int        `json:"skipped"` // files already in the space (same content), not copied again
	Failed   int        `json:"failed"`
	Folders  int        `json:"folders"`
	Bytes    int64      `json:"bytes"`
	Error    string     `json:"error,omitempty"`
	Started  time.Time  `json:"started_at"`
	Finished *time.Time `json:"finished_at,omitempty"`

	cancel context.CancelFunc
}

type jobRegistry struct {
	mu    sync.Mutex
	jobs  map[string]*CopyJob
	order []string
	bg    context.Context
	stop  context.CancelFunc
}

func (r *jobRegistry) background() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bg == nil {
		r.bg, r.stop = context.WithCancel(context.Background())
	}
	return r.bg
}

// snapshot returns a copy of a job, safe to hand out.
func (r *jobRegistry) snapshot(id string) (CopyJob, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, ok := r.jobs[id]
	if !ok {
		return CopyJob{}, false
	}
	c := *j
	c.cancel = nil
	return c, true
}

func (r *jobRegistry) update(id string, f func(j *CopyJob)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j, ok := r.jobs[id]; ok {
		f(j)
	}
}

// Close cancels the running copies (the server is stopping).
func (s *Service) Close() {
	s.jobs.mu.Lock()
	stop := s.jobs.stop
	s.jobs.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// StartCopy starts copying files or folders of a remote disk into a folder of one of the spaces, in the background.
// paths are relative to the share ("" is the whole share). Files whose content the space already has are skipped.
func (s *Service) StartCopy(ctx context.Context, diskID string, paths []string, spaceID, destPath string) (CopyJob, error) {
	if s.cfg.Dest == nil {
		return CopyJob{}, fmt.Errorf("copying is not available: %w", domain.ErrInvalid)
	}
	if len(paths) == 0 {
		return CopyJob{}, fmt.Errorf("nothing to copy: %w", domain.ErrInvalid)
	}
	d, err := s.cfg.Store.GetRemoteDisk(ctx, diskID)
	if err != nil {
		return CopyJob{}, err
	}
	if d.State == domain.RemoteGone {
		return CopyJob{}, ErrRemoteGone
	}
	if err := s.cfg.Dest.Check(ctx, spaceID, true); err != nil {
		return CopyJob{}, err
	}
	id, err := newID()
	if err != nil {
		return CopyJob{}, err
	}
	bg := s.jobs.background()
	jctx, cancel := context.WithCancel(bg)
	job := &CopyJob{ID: id, DiskID: diskID, SpaceID: spaceID, DestPath: destPath, State: CopyRunning, Started: s.now().UTC(), cancel: cancel}
	s.jobs.mu.Lock()
	if s.jobs.jobs == nil {
		s.jobs.jobs = map[string]*CopyJob{}
	}
	s.jobs.jobs[id] = job
	s.jobs.order = append(s.jobs.order, id)
	for len(s.jobs.order) > maxJobsKept { // forget the oldest finished one
		old := s.jobs.order[0]
		if j := s.jobs.jobs[old]; j != nil && j.State == CopyRunning {
			break
		}
		delete(s.jobs.jobs, old)
		s.jobs.order = s.jobs.order[1:]
	}
	s.jobs.mu.Unlock()
	go s.runCopy(jctx, d, paths, job)
	c, _ := s.jobs.snapshot(id)
	return c, nil
}

// CopyJobs returns the known copy jobs, newest first.
func (s *Service) CopyJobs() []CopyJob {
	s.jobs.mu.Lock()
	ids := append([]string(nil), s.jobs.order...)
	s.jobs.mu.Unlock()
	out := make([]CopyJob, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- {
		if j, ok := s.jobs.snapshot(ids[i]); ok {
			out = append(out, j)
		}
	}
	return out
}

// CopyJobByID returns one job (domain.ErrNotFound when unknown).
func (s *Service) CopyJobByID(id string) (CopyJob, error) {
	if j, ok := s.jobs.snapshot(id); ok {
		return j, nil
	}
	return CopyJob{}, fmt.Errorf("copy %q: %w", id, domain.ErrNotFound)
}

// CancelCopy stops a running copy.
func (s *Service) CancelCopy(id string) error {
	s.jobs.mu.Lock()
	defer s.jobs.mu.Unlock()
	j, ok := s.jobs.jobs[id]
	if !ok {
		return fmt.Errorf("copy %q: %w", id, domain.ErrNotFound)
	}
	if j.cancel != nil {
		j.cancel()
	}
	return nil
}

func (s *Service) runCopy(ctx context.Context, d domain.RemoteDisk, paths []string, job *CopyJob) {
	defer job.cancel()
	var err error
	for _, p := range paths {
		if err = s.copyPath(ctx, d, job, p, job.DestPath); err != nil {
			break
		}
	}
	now := s.now().UTC()
	s.jobs.update(job.ID, func(j *CopyJob) {
		j.Finished = &now
		switch {
		case errors.Is(err, context.Canceled):
			j.State = CopyCanceled
		case err != nil:
			j.State, j.Error = CopyFailed, err.Error()
		case j.Failed > 0:
			j.State = CopyFailed
			if j.Error == "" {
				j.Error = fmt.Sprintf("%d files could not be copied", j.Failed)
			}
		default:
			j.State = CopyDone
		}
	})
}

// fatal reports the errors that end the whole job (the share is gone or unreachable), as opposed to the ones that only
// fail one file.
func fatal(err error) bool {
	return errors.Is(err, ErrRemoteGone) || errors.Is(err, ErrRemoteUnavailable) || errors.Is(err, context.Canceled)
}

func (s *Service) copyPath(ctx context.Context, d domain.RemoteDisk, job *CopyJob, rel, destFolder string) error {
	l, err := s.RemoteList(ctx, d, rel)
	if err != nil {
		return err
	}
	if l.Node.Kind == domain.KindFile {
		return s.copyFile(ctx, d, job, rel, l.Node, destFolder)
	}
	here := path.Join(destFolder, l.Node.Name)
	if err := s.cfg.Dest.EnsureDir(ctx, job.SpaceID, here); err != nil {
		return err
	}
	s.jobs.update(job.ID, func(j *CopyJob) { j.Folders++ })
	for _, e := range l.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		child := path.Join(rel, e.Name)
		var cerr error
		if e.Kind == domain.KindFolder {
			cerr = s.copyPath(ctx, d, job, child, here)
		} else {
			cerr = s.copyFile(ctx, d, job, child, e, here)
		}
		if cerr != nil {
			if fatal(cerr) {
				return cerr
			}
			s.jobs.update(job.ID, func(j *CopyJob) {
				j.Failed++
				if j.Error == "" {
					j.Error = fmt.Sprintf("%s: %v", child, cerr)
				}
			})
		}
	}
	return nil
}

// sameContent reports whether the space already holds a file of that size and hash.
func (s *Service) sameContent(ctx context.Context, spaceID string, size int64, hash string) bool {
	cands, err := s.cfg.Dest.FilesOfSize(ctx, spaceID, size)
	if err != nil {
		return false
	}
	for _, p := range cands {
		if h, err := s.cfg.Dest.HashFile(ctx, spaceID, p, size); err == nil && h == hash {
			return true
		}
	}
	return false
}

func (s *Service) copyFile(ctx context.Context, d domain.RemoteDisk, job *CopyJob, rel string, e Entry, destFolder string) error {
	skip := func() error {
		s.jobs.update(job.ID, func(j *CopyJob) { j.Skipped++ })
		return nil
	}
	if e.Hash != "" && s.sameContent(ctx, job.SpaceID, e.Size, e.Hash) {
		return skip()
	}
	if err := s.cfg.Dest.EnsureDir(ctx, job.SpaceID, destFolder); err != nil {
		return err
	}
	tmpDir := filepath.Join(s.cfg.StateDir, "tmp", "fed-copy")
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(tmpDir, "copy-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	resp, err := s.RemoteContent(ctx, d, rel, http.Header{})
	if err != nil {
		tmp.Close()
		return err
	}
	h := blake3.New(32, nil)
	n, err := io.Copy(io.MultiWriter(tmp, h), resp.Body)
	resp.Body.Close()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("download: %w", err)
	}
	if s.sameContent(ctx, job.SpaceID, n, hex.EncodeToString(h.Sum(nil))) {
		return skip()
	}
	mod, _ := time.Parse(time.RFC3339Nano, e.Mtime)
	if err := s.cfg.Dest.Ingest(ctx, job.SpaceID, destFolder, e.Name, tmp.Name(), mod); err != nil {
		return err
	}
	s.jobs.update(job.ID, func(j *CopyJob) { j.Files++; j.Bytes += n })
	return nil
}
