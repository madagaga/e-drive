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

var _ domain.ContentHashStore = (*SpaceDB)(nil)

// fresh: the row still describes the file (a changed file has another size or mtime in the index).
const chFresh = `h.size = n.size AND h.mtime = n.mtime`

const (
	qChUnhashed = `SELECT n.id, n.uuid, n.size, n.mtime FROM nodes n
	      WHERE n.kind = 'file' AND n.missing_since IS NULL AND n.id > ?
	        AND NOT EXISTS (SELECT 1 FROM content_hashes h WHERE h.node_uuid = n.uuid AND ` + chFresh + `)
	      ORDER BY n.id LIMIT ?`
	qChCount = `SELECT COUNT(*) FROM nodes n
	      WHERE n.kind = 'file' AND n.missing_since IS NULL
	        AND NOT EXISTS (SELECT 1 FROM content_hashes h WHERE h.node_uuid = n.uuid AND ` + chFresh + `)`
	// The row is only written when the node still has the size and mtime the hash was computed for.
	qChSet = `INSERT INTO content_hashes (node_uuid, size, mtime, hash)
	      SELECT n.uuid, n.size, n.mtime, ? FROM nodes n WHERE n.uuid = ? AND n.kind = 'file' AND n.size = ? AND n.mtime = ?
	      ON CONFLICT (node_uuid) DO UPDATE SET size = excluded.size, mtime = excluded.mtime, hash = excluded.hash`
	qChGet   = `SELECT h.hash FROM content_hashes h JOIN nodes n ON n.uuid = h.node_uuid AND ` + chFresh + ` WHERE h.node_uuid = ?`
	qChPrune = `DELETE FROM content_hashes WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = content_hashes.node_uuid)`

	// The live files that have the content of a row of deleted_hashes.
	chLive = `SELECT 1 FROM content_hashes h JOIN nodes n ON n.uuid = h.node_uuid AND ` + chFresh + `
	      WHERE n.kind = 'file' AND n.missing_since IS NULL AND h.hash = `
	qChSubtree = `WITH RECURSIVE sub(id) AS (
	        SELECT ?
	        UNION ALL
	        SELECT c.id FROM nodes c JOIN sub s ON c.parent_id = s.id)
	      SELECT DISTINCT h.hash FROM sub JOIN nodes n ON n.id = sub.id
	      JOIN content_hashes h ON h.node_uuid = n.uuid AND ` + chFresh + `
	      WHERE n.kind = 'file' AND n.missing_since IS NULL`
	// ?1 is used twice: another copy that is still there means that the content was not deleted.
	qChDeleted = `INSERT INTO deleted_hashes (hash, deleted_at) SELECT ?1, ?2 WHERE NOT EXISTS (` + chLive + `?1)
	      ON CONFLICT (hash) DO UPDATE SET deleted_at = excluded.deleted_at`
	qChPruneDeleted = `DELETE FROM deleted_hashes WHERE EXISTS (` + chLive + `deleted_hashes.hash)`
)

// ListUnhashed implements domain.ContentHashStore.
func (d *SpaceDB) ListUnhashed(ctx context.Context, afterID int64, limit int) ([]domain.FileCandidate, error) {
	rows, err := d.reader.QueryContext(ctx, qChUnhashed, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list unhashed files: %w", err)
	}
	defer rows.Close()
	var out []domain.FileCandidate
	for rows.Next() {
		c, err := scanCandidate(rows)
		if err != nil {
			return nil, fmt.Errorf("scan candidate: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountUnhashed implements domain.ContentHashStore.
func (d *SpaceDB) CountUnhashed(ctx context.Context) (int, error) {
	var n int
	if err := d.reader.QueryRowContext(ctx, qChCount).Scan(&n); err != nil {
		return 0, fmt.Errorf("count unhashed files: %w", err)
	}
	return n, nil
}

// SetFileHash implements domain.ContentHashStore.
func (d *SpaceDB) SetFileHash(ctx context.Context, c domain.FileCandidate, hash []byte) (ok bool, err error) {
	if len(hash) != 32 {
		return false, fmt.Errorf("content hash of %d bytes: %w", len(hash), domain.ErrInvalid)
	}
	err = d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qChSet, hash, c.UUID, c.Size, c.Mtime.UnixNano())
		if err != nil {
			return fmt.Errorf("store content hash: %w", err)
		}
		n, _ := res.RowsAffected()
		ok = n > 0
		return nil
	})
	return ok, err
}

// FileHash implements domain.ContentHashStore.
func (d *SpaceDB) FileHash(ctx context.Context, uuid string) ([]byte, error) {
	var h []byte
	err := d.reader.QueryRowContext(ctx, qChGet, uuid).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read content hash: %w", err)
	}
	return h, nil
}

// PruneContentHashes implements domain.ContentHashStore.
func (d *SpaceDB) PruneContentHashes(ctx context.Context) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qChPrune); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, qChPruneDeleted)
		return err
	})
}

// DeleteTrashed implements domain.ContentHashStore.
func (d *SpaceDB) DeleteTrashed(ctx context.Context, nodeID int64, at time.Time) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		hashes, err := queryHashes(ctx, tx, qChSubtree, nodeID)
		if err != nil {
			return fmt.Errorf("list the deleted contents: %w", err)
		}
		if err := deleteTx(ctx, tx, []int64{nodeID}); err != nil {
			return err
		}
		for _, h := range hashes {
			if _, err := tx.ExecContext(ctx, qChDeleted, h, at.Unix()); err != nil {
				return fmt.Errorf("remember a deleted content: %w", err)
			}
		}
		return nil
	})
}

// PresentHashes implements domain.ContentHashStore: the given hashes that belong to a live file with a fresh row.
func (d *SpaceDB) PresentHashes(ctx context.Context, hashes [][]byte) ([][]byte, error) {
	return d.lookUpHashes(ctx, `SELECT DISTINCT h.hash FROM content_hashes h JOIN nodes n ON n.uuid = h.node_uuid AND `+chFresh+
		` WHERE n.kind = 'file' AND n.missing_since IS NULL AND h.hash IN `, hashes)
}

// DeletedHashes implements domain.ContentHashStore.
func (d *SpaceDB) DeletedHashes(ctx context.Context, hashes [][]byte) ([][]byte, error) {
	return d.lookUpHashes(ctx, `SELECT hash FROM deleted_hashes WHERE hash IN `, hashes)
}

// lookUpHashes runs query, which ends with "IN ", on the hashes, a batch at a time.
func (d *SpaceDB) lookUpHashes(ctx context.Context, query string, hashes [][]byte) ([][]byte, error) {
	const batch = 400
	var out [][]byte
	for start := 0; start < len(hashes); start += batch {
		chunk := hashes[start:min(start+batch, len(hashes))]
		args := make([]any, len(chunk))
		for i, h := range chunk {
			args[i] = h
		}
		found, err := queryHashes(ctx, d.reader, query+`(?`+strings.Repeat(",?", len(chunk)-1)+`)`, args...)
		if err != nil {
			return nil, fmt.Errorf("look up content hashes: %w", err)
		}
		out = append(out, found...)
	}
	return out, nil
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func queryHashes(ctx context.Context, db queryer, query string, args ...any) ([][]byte, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var h []byte
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
