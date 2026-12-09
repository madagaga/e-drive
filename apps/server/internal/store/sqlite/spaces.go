package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"e-drive/internal/domain"
)

var _ domain.SpaceStore = (*Store)(nil)

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

type scanner interface{ Scan(dest ...any) error }

func scanSpace(row scanner) (domain.Space, error) {
	var (
		s          domain.Space
		readOnly   int
		lastScan   sql.NullString
		created    string
		parseError error
		intervalS  int64
	)
	if err := row.Scan(&s.ID, &s.Name, &s.Driver, &s.Root, &s.Layout, &readOnly, &s.Status,
		&s.DBPath, &lastScan, &created, &intervalS, &s.FsID); err != nil {
		return domain.Space{}, err
	}
	s.ReadOnly = readOnly != 0
	s.ScanInterval = time.Duration(intervalS) * time.Second
	if s.CreatedAt, parseError = time.Parse(time.RFC3339Nano, created); parseError != nil {
		return domain.Space{}, fmt.Errorf("parse created_at: %w", parseError)
	}
	if lastScan.Valid {
		t, err := time.Parse(time.RFC3339Nano, lastScan.String)
		if err != nil {
			return domain.Space{}, fmt.Errorf("parse last_scan_at: %w", err)
		}
		s.LastScanAt = &t
	}
	return s, nil
}

// CreateSpace inserts a space; a duplicate name yields domain.ErrConflict.
func (s *Store) CreateSpace(ctx context.Context, sp domain.Space) error {
	var last any
	if sp.LastScanAt != nil {
		last = formatTime(*sp.LastScanAt)
	}
	ro := 0
	if sp.ReadOnly {
		ro = 1
	}
	_, err := s.writer.ExecContext(ctx, qInsertSpace, sp.ID, sp.Name, sp.Driver, sp.Root, sp.Layout, ro,
		sp.Status, sp.DBPath, last, formatTime(sp.CreatedAt), int64(sp.ScanInterval/time.Second), sp.FsID)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("space %q: %w", sp.Name, domain.ErrConflict)
		}
		return fmt.Errorf("insert space: %w", err)
	}
	return nil
}

func (s *Store) getSpace(ctx context.Context, query, arg string) (domain.Space, error) {
	sp, err := scanSpace(s.reader.QueryRowContext(ctx, query, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Space{}, fmt.Errorf("space %q: %w", arg, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Space{}, fmt.Errorf("query space: %w", err)
	}
	return sp, nil
}

// GetSpace returns a space by id.
func (s *Store) GetSpace(ctx context.Context, id string) (domain.Space, error) {
	return s.getSpace(ctx, qGetSpace, id)
}

// GetSpaceByName returns a space by name.
func (s *Store) GetSpaceByName(ctx context.Context, name string) (domain.Space, error) {
	return s.getSpace(ctx, qGetSpaceBy, name)
}

// ListSpaces returns all spaces ordered by name.
func (s *Store) ListSpaces(ctx context.Context) ([]domain.Space, error) {
	rows, err := s.reader.QueryContext(ctx, qListSpaces)
	if err != nil {
		return nil, fmt.Errorf("list spaces: %w", err)
	}
	defer rows.Close()
	var out []domain.Space
	for rows.Next() {
		sp, err := scanSpace(rows)
		if err != nil {
			return nil, fmt.Errorf("scan space: %w", err)
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (s *Store) execSpace(ctx context.Context, id, query string, arg any) error {
	res, err := s.writer.ExecContext(ctx, query, arg, id)
	if err != nil {
		return fmt.Errorf("update space: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("space %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// SetSpaceStatus updates the status of a space.
func (s *Store) SetSpaceStatus(ctx context.Context, id, status string) error {
	return s.execSpace(ctx, id, qSpaceStatus, status)
}

// SetSpaceLastScan records the completion time of the last scan.
func (s *Store) SetSpaceLastScan(ctx context.Context, id string, at time.Time) error {
	return s.execSpace(ctx, id, qSpaceScan, formatTime(at))
}

// SetSpaceScanInterval sets the period of the scheduled scan (0 disables it).
func (s *Store) SetSpaceScanInterval(ctx context.Context, id string, d time.Duration) error {
	return s.execSpace(ctx, id, qSpaceIntvl, int64(d/time.Second))
}

// SetSpaceFsID records the filesystem identity of the space root.
func (s *Store) SetSpaceFsID(ctx context.Context, id, fsID string) error {
	return s.execSpace(ctx, id, qSpaceFsID, fsID)
}

// RelocateSpaceDBs points every space database at <stateDir>/spaces/<id>.db.
// The path is stored absolute, so it goes stale when the state directory moves
// (another EDRIVE_STATE_DIR, a restored backup, a new container layout).
// It returns the number of spaces updated.
func (s *Store) RelocateSpaceDBs(ctx context.Context, stateDir string) (int, error) {
	spaces, err := s.ListSpaces(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, sp := range spaces {
		want := filepath.Join(stateDir, "spaces", sp.ID+".db")
		if sp.DBPath == want {
			continue
		}
		if err := s.execSpace(ctx, sp.ID, qSpaceDBPath, want); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
