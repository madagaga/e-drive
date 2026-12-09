package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const pendingEnrolTTL = 10 * time.Minute

// ErrEnrolNotFound is returned when a TOTP enrolment is unknown, expired or belongs to another session.
var ErrEnrolNotFound = errors.New("authenticator enrolment not found or expired")

type pendingTOTP struct {
	secret    string
	sessionID string
	expires   time.Time
	attempts  int
}

// TOTPEnrol is returned by StartTOTPEnrol.
type TOTPEnrol struct {
	EnrolID    string
	TOTPSecret string
	OTPAuthURI string
}

// ChangePassword re-authenticates with the current password and a second
// factor, stores the new password and revokes every session but keepSessionID.
// It returns how many sessions were revoked.
func (s *Service) ChangePassword(ctx context.Context, ci ClientInfo, keepSessionID string, c Credentials, newPassword string) (int, error) {
	// Validated first so that a typo does not burn a one-time code.
	if err := ValidatePassword(newPassword); err != nil {
		return 0, err
	}
	if _, err := s.verifyCredentials(ctx, ci, c); err != nil {
		return 0, err
	}
	hash, err := s.hashPassword(ctx, newPassword)
	if err != nil {
		return 0, err
	}
	if err := s.store.SetPasswordHash(ctx, hash); err != nil {
		return 0, fmt.Errorf("store password: %w", err)
	}
	n, err := s.store.DeleteSessionsExcept(ctx, keepSessionID)
	if err != nil {
		return 0, fmt.Errorf("revoke other sessions: %w", err)
	}
	return n, nil
}

// UnusedRecoveryCodes returns how many recovery codes remain usable.
func (s *Service) UnusedRecoveryCodes(ctx context.Context) (int, error) {
	return s.store.UnusedRecoveryCodes(ctx)
}

// RegenerateRecoveryCodes re-authenticates, then replaces the recovery codes.
// The new codes are returned once; the old ones stop working.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, ci ClientInfo, c Credentials) ([]string, error) {
	if _, err := s.verifyCredentials(ctx, ci, c); err != nil {
		return nil, err
	}
	codes, hashes, err := NewRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := s.store.ReplaceRecoveryCodes(ctx, hashes); err != nil {
		return nil, fmt.Errorf("store recovery codes: %w", err)
	}
	return codes, nil
}

// StartTOTPEnrol re-authenticates and returns a fresh TOTP secret. Nothing is
// stored: the current secret stays in force until ConfirmTOTPEnrol succeeds.
func (s *Service) StartTOTPEnrol(ctx context.Context, ci ClientInfo, sessionID string, c Credentials) (TOTPEnrol, error) {
	if _, err := s.verifyCredentials(ctx, ci, c); err != nil {
		return TOTPEnrol{}, err
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		return TOTPEnrol{}, err
	}
	id, err := randomToken(16)
	if err != nil {
		return TOTPEnrol{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, p := range s.enrolments {
		if !now.Before(p.expires) || p.sessionID == sessionID {
			delete(s.enrolments, k)
		}
	}
	s.enrolments[id] = &pendingTOTP{secret: secret, sessionID: sessionID, expires: now.Add(pendingEnrolTTL)}
	return TOTPEnrol{EnrolID: id, TOTPSecret: secret, OTPAuthURI: OTPAuthURI(issuer, account, secret)}, nil
}

// ConfirmTOTPEnrol checks a code produced by the new secret and only then
// replaces the stored secret. Failures count against the login rate limiter.
func (s *Service) ConfirmTOTPEnrol(ctx context.Context, ci ClientInfo, sessionID, enrolID, code string) error {
	if wait := s.loginLim.Check(loginKey(ci), accountKey); wait > 0 {
		return &RateLimitedError{wait}
	}
	s.mu.Lock()
	p, ok := s.enrolments[enrolID]
	if !ok || p.sessionID != sessionID || !s.now().Before(p.expires) {
		s.mu.Unlock()
		return ErrEnrolNotFound
	}
	step, valid := ValidateTOTP(p.secret, code, s.now(), 0)
	if !valid {
		if p.attempts++; p.attempts >= maxSetupTries {
			delete(s.enrolments, enrolID)
		}
		s.mu.Unlock()
		s.loginLim.Fail(loginKey(ci), accountKey)
		return ErrInvalidCode
	}
	delete(s.enrolments, enrolID)
	s.mu.Unlock()
	if err := s.store.ReplaceTOTP(ctx, p.secret, step); err != nil {
		return fmt.Errorf("store totp secret: %w", err)
	}
	return nil
}

// RevokeOthers deletes every session but keepID and returns how many were removed.
func (s *Service) RevokeOthers(ctx context.Context, keepID string) (int, error) {
	return s.store.DeleteSessionsExcept(ctx, keepID)
}
