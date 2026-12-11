package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.ChangeStore = (*SpaceDB)(nil)

// EnableChangeLog implements domain.ChangeStore.
func (d *SpaceDB) EnableChangeLog(ctx context.Context) error {
	_, err := d.writer.ExecContext(ctx, `UPDATE change_log SET enabled = 1 WHERE id = 1 AND enabled = 0`)
	if err != nil {
		return fmt.Errorf("enable change log: %w", err)
	}
	return nil
}

// LastChangeSeq implements domain.ChangeStore.
func (d *SpaceDB) LastChangeSeq(ctx context.Context) (int64, error) {
	var seq sql.NullInt64
	if err := d.reader.QueryRowContext(ctx, `SELECT MAX(seq) FROM node_changes`).Scan(&seq); err != nil {
		return 0, fmt.Errorf("last change: %w", err)
	}
	if seq.Valid {
		return seq.Int64, nil
	}
	// An empty log keeps the numbering: AUTOINCREMENT remembers the last value.
	var last sql.NullInt64
	if err := d.reader.QueryRowContext(ctx, `SELECT seq FROM sqlite_sequence WHERE name = 'node_changes'`).Scan(&last); err != nil && err != sql.ErrNoRows {
		return 0, fmt.Errorf("last change: %w", err)
	}
	return last.Int64, nil
}

// ChangesSince implements domain.ChangeStore.
func (d *SpaceDB) ChangesSince(ctx context.Context, seq int64, limit int) ([]domain.NodeChange, bool, error) {
	var prunedUpto int64
	if err := d.reader.QueryRowContext(ctx, `SELECT pruned_upto FROM change_log WHERE id = 1`).Scan(&prunedUpto); err != nil {
		return nil, false, fmt.Errorf("read change log: %w", err)
	}
	rows, err := d.reader.QueryContext(ctx, `SELECT seq, node_uuid, kind, name, old_name, parent_uuid, old_parent, op, at
		FROM node_changes WHERE seq > ? ORDER BY seq LIMIT ?`, seq, limit)
	if err != nil {
		return nil, false, fmt.Errorf("list changes: %w", err)
	}
	defer rows.Close()
	var out []domain.NodeChange
	for rows.Next() {
		var c domain.NodeChange
		var at int64
		if err := rows.Scan(&c.Seq, &c.NodeUUID, &c.Kind, &c.Name, &c.OldName, &c.ParentUUID, &c.OldParent, &c.Op, &at); err != nil {
			return nil, false, fmt.Errorf("scan change: %w", err)
		}
		c.At = time.Unix(0, at).UTC()
		out = append(out, c)
	}
	return out, seq < prunedUpto, rows.Err()
}

// PruneChanges implements domain.ChangeStore.
func (d *SpaceDB) PruneChanges(ctx context.Context, cutoff time.Time) (int, error) {
	var n int64
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		var maxSeq sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(seq) FROM node_changes WHERE at < ?`, cutoff.UnixNano()).Scan(&maxSeq); err != nil {
			return err
		}
		if !maxSeq.Valid {
			return nil
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM node_changes WHERE seq <= ?`, maxSeq.Int64)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		_, err = tx.ExecContext(ctx, `UPDATE change_log SET pruned_upto = ? WHERE id = 1`, maxSeq.Int64)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("prune changes: %w", err)
	}
	return int(n), nil
}
