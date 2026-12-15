package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

const (
	inboxColumns = `node_uuid, added_at, source, status, suggested_parent, reason, decided_at, from_parent`

	qInboxAdd    = `INSERT INTO inbox_items (node_uuid, added_at, source) VALUES (?, ?, ?) ON CONFLICT (node_uuid) DO NOTHING`
	qInboxGet    = `SELECT ` + inboxColumns + ` FROM inbox_items WHERE node_uuid = ?`
	qInboxUpdate = `UPDATE inbox_items SET status = ?, suggested_parent = ?, reason = ?, decided_at = ?, from_parent = ? WHERE node_uuid = ?`
	// qInboxPrune drops the rows whose node row is gone (deleted, trashed, moved to another space). Tombstoned nodes
	// are kept: a scan may revive them.
	qInboxPrune   = `DELETE FROM inbox_items WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = inbox_items.node_uuid)`
	qInboxDecided = `SELECT node_uuid, status FROM inbox_items WHERE status <> 'pending'`
	qMoveAdd      = `INSERT INTO move_events (node_uuid, from_parent, to_parent, name, ext, origin, created_at, batch_id, from_name) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	qMoveDelLast  = `DELETE FROM move_events WHERE id = (SELECT MAX(id) FROM move_events WHERE node_uuid = ? AND origin = ?)`
	qMoveByBatch  = `SELECT id, node_uuid, from_parent, to_parent, name, ext, origin, created_at, batch_id, from_name FROM move_events WHERE batch_id = ? ORDER BY id`
	qMoveDelBatch = `DELETE FROM move_events WHERE batch_id = ?`
	qMoveByExt    = `SELECT id, node_uuid, from_parent, to_parent, name, ext, origin, created_at FROM move_events WHERE ext = ? ORDER BY id DESC LIMIT ?`
	qFolders      = `WITH RECURSIVE f(id, uuid, path) AS (
	                   SELECT id, uuid, '' FROM nodes WHERE parent_id IS NULL
	                   UNION ALL
	                   SELECT n.id, n.uuid, CASE WHEN f.path = '' THEN n.name ELSE f.path || '/' || n.name END
	                   FROM nodes n JOIN f ON n.parent_id = f.id
	                   WHERE n.kind = 'folder' AND n.missing_since IS NULL AND n.name <> '.vault')
	                 SELECT uuid, path FROM f WHERE path <> '' ORDER BY path LIMIT ?`
	maxMoveEvents = 500
	maxFolders    = 5000
)

func scanInboxItem(row scanner) (domain.InboxItem, error) {
	var (
		it                domain.InboxItem
		added             int64
		suggested, reason sql.NullString
		decided           sql.NullInt64
		from              sql.NullString
	)
	if err := row.Scan(&it.NodeUUID, &added, &it.Source, &it.Status, &suggested, &reason, &decided, &from); err != nil {
		return domain.InboxItem{}, err
	}
	it.AddedAt = time.Unix(0, added).UTC()
	it.SuggestedParent, it.Reason, it.FromParent = suggested.String, reason.String, from.String
	if decided.Valid {
		t := time.Unix(0, decided.Int64).UTC()
		it.DecidedAt = &t
	}
	return it, nil
}

// AddInboxItem implements domain.InboxStore.
func (d *SpaceDB) AddInboxItem(ctx context.Context, nodeUUID, source string, at time.Time) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qInboxAdd, nodeUUID, at.UnixNano(), source); err != nil {
			return fmt.Errorf("add inbox item: %w", err)
		}
		return nil
	})
}

// GetInboxItem implements domain.InboxStore.
func (d *SpaceDB) GetInboxItem(ctx context.Context, nodeUUID string) (domain.InboxItem, error) {
	it, err := scanInboxItem(d.reader.QueryRowContext(ctx, qInboxGet, nodeUUID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.InboxItem{}, fmt.Errorf("inbox item %q: %w", nodeUUID, domain.ErrNotFound)
	}
	if err != nil {
		return domain.InboxItem{}, fmt.Errorf("query inbox item: %w", err)
	}
	return it, nil
}

// UpdateInboxItem implements domain.InboxStore.
func (d *SpaceDB) UpdateInboxItem(ctx context.Context, it domain.InboxItem) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		var decided any
		if it.DecidedAt != nil {
			decided = it.DecidedAt.UnixNano()
		}
		res, err := tx.ExecContext(ctx, qInboxUpdate, it.Status, nullable(it.SuggestedParent), nullable(it.Reason), decided,
			nullable(it.FromParent), it.NodeUUID)
		if err != nil {
			return fmt.Errorf("update inbox item: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("inbox item %q: %w", it.NodeUUID, domain.ErrNotFound)
		}
		return nil
	})
}

// InboxDecisions implements domain.InboxStore.
func (d *SpaceDB) InboxDecisions(ctx context.Context) (map[string]string, error) {
	if err := d.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, qInboxPrune)
		return err
	}); err != nil {
		return nil, fmt.Errorf("prune inbox: %w", err)
	}
	rows, err := d.reader.QueryContext(ctx, qInboxDecided)
	if err != nil {
		return nil, fmt.Errorf("list inbox decisions: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var uuid, status string
		if err := rows.Scan(&uuid, &status); err != nil {
			return nil, fmt.Errorf("scan inbox decision: %w", err)
		}
		out[uuid] = status
	}
	return out, rows.Err()
}

// AddMoveEvent implements domain.InboxStore.
func (d *SpaceDB) AddMoveEvent(ctx context.Context, ev domain.MoveEvent) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qMoveAdd, ev.NodeUUID, ev.FromParent, ev.ToParent, ev.Name, ev.Ext, ev.Origin,
			ev.CreatedAt.UnixNano(), nullable(ev.BatchID), nullable(ev.FromName)); err != nil {
			return fmt.Errorf("add move event: %w", err)
		}
		return nil
	})
}

// DeleteLastMoveEvent implements domain.InboxStore.
func (d *SpaceDB) DeleteLastMoveEvent(ctx context.Context, nodeUUID, origin string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qMoveDelLast, nodeUUID, origin); err != nil {
			return fmt.Errorf("delete move event: %w", err)
		}
		return nil
	})
}

// ListMoveEventsByBatch implements domain.InboxStore.
func (d *SpaceDB) ListMoveEventsByBatch(ctx context.Context, batchID string) ([]domain.MoveEvent, error) {
	rows, err := d.reader.QueryContext(ctx, qMoveByBatch, batchID)
	if err != nil {
		return nil, fmt.Errorf("list move events of a batch: %w", err)
	}
	defer rows.Close()
	var out []domain.MoveEvent
	for rows.Next() {
		var ev domain.MoveEvent
		var created int64
		var batch, fromName sql.NullString
		if err := rows.Scan(&ev.ID, &ev.NodeUUID, &ev.FromParent, &ev.ToParent, &ev.Name, &ev.Ext, &ev.Origin, &created, &batch, &fromName); err != nil {
			return nil, fmt.Errorf("scan move event: %w", err)
		}
		ev.CreatedAt, ev.BatchID, ev.FromName = time.Unix(0, created).UTC(), batch.String, fromName.String
		out = append(out, ev)
	}
	return out, rows.Err()
}

// DeleteMoveEventsByBatch implements domain.InboxStore.
func (d *SpaceDB) DeleteMoveEventsByBatch(ctx context.Context, batchID string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qMoveDelBatch, batchID); err != nil {
			return fmt.Errorf("delete move events of a batch: %w", err)
		}
		return nil
	})
}

// ListMoveEventsByExt implements domain.InboxStore.
func (d *SpaceDB) ListMoveEventsByExt(ctx context.Context, ext string) ([]domain.MoveEvent, error) {
	rows, err := d.reader.QueryContext(ctx, qMoveByExt, ext, maxMoveEvents)
	if err != nil {
		return nil, fmt.Errorf("list move events: %w", err)
	}
	defer rows.Close()
	var out []domain.MoveEvent
	for rows.Next() {
		var ev domain.MoveEvent
		var created int64
		if err := rows.Scan(&ev.ID, &ev.NodeUUID, &ev.FromParent, &ev.ToParent, &ev.Name, &ev.Ext, &ev.Origin, &created); err != nil {
			return nil, fmt.Errorf("scan move event: %w", err)
		}
		ev.CreatedAt = time.Unix(0, created).UTC()
		out = append(out, ev)
	}
	return out, rows.Err()
}

// ListFolders implements domain.InboxStore.
func (d *SpaceDB) ListFolders(ctx context.Context) ([]domain.FolderRef, error) {
	rows, err := d.reader.QueryContext(ctx, qFolders, maxFolders)
	if err != nil {
		return nil, fmt.Errorf("list folders: %w", err)
	}
	defer rows.Close()
	var out []domain.FolderRef
	for rows.Next() {
		var f domain.FolderRef
		if err := rows.Scan(&f.UUID, &f.Path); err != nil {
			return nil, fmt.Errorf("scan folder: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
