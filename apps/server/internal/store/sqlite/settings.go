package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var (
	_ domain.SettingsStore = (*Store)(nil)
	_ domain.ProfileStore  = (*Store)(nil)
)

// ListSettings implements domain.SettingsStore.
func (s *Store) ListSettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("scan setting: %w", err)
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetSetting implements domain.SettingsStore.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	if err != nil {
		return fmt.Errorf("set setting %q: %w", key, err)
	}
	return nil
}

// DeleteSetting implements domain.SettingsStore.
func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key); err != nil {
		return fmt.Errorf("delete setting %q: %w", key, err)
	}
	return nil
}

// Profile implements domain.ProfileStore.
func (s *Store) Profile(ctx context.Context) (domain.Profile, error) {
	var (
		p                   domain.Profile
		created             string
		pwChanged, enrolled sql.NullInt64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT display_name, created_at, password_changed_at, totp_enrolled_at FROM account WHERE id = 1`,
	).Scan(&p.DisplayName, &created, &pwChanged, &enrolled)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Profile{}, fmt.Errorf("account: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Profile{}, fmt.Errorf("query profile: %w", err)
	}
	if p.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return domain.Profile{}, fmt.Errorf("parse account created_at: %w", err)
	}
	if pwChanged.Valid {
		t := time.Unix(pwChanged.Int64, 0).UTC()
		p.PasswordChangedAt = &t
	}
	if enrolled.Valid {
		t := time.Unix(enrolled.Int64, 0).UTC()
		p.TOTPEnrolledAt = &t
	}
	return p, nil
}

// SetDisplayName implements domain.ProfileStore.
func (s *Store) SetDisplayName(ctx context.Context, name string) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE account SET display_name = ? WHERE id = 1`, name)
	if err != nil {
		return fmt.Errorf("set display name: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("account: %w", domain.ErrNotFound)
	}
	return nil
}
