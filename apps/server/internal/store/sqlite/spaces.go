package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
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

var _ domain.SpaceRemover = (*Store)(nil)

// RemoveSpaceData implements domain.SpaceRemover. Everything is deleted in one transaction on the write connection.
func (s *Store) RemoveSpaceData(ctx context.Context, id string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM spaces WHERE id = ?`, id).Scan(&n); err != nil {
		return fmt.Errorf("find space: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("space %s: %w", id, domain.ErrNotFound)
	}
	// The receiving folder setting is dropped when it points into the space.
	var raw sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, domain.SettingReceivingFolder).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read receiving setting: %w", err)
	}
	if raw.Valid {
		var cfg struct {
			SpaceID string `json:"space_id"`
		}
		if json.Unmarshal([]byte(raw.String), &cfg) == nil && cfg.SpaceID == id {
			if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, domain.SettingReceivingFolder); err != nil {
				return fmt.Errorf("clear receiving setting: %w", err)
			}
		}
	}
	steps := []struct{ name, query string }{
		{"album covers", `UPDATE albums SET cover_space_id = NULL, cover_node_uuid = NULL WHERE cover_space_id = ?`},
		{"album items", `DELETE FROM album_items WHERE space_id = ?`},
		{"applied albums", `DELETE FROM album_applies WHERE space_id = ?`},
		{"links", `DELETE FROM links WHERE space_id = ?`},
		{"peer grants", `DELETE FROM peer_grants WHERE space_id = ?`},
		{"duplicate review members", `DELETE FROM duplicate_review_members WHERE space_id = ?`},
		{"duplicate reviews", `DELETE FROM duplicate_reviews WHERE id NOT IN (SELECT review_id FROM duplicate_review_members)`},
		{"move jobs", `DELETE FROM move_jobs WHERE src_space_id = ? OR dest_space_id = ?`},
		{"copy jobs", `DELETE FROM copy_jobs WHERE space_id = ?`},
		{"notifications", `DELETE FROM notifications WHERE dedup_key LIKE ?`},
		{"space", `DELETE FROM spaces WHERE id = ?`},
	}
	for _, st := range steps {
		var args []any
		switch st.name {
		case "duplicate reviews":
		case "move jobs":
			args = []any{id, id}
		case "notifications":
			args = []any{"space.status." + id}
		default:
			args = []any{id}
		}
		if _, err := tx.ExecContext(ctx, st.query, args...); err != nil {
			return fmt.Errorf("remove %s: %w", st.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
