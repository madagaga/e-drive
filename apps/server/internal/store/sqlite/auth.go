package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.AuthStore = (*Store)(nil)

// Account returns the account, or domain.ErrNotFound when none exists.
func (s *Store) Account(ctx context.Context) (domain.Account, error) {
	var (
		a       domain.Account
		created string
	)
	err := s.reader.QueryRowContext(ctx, qGetAccount).Scan(&a.PasswordHash, &a.TOTPSecret, &a.TOTPLastStep, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Account{}, fmt.Errorf("account: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Account{}, fmt.Errorf("query account: %w", err)
	}
	if a.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return domain.Account{}, fmt.Errorf("parse account created_at: %w", err)
	}
	return a, nil
}

// CreateAccount stores the account and its recovery codes in one transaction.
func (s *Store) CreateAccount(ctx context.Context, a domain.Account, recoveryHashes []string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx, qCountAccount).Scan(&n); err != nil {
		return fmt.Errorf("count account: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("account already exists: %w", domain.ErrConflict)
	}
	if _, err := tx.ExecContext(ctx, qInsertAccount, a.PasswordHash, a.TOTPSecret, a.TOTPLastStep, formatTime(a.CreatedAt), a.CreatedAt.Unix(), a.CreatedAt.Unix()); err != nil {
		return fmt.Errorf("insert account: %w", err)
	}
	for _, h := range recoveryHashes {
		if _, err := tx.ExecContext(ctx, qInsertRecovery, h); err != nil {
			return fmt.Errorf("insert recovery code: %w", err)
		}
	}
	return tx.Commit()
}

// AdvanceTOTPStep records step when it is greater than the stored one.
func (s *Store) AdvanceTOTPStep(ctx context.Context, step int64) (bool, error) {
	res, err := s.writer.ExecContext(ctx, qAdvanceStep, step, step)
	if err != nil {
		return false, fmt.Errorf("advance totp step: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// UseRecoveryCode consumes an unused recovery code.
func (s *Store) UseRecoveryCode(ctx context.Context, hash string, now time.Time) (bool, error) {
	res, err := s.writer.ExecContext(ctx, qUseRecovery, now.Unix(), hash)
	if err != nil {
		return false, fmt.Errorf("use recovery code: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteAccount removes the account, its recovery codes and every session.
func (s *Store) DeleteAccount(ctx context.Context) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	for _, q := range []string{qDeleteSessions, `DELETE FROM device_pairings`, `DELETE FROM devices`, qDeleteRecovery, qDeleteAccount} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("delete auth data: %w", err)
		}
	}
	return tx.Commit()
}

// SetPasswordHash replaces the password hash.
func (s *Store) SetPasswordHash(ctx context.Context, hash string) error {
	if _, err := s.writer.ExecContext(ctx, qSetPassword, hash); err != nil {
		return fmt.Errorf("set password hash: %w", err)
	}
	return nil
}

// ReplaceTOTP replaces the TOTP secret and the replay-protection step.
func (s *Store) ReplaceTOTP(ctx context.Context, secret string, step int64) error {
	if _, err := s.writer.ExecContext(ctx, qReplaceTOTP, secret, step); err != nil {
		return fmt.Errorf("replace totp: %w", err)
	}
	return nil
}

// ReplaceRecoveryCodes swaps the whole recovery code set in one transaction.
func (s *Store) ReplaceRecoveryCodes(ctx context.Context, hashes []string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, qDeleteRecovery); err != nil {
		return fmt.Errorf("delete recovery codes: %w", err)
	}
	for _, h := range hashes {
		if _, err := tx.ExecContext(ctx, qInsertRecovery, h); err != nil {
			return fmt.Errorf("insert recovery code: %w", err)
		}
	}
	return tx.Commit()
}

// UnusedRecoveryCodes counts the recovery codes still available.
func (s *Store) UnusedRecoveryCodes(ctx context.Context) (int, error) {
	var n int
	if err := s.reader.QueryRowContext(ctx, qCountRecovery).Scan(&n); err != nil {
		return 0, fmt.Errorf("count recovery codes: %w", err)
	}
	return n, nil
}

// DeleteSessionsExcept removes every session but keepID.
func (s *Store) DeleteSessionsExcept(ctx context.Context, keepID string) (int, error) {
	res, err := s.writer.ExecContext(ctx, qDeleteOthers, keepID)
	if err != nil {
		return 0, fmt.Errorf("delete other sessions: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// CreateSession inserts a session.
func (s *Store) CreateSession(ctx context.Context, sess domain.Session) error {
	_, err := s.writer.ExecContext(ctx, qInsertSession, sess.ID, sess.CreatedAt.Unix(), sess.LastSeenAt.Unix(),
		sess.ExpiresAt.Unix(), sess.UserAgent, sess.IP, sess.Label)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func scanSession(row scanner) (domain.Session, error) {
	var (
		s                    domain.Session
		created, seen, expir int64
	)
	if err := row.Scan(&s.ID, &created, &seen, &expir, &s.UserAgent, &s.IP, &s.Label); err != nil {
		return domain.Session{}, err
	}
	s.CreatedAt, s.LastSeenAt, s.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(seen, 0).UTC(), time.Unix(expir, 0).UTC()
	return s, nil
}

// Session returns a session by id.
func (s *Store) Session(ctx context.Context, id string) (domain.Session, error) {
	sess, err := scanSession(s.reader.QueryRowContext(ctx, qGetSession, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, fmt.Errorf("session: %w", domain.ErrNotFound)
	}
	if err != nil {
		return domain.Session{}, fmt.Errorf("query session: %w", err)
	}
	return sess, nil
}

// TouchSession updates the activity time and the sliding expiry.
func (s *Store) TouchSession(ctx context.Context, id string, lastSeen, expires time.Time) error {
	if _, err := s.writer.ExecContext(ctx, qTouchSession, lastSeen.Unix(), expires.Unix(), id); err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

// ListSessions returns all sessions, newest first.
func (s *Store) ListSessions(ctx context.Context) ([]domain.Session, error) {
	rows, err := s.reader.QueryContext(ctx, qListSessions)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()
	var out []domain.Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// DeleteSession removes a session; domain.ErrNotFound when unknown.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	res, err := s.writer.ExecContext(ctx, qDeleteSession, id)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("session: %w", domain.ErrNotFound)
	}
	return nil
}

// DeleteExpiredSessions removes the sessions whose sliding expiry has passed.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error) {
	res, err := s.writer.ExecContext(ctx, qDeleteExpired, now.Unix())
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
