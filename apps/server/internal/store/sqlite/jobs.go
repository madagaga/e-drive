package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.JobStore = (*Store)(nil)

const jobSelect = `SELECT id, kind, status, done, total, bytes_done, bytes_total, params, result, error, created_at,
	started_at, finished_at FROM jobs`

func scanJob(row scanner) (domain.Job, error) {
	var j domain.Job
	var params, result, created string
	var started, finished sql.NullString
	if err := row.Scan(&j.ID, &j.Kind, &j.Status, &j.Done, &j.Total, &j.BytesDone, &j.BytesTotal, &params, &result,
		&j.Error, &created, &started, &finished); err != nil {
		return j, err
	}
	j.Params, j.Result = []byte(params), []byte(result)
	var err error
	if j.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return j, err
	}
	if j.StartedAt, err = parseOpt(started); err != nil {
		return j, err
	}
	j.FinishedAt, err = parseOpt(finished)
	return j, err
}

func optTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatFixed(*t)
}

func jsonOrEmpty(b []byte) string {
	if len(b) == 0 {
		return "{}"
	}
	return string(b)
}

// CreateJob implements domain.JobStore.
func (s *Store) CreateJob(ctx context.Context, j domain.Job) error {
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO jobs (id, kind, status, done, total, bytes_done, bytes_total, params, result, error, created_at, started_at, finished_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.Kind, j.Status, j.Done, j.Total, j.BytesDone, j.BytesTotal, jsonOrEmpty(j.Params), jsonOrEmpty(j.Result),
		j.Error, formatFixed(j.CreatedAt), optTime(j.StartedAt), optTime(j.FinishedAt))
	if err != nil {
		return fmt.Errorf("create job: %w", err)
	}
	return nil
}

// UpdateJob implements domain.JobStore.
func (s *Store) UpdateJob(ctx context.Context, j domain.Job) error {
	res, err := s.writer.ExecContext(ctx,
		`UPDATE jobs SET status = ?, done = ?, total = ?, bytes_done = ?, bytes_total = ?, result = ?, error = ?,
		 started_at = ?, finished_at = ? WHERE id = ?`,
		j.Status, j.Done, j.Total, j.BytesDone, j.BytesTotal, jsonOrEmpty(j.Result), j.Error,
		optTime(j.StartedAt), optTime(j.FinishedAt), j.ID)
	if err != nil {
		return fmt.Errorf("update job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("job %q: %w", j.ID, domain.ErrNotFound)
	}
	return nil
}

// GetJob implements domain.JobStore.
func (s *Store) GetJob(ctx context.Context, id string) (domain.Job, error) {
	j, err := scanJob(s.reader.QueryRowContext(ctx, jobSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return j, fmt.Errorf("job %q: %w", id, domain.ErrNotFound)
	}
	return j, err
}

// ListJobs implements domain.JobStore.
func (s *Store) ListJobs(ctx context.Context, limit int) ([]domain.Job, error) {
	rows, err := s.reader.QueryContext(ctx, jobSelect+` ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()
	var out []domain.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// InterruptJobs implements domain.JobStore.
func (s *Store) InterruptJobs(ctx context.Context, now time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx,
		`UPDATE jobs SET status = 'interrupted', finished_at = ? WHERE status IN ('queued', 'running')`, formatFixed(now))
	if err != nil {
		return 0, fmt.Errorf("interrupt jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// PruneJobs implements domain.JobStore.
func (s *Store) PruneJobs(ctx context.Context, before time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM jobs WHERE finished_at IS NOT NULL AND finished_at < ?`, formatFixed(before))
	if err != nil {
		return 0, fmt.Errorf("prune jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
