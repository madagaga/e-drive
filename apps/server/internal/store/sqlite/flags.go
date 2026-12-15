package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

// maskedTree lists the folders the user hid, with every folder below them: the searches and the favourites leave out
// what sits directly in one of them (a node below a hidden folder carries no flag itself). It starts from the partial
// index on masked_at, so it costs nothing when nothing is hidden, and walks folders only.
const maskedTree = `WITH RECURSIVE masked_tree(id) AS (
	SELECT id FROM nodes WHERE kind = 'folder' AND masked_at IS NOT NULL
	UNION
	SELECT n.id FROM nodes n JOIN masked_tree h ON n.parent_id = h.id WHERE n.kind = 'folder')`

const (
	qFlagKind    = `SELECT kind FROM nodes WHERE uuid = ? AND parent_id IS NOT NULL AND missing_since IS NULL`
	qSetMasked   = `UPDATE nodes SET masked_at = ? WHERE uuid = ?`
	qSetArchived = `UPDATE nodes SET archived_at = ? WHERE uuid = ?`
	qListMasked  = `SELECT ` + nodeColumnsN + `, n.masked_at FROM nodes n
	                WHERE n.masked_at IS NOT NULL AND n.missing_since IS NULL ORDER BY n.masked_at DESC, n.id LIMIT ?`
	qCountMasked     = `SELECT COUNT(*) FROM nodes WHERE masked_at IS NOT NULL AND missing_since IS NULL`
	qVisibleChildren = `SELECT ` + nodeColumns + `, masked_at IS NOT NULL FROM nodes WHERE parent_id = ? AND missing_since IS NULL AND (masked_at IS NULL OR ?) ORDER BY name`
)

// setFlag sets or clears a flag. Archiving applies to files only; masking (hiding) also applies to folders, whose whole
// subtree then leaves the views (the views look for a masked ancestor, nothing is written below the folder).
func (d *SpaceDB) setFlag(ctx context.Context, query, nodeUUID string, at *time.Time, foldersToo bool) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		var kind string
		if err := tx.QueryRowContext(ctx, qFlagKind, nodeUUID).Scan(&kind); errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("node %q: %w", nodeUUID, domain.ErrNotFound)
		} else if err != nil {
			return fmt.Errorf("query node: %w", err)
		}
		if kind != domain.KindFile && !foldersToo {
			return fmt.Errorf("node %q is a folder, only files can be archived: %w", nodeUUID, domain.ErrInvalid)
		}
		var v any
		if at != nil {
			v = at.UnixNano()
		}
		if _, err := tx.ExecContext(ctx, query, v, nodeUUID); err != nil {
			return fmt.Errorf("update node: %w", err)
		}
		return nil
	})
}

// SetMasked implements domain.FlagStore.
func (d *SpaceDB) SetMasked(ctx context.Context, nodeUUID string, at *time.Time) error {
	return d.setFlag(ctx, qSetMasked, nodeUUID, at, true)
}

// SetArchived implements domain.FlagStore.
func (d *SpaceDB) SetArchived(ctx context.Context, nodeUUID string, at *time.Time) error {
	return d.setFlag(ctx, qSetArchived, nodeUUID, at, false)
}

// ListMasked implements domain.FlagStore.
func (d *SpaceDB) ListMasked(ctx context.Context, limit int) ([]domain.MaskedNode, error) {
	rows, err := d.reader.QueryContext(ctx, qListMasked, limit)
	if err != nil {
		return nil, fmt.Errorf("list masked: %w", err)
	}
	var out []domain.MaskedNode
	for rows.Next() {
		var at int64
		n, err := scanNode(extraScanner{rows, []any{&at}})
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan masked node: %w", err)
		}
		out = append(out, domain.MaskedNode{Node: n, MaskedAt: time.Unix(0, at).UTC()})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	kept := out[:0]
	for _, m := range out {
		p, hidden, err := d.pathOf(ctx, m.Node.ID)
		if err != nil {
			return nil, err
		}
		if hidden {
			continue
		}
		m.Path = p
		if info, err := d.GetMedia(ctx, m.Node.UUID); err == nil {
			m.Media = &info
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		kept = append(kept, m)
	}
	return kept, nil
}

// CountMasked implements domain.FlagStore.
func (d *SpaceDB) CountMasked(ctx context.Context) (int, error) {
	var n int
	if err := d.reader.QueryRowContext(ctx, qCountMasked).Scan(&n); err != nil {
		return 0, fmt.Errorf("count masked: %w", err)
	}
	return n, nil
}

// ListVisibleChildren implements domain.FlagStore.
func (d *SpaceDB) ListVisibleChildren(ctx context.Context, parentID int64, includeMasked bool) ([]domain.Node, map[string]bool, error) {
	rows, err := d.reader.QueryContext(ctx, qVisibleChildren, parentID, includeMasked)
	if err != nil {
		return nil, nil, fmt.Errorf("list children: %w", err)
	}
	defer rows.Close()
	var out []domain.Node
	var masked map[string]bool
	for rows.Next() {
		var m bool
		n, err := scanNode(extraScanner{rows, []any{&m}})
		if err != nil {
			return nil, nil, fmt.Errorf("scan node: %w", err)
		}
		if m {
			if masked == nil {
				masked = map[string]bool{}
			}
			masked[n.UUID] = true
		}
		out = append(out, n)
	}
	return out, masked, rows.Err()
}
