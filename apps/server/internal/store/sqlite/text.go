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

// textSyncBatch bounds the rows handled in one transaction of SyncText.
const textSyncBatch = 1000

// likeAny builds a SQL condition matching names that end with one of the extensions (LIKE is
// case-insensitive for ASCII). The extensions are constants of the domain, never user input.
func likeAny(col string, exts []string) string {
	parts := make([]string, len(exts))
	for i, e := range exts {
		parts[i] = col + ` LIKE '%` + e + `'`
	}
	return `(` + strings.Join(parts, ` OR `) + `)`
}

var (
	textExtFilter = likeAny("n.name", domain.TextExtensions())

	// qTextPrune drops the rows whose node is gone or no longer has a text extension (the delete
	// trigger takes the text out of the full-text index).
	qTextPrune = `DELETE FROM node_text WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = node_text.node_uuid AND ` + textExtFilter + `)`
	// qTextStale lists the text files that have no row or whose row is out of date.
	qTextStale = `SELECT n.uuid, n.name, n.size, n.mtime FROM nodes n LEFT JOIN node_text t ON t.node_uuid = n.uuid
	              WHERE n.kind = 'file' AND n.missing_since IS NULL AND ` + textExtFilter + `
	                AND (t.node_uuid IS NULL OR t.file_size <> n.size OR t.file_mtime <> n.mtime) LIMIT ?`
	qTextUpsert = `INSERT INTO node_text (node_uuid, source, status, error, text, chars, file_size, file_mtime, updated_at)
	               VALUES (?, ?, 'pending', NULL, '', 0, ?, ?, ?)
	               ON CONFLICT (node_uuid) DO UPDATE SET source = excluded.source, status = 'pending', error = NULL, text = '',
	                 chars = 0, file_size = excluded.file_size, file_mtime = excluded.file_mtime, updated_at = excluded.updated_at`
	qTextPending = `SELECT t.node_uuid, t.source, t.status, t.error, t.chars, t.file_size, t.file_mtime, t.updated_at
	                FROM node_text t JOIN nodes n ON n.uuid = t.node_uuid
	                WHERE t.status = 'pending' AND n.missing_since IS NULL ORDER BY t.updated_at DESC, t.node_uuid LIMIT ?`
	qTextGet = `SELECT node_uuid, source, status, error, chars, file_size, file_mtime, updated_at FROM node_text WHERE node_uuid = ?`
	// qTextUpdate stores a result unless the file changed (the guard is the size and mtime of the row).
	qTextUpdate = `UPDATE node_text SET status = ?, error = ?, text = ?, chars = ?, updated_at = ?
	               WHERE node_uuid = ? AND file_size = ? AND file_mtime = ?`
	qTextRetry = `UPDATE node_text SET status = 'pending', error = NULL, updated_at = ?
	              WHERE status = 'unsupported' AND source = ? AND error LIKE 'tool:%'`
)

func scanText(row scanner) (domain.TextInfo, error) {
	var (
		t                  domain.TextInfo
		errText            sql.NullString
		mtime, updatedNano int64
	)
	if err := row.Scan(&t.NodeUUID, &t.Source, &t.Status, &errText, &t.Chars, &t.FileSize, &mtime, &updatedNano); err != nil {
		return domain.TextInfo{}, err
	}
	t.Error = errText.String
	t.FileMtime = time.Unix(0, mtime).UTC()
	t.UpdatedAt = time.Unix(0, updatedNano).UTC()
	return t, nil
}

// SyncText implements domain.TextStore.
func (d *SpaceDB) SyncText(ctx context.Context, now time.Time) (int, error) {
	if err := d.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, qTextPrune)
		return err
	}); err != nil {
		return 0, fmt.Errorf("prune text: %w", err)
	}
	type stale struct {
		uuid, name string
		size, mt   int64
	}
	total := 0
	for {
		var batch []stale
		err := d.inTx(ctx, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, qTextStale, textSyncBatch)
			if err != nil {
				return err
			}
			for rows.Next() {
				var s stale
				if err := rows.Scan(&s.uuid, &s.name, &s.size, &s.mt); err != nil {
					rows.Close()
					return err
				}
				batch = append(batch, s)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			for _, s := range batch {
				src, ok := domain.TextSourceOf(s.name)
				if !ok {
					continue
				}
				if _, err := tx.ExecContext(ctx, qTextUpsert, s.uuid, src, s.size, s.mt, now.UnixNano()); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, fmt.Errorf("sync text: %w", err)
		}
		total += len(batch)
		if len(batch) < textSyncBatch {
			return total, nil
		}
	}
}

// ListPendingText implements domain.TextStore.
func (d *SpaceDB) ListPendingText(ctx context.Context, limit int) ([]domain.TextInfo, error) {
	rows, err := d.reader.QueryContext(ctx, qTextPending, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending text: %w", err)
	}
	defer rows.Close()
	var out []domain.TextInfo
	for rows.Next() {
		t, err := scanText(rows)
		if err != nil {
			return nil, fmt.Errorf("scan text: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetText implements domain.TextStore.
func (d *SpaceDB) GetText(ctx context.Context, nodeUUID string) (domain.TextInfo, error) {
	t, err := scanText(d.reader.QueryRowContext(ctx, qTextGet, nodeUUID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.TextInfo{}, fmt.Errorf("text %q: %w", nodeUUID, domain.ErrNotFound)
	}
	if err != nil {
		return domain.TextInfo{}, fmt.Errorf("query text: %w", err)
	}
	return t, nil
}

// UpdateText implements domain.TextStore.
func (d *SpaceDB) UpdateText(ctx context.Context, t domain.TextInfo) (bool, error) {
	var ok bool
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qTextUpdate, t.Status, nullable(t.Error), t.Text, len([]rune(t.Text)),
			time.Now().UnixNano(), t.NodeUUID, t.FileSize, t.FileMtime.UnixNano())
		if err != nil {
			return fmt.Errorf("update text: %w", err)
		}
		n, _ := res.RowsAffected()
		ok = n > 0
		return nil
	})
	return ok, err
}

// RetryUnsupportedText implements domain.TextStore.
func (d *SpaceDB) RetryUnsupportedText(ctx context.Context, source string) (n int, err error) {
	err = d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qTextRetry, time.Now().UnixNano(), source)
		if err != nil {
			return fmt.Errorf("retry unsupported text: %w", err)
		}
		c, _ := res.RowsAffected()
		n = int(c)
		return nil
	})
	return n, err
}
