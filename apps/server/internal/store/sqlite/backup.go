package sqlite

import (
	"context"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.BackupStore = (*Store)(nil)

const backupTimeFormat = "2006-01-02T15:04:05.000Z"

// AddBackupRun implements domain.BackupStore.
func (s *Store) AddBackupRun(ctx context.Context, r domain.BackupRun) (int64, error) {
	res, err := s.writer.ExecContext(ctx,
		`INSERT INTO backup_runs (kind, started_at, finished_at, result, snapshot, bytes, error) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.Kind, r.StartedAt.UTC().Format(backupTimeFormat), r.FinishedAt.UTC().Format(backupTimeFormat), r.Result,
		r.Snapshot, r.Bytes, r.Error)
	if err != nil {
		return 0, fmt.Errorf("add backup run: %w", err)
	}
	return res.LastInsertId()
}

// ListBackupRuns implements domain.BackupStore.
func (s *Store) ListBackupRuns(ctx context.Context, kind string, limit int) ([]domain.BackupRun, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT id, kind, started_at, finished_at, result, snapshot, bytes, error FROM backup_runs WHERE kind = ? ORDER BY id DESC LIMIT ?`,
		kind, limit)
	if err != nil {
		return nil, fmt.Errorf("list backup runs: %w", err)
	}
	defer rows.Close()
	var out []domain.BackupRun
	for rows.Next() {
		var (
			r                 domain.BackupRun
			started, finished string
		)
		if err := rows.Scan(&r.ID, &r.Kind, &started, &finished, &r.Result, &r.Snapshot, &r.Bytes, &r.Error); err != nil {
			return nil, fmt.Errorf("scan backup run: %w", err)
		}
		r.StartedAt, _ = time.Parse(backupTimeFormat, started)
		r.FinishedAt, _ = time.Parse(backupTimeFormat, finished)
		out = append(out, r)
	}
	return out, rows.Err()
}

// PurgeBackupRuns implements domain.BackupStore.
func (s *Store) PurgeBackupRuns(ctx context.Context, keep int) error {
	_, err := s.writer.ExecContext(ctx,
		`DELETE FROM backup_runs WHERE id NOT IN (
		   SELECT id FROM backup_runs b WHERE (SELECT COUNT(*) FROM backup_runs c WHERE c.kind = b.kind AND c.id > b.id) < ?)`, keep)
	if err != nil {
		return fmt.Errorf("purge backup runs: %w", err)
	}
	return nil
}
