package domain

import (
	"context"
	"encoding/json"
	"time"
)

// Job statuses.
const (
	JobQueued      = "queued"
	JobRunning     = "running"
	JobDone        = "done"
	JobFailed      = "failed"
	JobCanceled    = "canceled"
	JobInterrupted = "interrupted"
)

// Job is a long action run in the background by the job runner (a batch of duplicate decisions, a bulk restore of
// the trash...). Params and Result are JSON documents whose shape belongs to the kind of job.
type Job struct {
	ID     string
	Kind   string
	Status string

	// Progress: items done out of Total (0 when unknown), and bytes done out of BytesTotal (0 when unknown).
	Done       int64
	Total      int64
	BytesDone  int64
	BytesTotal int64

	Params json.RawMessage
	Result json.RawMessage
	Error  string

	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
}

// Finished tells whether the job reached a final status.
func (j Job) Finished() bool {
	switch j.Status {
	case JobDone, JobFailed, JobCanceled, JobInterrupted:
		return true
	}
	return false
}

// JobStore persists the jobs (system database).
type JobStore interface {
	CreateJob(ctx context.Context, j Job) error
	// UpdateJob rewrites the mutable fields of a job: status, progress, result, error and the timestamps.
	UpdateJob(ctx context.Context, j Job) error
	GetJob(ctx context.Context, id string) (Job, error)
	// ListJobs returns the most recently created jobs, newest first.
	ListJobs(ctx context.Context, limit int) ([]Job, error)
	// InterruptJobs turns the queued and running jobs into interrupted ones (a restart ended them) and returns how
	// many there were.
	InterruptJobs(ctx context.Context, now time.Time) (int, error)
	// PruneJobs deletes the finished jobs that ended before the given time and returns how many there were.
	PruneJobs(ctx context.Context, before time.Time) (int, error)
}
