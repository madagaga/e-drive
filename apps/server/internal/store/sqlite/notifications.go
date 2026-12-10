package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.NotificationStore = (*Store)(nil)

const notificationColumns = `id, kind, severity, title, body, link, created_at, read_at, dedup_key, code, params`

// UpsertNotification implements domain.NotificationStore.
func (s *Store) UpsertNotification(ctx context.Context, n domain.Notification) (domain.Notification, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return domain.Notification{}, fmt.Errorf("begin notification: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit
	at := formatFixed(n.CreatedAt)
	pj, err := json.Marshal(n.Params)
	if err != nil {
		return domain.Notification{}, fmt.Errorf("encode notification params: %w", err)
	}
	params := string(pj)
	if n.Params == nil {
		params = "{}"
	}
	var id int64
	if n.DedupKey != "" {
		err = tx.QueryRowContext(ctx,
			`UPDATE notifications SET kind = ?, body = ?, title = ?, severity = ?, link = ?, created_at = ?, code = ?, params = ?
			 WHERE dedup_key = ? AND read_at IS NULL RETURNING id`,
			n.Kind, n.Body, n.Title, n.Severity, n.Link, at, n.Code, params, n.DedupKey).Scan(&id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.Notification{}, fmt.Errorf("refresh notification: %w", err)
		}
	}
	if id == 0 {
		var key any
		if n.DedupKey != "" {
			key = n.DedupKey
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO notifications (kind, severity, title, body, link, created_at, dedup_key, code, params) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			n.Kind, n.Severity, n.Title, n.Body, n.Link, at, key, n.Code, params)
		if err != nil {
			return domain.Notification{}, fmt.Errorf("insert notification: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return domain.Notification{}, err
		}
	}
	row := tx.QueryRowContext(ctx, `SELECT `+notificationColumns+` FROM notifications WHERE id = ?`, id)
	out, err := scanNotification(row)
	if err != nil {
		return domain.Notification{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Notification{}, fmt.Errorf("commit notification: %w", err)
	}
	return out, nil
}

type rowScanner interface{ Scan(dest ...any) error }

func scanNotification(r rowScanner) (domain.Notification, error) {
	var (
		n       domain.Notification
		created string
		read    sql.NullString
		key     sql.NullString
		params  string
	)
	if err := r.Scan(&n.ID, &n.Kind, &n.Severity, &n.Title, &n.Body, &n.Link, &created, &read, &key, &n.Code, &params); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return n, domain.ErrNotFound
		}
		return n, fmt.Errorf("scan notification: %w", err)
	}
	var err error
	if n.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return n, fmt.Errorf("parse notification time: %w", err)
	}
	if read.Valid {
		t, err := time.Parse(time.RFC3339Nano, read.String)
		if err != nil {
			return n, fmt.Errorf("parse notification read time: %w", err)
		}
		n.ReadAt = &t
	}
	n.DedupKey = key.String
	if params != "" && params != "{}" {
		if err := json.Unmarshal([]byte(params), &n.Params); err != nil {
			return n, fmt.Errorf("parse notification params: %w", err)
		}
	}
	return n, nil
}

// ListNotifications implements domain.NotificationStore.
func (s *Store) ListNotifications(ctx context.Context, before int64, limit int) ([]domain.Notification, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT ` + notificationColumns + ` FROM notifications`
	args := []any{}
	if before > 0 {
		q += ` WHERE (created_at, id) < (SELECT created_at, id FROM notifications WHERE id = ?)`
		args = append(args, before)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()
	var out []domain.Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CountUnreadNotifications implements domain.NotificationStore.
func (s *Store) CountUnreadNotifications(ctx context.Context) (int, error) {
	var n int
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM notifications WHERE read_at IS NULL`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return n, nil
}

// MarkNotificationRead implements domain.NotificationStore.
func (s *Store) MarkNotificationRead(ctx context.Context, id int64, at time.Time) error {
	res, err := s.writer.ExecContext(ctx,
		`UPDATE notifications SET read_at = COALESCE(read_at, ?) WHERE id = ?`, formatFixed(at), id)
	if err != nil {
		return fmt.Errorf("mark notification read: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// MarkAllNotificationsRead implements domain.NotificationStore.
func (s *Store) MarkAllNotificationsRead(ctx context.Context, at time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE read_at IS NULL`, formatFixed(at))
	if err != nil {
		return 0, fmt.Errorf("mark all notifications read: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// DeleteNotification implements domain.NotificationStore.
func (s *Store) DeleteNotification(ctx context.Context, id int64) error {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM notifications WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete notification: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// PruneNotifications implements domain.NotificationStore.
func (s *Store) PruneNotifications(ctx context.Context, keep int, readBefore time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM notifications WHERE (read_at IS NOT NULL AND read_at < ?)
		 OR id NOT IN (SELECT id FROM notifications ORDER BY created_at DESC, id DESC LIMIT ?)`,
		formatFixed(readBefore), keep)
	if err != nil {
		return 0, fmt.Errorf("prune notifications: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
