package domain

import (
	"context"
	"errors"
	"time"
)

// ErrUnauthenticated indicates a missing, invalid or expired session.
var ErrUnauthenticated = errors.New("unauthenticated")

// Account is the single owner of the instance.
type Account struct {
	PasswordHash string // PHC-encoded Argon2id hash
	// TOTPSecret is the base32 TOTP secret.
	// TODO(auth): encrypt at rest (key derived from a server secret) after V1.
	TOTPSecret   string
	TOTPLastStep int64 // last accepted TOTP time step (replay protection)
	CreatedAt    time.Time
}

// Session is a login session. ID is the hex SHA-256 of the secret token held
// by the client; the token itself is never stored.
type Session struct {
	ID         string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time // sliding expiry
	UserAgent  string
	IP         string
	Label      string
}

// AuthStore persists the account, its recovery codes and the sessions.
type AuthStore interface {
	// Account returns the account, or ErrNotFound when none exists.
	Account(ctx context.Context) (Account, error)
	// CreateAccount stores the account and its recovery code hashes; ErrConflict when one exists.
	CreateAccount(ctx context.Context, a Account, recoveryHashes []string) error
	// AdvanceTOTPStep atomically records step if it is greater than the stored one.
	AdvanceTOTPStep(ctx context.Context, step int64) (bool, error)
	// UseRecoveryCode marks an unused recovery code as used; false when unknown or already used.
	UseRecoveryCode(ctx context.Context, hash string, now time.Time) (bool, error)
	// DeleteAccount removes the account, its recovery codes and all sessions.
	DeleteAccount(ctx context.Context) error
	// SetPasswordHash replaces the password hash.
	SetPasswordHash(ctx context.Context, hash string) error
	// ReplaceTOTP replaces the TOTP secret and the last accepted step.
	ReplaceTOTP(ctx context.Context, secret string, step int64) error
	// ReplaceRecoveryCodes atomically deletes every recovery code and stores the new hashes.
	ReplaceRecoveryCodes(ctx context.Context, hashes []string) error
	// UnusedRecoveryCodes counts the recovery codes that were not used yet.
	UnusedRecoveryCodes(ctx context.Context) (int, error)

	CreateSession(ctx context.Context, s Session) error
	// Session returns a session by id, or ErrNotFound.
	Session(ctx context.Context, id string) (Session, error)
	TouchSession(ctx context.Context, id string, lastSeen, expires time.Time) error
	ListSessions(ctx context.Context) ([]Session, error)
	// DeleteSession removes a session; ErrNotFound when unknown.
	DeleteSession(ctx context.Context, id string) error
	// DeleteSessionsExcept removes every session but keepID and returns how many were removed.
	DeleteSessionsExcept(ctx context.Context, keepID string) (int, error)
	DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error)
}
