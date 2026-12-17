package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// The fingerprint listings cover the visible files only (photoHidden and photoVisible: not tombstoned, not below a
// tombstoned or dot folder, not a dot file, not masked) and ignore the rows that do not match the node any more.
const (
	fpFresh = `f.size = n.size AND f.mtime = n.mtime`

	qFpPrune           = `DELETE FROM fingerprints WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = fingerprints.node_uuid)`
	qFpSizes           = photoHidden + ` SELECT n.size FROM nodes n WHERE n.kind = 'file' AND n.size >= ? AND ` + photoVisible
	qFpQuickCandidates = photoHidden + ` SELECT n.id, n.uuid, n.size, n.mtime FROM nodes n
	      LEFT JOIN fingerprints f ON f.node_uuid = n.uuid
	      WHERE n.kind = 'file' AND n.id > ? AND n.size >= ? AND ` + photoVisible + `
	        AND (f.node_uuid IS NULL OR f.size <> n.size OR f.mtime <> n.mtime) ORDER BY n.id LIMIT ?`
	// qFpSetQuick writes the row only if the node still has the size and mtime that were hashed. The content hash
	// survives only when the row already described that very content.
	qFpSetQuick = `INSERT INTO fingerprints (node_uuid, size, mtime, quick_hash, content_hash, updated_at)
	      SELECT ?, ?, ?, ?, NULL, ? WHERE EXISTS (SELECT 1 FROM nodes WHERE uuid = ? AND size = ? AND mtime = ?)
	      ON CONFLICT (node_uuid) DO UPDATE SET
	        content_hash = CASE WHEN fingerprints.size = excluded.size AND fingerprints.mtime = excluded.mtime
	                             AND fingerprints.quick_hash = excluded.quick_hash THEN fingerprints.content_hash ELSE NULL END,
	        size = excluded.size, mtime = excluded.mtime, quick_hash = excluded.quick_hash, updated_at = excluded.updated_at`
	qFpQuickKeys = photoHidden + ` SELECT f.size, f.quick_hash FROM fingerprints f JOIN nodes n ON n.uuid = f.node_uuid AND ` + fpFresh + `
	      WHERE n.kind = 'file' AND ` + photoVisible
	qFpContentCandidates = photoHidden + ` SELECT n.id, n.uuid, n.size, n.mtime, f.quick_hash FROM fingerprints f
	      JOIN nodes n ON n.uuid = f.node_uuid AND ` + fpFresh + `
	      WHERE n.kind = 'file' AND n.id > ? AND f.content_hash IS NULL AND ` + photoVisible + ` ORDER BY n.id LIMIT ?`
	qFpSetContent = `UPDATE fingerprints SET content_hash = ?, updated_at = ? WHERE node_uuid = ? AND size = ? AND mtime = ?
	      AND EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = fingerprints.node_uuid AND n.size = fingerprints.size AND n.mtime = fingerprints.mtime)`
	qFpContents = photoHidden + ` SELECT n.uuid, n.name, n.size, n.mtime, f.quick_hash, f.content_hash FROM fingerprints f
	      JOIN nodes n ON n.uuid = f.node_uuid AND ` + fpFresh + `
	      WHERE n.kind = 'file' AND f.content_hash IS NOT NULL AND ` + photoVisible
	qFpPictures = photoHidden + ` SELECT m.node_uuid, m.phash, COALESCE(m.width, 0), COALESCE(m.height, 0), m.rotation, n.size,
	        COALESCE(f.quick_hash, ''), COALESCE(f.content_hash, '')
	      FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	      LEFT JOIN fingerprints f ON f.node_uuid = n.uuid AND ` + fpFresh + `
	      WHERE m.phash IS NOT NULL AND m.kind = 'image' AND m.meta_done <> 0 AND m.file_size = n.size AND m.file_mtime = n.mtime
	        AND n.kind = 'file' AND ` + photoVisible
)

// PruneFingerprints implements domain.FingerprintStore.
func (d *SpaceDB) PruneFingerprints(ctx context.Context) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, qFpPrune)
		return err
	})
}

// FilesOfSize implements domain.FingerprintStore.
func (d *SpaceDB) FilesOfSize(ctx context.Context, size int64, limit int) ([]domain.FileCandidate, error) {
	rows, err := d.reader.QueryContext(ctx,
		`SELECT id, uuid, size, mtime FROM nodes WHERE kind = 'file' AND size = ? AND missing_since IS NULL ORDER BY id LIMIT ?`, size, limit)
	if err != nil {
		return nil, fmt.Errorf("list files of a size: %w", err)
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

// ForEachFileSize implements domain.FingerprintStore.
func (d *SpaceDB) ForEachFileSize(ctx context.Context, minSize int64, fn func(size int64) error) error {
	rows, err := d.reader.QueryContext(ctx, qFpSizes, minSize)
	if err != nil {
		return fmt.Errorf("list file sizes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var size int64
		if err := rows.Scan(&size); err != nil {
			return fmt.Errorf("scan file size: %w", err)
		}
		if err := fn(size); err != nil {
			return err
		}
	}
	return rows.Err()
}

func scanCandidate(rows *sql.Rows, extra ...any) (domain.FileCandidate, error) {
	var c domain.FileCandidate
	var mtime int64
	dest := append([]any{&c.ID, &c.UUID, &c.Size, &mtime}, extra...)
	if err := rows.Scan(dest...); err != nil {
		return c, err
	}
	c.Mtime = time.Unix(0, mtime).UTC()
	return c, nil
}

// ListQuickCandidates implements domain.FingerprintStore.
func (d *SpaceDB) ListQuickCandidates(ctx context.Context, afterID, minSize int64, limit int) ([]domain.FileCandidate, error) {
	rows, err := d.reader.QueryContext(ctx, qFpQuickCandidates, afterID, minSize, limit)
	if err != nil {
		return nil, fmt.Errorf("list quick hash candidates: %w", err)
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

// SetQuickHash implements domain.FingerprintStore.
func (d *SpaceDB) SetQuickHash(ctx context.Context, c domain.FileCandidate, quick string) (ok bool, err error) {
	err = d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qFpSetQuick, c.UUID, c.Size, c.Mtime.UnixNano(), quick, time.Now().UnixNano(), c.UUID, c.Size, c.Mtime.UnixNano())
		if err != nil {
			return fmt.Errorf("store quick hash: %w", err)
		}
		n, _ := res.RowsAffected()
		ok = n > 0
		return nil
	})
	return ok, err
}

// ForEachQuickKey implements domain.FingerprintStore.
func (d *SpaceDB) ForEachQuickKey(ctx context.Context, fn func(size int64, quick string) error) error {
	rows, err := d.reader.QueryContext(ctx, qFpQuickKeys)
	if err != nil {
		return fmt.Errorf("list quick hashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var size int64
		var quick string
		if err := rows.Scan(&size, &quick); err != nil {
			return fmt.Errorf("scan quick hash: %w", err)
		}
		if err := fn(size, quick); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ListContentCandidates implements domain.FingerprintStore.
func (d *SpaceDB) ListContentCandidates(ctx context.Context, afterID int64, limit int) ([]domain.ContentCandidate, error) {
	rows, err := d.reader.QueryContext(ctx, qFpContentCandidates, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list content hash candidates: %w", err)
	}
	defer rows.Close()
	var out []domain.ContentCandidate
	for rows.Next() {
		var quick string
		c, err := scanCandidate(rows, &quick)
		if err != nil {
			return nil, fmt.Errorf("scan candidate: %w", err)
		}
		out = append(out, domain.ContentCandidate{FileCandidate: c, QuickHash: quick})
	}
	return out, rows.Err()
}

// SetContentHash implements domain.FingerprintStore.
func (d *SpaceDB) SetContentHash(ctx context.Context, c domain.FileCandidate, hash string) (ok bool, err error) {
	err = d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qFpSetContent, hash, time.Now().UnixNano(), c.UUID, c.Size, c.Mtime.UnixNano())
		if err != nil {
			return fmt.Errorf("store content hash: %w", err)
		}
		n, _ := res.RowsAffected()
		ok = n > 0
		return nil
	})
	return ok, err
}

// PresentContentHashes returns the subset of hashes (lowercase hex BLAKE3) that belong to a visible file of the
// space with a fresh fingerprint. The hashes are looked up in batches through the fingerprints_content index.
func (d *SpaceDB) PresentContentHashes(ctx context.Context, hashes []string) ([]string, error) {
	const batch = 400
	var out []string
	for start := 0; start < len(hashes); start += batch {
		chunk := hashes[start:min(start+batch, len(hashes))]
		args := make([]any, len(chunk))
		for i, h := range chunk {
			args[i] = h
		}
		q := photoHidden + ` SELECT DISTINCT f.content_hash FROM fingerprints f JOIN nodes n ON n.uuid = f.node_uuid AND ` + fpFresh +
			` WHERE n.kind = 'file' AND f.content_hash IN (?` + strings.Repeat(",?", len(chunk)-1) + `) AND ` + photoVisible
		rows, err := d.reader.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("look up content hashes: %w", err)
		}
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan content hash: %w", err)
			}
			out = append(out, h)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ForEachFingerprint implements domain.FingerprintStore.
func (d *SpaceDB) ForEachFingerprint(ctx context.Context, fn func(domain.FileFingerprint) error) error {
	rows, err := d.reader.QueryContext(ctx, qFpContents)
	if err != nil {
		return fmt.Errorf("list fingerprints: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f domain.FileFingerprint
		var mtime int64
		if err := rows.Scan(&f.NodeUUID, &f.Name, &f.Size, &mtime, &f.QuickHash, &f.ContentHash); err != nil {
			return fmt.Errorf("scan fingerprint: %w", err)
		}
		f.Mtime = time.Unix(0, mtime).UTC()
		if err := fn(f); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ForEachPictureHash implements domain.FingerprintStore.
func (d *SpaceDB) ForEachPictureHash(ctx context.Context, fn func(domain.PictureHash) error) error {
	rows, err := d.reader.QueryContext(ctx, qFpPictures)
	if err != nil {
		return fmt.Errorf("list picture hashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p domain.PictureHash
		var ph int64
		var rotation int
		if err := rows.Scan(&p.NodeUUID, &ph, &p.Width, &p.Height, &rotation, &p.Size, &p.QuickHash, &p.ContentHash); err != nil {
			return fmt.Errorf("scan picture hash: %w", err)
		}
		p.PHash = uint64(ph)
		if rotation == 90 || rotation == 270 {
			p.Width, p.Height = p.Height, p.Width
		}
		if err := fn(p); err != nil {
			return err
		}
	}
	return rows.Err()
}

// FavoritesOf implements domain.FingerprintStore.
func (d *SpaceDB) FavoritesOf(ctx context.Context, uuids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for len(uuids) > 0 {
		chunk := uuids[:min(len(uuids), 400)]
		uuids = uuids[len(chunk):]
		args := make([]any, len(chunk))
		for i, u := range chunk {
			args[i] = u
		}
		rows, err := d.reader.QueryContext(ctx, `SELECT node_uuid FROM favorites WHERE node_uuid IN (`+strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")+`)`, args...)
		if err != nil {
			return nil, fmt.Errorf("query favorites: %w", err)
		}
		for rows.Next() {
			var u string
			if err := rows.Scan(&u); err != nil {
				rows.Close()
				return nil, err
			}
			out[u] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}
