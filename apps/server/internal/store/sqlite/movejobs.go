package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.MoveJobStore = (*Store)(nil)

const moveJobSelect = `SELECT id, src_space_id, dest_space_id, dest_path, items, state, files, folders, failed, bytes, error,
	error_code, error_params, origin, created_at, updated_at, finished_at FROM move_jobs`

func scanMoveJob(row scanner) (domain.MoveJob, error) {
	var j domain.MoveJob
	var items, params, created, updated string
	var finished sql.NullString
	if err := row.Scan(&j.ID, &j.SrcSpaceID, &j.DestSpaceID, &j.DestPath, &items, &j.State, &j.Files, &j.Folders, &j.Failed,
		&j.Bytes, &j.Error, &j.ErrorCode, &params, &j.Origin, &created, &updated, &finished); err != nil {
		return j, err
	}
	if err := json.Unmarshal([]byte(items), &j.Items); err != nil {
		return j, fmt.Errorf("decode move items: %w", err)
	}
	if params != "" {
		if err := json.Unmarshal([]byte(params), &j.ErrorParams); err != nil {
			return j, fmt.Errorf("decode move error params: %w", err)
		}
	}
	var err error
	if j.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return j, err
	}
	if j.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return j, err
	}
	j.FinishedAt, err = parseOpt(finished)
	return j, err
}

func encodeParams(p map[string]any) (string, error) {
	if len(p) == 0 {
		return "", nil
	}
	b, err := json.Marshal(p)
	return string(b), err
}

// CreateMoveJob implements domain.MoveJobStore.
func (s *Store) CreateMoveJob(ctx context.Context, j domain.MoveJob) error {
	items, err := json.Marshal(j.Items)
	if err != nil {
		return fmt.Errorf("encode move items: %w", err)
	}
	params, err := encodeParams(j.ErrorParams)
	if err != nil {
		return fmt.Errorf("encode move error params: %w", err)
	}
	_, err = s.writer.ExecContext(ctx, `INSERT INTO move_jobs (id, src_space_id, dest_space_id, dest_path, items, state, files, folders,
		failed, bytes, error, error_code, error_params, origin, created_at, updated_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.SrcSpaceID, j.DestSpaceID, j.DestPath, string(items), j.State, j.Files, j.Folders, j.Failed, j.Bytes, j.Error,
		j.ErrorCode, params, j.Origin, formatFixed(j.CreatedAt), formatFixed(j.UpdatedAt), nullTime(j.FinishedAt))
	if err != nil {
		return fmt.Errorf("insert move job: %w", err)
	}
	return nil
}

// UpdateMoveJob implements domain.MoveJobStore.
func (s *Store) UpdateMoveJob(ctx context.Context, j domain.MoveJob) error {
	params, err := encodeParams(j.ErrorParams)
	if err != nil {
		return fmt.Errorf("encode move error params: %w", err)
	}
	res, err := s.writer.ExecContext(ctx, `UPDATE move_jobs SET state = ?, files = ?, folders = ?, failed = ?, bytes = ?, error = ?,
		error_code = ?, error_params = ?, updated_at = ?, finished_at = ? WHERE id = ?`,
		j.State, j.Files, j.Folders, j.Failed, j.Bytes, j.Error, j.ErrorCode, params, formatFixed(j.UpdatedAt),
		nullTime(j.FinishedAt), j.ID)
	if err != nil {
		return fmt.Errorf("update move job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("move job %q: %w", j.ID, domain.ErrNotFound)
	}
	return nil
}

// GetMoveJob implements domain.MoveJobStore.
func (s *Store) GetMoveJob(ctx context.Context, id string) (domain.MoveJob, error) {
	j, err := scanMoveJob(s.reader.QueryRowContext(ctx, moveJobSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return j, fmt.Errorf("move job %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return j, fmt.Errorf("query move job: %w", err)
	}
	return j, nil
}

func (s *Store) queryMoveJobs(ctx context.Context, q string, args ...any) ([]domain.MoveJob, error) {
	rows, err := s.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list move jobs: %w", err)
	}
	defer rows.Close()
	var out []domain.MoveJob
	for rows.Next() {
		j, err := scanMoveJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan move job: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ListMoveJobs implements domain.MoveJobStore.
func (s *Store) ListMoveJobs(ctx context.Context, limit int) ([]domain.MoveJob, error) {
	return s.queryMoveJobs(ctx, moveJobSelect+` ORDER BY created_at DESC, id LIMIT ?`, limit)
}

// UnfinishedMoveJobs implements domain.MoveJobStore.
func (s *Store) UnfinishedMoveJobs(ctx context.Context) ([]domain.MoveJob, error) {
	return s.queryMoveJobs(ctx, moveJobSelect+` WHERE state IN ('queued', 'running') ORDER BY created_at, id`)
}

// PruneMoveJobs implements domain.MoveJobStore.
func (s *Store) PruneMoveJobs(ctx context.Context, cutoff time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM move_jobs WHERE finished_at IS NOT NULL AND finished_at < ?`, formatFixed(cutoff))
	if err != nil {
		return 0, fmt.Errorf("prune move jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// GetMoveFile implements domain.MoveJobStore.
func (s *Store) GetMoveFile(ctx context.Context, jobID, srcPath string) (domain.MoveFile, error) {
	f := domain.MoveFile{JobID: jobID, SrcPath: srcPath}
	err := s.reader.QueryRowContext(ctx, `SELECT dest_path, phase, size, mtime, hash FROM move_job_files WHERE job_id = ? AND src_path = ?`,
		jobID, srcPath).Scan(&f.DestPath, &f.Phase, &f.Size, &f.Mtime, &f.Hash)
	if errors.Is(err, sql.ErrNoRows) {
		return f, fmt.Errorf("move file %q: %w", srcPath, domain.ErrNotFound)
	}
	if err != nil {
		return f, fmt.Errorf("query move file: %w", err)
	}
	return f, nil
}

// PutMoveFile implements domain.MoveJobStore.
func (s *Store) PutMoveFile(ctx context.Context, f domain.MoveFile) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO move_job_files (job_id, src_path, dest_path, phase, size, mtime, hash)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (job_id, src_path) DO UPDATE SET dest_path = excluded.dest_path,
		phase = excluded.phase, size = excluded.size, mtime = excluded.mtime, hash = excluded.hash`,
		f.JobID, f.SrcPath, f.DestPath, f.Phase, f.Size, f.Mtime, f.Hash)
	if err != nil {
		return fmt.Errorf("put move file: %w", err)
	}
	return nil
}
