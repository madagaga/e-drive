// Package jobs runs the long actions of the instance (bulk duplicate decisions, bulk trash restore and purge) in the
// background, one at a time, and keeps a record of them in the system database. A job is not resumed after a
// restart: it becomes "interrupted", and the actions it was made of are idempotent enough to be started again.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"e-drive/internal/domain"
)

const (
	// DefaultRetention is how long a finished job stays in the list.
	DefaultRetention = 3 * 24 * time.Hour
	// DefaultFlushEvery bounds how often the progress of a running job is written to the database.
	DefaultFlushEvery = time.Second
	// DefaultListed is the number of jobs GET /api/jobs returns.
	DefaultListed = 50
	// maxQueued bounds the jobs waiting for the worker.
	maxQueued = 20
	// closeTimeout is how long Close waits for the running job to stop.
	closeTimeout = 15 * time.Second
)

// ErrBusy is returned by Submit when too many jobs are waiting.
var ErrBusy = errors.New("too many jobs are waiting")

// Handler runs one job. It reports its progress and result through run and must return soon after ctx is
// canceled. Whatever result it set is kept, even when it fails or is canceled (an undo list stays useful).
type Handler func(ctx context.Context, run *Run) error

// Config groups the dependencies of a Runner.
type Config struct {
	Store     domain.JobStore
	Log       *slog.Logger
	Now       func() time.Time
	Retention time.Duration
	// FlushEvery bounds how often progress is persisted (default DefaultFlushEvery).
	FlushEvery time.Duration
	// OnFinish is called after a job reached a final status (optional).
	OnFinish func(domain.Job)
}

// Runner executes the submitted jobs one after the other on a single worker.
type Runner struct {
	cfg Config

	mu       sync.Mutex
	handlers map[string]Handler
	queue    []string
	live     map[string]*Run // queued and running jobs
	wake     chan struct{}

	started bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// New builds a runner. Register the handlers, then call Start.
func New(cfg Config) *Runner {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Retention <= 0 {
		cfg.Retention = DefaultRetention
	}
	if cfg.FlushEvery <= 0 {
		cfg.FlushEvery = DefaultFlushEvery
	}
	return &Runner{cfg: cfg, handlers: map[string]Handler{}, live: map[string]*Run{}, wake: make(chan struct{}, 1)}
}

// Register sets the handler of a kind of job. It must be called before Start.
func (r *Runner) Register(kind string, h Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[kind] = h
}

// Start turns the jobs a previous run left queued or running into interrupted ones, prunes the old ones and starts
// the worker. It returns when the worker runs; Close stops it. Calling Start twice does nothing.
func (r *Runner) Start(ctx context.Context) error {
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		return nil
	}
	r.started = true
	r.mu.Unlock()
	now := r.cfg.Now()
	if n, err := r.cfg.Store.InterruptJobs(ctx, now); err != nil {
		return fmt.Errorf("interrupt jobs: %w", err)
	} else if n > 0 {
		r.cfg.Log.Warn("jobs left over by the previous run were marked interrupted", "count", n)
	}
	if n, err := r.cfg.Store.PruneJobs(ctx, now.Add(-r.cfg.Retention)); err != nil {
		r.cfg.Log.Warn("cannot prune the old jobs", "err", err)
	} else if n > 0 {
		r.cfg.Log.Info("old jobs pruned", "count", n)
	}
	wctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.cancel = cancel
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		r.work(wctx)
	}()
	return nil
}

// Prune deletes the jobs that ended before the retention (the periodic maintenance calls it).
func (r *Runner) Prune(ctx context.Context) {
	if _, err := r.cfg.Store.PruneJobs(ctx, r.cfg.Now().Add(-r.cfg.Retention)); err != nil && ctx.Err() == nil {
		r.cfg.Log.Warn("cannot prune the old jobs", "err", err)
	}
}

// Close cancels the running job (it becomes interrupted), drops the queued ones and waits for the worker.
func (r *Runner) Close() {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(closeTimeout):
		r.cfg.Log.Warn("the job worker did not stop in time")
	}
}

func newID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Submit records a job and queues it. params is encoded as JSON.
func (r *Runner) Submit(ctx context.Context, kind string, params any) (domain.Job, error) {
	r.mu.Lock()
	_, ok := r.handlers[kind]
	started := r.started
	full := len(r.queue) >= maxQueued
	r.mu.Unlock()
	if !ok {
		return domain.Job{}, fmt.Errorf("unknown kind of job %q: %w", kind, domain.ErrInvalid)
	}
	if !started {
		return domain.Job{}, errors.New("the job runner is not started")
	}
	if full {
		return domain.Job{}, ErrBusy
	}
	pj, err := json.Marshal(params)
	if err != nil {
		return domain.Job{}, fmt.Errorf("encode job params: %w", err)
	}
	j := domain.Job{ID: newID(), Kind: kind, Status: domain.JobQueued, Params: pj, Result: []byte("{}"), CreatedAt: r.cfg.Now()}
	if err := r.cfg.Store.CreateJob(ctx, j); err != nil {
		return domain.Job{}, err
	}
	run := &Run{r: r, job: j}
	r.mu.Lock()
	r.live[j.ID] = run
	r.queue = append(r.queue, j.ID)
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
	return j, nil
}

// Get returns a job with its live progress.
func (r *Runner) Get(ctx context.Context, id string) (domain.Job, error) {
	r.mu.Lock()
	run := r.live[id]
	r.mu.Unlock()
	if run != nil {
		return run.snapshot(), nil
	}
	return r.cfg.Store.GetJob(ctx, id)
}

// List returns the most recent jobs, newest first, with the live progress of the active ones.
func (r *Runner) List(ctx context.Context, limit int) ([]domain.Job, error) {
	if limit <= 0 {
		limit = DefaultListed
	}
	jobs, err := r.cfg.Store.ListJobs(ctx, limit)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, j := range jobs {
		if run := r.live[j.ID]; run != nil {
			jobs[i] = run.snapshot()
		}
	}
	return jobs, nil
}

// Active reports whether a job is queued or running.
func (r *Runner) Active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.live) > 0
}

// Cancel stops a job: a queued one is canceled at once, a running one at its next check of the context. Canceling
// a finished job is an error.
func (r *Runner) Cancel(ctx context.Context, id string) (domain.Job, error) {
	r.mu.Lock()
	run := r.live[id]
	r.mu.Unlock()
	if run == nil {
		j, err := r.cfg.Store.GetJob(ctx, id)
		if err != nil {
			return j, err
		}
		return j, fmt.Errorf("job %q is already finished: %w", id, domain.ErrConflict)
	}
	if run.requestCancel() {
		run.finish(ctx, domain.JobCanceled, "")
	}
	return run.snapshot(), nil
}

func (r *Runner) next() (*Run, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(r.queue) > 0 {
		id := r.queue[0]
		r.queue = r.queue[1:]
		if run := r.live[id]; run != nil {
			return run, true
		}
	}
	return nil, false
}

func (r *Runner) work(ctx context.Context) {
	defer r.drain()
	for {
		run, ok := r.next()
		if !ok {
			select {
			case <-ctx.Done():
				return
			case <-r.wake:
				continue
			}
		}
		if ctx.Err() != nil {
			return
		}
		r.execute(ctx, run)
	}
}

// drain interrupts the jobs still queued when the worker stops.
func (r *Runner) drain() {
	r.mu.Lock()
	runs := make([]*Run, 0, len(r.live))
	for _, run := range r.live {
		runs = append(runs, run)
	}
	r.queue = nil
	r.mu.Unlock()
	for _, run := range runs {
		run.finish(context.Background(), domain.JobInterrupted, "")
	}
}

func (r *Runner) execute(ctx context.Context, run *Run) {
	r.mu.Lock()
	h := r.handlers[run.job.Kind]
	r.mu.Unlock()
	jctx, cancel := context.WithCancel(ctx)
	if !run.begin(cancel) { // canceled while it was queued
		cancel()
		run.finish(context.Background(), domain.JobCanceled, "")
		return
	}
	defer cancel()
	run.flush(context.Background())
	var err error
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("job panicked: %v", p)
				r.cfg.Log.Error("job panicked", "job", run.job.ID, "kind", run.job.Kind, "panic", p)
			}
		}()
		err = h(jctx, run)
	}()
	switch {
	case err == nil:
		run.finish(context.Background(), domain.JobDone, "")
	case run.canceledByUser():
		run.finish(context.Background(), domain.JobCanceled, "")
	case ctx.Err() != nil:
		run.finish(context.Background(), domain.JobInterrupted, "")
	default:
		r.cfg.Log.Warn("job failed", "job", run.job.ID, "kind", run.job.Kind, "err", err)
		run.finish(context.Background(), domain.JobFailed, firstLine(err.Error()))
	}
}

func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}

// Run is the view a handler has of its job: its parameters, and the progress and result it reports.
type Run struct {
	r *Runner

	mu         sync.Mutex
	job        domain.Job
	cancel     context.CancelFunc
	userCancel bool
	finished   bool
	bytesBase  int64
	partial    int64
	resultFn   func() any
	lastFlush  time.Time
}

func (u *Run) snapshot() domain.Job {
	u.mu.Lock()
	defer u.mu.Unlock()
	j := u.job
	j.BytesDone = u.bytesBase + u.partial
	return j
}

// Params returns the JSON parameters of the job.
func (u *Run) Params() json.RawMessage {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.job.Params
}

// SetTotal sets the number of items and bytes the job will process (0: unknown).
func (u *Run) SetTotal(items, bytes int64) {
	u.mu.Lock()
	u.job.Total, u.job.BytesTotal = items, bytes
	u.mu.Unlock()
	u.maybeFlush()
}

// AddTotal grows the expected number of items and bytes.
func (u *Run) AddTotal(items, bytes int64) {
	u.mu.Lock()
	u.job.Total += items
	u.job.BytesTotal += bytes
	u.mu.Unlock()
	u.maybeFlush()
}

// Advance records items fully processed, and the bytes of them: a partial copy in progress is then forgotten.
func (u *Run) Advance(items, bytes int64) {
	u.mu.Lock()
	u.job.Done += items
	u.bytesBase += bytes
	u.partial = 0
	u.mu.Unlock()
	u.maybeFlush()
}

// Copied records bytes copied so far of the item being processed (the callback of space.WithProgress); Advance
// resets it when the item is finished.
func (u *Run) Copied(n int64) {
	u.mu.Lock()
	u.partial += n
	u.mu.Unlock()
	u.maybeFlush()
}

// SetResult sets a function that builds the result of the job. It is called from the handler's goroutine when
// progress is persisted and when the job ends, so it needs no locking of its own as long as the handler is the only
// one to touch what it reads.
func (u *Run) SetResult(f func() any) {
	u.mu.Lock()
	u.resultFn = f
	u.mu.Unlock()
}

// requestCancel asks the job to stop. It returns true when the job had not started: the caller then ends it.
func (u *Run) requestCancel() (queued bool) {
	u.mu.Lock()
	u.userCancel = true
	c := u.cancel
	queued = u.job.Status == domain.JobQueued
	u.mu.Unlock()
	if c != nil {
		c()
	}
	return queued
}

func (u *Run) canceledByUser() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.userCancel
}

// begin marks the job running; it returns false when the job was canceled before.
func (u *Run) begin(cancel context.CancelFunc) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.userCancel {
		return false
	}
	u.cancel = cancel
	now := u.r.cfg.Now()
	u.job.Status = domain.JobRunning
	u.job.StartedAt = &now
	return true
}

func (u *Run) maybeFlush() {
	u.mu.Lock()
	due := u.job.Status == domain.JobRunning && u.r.cfg.Now().Sub(u.lastFlush) >= u.r.cfg.FlushEvery
	u.mu.Unlock()
	if due {
		u.flush(context.Background())
	}
}

// flush persists the progress (and the result built so far). It runs on the goroutine of the handler.
func (u *Run) flush(ctx context.Context) {
	u.mu.Lock()
	fn := u.resultFn
	u.mu.Unlock()
	var res []byte
	if fn != nil {
		b, err := json.Marshal(fn())
		if err != nil {
			u.r.cfg.Log.Warn("cannot encode the result of a job", "job", u.job.ID, "err", err)
		} else {
			res = b
		}
	}
	u.mu.Lock()
	if res != nil {
		u.job.Result = res
	}
	u.lastFlush = u.r.cfg.Now()
	j := u.job
	j.BytesDone = u.bytesBase + u.partial
	u.mu.Unlock()
	if err := u.r.cfg.Store.UpdateJob(ctx, j); err != nil {
		u.r.cfg.Log.Warn("cannot save the progress of a job", "job", j.ID, "err", err)
	}
}

// finish gives the job its final status, persists it and takes it out of the live set.
func (u *Run) finish(ctx context.Context, status, errText string) {
	u.mu.Lock()
	if u.finished {
		u.mu.Unlock()
		return
	}
	u.finished = true
	u.mu.Unlock()
	u.flush(ctx)
	u.mu.Lock()
	now := u.r.cfg.Now()
	u.job.Status, u.job.Error, u.job.FinishedAt = status, errText, &now
	u.job.BytesDone = u.bytesBase + u.partial
	j := u.job
	u.mu.Unlock()
	if err := u.r.cfg.Store.UpdateJob(ctx, j); err != nil {
		u.r.cfg.Log.Error("cannot save the end of a job", "job", j.ID, "err", err)
	}
	u.r.mu.Lock()
	delete(u.r.live, j.ID)
	u.r.mu.Unlock()
	if u.r.cfg.OnFinish != nil {
		u.r.cfg.OnFinish(j)
	}
}
