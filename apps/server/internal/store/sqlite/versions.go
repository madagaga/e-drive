package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

const versionColumns = `id, node_uuid, version_no, size, mtime, content_hash, created_at, storage_path`

const (
	qVerNodeByUUID = `SELECT ` + nodeColumns + ` FROM nodes WHERE uuid = ? AND parent_id IS NOT NULL`
	qVerNextNo     = `SELECT COALESCE(MAX(version_no), 0) + 1 FROM file_versions WHERE node_uuid = ?`
	qVerInsert     = `INSERT INTO file_versions (node_uuid, version_no, size, mtime, content_hash, created_at, storage_path)
	                  VALUES (?, ?, ?, ?, ?, ?, ?)`
	qVerList   = `SELECT ` + versionColumns + ` FROM file_versions WHERE node_uuid = ? ORDER BY version_no DESC`
	qVerGet    = `SELECT ` + versionColumns + ` FROM file_versions WHERE node_uuid = ? AND version_no = ?`
	qVerDelete = `DELETE FROM file_versions WHERE node_uuid = ? AND version_no = ?`
	qVerOld    = `SELECT ` + versionColumns + ` FROM file_versions WHERE created_at <= ? ORDER BY created_at, id`
	qVerOrphan = `SELECT ` + versionColumns + ` FROM file_versions v
	              WHERE NOT EXISTS (SELECT 1 FROM nodes n WHERE n.uuid = v.node_uuid)
	                AND NOT EXISTS (SELECT 1 FROM trash t WHERE t.node_id = v.node_uuid)
	              ORDER BY id`
)

func scanVersion(row scanner) (domain.FileVersion, error) {
	var (
		v              domain.FileVersion
		mtime, created int64
		hash           sql.NullString
	)
	if err := row.Scan(&v.ID, &v.NodeUUID, &v.VersionNo, &v.Size, &mtime, &hash, &created, &v.StoragePath); err != nil {
		return domain.FileVersion{}, err
	}
	if hash.Valid {
		h := hash.String
		v.ContentHash = &h
	}
	v.Mtime, v.CreatedAt = time.Unix(0, mtime).UTC(), time.Unix(0, created).UTC()
	return v, nil
}

// NodeByUUID implements domain.VersionStore.
func (d *SpaceDB) NodeByUUID(ctx context.Context, uuid string) (domain.Node, string, error) {
	n, err := scanNode(d.reader.QueryRowContext(ctx, qVerNodeByUUID, uuid))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Node{}, "", fmt.Errorf("node %q: %w", uuid, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Node{}, "", fmt.Errorf("query node: %w", err)
	}
	p, hidden, err := d.pathOf(ctx, n.ID)
	if err != nil {
		return domain.Node{}, "", err
	}
	if hidden {
		return domain.Node{}, "", fmt.Errorf("node %q: %w", uuid, domain.ErrNotFound)
	}
	return n, p, nil
}

// AddVersion implements domain.VersionStore.
func (d *SpaceDB) AddVersion(ctx context.Context, v domain.FileVersion) (out domain.FileVersion, err error) {
	err = d.inTx(ctx, func(tx *sql.Tx) error {
		var no int
		if err := tx.QueryRowContext(ctx, qVerNextNo, v.NodeUUID).Scan(&no); err != nil {
			return fmt.Errorf("next version number: %w", err)
		}
		var hash any
		if v.ContentHash != nil {
			hash = *v.ContentHash
		}
		res, err := tx.ExecContext(ctx, qVerInsert, v.NodeUUID, no, v.Size, v.Mtime.UnixNano(), hash,
			v.CreatedAt.UnixNano(), v.StoragePath)
		if err != nil {
			return fmt.Errorf("insert version: %w", err)
		}
		out = v
		out.VersionNo = no
		out.ID, _ = res.LastInsertId()
		return nil
	})
	return out, err
}

func (d *SpaceDB) queryVersions(ctx context.Context, q string, args ...any) ([]domain.FileVersion, error) {
	rows, err := d.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	defer rows.Close()
	var out []domain.FileVersion
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, fmt.Errorf("scan version: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ListVersions implements domain.VersionStore.
func (d *SpaceDB) ListVersions(ctx context.Context, nodeUUID string) ([]domain.FileVersion, error) {
	return d.queryVersions(ctx, qVerList, nodeUUID)
}

// GetVersion implements domain.VersionStore.
func (d *SpaceDB) GetVersion(ctx context.Context, nodeUUID string, no int) (domain.FileVersion, error) {
	v, err := scanVersion(d.reader.QueryRowContext(ctx, qVerGet, nodeUUID, no))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FileVersion{}, fmt.Errorf("version %d of node %q: %w", no, nodeUUID, domain.ErrNotFound)
	}
	if err != nil {
		return domain.FileVersion{}, fmt.Errorf("query version: %w", err)
	}
	return v, nil
}

// DeleteVersion implements domain.VersionStore.
func (d *SpaceDB) DeleteVersion(ctx context.Context, nodeUUID string, no int) error {
	return d.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, qVerDelete, nodeUUID, no)
		if err != nil {
			return fmt.Errorf("delete version: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("version %d of node %q: %w", no, nodeUUID, domain.ErrNotFound)
		}
		return nil
	})
}

// ListOldVersions implements domain.VersionStore.
func (d *SpaceDB) ListOldVersions(ctx context.Context, cutoff time.Time) ([]domain.FileVersion, error) {
	return d.queryVersions(ctx, qVerOld, cutoff.UnixNano())
}

// ListOrphanVersions implements domain.VersionStore.
func (d *SpaceDB) ListOrphanVersions(ctx context.Context) ([]domain.FileVersion, error) {
	return d.queryVersions(ctx, qVerOrphan)
}
