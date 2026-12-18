package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"e-drive/internal/domain"
)

var _ domain.DedupStore = (*SpaceDB)(nil)

// The listings of the duplicates feature cover the visible files only (photoHidden and photoVisible: not tombstoned,
// not below a tombstoned or dot folder, not a dot file, not masked) and ignore the content hashes that do not match
// the node any more (chFresh).
const (
	// The hash is read as lowercase hex, the form the groups and the API use.
	qFileHashes = photoHidden + ` SELECT n.uuid, n.name, n.size, n.mtime, lower(hex(h.hash)) FROM content_hashes h
	      JOIN nodes n ON n.uuid = h.node_uuid AND ` + chFresh + `
	      WHERE n.kind = 'file' AND ` + photoVisible
	qFpPictures = photoHidden + ` SELECT m.node_uuid, m.phash, COALESCE(m.width, 0), COALESCE(m.height, 0), m.rotation, n.size,
	        COALESCE(lower(hex(h.hash)), '')
	      FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	      LEFT JOIN content_hashes h ON h.node_uuid = n.uuid AND ` + chFresh + `
	      WHERE m.phash IS NOT NULL AND m.kind = 'image' AND m.meta_done <> 0 AND m.file_size = n.size AND m.file_mtime = n.mtime
	        AND n.kind = 'file' AND ` + photoVisible
)

// FilesOfSize implements domain.DedupStore.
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

// ForEachFileHash implements domain.DedupStore.
func (d *SpaceDB) ForEachFileHash(ctx context.Context, fn func(domain.FileHash) error) error {
	rows, err := d.reader.QueryContext(ctx, qFileHashes)
	if err != nil {
		return fmt.Errorf("list content hashes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f domain.FileHash
		var mtime int64
		if err := rows.Scan(&f.NodeUUID, &f.Name, &f.Size, &mtime, &f.ContentHash); err != nil {
			return fmt.Errorf("scan content hash: %w", err)
		}
		f.Mtime = time.Unix(0, mtime).UTC()
		if err := fn(f); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ForEachPictureHash implements domain.DedupStore.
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
		if err := rows.Scan(&p.NodeUUID, &ph, &p.Width, &p.Height, &rotation, &p.Size, &p.ContentHash); err != nil {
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

// FavoritesOf implements domain.DedupStore.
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
