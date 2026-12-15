package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"e-drive/internal/domain"
)

const trashColumns = `id, node_id, original_path, name, is_dir, size, trashed_at, purge_after`

const (
	qTrashInsert  = `INSERT INTO trash (` + trashColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	qTrashGet     = `SELECT ` + trashColumns + ` FROM trash WHERE id = ?`
	qTrashList    = `SELECT ` + trashColumns + ` FROM trash ORDER BY trashed_at DESC, id`
	qTrashExpired = `SELECT ` + trashColumns + ` FROM trash WHERE purge_after <= ? ORDER BY purge_after, id`
	qTrashDelete  = `DELETE FROM trash WHERE id = ?`
)

func scanTrash(row scanner) (domain.TrashItem, error) {
	var (
		it                domain.TrashItem
		isDir             int
		trashed, purgeAft int64
	)
	if err := row.Scan(&it.ID, &it.NodeUUID, &it.OriginalPath, &it.Name, &isDir, &it.Size, &trashed, &purgeAft); err != nil {
		return domain.TrashItem{}, err
	}
	it.IsDir = isDir != 0
	it.TrashedAt, it.PurgeAfter = time.Unix(0, trashed).UTC(), time.Unix(0, purgeAft).UTC()
	return it, nil
}

// AddTrash implements domain.TrashStore.
func (d *SpaceDB) AddTrash(ctx context.Context, it domain.TrashItem) error {
	isDir := 0
	if it.IsDir {
		isDir = 1
	}
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qTrashInsert, it.ID, it.NodeUUID, it.OriginalPath, it.Name, isDir, it.Size,
			it.TrashedAt.UnixNano(), it.PurgeAfter.UnixNano()); err != nil {
			return fmt.Errorf("insert trash item: %w", err)
		}
		return nil
	})
}

// GetTrash implements domain.TrashStore.
func (d *SpaceDB) GetTrash(ctx context.Context, id string) (domain.TrashItem, error) {
	it, err := scanTrash(d.reader.QueryRowContext(ctx, qTrashGet, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TrashItem{}, fmt.Errorf("trash item %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.TrashItem{}, fmt.Errorf("query trash item: %w", err)
	}
	return it, nil
}

func (d *SpaceDB) queryTrash(ctx context.Context, q string, args ...any) ([]domain.TrashItem, error) {
	rows, err := d.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list trash: %w", err)
	}
	defer rows.Close()
	var out []domain.TrashItem
	for rows.Next() {
		it, err := scanTrash(rows)
		if err != nil {
			return nil, fmt.Errorf("scan trash item: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ListTrash implements domain.TrashStore.
func (d *SpaceDB) ListTrash(ctx context.Context) ([]domain.TrashItem, error) {
	return d.queryTrash(ctx, qTrashList)
}

// ListTrashPage implements domain.TrashStore.
func (d *SpaceDB) ListTrashPage(ctx context.Context, after *domain.TrashCursor, limit int, text string) ([]domain.TrashItem, error) {
	// Every word of the text must be part of the name. Words are letters and digits only, so they hold no LIKE
	// wildcard. The keyset order (trashed_at, id) is kept, so a page stops as soon as it is full.
	var cond string
	var args []any
	for _, w := range searchWords(text) {
		cond += " AND name LIKE ?"
		args = append(args, "%"+w+"%")
	}
	if after == nil {
		return d.queryTrash(ctx, `SELECT `+trashColumns+` FROM trash WHERE 1 = 1`+cond+` ORDER BY trashed_at DESC, id LIMIT ?`, append(args, limit)...)
	}
	ts := after.TrashedAt.UnixNano()
	args = append([]any{ts, ts, after.ID}, args...)
	return d.queryTrash(ctx, `SELECT `+trashColumns+` FROM trash WHERE (trashed_at < ? OR (trashed_at = ? AND id > ?))`+cond+` ORDER BY trashed_at DESC, id LIMIT ?`, append(args, limit)...)
}

// ListExpiredTrash implements domain.TrashStore.
func (d *SpaceDB) ListExpiredTrash(ctx context.Context, now time.Time) ([]domain.TrashItem, error) {
	return d.queryTrash(ctx, qTrashExpired, now.UnixNano())
}

// DeleteTrash implements domain.TrashStore.
func (d *SpaceDB) DeleteTrash(ctx context.Context, id string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qTrashDelete, id)
		if err != nil {
			return fmt.Errorf("delete trash item: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("trash item %q: %w", id, domain.ErrNotFound)
		}
		return nil
	})
}

// MoveReplacing implements domain.NodeStore.
func (d *SpaceDB) MoveReplacing(ctx context.Context, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qNodeDeleteChild, parentID, name, id); err != nil {
			return fmt.Errorf("clear target name: %w", err)
		}
		return moveTx(ctx, tx, id, parentID, name, size, mtime, fileID, quickHash)
	})
}

// SetUUID implements domain.NodeStore.
func (d *SpaceDB) SetUUID(ctx context.Context, id int64, uuid string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qNodeSetUUID, uuid, id); err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return fmt.Errorf("uuid %s is already used: %w", uuid, domain.ErrConflict)
			}
			return fmt.Errorf("set node uuid: %w", err)
		}
		return nil
	})
}
