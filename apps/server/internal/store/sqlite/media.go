package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"e-drive/internal/domain"
)

const mediaColumns = `m.node_uuid, m.kind, m.mime, m.file_size, m.file_mtime, m.meta_done, m.taken_at, m.taken_source, m.width, m.height,
	m.orientation, m.camera_make, m.camera_model, m.gps_lat, m.gps_lon, m.duration_ms, m.thumb_status, m.thumb_error, m.content_key,
	m.origin, m.added_at, m.updated_at, m.rotation, m.codec, m.thumb_preview, m.phash, m.live_with`

// mediaSyncBatch bounds the rows handled in one transaction of SyncMedia.
const mediaSyncBatch = 1000

var (
	// mediaExtFilter selects the nodes whose name has a media extension (LIKE is case-insensitive for ASCII).
	mediaExtFilter = func() string {
		var parts []string
		for _, e := range domain.MediaExtensions() {
			parts = append(parts, `n.name LIKE '%`+e+`'`)
		}
		return `(` + strings.Join(parts, ` OR `) + `)`
	}()

	qMediaPrune = `DELETE FROM media WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = media.node_uuid)`
	// qMediaStale lists the media files that have no row or whose row is out of date.
	qMediaStale = `SELECT n.uuid, n.name, n.size, n.mtime FROM nodes n LEFT JOIN media m ON m.node_uuid = n.uuid
	               WHERE n.kind = 'file' AND n.missing_since IS NULL AND ` + mediaExtFilter + `
	                 AND (m.node_uuid IS NULL OR m.file_size <> n.size OR m.file_mtime <> n.mtime) LIMIT ?`
	qMediaUpsert = `INSERT INTO media (node_uuid, kind, mime, file_size, file_mtime, origin, added_at, updated_at)
	                VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	                ON CONFLICT (node_uuid) DO UPDATE SET kind = excluded.kind, mime = excluded.mime, file_size = excluded.file_size,
	                  file_mtime = excluded.file_mtime, meta_done = 0, thumb_status = 'pending', thumb_error = NULL, content_key = NULL,
	                  codec = NULL, thumb_preview = 0, phash = NULL, live_with = NULL,
	                  origin = excluded.origin, added_at = excluded.added_at, updated_at = excluded.updated_at`
	qMediaGet = `SELECT ` + mediaColumns + ` FROM media m WHERE m.node_uuid = ?`
	qMediaIn  = `SELECT ` + mediaColumns + ` FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	             WHERE n.parent_id = ? AND n.missing_since IS NULL`
	// qMediaPending only lists rows whose node is visible, so that a deleted or tombstoned file does not spin the queue.
	qMediaPending = `SELECT ` + mediaColumns + ` FROM media m JOIN nodes n ON n.uuid = m.node_uuid
	                 WHERE m.thumb_status = 'pending' AND n.missing_since IS NULL ORDER BY m.added_at DESC, m.node_uuid LIMIT ?`
	qMediaUpdate = `UPDATE media SET meta_done = ?, taken_at = ?, taken_source = ?, width = ?, height = ?, orientation = ?, camera_make = ?,
	                  camera_model = ?, gps_lat = ?, gps_lon = ?, duration_ms = ?, thumb_status = ?, thumb_error = ?, content_key = ?,
	                  codec = ?, thumb_preview = ?, phash = ?, updated_at = ?
	                WHERE node_uuid = ? AND file_size = ? AND file_mtime = ?`
	qMediaRequeue = `UPDATE media SET thumb_status = 'pending', thumb_error = NULL, updated_at = ? WHERE node_uuid = ?`
	qMediaRetry   = `UPDATE media SET thumb_status = 'pending', thumb_error = NULL, updated_at = ?
	                 WHERE thumb_status = 'unsupported' AND kind = ? AND thumb_error LIKE 'tool:%'`
)

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// phashArg stores a hash as a signed integer (SQLite has no unsigned 64-bit type), NULL when there is none.
func phashArg(h *uint64) any {
	if h == nil {
		return nil
	}
	return int64(*h)
}

func nullInt(v int) any {
	if v == 0 {
		return nil
	}
	return v
}

func scanMedia(row scanner) (domain.MediaInfo, error) {
	var (
		m                      domain.MediaInfo
		mtime, added, updated  int64
		metaDone               int
		taken                  sql.NullInt64
		takenSrc, make_, model sql.NullString
		w, h, orient, dur      sql.NullInt64
		lat, lon               sql.NullFloat64
		thumbErr, key          sql.NullString
		rotation               int
		codec, live            sql.NullString
		preview                int
		phash                  sql.NullInt64
	)
	if err := row.Scan(&m.NodeUUID, &m.Kind, &m.Mime, &m.FileSize, &mtime, &metaDone, &taken, &takenSrc, &w, &h, &orient,
		&make_, &model, &lat, &lon, &dur, &m.ThumbStatus, &thumbErr, &key, &m.Origin, &added, &updated, &rotation, &codec, &preview, &phash, &live); err != nil {
		return domain.MediaInfo{}, err
	}
	m.FileMtime = time.Unix(0, mtime).UTC()
	m.MetaDone = metaDone != 0
	if taken.Valid {
		t := time.Unix(0, taken.Int64).UTC()
		m.TakenAt = &t
	}
	m.TakenSource = takenSrc.String
	m.Width, m.Height, m.Orientation, m.DurationMs = int(w.Int64), int(h.Int64), int(orient.Int64), dur.Int64
	m.CameraMake, m.CameraModel = make_.String, model.String
	if lat.Valid && lon.Valid {
		m.GPSLat, m.GPSLon = &lat.Float64, &lon.Float64
	}
	m.Rotation = rotation
	m.Codec, m.ThumbPreview, m.LiveWith = codec.String, preview != 0, live.String
	if phash.Valid {
		h := uint64(phash.Int64)
		m.PHash = &h
	}
	m.ThumbError, m.ContentKey = thumbErr.String, key.String
	m.AddedAt, m.UpdatedAt = time.Unix(0, added).UTC(), time.Unix(0, updated).UTC()
	return m, nil
}

// qLiveRepair unpairs the rows whose partner is gone, changed or points elsewhere.
const qLiveRepair = `UPDATE media SET live_with = NULL WHERE live_with IS NOT NULL AND NOT EXISTS
	(SELECT 1 FROM media o WHERE o.node_uuid = media.live_with AND o.live_with = media.node_uuid)`

// SyncMedia implements domain.MediaStore.
func (d *SpaceDB) SyncMedia(ctx context.Context, origin string, now time.Time) (int, error) {
	n, err := d.syncMedia(ctx, origin, now)
	if err != nil {
		return n, err
	}
	if err := d.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, qLiveRepair)
		return err
	}); err != nil {
		return n, fmt.Errorf("repair live photos: %w", err)
	}
	return n, nil
}

func (d *SpaceDB) syncMedia(ctx context.Context, origin string, now time.Time) (int, error) {
	if err := d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qMediaPrune); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM media_sidecar WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = media_sidecar.node_uuid)`)
		return err
	}); err != nil {
		return 0, fmt.Errorf("prune media: %w", err)
	}
	type stale struct {
		uuid, name string
		size, mt   int64
	}
	total := 0
	for {
		var batch []stale
		err := d.inTx(ctx, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, qMediaStale, mediaSyncBatch)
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
				kind, mime, ok := domain.MediaTypeOf(s.name)
				if !ok {
					continue
				}
				if _, err := tx.ExecContext(ctx, qMediaUpsert, s.uuid, kind, mime, s.size, s.mt, origin, now.UnixNano(), now.UnixNano()); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, fmt.Errorf("sync media: %w", err)
		}
		total += len(batch)
		if len(batch) < mediaSyncBatch {
			return total, nil
		}
	}
}

// GetMedia implements domain.MediaStore.
func (d *SpaceDB) GetMedia(ctx context.Context, nodeUUID string) (domain.MediaInfo, error) {
	m, err := scanMedia(d.reader.QueryRowContext(ctx, qMediaGet, nodeUUID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.MediaInfo{}, fmt.Errorf("media %q: %w", nodeUUID, domain.ErrNotFound)
	}
	if err != nil {
		return domain.MediaInfo{}, fmt.Errorf("query media: %w", err)
	}
	return m, nil
}

// MediaIn implements domain.MediaStore.
func (d *SpaceDB) MediaIn(ctx context.Context, parentID int64) (map[string]domain.MediaInfo, error) {
	rows, err := d.reader.QueryContext(ctx, qMediaIn, parentID)
	if err != nil {
		return nil, fmt.Errorf("list media: %w", err)
	}
	defer rows.Close()
	out := map[string]domain.MediaInfo{}
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, fmt.Errorf("scan media: %w", err)
		}
		out[m.NodeUUID] = m
	}
	return out, rows.Err()
}

// ListPendingMedia implements domain.MediaStore.
func (d *SpaceDB) ListPendingMedia(ctx context.Context, limit int) ([]domain.MediaInfo, error) {
	rows, err := d.reader.QueryContext(ctx, qMediaPending, limit)
	if err != nil {
		return nil, fmt.Errorf("list pending media: %w", err)
	}
	defer rows.Close()
	var out []domain.MediaInfo
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, fmt.Errorf("scan media: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// UpdateMedia implements domain.MediaStore.
func (d *SpaceDB) UpdateMedia(ctx context.Context, m domain.MediaInfo) (bool, error) {
	var ok bool
	err := d.inTx(ctx, func(tx *sql.Tx) error {
		var taken, lat, lon any
		if m.TakenAt != nil {
			taken = m.TakenAt.UnixNano()
		}
		if m.GPSLat != nil && m.GPSLon != nil {
			lat, lon = *m.GPSLat, *m.GPSLon
		}
		meta := 0
		if m.MetaDone {
			meta = 1
		}
		var dur any
		if m.DurationMs > 0 {
			dur = m.DurationMs
		}
		res, err := tx.ExecContext(ctx, qMediaUpdate, meta, taken, nullable(m.TakenSource), nullInt(m.Width), nullInt(m.Height),
			nullInt(m.Orientation), nullable(m.CameraMake), nullable(m.CameraModel), lat, lon, dur, m.ThumbStatus,
			nullable(m.ThumbError), nullable(m.ContentKey), nullable(m.Codec), boolInt(m.ThumbPreview), phashArg(m.PHash), time.Now().UnixNano(), m.NodeUUID, m.FileSize, m.FileMtime.UnixNano())
		if err != nil {
			return fmt.Errorf("update media: %w", err)
		}
		n, _ := res.RowsAffected()
		ok = n > 0
		if ok && m.MetaDone {
			// A sidecar (Takeout JSON) of the file applies after the metadata of the file, in the same
			// transaction: EXIF > sidecar > file time. Two statements that touch nothing without a sidecar.
			return d.applySidecarTx(ctx, tx, m.NodeUUID)
		}
		return nil
	})
	return ok, err
}

// RequeueMedia implements domain.MediaStore.
func (d *SpaceDB) RequeueMedia(ctx context.Context, nodeUUID string) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, qMediaRequeue, time.Now().UnixNano(), nodeUUID); err != nil {
			return fmt.Errorf("requeue media: %w", err)
		}
		return nil
	})
}

// RetryUnsupportedMedia implements domain.MediaStore.
func (d *SpaceDB) RetryUnsupportedMedia(ctx context.Context, kind string) (n int, err error) {
	err = d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qMediaRetry, time.Now().UnixNano(), kind)
		if err != nil {
			return fmt.Errorf("retry unsupported media: %w", err)
		}
		c, _ := res.RowsAffected()
		n = int(c)
		return nil
	})
	return n, err
}

// SetMediaRotation implements domain.MediaStore.
func (d *SpaceDB) SetMediaRotation(ctx context.Context, nodeUUID string, degrees int) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE media SET rotation = ?, updated_at = ? WHERE node_uuid = ?`, degrees, time.Now().UnixNano(), nodeUUID)
		if err != nil {
			return fmt.Errorf("set rotation: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("media %q: %w", nodeUUID, domain.ErrNotFound)
		}
		return nil
	})
}

// UsedContentKeys implements domain.MediaStore.
func (d *SpaceDB) UsedContentKeys(ctx context.Context, keys []string) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	b, _ := json.Marshal(keys)
	rows, err := d.reader.QueryContext(ctx, `SELECT DISTINCT content_key FROM media WHERE content_key IN (SELECT value FROM json_each(?))`, string(b))
	if err != nil {
		return nil, fmt.Errorf("query content keys: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("scan content key: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
