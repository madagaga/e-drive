package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.DeviceStore = (*Store)(nil)

const (
	pairingColumns = `id, created_at, expires_at, state, device_name, device_platform, COALESCE(device_id, '')`
	deviceColumns  = `id, name, platform, created_at, last_seen_at, revoked_at`
)

func scanPairing(row scanner) (domain.Pairing, error) {
	var (
		p                domain.Pairing
		created, expires int64
	)
	if err := row.Scan(&p.ID, &created, &expires, &p.State, &p.DeviceName, &p.DevicePlatform, &p.DeviceID); err != nil {
		return domain.Pairing{}, err
	}
	p.CreatedAt, p.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC()
	return p, nil
}

func scanDevice(row scanner) (domain.Device, error) {
	var (
		d             domain.Device
		created, seen int64
		revoked       sql.NullInt64
	)
	if err := row.Scan(&d.ID, &d.Name, &d.Platform, &created, &seen, &revoked); err != nil {
		return domain.Device{}, err
	}
	d.CreatedAt, d.LastSeenAt = time.Unix(created, 0).UTC(), time.Unix(seen, 0).UTC()
	if revoked.Valid {
		t := time.Unix(revoked.Int64, 0).UTC()
		d.RevokedAt = &t
	}
	return d, nil
}

// CreatePairing implements domain.DeviceStore.
func (s *Store) CreatePairing(ctx context.Context, p domain.Pairing, codeHash string) error {
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO device_pairings (id, code_hash, created_at, expires_at, state) VALUES (?, ?, ?, ?, ?)`,
		p.ID, codeHash, p.CreatedAt.Unix(), p.ExpiresAt.Unix(), domain.PairingPending)
	if err != nil {
		return fmt.Errorf("insert pairing: %w", err)
	}
	return nil
}

// Pairing implements domain.DeviceStore.
func (s *Store) Pairing(ctx context.Context, id string) (domain.Pairing, error) {
	p, err := scanPairing(s.reader.QueryRowContext(ctx, `SELECT `+pairingColumns+` FROM device_pairings WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Pairing{}, fmt.Errorf("pairing: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Pairing{}, fmt.Errorf("query pairing: %w", err)
	}
	return p, nil
}

// ClaimPairing implements domain.DeviceStore. The conditional UPDATE makes a code single use.
func (s *Store) ClaimPairing(ctx context.Context, codeHash, pollHash, name, platform string, now time.Time) (domain.Pairing, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return domain.Pairing{}, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE device_pairings SET state = ?, poll_hash = ?, device_name = ?, device_platform = ?
		 WHERE code_hash = ? AND state = ? AND expires_at > ?`,
		domain.PairingClaimed, pollHash, name, platform, codeHash, domain.PairingPending, now.Unix())
	if err != nil {
		return domain.Pairing{}, fmt.Errorf("claim pairing: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Pairing{}, fmt.Errorf("pairing: %w", domain.ErrNotFound)
	}
	p, err := scanPairing(tx.QueryRowContext(ctx, `SELECT `+pairingColumns+` FROM device_pairings WHERE code_hash = ?`, codeHash))
	if err != nil {
		return domain.Pairing{}, fmt.Errorf("read claimed pairing: %w", err)
	}
	return p, tx.Commit()
}

// PairingByPoll implements domain.DeviceStore.
func (s *Store) PairingByPoll(ctx context.Context, pollHash string) (domain.Pairing, error) {
	if pollHash == "" {
		return domain.Pairing{}, fmt.Errorf("pairing: %w", domain.ErrNotFound)
	}
	p, err := scanPairing(s.reader.QueryRowContext(ctx, `SELECT `+pairingColumns+` FROM device_pairings WHERE poll_hash = ?`, pollHash))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Pairing{}, fmt.Errorf("pairing: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Pairing{}, fmt.Errorf("query pairing: %w", err)
	}
	return p, nil
}

// DecidePairing implements domain.DeviceStore.
func (s *Store) DecidePairing(ctx context.Context, id, state string, now time.Time) error {
	res, err := s.writer.ExecContext(ctx,
		`UPDATE device_pairings SET state = ? WHERE id = ? AND state = ? AND expires_at > ?`,
		state, id, domain.PairingClaimed, now.Unix())
	if err != nil {
		return fmt.Errorf("decide pairing: %w", err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var one int
	if err := s.writer.QueryRowContext(ctx, `SELECT 1 FROM device_pairings WHERE id = ?`, id).Scan(&one); errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("pairing: %w", domain.ErrNotFound)
	}
	return fmt.Errorf("pairing is not waiting for a decision: %w", domain.ErrConflict)
}

// CollectPairing implements domain.DeviceStore.
func (s *Store) CollectPairing(ctx context.Context, id string, d domain.Device, tokenHash string, now time.Time) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE device_pairings SET device_id = ? WHERE id = ? AND state = ? AND device_id IS NULL AND expires_at > ?`,
		d.ID, id, domain.PairingApproved, now.Unix())
	if err != nil {
		return fmt.Errorf("link pairing: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("pairing cannot be collected: %w", domain.ErrConflict)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO devices (`+deviceColumns+`, token_hash) VALUES (?, ?, ?, ?, ?, NULL, ?)`,
		d.ID, d.Name, d.Platform, d.CreatedAt.Unix(), d.LastSeenAt.Unix(), tokenHash); err != nil {
		return fmt.Errorf("insert device: %w", err)
	}
	return tx.Commit()
}

// DeleteOldPairings implements domain.DeviceStore.
func (s *Store) DeleteOldPairings(ctx context.Context, before time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM device_pairings WHERE expires_at <= ?`, before.Unix())
	if err != nil {
		return 0, fmt.Errorf("delete old pairings: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// DeviceByToken implements domain.DeviceStore.
func (s *Store) DeviceByToken(ctx context.Context, tokenHash string) (domain.Device, error) {
	d, err := scanDevice(s.reader.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM devices WHERE token_hash = ?`, tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Device{}, fmt.Errorf("device: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Device{}, fmt.Errorf("query device: %w", err)
	}
	return d, nil
}

// TouchDevice implements domain.DeviceStore.
func (s *Store) TouchDevice(ctx context.Context, id string, seen time.Time) error {
	if _, err := s.writer.ExecContext(ctx, `UPDATE devices SET last_seen_at = ? WHERE id = ?`, seen.Unix(), id); err != nil {
		return fmt.Errorf("touch device: %w", err)
	}
	return nil
}

// ListDevices implements domain.DeviceStore.
func (s *Store) ListDevices(ctx context.Context) ([]domain.Device, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE revoked_at IS NULL ORDER BY created_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()
	var out []domain.Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeDevice implements domain.DeviceStore.
func (s *Store) RevokeDevice(ctx context.Context, id string, now time.Time) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE devices SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.Unix(), id)
	if err != nil {
		return fmt.Errorf("revoke device: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("device: %w", domain.ErrNotFound)
	}
	return nil
}
