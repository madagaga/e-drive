package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.AlbumStore = (*Store)(nil)

const albumSelect = `SELECT a.id, a.name, a.cover_space_id, a.cover_node_uuid, a.created_at, a.updated_at,
	(SELECT COUNT(*) FROM album_items i WHERE i.album_id = a.id) FROM albums a`

func scanAlbum(row scanner) (domain.Album, error) {
	var (
		a                   domain.Album
		coverSpace, coverID sql.NullString
		created, updated    string
	)
	if err := row.Scan(&a.ID, &a.Name, &coverSpace, &coverID, &created, &updated, &a.Count); err != nil {
		return domain.Album{}, err
	}
	if coverSpace.Valid && coverID.Valid {
		a.Cover = &domain.NodeRef{SpaceID: coverSpace.String, NodeUUID: coverID.String}
	}
	var err error
	if a.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return domain.Album{}, fmt.Errorf("parse created_at: %w", err)
	}
	if a.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return domain.Album{}, fmt.Errorf("parse updated_at: %w", err)
	}
	return a, nil
}

func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// CreateAlbum implements domain.AlbumStore.
func (s *Store) CreateAlbum(ctx context.Context, a domain.Album) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO albums (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		a.ID, a.Name, formatTime(a.CreatedAt), formatTime(a.UpdatedAt))
	if err != nil {
		return fmt.Errorf("insert album: %w", err)
	}
	return nil
}

// ListAlbums implements domain.AlbumStore.
func (s *Store) ListAlbums(ctx context.Context) ([]domain.Album, error) {
	rows, err := s.reader.QueryContext(ctx, albumSelect+` ORDER BY a.updated_at DESC, a.id`)
	if err != nil {
		return nil, fmt.Errorf("list albums: %w", err)
	}
	defer rows.Close()
	var out []domain.Album
	for rows.Next() {
		a, err := scanAlbum(rows)
		if err != nil {
			return nil, fmt.Errorf("scan album: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAlbum implements domain.AlbumStore.
func (s *Store) GetAlbum(ctx context.Context, id string) (domain.Album, error) {
	a, err := scanAlbum(s.reader.QueryRowContext(ctx, albumSelect+` WHERE a.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Album{}, fmt.Errorf("album %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Album{}, fmt.Errorf("query album: %w", err)
	}
	return a, nil
}

func (s *Store) touchAlbum(ctx context.Context, tx *sql.Tx, id string, now time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE albums SET updated_at = ? WHERE id = ?`, formatTime(now), id)
	if err != nil {
		return fmt.Errorf("update album: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("album %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// RenameAlbum implements domain.AlbumStore.
func (s *Store) RenameAlbum(ctx context.Context, id, name string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.touchAlbum(ctx, tx, id, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE albums SET name = ? WHERE id = ?`, name, id)
		return err
	})
}

// SetAlbumCover implements domain.AlbumStore.
func (s *Store) SetAlbumCover(ctx context.Context, id string, cover *domain.NodeRef, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.touchAlbum(ctx, tx, id, now); err != nil {
			return err
		}
		var sp, node any
		if cover != nil {
			sp, node = cover.SpaceID, cover.NodeUUID
		}
		_, err := tx.ExecContext(ctx, `UPDATE albums SET cover_space_id = ?, cover_node_uuid = ? WHERE id = ?`, sp, node, id)
		return err
	})
}

// DeleteAlbum implements domain.AlbumStore.
func (s *Store) DeleteAlbum(ctx context.Context, id string) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM albums WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete album: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("album %q: %w", id, domain.ErrNotFound)
	}
	return nil
}

// AlbumItems implements domain.AlbumStore.
func (s *Store) AlbumItems(ctx context.Context, id string) ([]domain.AlbumItem, error) {
	if _, err := s.GetAlbum(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT space_id, node_uuid, position, added_at FROM album_items WHERE album_id = ? ORDER BY position`, id)
	if err != nil {
		return nil, fmt.Errorf("list album items: %w", err)
	}
	defer rows.Close()
	var out []domain.AlbumItem
	for rows.Next() {
		var it domain.AlbumItem
		var added string
		if err := rows.Scan(&it.SpaceID, &it.NodeUUID, &it.Position, &added); err != nil {
			return nil, fmt.Errorf("scan album item: %w", err)
		}
		it.AddedAt, _ = time.Parse(time.RFC3339Nano, added)
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddAlbumItems implements domain.AlbumStore.
func (s *Store) AddAlbumItems(ctx context.Context, id string, refs []domain.NodeRef, now time.Time) (added int, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.touchAlbum(ctx, tx, id, now); err != nil {
			return err
		}
		var next int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position) + 1, 0) FROM album_items WHERE album_id = ?`, id).Scan(&next); err != nil {
			return fmt.Errorf("next position: %w", err)
		}
		for _, r := range refs {
			res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO album_items (album_id, space_id, node_uuid, position, added_at) VALUES (?, ?, ?, ?, ?)`,
				id, r.SpaceID, r.NodeUUID, next, formatTime(now))
			if err != nil {
				return fmt.Errorf("insert album item: %w", err)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				next++
				added++
			}
		}
		return nil
	})
	return added, err
}

// RemoveAlbumItems implements domain.AlbumStore.
func (s *Store) RemoveAlbumItems(ctx context.Context, id string, refs []domain.NodeRef, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.touchAlbum(ctx, tx, id, now); err != nil {
			return err
		}
		for _, r := range refs {
			if _, err := tx.ExecContext(ctx, `DELETE FROM album_items WHERE album_id = ? AND space_id = ? AND node_uuid = ?`, id, r.SpaceID, r.NodeUUID); err != nil {
				return fmt.Errorf("delete album item: %w", err)
			}
		}
		return nil
	})
}

// ReorderAlbumItems implements domain.AlbumStore.
func (s *Store) ReorderAlbumItems(ctx context.Context, id string, order []domain.NodeRef, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.touchAlbum(ctx, tx, id, now); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT space_id, node_uuid FROM album_items WHERE album_id = ? ORDER BY position`, id)
		if err != nil {
			return fmt.Errorf("list album items: %w", err)
		}
		var current []domain.NodeRef
		for rows.Next() {
			var r domain.NodeRef
			if err := rows.Scan(&r.SpaceID, &r.NodeUUID); err != nil {
				rows.Close()
				return err
			}
			current = append(current, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		in := make(map[domain.NodeRef]bool, len(current))
		for _, r := range current {
			in[r] = true
		}
		final := make([]domain.NodeRef, 0, len(current))
		placed := make(map[domain.NodeRef]bool, len(current))
		for _, r := range order {
			if in[r] && !placed[r] {
				placed[r] = true
				final = append(final, r)
			}
		}
		for _, r := range current {
			if !placed[r] {
				final = append(final, r)
			}
		}
		for i, r := range final {
			if _, err := tx.ExecContext(ctx, `UPDATE album_items SET position = ? WHERE album_id = ? AND space_id = ? AND node_uuid = ?`, i, id, r.SpaceID, r.NodeUUID); err != nil {
				return fmt.Errorf("reorder album item: %w", err)
			}
		}
		return nil
	})
}

// AlbumsOf implements domain.AlbumStore.
func (s *Store) AlbumsOf(ctx context.Context, ref domain.NodeRef) ([]domain.Album, error) {
	rows, err := s.reader.QueryContext(ctx, albumSelect+` WHERE a.id IN (SELECT album_id FROM album_items WHERE space_id = ? AND node_uuid = ?) ORDER BY a.name COLLATE NOCASE, a.id`,
		ref.SpaceID, ref.NodeUUID)
	if err != nil {
		return nil, fmt.Errorf("list albums of node: %w", err)
	}
	defer rows.Close()
	var out []domain.Album
	for rows.Next() {
		a, err := scanAlbum(rows)
		if err != nil {
			return nil, fmt.Errorf("scan album: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddAlbumApply implements domain.AlbumStore.
func (s *Store) AddAlbumApply(ctx context.Context, a domain.AlbumApply) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO album_applies (id, album_id, space_id, dest_uuid, dest_path, created_path, applied_at, moved, skipped, failed)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, a.AlbumID, a.SpaceID, a.DestUUID, a.DestPath, a.CreatedPath, formatTime(a.AppliedAt), a.Moved, a.Skipped, a.Failed)
	if err != nil {
		return fmt.Errorf("insert album apply: %w", err)
	}
	return nil
}

// LatestAlbumApply implements domain.AlbumStore.
func (s *Store) LatestAlbumApply(ctx context.Context, albumID string) (domain.AlbumApply, error) {
	var (
		a       domain.AlbumApply
		applied string
		undone  sql.NullString
	)
	err := s.reader.QueryRowContext(ctx, `SELECT id, album_id, space_id, dest_uuid, dest_path, created_path, applied_at, moved, skipped, failed, undone_at
		FROM album_applies WHERE album_id = ? ORDER BY applied_at DESC, rowid DESC LIMIT 1`, albumID).
		Scan(&a.ID, &a.AlbumID, &a.SpaceID, &a.DestUUID, &a.DestPath, &a.CreatedPath, &applied, &a.Moved, &a.Skipped, &a.Failed, &undone)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AlbumApply{}, fmt.Errorf("album %q was never applied: %w", albumID, domain.ErrNotFound)
	}
	if err != nil {
		return domain.AlbumApply{}, fmt.Errorf("query album apply: %w", err)
	}
	if a.AppliedAt, err = time.Parse(time.RFC3339Nano, applied); err != nil {
		return domain.AlbumApply{}, fmt.Errorf("parse applied_at: %w", err)
	}
	if undone.Valid {
		t, err := time.Parse(time.RFC3339Nano, undone.String)
		if err != nil {
			return domain.AlbumApply{}, fmt.Errorf("parse undone_at: %w", err)
		}
		a.UndoneAt = &t
	}
	return a, nil
}

// MarkAlbumApplyUndone implements domain.AlbumStore.
func (s *Store) MarkAlbumApplyUndone(ctx context.Context, id string, at time.Time) error {
	if _, err := s.writer.ExecContext(ctx, `UPDATE album_applies SET undone_at = ? WHERE id = ?`, formatTime(at), id); err != nil {
		return fmt.Errorf("mark album apply undone: %w", err)
	}
	return nil
}
