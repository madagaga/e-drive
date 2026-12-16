package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/jobs"
	"e-drive/internal/store/sqlite"
)

func newStore(t *testing.T) *sqlite.Store {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func newRunner(t *testing.T, st domain.JobStore, now func() time.Time) *jobs.Runner {
	t.Helper()
	r := jobs.New(jobs.Config{Store: st, Now: now, FlushEvery: time.Millisecond})
	t.Cleanup(r.Close)
	return r
}

func waitFor(t *testing.T, r *jobs.Runner, id string, ok func(domain.Job) bool) domain.Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, err := r.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if ok(j) {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach the expected state", id)
	return domain.Job{}
}

func finished(j domain.Job) bool { return j.Finished() }

func TestJobDoneKeepsProgressAndResult(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	r := newRunner(t, st, nil)
	r.Register("count", func(ctx context.Context, run *jobs.Run) error {
		var p struct{ N int }
		if err := json.Unmarshal(run.Params(), &p); err != nil {
			return err
		}
		run.SetTotal(int64(p.N), 100)
		done := 0
		run.SetResult(func() any { return map[string]int{"done": done} })
		for i := 0; i < p.N; i++ {
			done++
			run.Advance(1, 10)
		}
		return nil
	})
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	j, err := r.Submit(ctx, "count", map[string]int{"N": 10})
	if err != nil || j.Status != domain.JobQueued {
		t.Fatalf("submit: %+v %v", j, err)
	}
	j = waitFor(t, r, j.ID, finished)
	if j.Status != domain.JobDone || j.Done != 10 || j.Total != 10 || j.BytesDone != 100 || j.BytesTotal != 100 {
		t.Fatalf("job = %+v", j)
	}
	if string(j.Result) != `{"done":10}` || j.StartedAt == nil || j.FinishedAt == nil {
		t.Fatalf("result=%s started=%v finished=%v", j.Result, j.StartedAt, j.FinishedAt)
	}
	// What the store holds is the same.
	saved, err := st.GetJob(ctx, j.ID)
	if err != nil || saved.Status != domain.JobDone || saved.Done != 10 || string(saved.Result) != `{"done":10}` {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	if r.Active() {
		t.Fatal("runner still active")
	}
	if _, err := r.Submit(ctx, "nope", nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unknown kind: %v", err)
	}
}

func TestJobFailedKeepsTheResultSoFar(t *testing.T) {
	ctx := context.Background()
	r := newRunner(t, newStore(t), nil)
	r.Register("boom", func(ctx context.Context, run *jobs.Run) error {
		run.SetResult(func() any { return map[string]string{"partial": "yes"} })
		return errors.New("disk on fire\nsecond line")
	})
	r.Register("panic", func(ctx context.Context, run *jobs.Run) error { panic("oops") })
	_ = r.Start(ctx)
	j, _ := r.Submit(ctx, "boom", nil)
	j = waitFor(t, r, j.ID, finished)
	if j.Status != domain.JobFailed || j.Error != "disk on fire" || string(j.Result) != `{"partial":"yes"}` {
		t.Fatalf("job = %+v", j)
	}
	p, _ := r.Submit(ctx, "panic", nil)
	p = waitFor(t, r, p.ID, finished)
	if p.Status != domain.JobFailed {
		t.Fatalf("a panicking job must fail, got %+v", p)
	}
}

func TestJobCancelRunningAndQueued(t *testing.T) {
	ctx := context.Background()
	r := newRunner(t, newStore(t), nil)
	started := make(chan struct{})
	r.Register("wait", func(ctx context.Context, run *jobs.Run) error {
		run.SetResult(func() any { return map[string]bool{"partial": true} })
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	r.Register("noop", func(ctx context.Context, run *jobs.Run) error { return nil })
	_ = r.Start(ctx)
	first, _ := r.Submit(ctx, "wait", nil)
	second, _ := r.Submit(ctx, "noop", nil) // waits behind the first one
	<-started
	if j := waitFor(t, r, first.ID, func(j domain.Job) bool { return j.Status == domain.JobRunning }); j.StartedAt == nil {
		t.Fatalf("running job without start time: %+v", j)
	}
	// The queued job is canceled at once and never runs.
	if j, err := r.Cancel(ctx, second.ID); err != nil || j.Status != domain.JobCanceled {
		t.Fatalf("cancel queued: %+v %v", j, err)
	}
	if _, err := r.Cancel(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	j := waitFor(t, r, first.ID, finished)
	if j.Status != domain.JobCanceled || string(j.Result) != `{"partial":true}` {
		t.Fatalf("canceled job = %+v", j)
	}
	if j := waitFor(t, r, second.ID, finished); j.Status != domain.JobCanceled || j.StartedAt != nil {
		t.Fatalf("queued job = %+v", j)
	}
	if _, err := r.Cancel(ctx, first.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("canceling a finished job: %v", err)
	}
	if _, err := r.Cancel(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("canceling a missing job: %v", err)
	}
}

func TestJobsRunOneAfterTheOther(t *testing.T) {
	ctx := context.Background()
	r := newRunner(t, newStore(t), nil)
	running, maxRunning := 0, 0
	r.Register("seq", func(ctx context.Context, run *jobs.Run) error {
		running++
		maxRunning = max(maxRunning, running)
		time.Sleep(10 * time.Millisecond)
		running--
		return nil
	})
	_ = r.Start(ctx)
	var ids []string
	for range 4 {
		j, err := r.Submit(ctx, "seq", nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, j.ID)
	}
	for _, id := range ids {
		waitFor(t, r, id, finished)
	}
	if maxRunning != 1 {
		t.Fatalf("%d jobs ran at the same time", maxRunning)
	}
}

func TestJobsLeftByARestartAreInterruptedAndOldOnesPruned(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	mk := func(id, status string, finishedAgo time.Duration) {
		j := domain.Job{ID: id, Kind: "x", Status: status, CreatedAt: now.Add(-finishedAgo - time.Minute)}
		if finishedAgo > 0 {
			f := now.Add(-finishedAgo)
			j.FinishedAt = &f
		}
		if err := st.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	mk("running", domain.JobRunning, 0)
	mk("queued", domain.JobQueued, 0)
	mk("old", domain.JobDone, 5*24*time.Hour)
	mk("recent", domain.JobDone, time.Hour)

	r := jobs.New(jobs.Config{Store: st, Now: func() time.Time { return now }, Retention: 3 * 24 * time.Hour})
	defer r.Close()
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"running", "queued"} {
		j, err := st.GetJob(ctx, id)
		if err != nil || j.Status != domain.JobInterrupted || j.FinishedAt == nil {
			t.Fatalf("%s = %+v, %v", id, j, err)
		}
	}
	if _, err := st.GetJob(ctx, "old"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the old job must be pruned: %v", err)
	}
	if _, err := st.GetJob(ctx, "recent"); err != nil {
		t.Fatalf("the recent job must stay: %v", err)
	}
	list, err := r.List(ctx, 0)
	if err != nil || len(list) != 3 {
		t.Fatalf("list = %d jobs, %v", len(list), err)
	}
}

func TestCloseInterruptsTheRunningJob(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	r := jobs.New(jobs.Config{Store: st})
	started := make(chan struct{})
	r.Register("wait", func(ctx context.Context, run *jobs.Run) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	_ = r.Start(ctx)
	j, _ := r.Submit(ctx, "wait", nil)
	queued, _ := r.Submit(ctx, "wait", nil)
	<-started
	r.Close()
	for _, id := range []string{j.ID, queued.ID} {
		saved, err := st.GetJob(ctx, id)
		if err != nil || saved.Status != domain.JobInterrupted {
			t.Fatalf("%s = %+v, %v", id, saved, err)
		}
	}
}
