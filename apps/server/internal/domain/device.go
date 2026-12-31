package domain

import (
	"context"
	"time"
)

// Pairing states.
const (
	PairingPending  = "pending"  // the QR code is shown, nobody scanned it yet
	PairingClaimed  = "claimed"  // a phone scanned it and waits for the owner's decision
	PairingApproved = "approved" // the owner allowed it
	PairingDenied   = "denied"   // the owner refused it
	PairingExpired  = "expired"  // the code is out of date (derived from ExpiresAt)
)

// Device is a paired mobile device. ID is random; the token that authenticates it is never stored (only its hash).
type Device struct {
	ID         string
	Name       string
	Platform   string
	CreatedAt  time.Time
	LastSeenAt time.Time
	RevokedAt  *time.Time
}

// Pairing is an attempt to pair a device.
type Pairing struct {
	ID             string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	State          string
	DeviceName     string
	DevicePlatform string
	// DeviceID is set once the approved device collected its token.
	DeviceID string
}

// DeviceStore persists the paired devices and the pairings. Hashes are hex SHA-256 values.
type DeviceStore interface {
	CreatePairing(ctx context.Context, p Pairing, codeHash string) error
	// Pairing returns a pairing by id, or ErrNotFound. The state is the stored one (expiry is derived by the caller).
	Pairing(ctx context.Context, id string) (Pairing, error)
	// ClaimPairing moves the pending, unexpired pairing with that code hash to claimed. ErrNotFound when no
	// such pairing is claimable.
	ClaimPairing(ctx context.Context, codeHash, pollHash, name, platform string, now time.Time) (Pairing, error)
	// PairingByPoll returns the pairing with that poll hash, or ErrNotFound.
	PairingByPoll(ctx context.Context, pollHash string) (Pairing, error)
	// DecidePairing moves a claimed, unexpired pairing to approved or denied (ErrConflict otherwise, ErrNotFound when unknown).
	DecidePairing(ctx context.Context, id, state string, now time.Time) error
	// CollectPairing atomically creates the device of an approved, unexpired pairing that has none yet and links it.
	// ErrConflict when the pairing is not approved or was already collected.
	CollectPairing(ctx context.Context, id string, d Device, tokenHash string, now time.Time) error
	// DeleteOldPairings deletes the pairings that expired before the given time.
	DeleteOldPairings(ctx context.Context, before time.Time) (int, error)

	// DeviceByToken returns the device (revoked ones included) of a token hash, or ErrNotFound.
	DeviceByToken(ctx context.Context, tokenHash string) (Device, error)
	TouchDevice(ctx context.Context, id string, seen time.Time) error
	// ListDevices returns the active devices, newest first.
	ListDevices(ctx context.Context) ([]Device, error)
	// RevokeDevice revokes an active device; ErrNotFound when unknown or already revoked.
	RevokeDevice(ctx context.Context, id string, now time.Time) error
}

// ContentCheck is the answer of ContentIndex.Check.
type ContentCheck struct {
	// Present are the hashes (lowercase hex) of files already stored in an active space.
	Present map[string]bool
	// Deleted are the hashes of contents that the user deleted and that no active space holds any more.
	Deleted map[string]bool
	// Pending is the number of live files that are not hashed yet; while it is not 0 (or a space is not active), an
	// absent hash is not authoritative.
	Pending int
	// Complete is true when every file of every space is hashed and every space was looked at.
	Complete bool
}

// ContentIndex tells which content hashes are already stored.
type ContentIndex interface {
	Check(ctx context.Context, hashes []string) (ContentCheck, error)
}
