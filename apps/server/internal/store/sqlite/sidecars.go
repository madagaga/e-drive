package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

// qSidecarApplyTime gives a processed media row the capture time of its sidecar, unless the file states its own.
// qSidecarApplyGPS gives it the position of the sidecar when the file has none.
const (
	qSidecarApplyTime = `UPDATE media SET taken_at = (SELECT s.taken_at FROM media_sidecar s WHERE s.node_uuid = media.node_uuid),
	                       taken_source = 'sidecar', updated_at = ?
	                     WHERE node_uuid = ? AND meta_done = 1 AND (taken_source IS NULL OR taken_source <> 'exif')
	                       AND EXISTS (SELECT 1 FROM media_sidecar s WHERE s.node_uuid = media.node_uuid AND s.taken_at IS NOT NULL
	                                     AND (media.taken_at IS NULL OR s.taken_at <> media.taken_at OR media.taken_source <> 'sidecar'))`
	qSidecarApplyGPS = `UPDATE media SET gps_lat = (SELECT s.gps_lat FROM media_sidecar s WHERE s.node_uuid = media.node_uuid),
	                      gps_lon = (SELECT s.gps_lon FROM media_sidecar s WHERE s.node_uuid = media.node_uuid), updated_at = ?
	                    WHERE node_uuid = ? AND meta_done = 1 AND gps_lat IS NULL
	                      AND EXISTS (SELECT 1 FROM media_sidecar s WHERE s.node_uuid = media.node_uuid AND s.gps_lat IS NOT NULL AND s.gps_lon IS NOT NULL)`
)

func (d *SpaceDB) applySidecarTx(ctx context.Context, tx *sql.Tx, nodeUUID string) error {
	now := time.Now().UnixNano()
	if _, err := tx.ExecContext(ctx, qSidecarApplyTime, now, nodeUUID); err != nil {
		return fmt.Errorf("apply sidecar time: %w", err)
	}
	if _, err := tx.ExecContext(ctx, qSidecarApplyGPS, now, nodeUUID); err != nil {
		return fmt.Errorf("apply sidecar position: %w", err)
	}
	return nil
}

// SetSidecar implements domain.SidecarStore.
func (d *SpaceDB) SetSidecar(ctx context.Context, s domain.Sidecar) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		var taken, lat, lon any
		if s.TakenAt != nil {
			taken = s.TakenAt.UnixNano()
		}
		if s.GPSLat != nil && s.GPSLon != nil {
			lat, lon = *s.GPSLat, *s.GPSLon
		}
		src := s.Source
		if src == "" {
			src = "takeout"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO media_sidecar (node_uuid, taken_at, gps_lat, gps_lon, description, source, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			s.NodeUUID, taken, lat, lon, s.Description, src, time.Now().UnixNano()); err != nil {
			return fmt.Errorf("store sidecar: %w", err)
		}
		return d.applySidecarTx(ctx, tx, s.NodeUUID)
	})
}

// GetSidecar implements domain.SidecarStore.
func (d *SpaceDB) GetSidecar(ctx context.Context, nodeUUID string) (domain.Sidecar, error) {
	var (
		s        = domain.Sidecar{NodeUUID: nodeUUID}
		taken    sql.NullInt64
		lat, lon sql.NullFloat64
	)
	err := d.reader.QueryRowContext(ctx, `SELECT taken_at, gps_lat, gps_lon, description, source FROM media_sidecar WHERE node_uuid = ?`, nodeUUID).
		Scan(&taken, &lat, &lon, &s.Description, &s.Source)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Sidecar{}, fmt.Errorf("sidecar of %q: %w", nodeUUID, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Sidecar{}, fmt.Errorf("query sidecar: %w", err)
	}
	if taken.Valid {
		t := time.Unix(0, taken.Int64).UTC()
		s.TakenAt = &t
	}
	if lat.Valid && lon.Valid {
		s.GPSLat, s.GPSLon = &lat.Float64, &lon.Float64
	}
	return s, nil
}
