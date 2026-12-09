package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.ImportStore = (*Store)(nil)

const importTimeFormat = "2006-01-02T15:04:05.000Z"

func fmtImportTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(importTimeFormat)
}

func parseImportTime(s string) time.Time {
	t, _ := time.Parse(importTimeFormat, s)
	return t
}

const importJobColumns = `id, mode, dry_run, source, rules, status, created_at, started_at, finished_at, error, report`

func scanImportJob(row scanner) (domain.ImportJob, error) {
	var (
		j                          domain.ImportJob
		dry                        int
		created, started, finished string
	)
	if err := row.Scan(&j.ID, &j.Mode, &dry, &j.Source, &j.Rules, &j.Status, &created, &started, &finished, &j.Error, &j.Report); err != nil {
		return domain.ImportJob{}, err
	}
	j.DryRun = dry != 0
	j.CreatedAt, j.StartedAt, j.FinishedAt = parseImportTime(created), parseImportTime(started), parseImportTime(finished)
	return j, nil
}

// CreateImportJob implements domain.ImportStore.
func (s *Store) CreateImportJob(ctx context.Context, j domain.ImportJob) error {
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO import_jobs (`+importJobColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.Mode, boolInt(j.DryRun), j.Source, j.Rules, j.Status, fmtImportTime(j.CreatedAt), fmtImportTime(j.StartedAt),
		fmtImportTime(j.FinishedAt), j.Error, j.Report)
	if err != nil {
		return fmt.Errorf("create import job: %w", err)
	}
	return nil
}

// UpdateImportJob implements domain.ImportStore.
func (s *Store) UpdateImportJob(ctx context.Context, j domain.ImportJob) error {
	res, err := s.writer.ExecContext(ctx,
		`UPDATE import_jobs SET status = ?, started_at = ?, finished_at = ?, error = ?, report = ? WHERE id = ?`,
		j.Status, fmtImportTime(j.StartedAt), fmtImportTime(j.FinishedAt), j.Error, j.Report, j.ID)
	if err != nil {
		return fmt.Errorf("update import job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("import %q: %w", j.ID, domain.ErrNotFound)
	}
	return nil
}

// GetImportJob implements domain.ImportStore.
func (s *Store) GetImportJob(ctx context.Context, id string) (domain.ImportJob, error) {
	j, err := scanImportJob(s.reader.QueryRowContext(ctx, `SELECT `+importJobColumns+` FROM import_jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ImportJob{}, fmt.Errorf("import %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.ImportJob{}, fmt.Errorf("get import job: %w", err)
	}
	return j, nil
}

// ListImportJobs implements domain.ImportStore.
func (s *Store) ListImportJobs(ctx context.Context, limit int) ([]domain.ImportJob, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.reader.QueryContext(ctx,
		`SELECT `+importJobColumns+` FROM import_jobs ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list import jobs: %w", err)
	}
	defer rows.Close()
	var out []domain.ImportJob
	for rows.Next() {
		j, err := scanImportJob(rows)
		if err != nil {
			return nil, fmt.Errorf("scan import job: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// DeleteImportJob implements domain.ImportStore.
func (s *Store) DeleteImportJob(ctx context.Context, id string) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM import_jobs WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete import job: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("import %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// PurgeImportJobs implements domain.ImportStore.
func (s *Store) PurgeImportJobs(ctx context.Context, keep int) error {
	_, err := s.writer.ExecContext(ctx,
		`DELETE FROM import_jobs WHERE id NOT IN (SELECT id FROM import_jobs ORDER BY created_at DESC, id DESC LIMIT ?)`, keep)
	if err != nil {
		return fmt.Errorf("purge import jobs: %w", err)
	}
	return nil
}

// InterruptImportJobs implements domain.ImportStore.
func (s *Store) InterruptImportJobs(ctx context.Context) (int, error) {
	res, err := s.writer.ExecContext(ctx, `UPDATE import_jobs SET status = ? WHERE status = ?`, domain.ImportInterrupted, domain.ImportRunning)
	if err != nil {
		return 0, fmt.Errorf("interrupt import jobs: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// AddImportEntry implements domain.ImportStore.
func (s *Store) AddImportEntry(ctx context.Context, e domain.ImportEntry) error {
	_, err := s.writer.ExecContext(ctx,
		`INSERT OR REPLACE INTO import_entries (job_id, archive, path, size, outcome, album, space_id, node_uuid, dest, error)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.JobID, e.Archive, e.Path, e.Size, e.Outcome, e.Album, e.SpaceID, e.NodeUUID, e.Dest, e.Error)
	if err != nil {
		return fmt.Errorf("add import entry: %w", err)
	}
	return nil
}

// DeleteImportEntries implements domain.ImportStore.
func (s *Store) DeleteImportEntries(ctx context.Context, jobID string) error {
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM import_entries WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("delete import entries: %w", err)
	}
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM import_albums WHERE job_id = ?`, jobID); err != nil {
		return fmt.Errorf("delete import albums: %w", err)
	}
	return nil
}

// HasImportEntry implements domain.ImportStore.
func (s *Store) HasImportEntry(ctx context.Context, jobID, archive, path string) (bool, error) {
	var one int
	err := s.reader.QueryRowContext(ctx, `SELECT 1 FROM import_entries WHERE job_id = ? AND archive = ? AND path = ? AND outcome <> ?`, jobID, archive, path, domain.ImportOutcomeError).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look up import entry: %w", err)
	}
	return true, nil
}

// ImportTotals implements domain.ImportStore.
func (s *Store) ImportTotals(ctx context.Context, jobID string) ([]domain.ImportTotal, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT outcome, album, COUNT(*), COALESCE(SUM(size), 0) FROM import_entries WHERE job_id = ? GROUP BY outcome, album`, jobID)
	if err != nil {
		return nil, fmt.Errorf("total import entries: %w", err)
	}
	defer rows.Close()
	var out []domain.ImportTotal
	for rows.Next() {
		var t domain.ImportTotal
		if err := rows.Scan(&t.Outcome, &t.Album, &t.Count, &t.Bytes); err != nil {
			return nil, fmt.Errorf("scan import total: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ImportErrors implements domain.ImportStore.
func (s *Store) ImportErrors(ctx context.Context, jobID string, limit int) ([]domain.ImportEntry, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT archive, path, size, error FROM import_entries WHERE job_id = ? AND outcome = ? ORDER BY archive, path LIMIT ?`,
		jobID, domain.ImportOutcomeError, limit)
	if err != nil {
		return nil, fmt.Errorf("list import errors: %w", err)
	}
	defer rows.Close()
	var out []domain.ImportEntry
	for rows.Next() {
		e := domain.ImportEntry{JobID: jobID, Outcome: domain.ImportOutcomeError}
		if err := rows.Scan(&e.Archive, &e.Path, &e.Size, &e.Error); err != nil {
			return nil, fmt.Errorf("scan import error: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ForEachImportAlbumItem implements domain.ImportStore. Entries are read in pages so that the callback may use the
// database.
func (s *Store) ForEachImportAlbumItem(ctx context.Context, jobID string, fn func(domain.ImportAlbumItem) error) error {
	const page = 500
	var lastAlbum, lastPath, lastArchive string
	first := true
	for {
		var q string
		var args []any
		if first {
			q = `SELECT album, archive, path, space_id, node_uuid FROM import_entries WHERE job_id = ? AND album <> '' AND node_uuid <> ''
			     ORDER BY album, archive, path LIMIT ?`
			args = []any{jobID, page}
		} else {
			q = `SELECT album, archive, path, space_id, node_uuid FROM import_entries WHERE job_id = ? AND album <> '' AND node_uuid <> ''
			     AND (album, archive, path) > (?, ?, ?) ORDER BY album, archive, path LIMIT ?`
			args = []any{jobID, lastAlbum, lastArchive, lastPath, page}
		}
		rows, err := s.reader.QueryContext(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("list album items: %w", err)
		}
		var items []domain.ImportAlbumItem
		for rows.Next() {
			var it domain.ImportAlbumItem
			if err := rows.Scan(&it.Album, &lastArchive, &lastPath, &it.SpaceID, &it.NodeUUID); err != nil {
				rows.Close()
				return fmt.Errorf("scan album item: %w", err)
			}
			lastAlbum = it.Album
			items = append(items, it)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, it := range items {
			if err := fn(it); err != nil {
				return err
			}
		}
		if len(items) < page {
			return nil
		}
		first = false
	}
}

// GetImportAlbumID implements domain.ImportStore.
func (s *Store) GetImportAlbumID(ctx context.Context, jobID, name string) (string, error) {
	var id string
	err := s.reader.QueryRowContext(ctx, `SELECT album_id FROM import_albums WHERE job_id = ? AND name = ?`, jobID, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get import album: %w", err)
	}
	return id, nil
}

// SetImportAlbumID implements domain.ImportStore.
func (s *Store) SetImportAlbumID(ctx context.Context, jobID, name, albumID string) error {
	_, err := s.writer.ExecContext(ctx, `INSERT OR REPLACE INTO import_albums (job_id, name, album_id) VALUES (?, ?, ?)`, jobID, name, albumID)
	if err != nil {
		return fmt.Errorf("set import album: %w", err)
	}
	return nil
}
