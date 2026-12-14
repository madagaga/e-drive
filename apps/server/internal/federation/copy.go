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
	"strconv"
	"strings"
	"sync"
	"time"

	"lukechampine.com/blake3"

	"e-drive/internal/domain"
)

// Copy job states.
const (
	CopyRunning  = domain.CopyRunning
	CopyDone     = domain.CopyDone
	CopyFailed   = domain.CopyFailed
	CopyCanceled = domain.CopyCanceled
)

const (
	// copyJobsListed is how many copy jobs the list returns (the newest ones).
	copyJobsListed = 100
	// copyJobsKeepFor is how long a finished copy job stays in the list.
	copyJobsKeepFor = 30 * 24 * time.Hour
	// copyFlushEvery bounds how often the progress of a running copy is written to the database.
	copyFlushEvery = 2 * time.Second
)

// CopyJob is the progress of a "Copy to my e-drive".
type CopyJob struct {
	ID       string `json:"id"`
	DiskID   string `json:"disk_id"`
	SpaceID  string `json:"space_id"`
	DestPath string `json:"dest_path"`
	State    string `json:"state"`
	Files    int    `json:"files"`   // files copied
	Skipped  int    `json:"skipped"` // files already in the space (same content), not copied again
	Failed   int    `json:"failed"`
	Folders  int    `json:"folders"`
	Bytes    int64  `json:"bytes"`
	Error    string `json:"error,omitempty"`
	// ErrorCode and ErrorParams are the translatable form of Error when the service wrote it itself (see CopyErrorCode).
	ErrorCode   string         `json:"error_code,omitempty"`
	ErrorParams map[string]any `json:"error_params,omitempty"`
	Started     time.Time      `json:"started_at"`
	Finished    *time.Time     `json:"finished_at,omitempty"`
}

// Texts that the service writes itself in CopyJob.Error.
const (
	copyInterrupted = "interrupted by a restart and could not be resumed: "
	copySomeFailed  = " files could not be copied" // after the count
)

// CopyErrorCode gives the stable code and parameters of the text of CopyJob.Error when the service wrote it itself:
// "copy.interrupted" (param error), "copy.someFailed" (param count), "copy.remoteGone" and "copy.remoteUnavailable".
// It returns "" for the free text of an underlying error.
func CopyErrorCode(text string) (code string, params map[string]any) {
	switch text {
	case ErrRemoteGone.Error():
		return "copy.remoteGone", map[string]any{}
	case ErrRemoteUnavailable.Error():
		return "copy.remoteUnavailable", map[string]any{}
	}
	if why, ok := strings.CutPrefix(text, copyInterrupted); ok {
		return "copy.interrupted", map[string]any{"error": why}
	}
	if n, ok := strings.CutSuffix(text, copySomeFailed); ok {
		if count, err := strconv.Atoi(n); err == nil {
			return "copy.someFailed", map[string]any{"count": count}
		}
	}
	return "", nil
}

func jobFromDomain(j domain.CopyJob) CopyJob {
	code, params := CopyErrorCode(j.Error)
	return CopyJob{ErrorCode: code, ErrorParams: params, ID: j.ID, DiskID: j.DiskID, SpaceID: j.SpaceID, DestPath: j.DestPath, State: j.State, Files: j.Files,
		Skipped: j.Skipped, Failed: j.Failed, Folders: j.Folders, Bytes: j.Bytes, Error: j.Error, Started: j.Started, Finished: j.Finished}
}

// liveJob is a copy running in this process: the freshest progress is here, the database is written at most every
// copyFlushEvery.
type liveJob struct {
	job      domain.CopyJob
	cancel   context.CancelFunc
	canceled bool // by the user (as opposed to the server stopping)
	flushed  time.Time
}

type jobRegistry struct {
	mu   sync.Mutex
	live map[string]*liveJob
	bg   context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup
}

func (r *jobRegistry) background() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bg == nil {
		r.bg, r.stop = context.WithCancel(context.Background())
	}
	return r.bg
}

// Close cancels the running copies (the server is stopping) and waits for them. Their jobs stay running in the
// database: they are resumed at the next start.
func (s *Service) Close() {
	s.jobs.mu.Lock()
	stop := s.jobs.stop
	s.jobs.mu.Unlock()
	if stop != nil {
		stop()
	}
	s.jobs.wg.Wait()
}

// persist writes a job, even when the context of the copy is over.
func (s *Service) persist(j domain.CopyJob) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.jobs.background()), 10*time.Second)
	defer cancel()
	if err := s.cfg.Store.UpdateCopyJob(ctx, j); err != nil {
		s.cfg.Log.Warn("saving a copy job failed", "job", j.ID, "err", err)
		return err
	}
	return nil
}

// updateJob changes the progress of a running copy and saves it now and then.
func (s *Service) updateJob(id string, f func(j *domain.CopyJob)) {
	s.jobs.mu.Lock()
	lj, ok := s.jobs.live[id]
	if !ok {
		s.jobs.mu.Unlock()
		return
	}
	f(&lj.job)
	now := s.now().UTC()
	lj.job.Updated = now
	var save *domain.CopyJob
	if now.Sub(lj.flushed) >= copyFlushEvery {
		lj.flushed = now
		c := lj.job
		save = &c
	}
	s.jobs.mu.Unlock()
	if save != nil {
		_ = s.persist(*save)
	}
}

// launch runs a job in the background.
func (s *Service) launch(d domain.RemoteDisk, job domain.CopyJob) {
	bg := s.jobs.background()
	jctx, cancel := context.WithCancel(bg)
	s.jobs.mu.Lock()
	if s.jobs.live == nil {
		s.jobs.live = map[string]*liveJob{}
	}
	if bg.Err() != nil { // closing: the job stays as it is and is resumed later
		s.jobs.mu.Unlock()
		cancel()
		return
	}
	s.jobs.live[job.ID] = &liveJob{job: job, cancel: cancel, flushed: s.now().UTC()}
	s.jobs.wg.Add(1)
	s.jobs.mu.Unlock()
	go func() {
		defer s.jobs.wg.Done()
		s.runCopy(jctx, d, job)
	}()
}

// StartCopy starts copying files or folders of a remote disk into a folder of one of the spaces, in the background.
// paths are relative to the share ("" is the whole share). Files whose content the space already has are skipped.
// The job is saved: after a restart it is resumed (ResumeCopies).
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
	now := s.now().UTC()
	job := domain.CopyJob{ID: id, DiskID: diskID, Paths: append([]string(nil), paths...), SpaceID: spaceID, DestPath: destPath,
		State: domain.CopyRunning, Started: now, Updated: now}
	if err := s.cfg.Store.CreateCopyJob(ctx, job); err != nil {
		return CopyJob{}, err
	}
	s.launch(d, job)
	return jobFromDomain(job), nil
}

// ResumeCopies restarts the copies a restart interrupted (jobs left queued or running). A copy skips the files the
// space already holds (same size and BLAKE3 hash), so running it again is safe and only does the remaining work; the
// counters start again from zero. A job that cannot be resumed (the share is gone, the space is unavailable) is marked
// failed with an "interrupted by a restart" error.
func (s *Service) ResumeCopies(ctx context.Context) error {
	jobs, err := s.cfg.Store.UnfinishedCopyJobs(ctx)
	if err != nil {
		return fmt.Errorf("list unfinished copies: %w", err)
	}
	for _, j := range jobs {
		s.jobs.mu.Lock()
		_, running := s.jobs.live[j.ID]
		s.jobs.mu.Unlock()
		if running {
			continue
		}
		s.resumeCopy(ctx, j)
	}
	return nil
}

func (s *Service) resumeCopy(ctx context.Context, j domain.CopyJob) {
	fail := func(why error) {
		now := s.now().UTC()
		j.State, j.Finished, j.Updated = domain.CopyFailed, &now, now
		j.Error = fmt.Sprintf(copyInterrupted+"%v", why)
		_ = s.persist(j)
		s.cfg.Log.Warn("copy interrupted by a restart could not be resumed", "job", j.ID, "err", why)
	}
	if s.cfg.Dest == nil {
		fail(errors.New("copying is not available"))
		return
	}
	d, err := s.cfg.Store.GetRemoteDisk(ctx, j.DiskID)
	if err != nil {
		fail(err)
		return
	}
	if d.State == domain.RemoteGone {
		fail(ErrRemoteGone)
		return
	}
	if err := s.cfg.Dest.Check(ctx, j.SpaceID, true); err != nil {
		fail(err)
		return
	}
	j.State, j.Error, j.Finished, j.Updated = domain.CopyRunning, "", nil, s.now().UTC()
	j.Files, j.Skipped, j.Failed, j.Folders, j.Bytes = 0, 0, 0, 0, 0
	if err := s.persist(j); err != nil {
		return
	}
	s.cfg.Log.Info("resuming a copy interrupted by a restart", "job", j.ID)
	s.launch(d, j)
}

// CopyJobs returns the known copy jobs, newest first.
func (s *Service) CopyJobs(ctx context.Context) ([]CopyJob, error) {
	stored, err := s.cfg.Store.ListCopyJobs(ctx, copyJobsListed)
	if err != nil {
		return nil, err
	}
	s.jobs.mu.Lock()
	defer s.jobs.mu.Unlock()
	out := make([]CopyJob, 0, len(stored))
	for _, j := range stored {
		if lj, ok := s.jobs.live[j.ID]; ok {
			j = lj.job
		}
		out = append(out, jobFromDomain(j))
	}
	return out, nil
}

// CopyJobByID returns one job (domain.ErrNotFound when unknown).
func (s *Service) CopyJobByID(ctx context.Context, id string) (CopyJob, error) {
	s.jobs.mu.Lock()
	lj, ok := s.jobs.live[id]
	var j domain.CopyJob
	if ok {
		j = lj.job
	}
	s.jobs.mu.Unlock()
	if ok {
		return jobFromDomain(j), nil
	}
	j, err := s.cfg.Store.GetCopyJob(ctx, id)
	if err != nil {
		return CopyJob{}, err
	}
	return jobFromDomain(j), nil
}

// CancelCopy stops a running copy.
func (s *Service) CancelCopy(ctx context.Context, id string) error {
	s.jobs.mu.Lock()
	lj, ok := s.jobs.live[id]
	if ok {
		lj.canceled = true
		lj.cancel()
	}
	s.jobs.mu.Unlock()
	if ok {
		return nil
	}
	j, err := s.cfg.Store.GetCopyJob(ctx, id)
	if err != nil {
		return err
	}
	if j.State == domain.CopyQueued || j.State == domain.CopyRunning { // not running in this process: nobody will end it
		now := s.now().UTC()
		j.State, j.Finished, j.Updated = domain.CopyCanceled, &now, now
		return s.cfg.Store.UpdateCopyJob(ctx, j)
	}
	return nil
}

// PruneCopies forgets the copy jobs that ended long ago.
func (s *Service) PruneCopies(ctx context.Context) error {
	n, err := s.cfg.Store.PruneCopyJobs(ctx, s.now().Add(-copyJobsKeepFor))
	if err != nil {
		return err
	}
	if n > 0 {
		s.cfg.Log.Info("forgot old copy jobs", "count", n)
	}
	return nil
}

// PruneNonces drops the replay-cache entries whose time window is over.
func (s *Service) PruneNonces(ctx context.Context) error {
	_, err := s.cfg.Store.PruneNonces(ctx, s.now())
	return err
}

func (s *Service) runCopy(ctx context.Context, d domain.RemoteDisk, job domain.CopyJob) {
	cp := jobFromDomain(job) // immutable fields only are read below
	defer func() {
		s.jobs.mu.Lock()
		if lj, ok := s.jobs.live[job.ID]; ok {
			lj.cancel()
		}
		s.jobs.mu.Unlock()
	}()
	var err error
	for _, p := range job.Paths {
		if err = s.copyPath(ctx, d, &cp, p, job.DestPath); err != nil {
			break
		}
	}
	s.jobs.mu.Lock()
	lj := s.jobs.live[job.ID]
	if errors.Is(err, context.Canceled) && !lj.canceled && s.jobs.bg.Err() != nil {
		// The server is stopping: the job stays running in the database and is resumed at the next start.
		delete(s.jobs.live, job.ID)
		s.jobs.mu.Unlock()
		return
	}
	now := s.now().UTC()
	j := &lj.job
	j.Finished, j.Updated = &now, now
	switch {
	case errors.Is(err, context.Canceled):
		j.State = CopyCanceled
	case err != nil:
		j.State, j.Error = CopyFailed, err.Error()
	case j.Failed > 0:
		j.State = CopyFailed
		if j.Error == "" {
			j.Error = fmt.Sprintf("%d"+copySomeFailed, j.Failed)
		}
	default:
		j.State = CopyDone
	}
	final := *j
	s.jobs.mu.Unlock()
	_ = s.persist(final) // while the job is still live: a reader never sees the stale state
	s.jobs.mu.Lock()
	delete(s.jobs.live, job.ID)
	s.jobs.mu.Unlock()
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
	s.updateJob(job.ID, func(j *domain.CopyJob) { j.Folders++ })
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
			s.updateJob(job.ID, func(j *domain.CopyJob) {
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
		s.updateJob(job.ID, func(j *domain.CopyJob) { j.Skipped++ })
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
	s.updateJob(job.ID, func(j *domain.CopyJob) { j.Files++; j.Bytes += n })
	return nil
}
