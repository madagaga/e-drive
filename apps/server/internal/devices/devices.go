// Package devices pairs mobile devices with the instance and authenticates them with a bearer token.
//
// A pairing is started by the owner from the web UI (a QR code holding a one-time code). The phone claims it, the
// owner approves or denies it on the web, and the phone then collects its device token exactly once. Only the
// SHA-256 of the codes and of the token is stored.
package devices

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"e-drive/internal/auth"
	"e-drive/internal/domain"
)

const (
	// PairingTTL is how long a QR code can be scanned and the pairing decided.
	PairingTTL = 5 * time.Minute
	// TouchInterval is the minimum delay between two updates of a device's last_seen_at.
	TouchInterval = time.Minute
	// TokenPrefix marks device tokens (it lets secret scanners and humans recognise them).
	TokenPrefix = "edv_"

	maxNameLen = 64
)

// Errors of the pairing flow.
var (
	// ErrInvalidCode is an unknown, expired or already used pairing code.
	ErrInvalidCode = errors.New("invalid pairing code")
	// ErrNotPending means the pairing is not waiting for the owner's decision any more.
	ErrNotPending = errors.New("pairing is not waiting for a decision")
	// ErrUnknownPoll is an unknown poll token.
	ErrUnknownPoll = errors.New("unknown poll token")
)

// Config configures a Service.
type Config struct {
	Store domain.DeviceStore
	Now   func() time.Time // defaults to time.Now
	Log   *slog.Logger
}

// Service is the device use case set.
type Service struct {
	store domain.DeviceStore
	now   func() time.Time
	log   *slog.Logger
	lim   *auth.Limiter

	mu      sync.Mutex
	touched map[string]time.Time // last_seen_at writes, to throttle without reading the row
}

// New builds a Service.
func New(c Config) *Service {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	return &Service{store: c.Store, now: c.Now, log: c.Log, lim: auth.NewLimiter(c.Now), touched: map[string]time.Time{}}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("random: %w", err)
	}
	return b, nil
}

// NewPairing is a freshly created pairing with its clear code (never stored).
type NewPairing struct {
	Pairing domain.Pairing
	Code    string
}

// CreatePairing starts a pairing: a 128-bit code, valid for PairingTTL.
func (s *Service) CreatePairing(ctx context.Context) (NewPairing, error) {
	idb, err := randomBytes(12)
	if err != nil {
		return NewPairing{}, err
	}
	cb, err := randomBytes(16)
	if err != nil {
		return NewPairing{}, err
	}
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(cb)
	now := s.now().UTC()
	p := domain.Pairing{ID: hex.EncodeToString(idb), CreatedAt: now, ExpiresAt: now.Add(PairingTTL), State: domain.PairingPending}
	if err := s.store.CreatePairing(ctx, p, hashOf(code)); err != nil {
		return NewPairing{}, err
	}
	return NewPairing{Pairing: p, Code: code}, nil
}

// withState reports a stored pairing with its derived state: a pairing that is not decided or collected and whose
// time is up is expired.
func (s *Service) withState(p domain.Pairing) domain.Pairing {
	live := p.State == domain.PairingPending || p.State == domain.PairingClaimed || (p.State == domain.PairingApproved && p.DeviceID == "")
	if live && !s.now().Before(p.ExpiresAt) {
		p.State = domain.PairingExpired
	}
	return p
}

// Pairing returns a pairing (domain.ErrNotFound when unknown).
func (s *Service) Pairing(ctx context.Context, id string) (domain.Pairing, error) {
	p, err := s.store.Pairing(ctx, id)
	if err != nil {
		return domain.Pairing{}, err
	}
	return s.withState(p), nil
}

// Claimed is what the phone gets after scanning the code.
type Claimed struct {
	PairingID string
	PollToken string
}

func normalizeCode(c string) string {
	return strings.ToUpper(strings.TrimSpace(c))
}

func cleanName(n string) string {
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(n))
	for utf8.RuneCountInString(n) > maxNameLen {
		_, sz := utf8.DecodeLastRuneInString(n)
		n = n[:len(n)-sz]
	}
	return strings.TrimSpace(n)
}

func validPlatform(p string) bool {
	if p == "" || len(p) > 16 {
		return false
	}
	for _, r := range p {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func ipKey(ci auth.ClientInfo) string { return "pair-ip:" + ci.IP }

// Claim registers the phone against a code. An unknown, expired or used code is ErrInvalidCode and counts as a
// failure of the caller's address; a locked address gets an *auth.RateLimitedError.
func (s *Service) Claim(ctx context.Context, ci auth.ClientInfo, code, name, platform string) (Claimed, error) {
	if wait := s.lim.Check(ipKey(ci)); wait > 0 {
		return Claimed{}, &auth.RateLimitedError{RetryAfter: wait}
	}
	name, platform = cleanName(name), strings.ToLower(strings.TrimSpace(platform))
	if name == "" || !validPlatform(platform) {
		return Claimed{}, fmt.Errorf("device name and platform are required: %w", domain.ErrInvalid)
	}
	pollTok, err := randomBytes(32)
	if err != nil {
		return Claimed{}, err
	}
	poll := base64.RawURLEncoding.EncodeToString(pollTok)
	p, err := s.store.ClaimPairing(ctx, hashOf(normalizeCode(code)), hashOf(poll), name, platform, s.now())
	if errors.Is(err, domain.ErrNotFound) {
		s.lim.Fail(ipKey(ci))
		return Claimed{}, ErrInvalidCode
	}
	if err != nil {
		return Claimed{}, err
	}
	return Claimed{PairingID: p.ID, PollToken: poll}, nil
}

// PollResult is the outcome of a poll.
type PollResult struct {
	State    string // domain.Pairing* state
	Token    string // set once, when the approved pairing is collected
	DeviceID string
}

// Poll lets the phone follow its pairing. When the pairing is approved, the first poll creates the device and returns
// its token; the token cannot be obtained again.
func (s *Service) Poll(ctx context.Context, ci auth.ClientInfo, pollToken string) (PollResult, error) {
	if wait := s.lim.Check(ipKey(ci)); wait > 0 {
		return PollResult{}, &auth.RateLimitedError{RetryAfter: wait}
	}
	p, err := s.store.PairingByPoll(ctx, hashOf(pollToken))
	if errors.Is(err, domain.ErrNotFound) {
		s.lim.Fail(ipKey(ci))
		return PollResult{}, ErrUnknownPoll
	}
	if err != nil {
		return PollResult{}, err
	}
	p = s.withState(p)
	if p.State != domain.PairingApproved {
		return PollResult{State: p.State}, nil
	}
	if p.DeviceID != "" { // already collected
		return PollResult{State: "collected"}, nil
	}
	idb, err := randomBytes(12)
	if err != nil {
		return PollResult{}, err
	}
	tb, err := randomBytes(32)
	if err != nil {
		return PollResult{}, err
	}
	tok := TokenPrefix + base64.RawURLEncoding.EncodeToString(tb)
	now := s.now().UTC()
	d := domain.Device{ID: hex.EncodeToString(idb), Name: p.DeviceName, Platform: p.DevicePlatform, CreatedAt: now, LastSeenAt: now}
	if err := s.store.CollectPairing(ctx, p.ID, d, hashOf(tok), now); err != nil {
		if errors.Is(err, domain.ErrConflict) { // lost a race with another poll, or expired meanwhile
			return PollResult{State: "collected"}, nil
		}
		return PollResult{}, err
	}
	return PollResult{State: domain.PairingApproved, Token: tok, DeviceID: d.ID}, nil
}

// Approve lets the claimed device in.
func (s *Service) Approve(ctx context.Context, id string) error {
	return s.decide(ctx, id, domain.PairingApproved)
}

// Deny refuses the claimed device.
func (s *Service) Deny(ctx context.Context, id string) error {
	return s.decide(ctx, id, domain.PairingDenied)
}

func (s *Service) decide(ctx context.Context, id, state string) error {
	err := s.store.DecidePairing(ctx, id, state, s.now())
	if errors.Is(err, domain.ErrConflict) {
		return ErrNotPending
	}
	return err
}

// Authenticate resolves a bearer token to its device. It returns domain.ErrUnauthenticated for unknown or revoked
// tokens, and refreshes last_seen_at at most once a minute.
func (s *Service) Authenticate(ctx context.Context, token string) (domain.Device, error) {
	if !strings.HasPrefix(token, TokenPrefix) {
		return domain.Device{}, domain.ErrUnauthenticated
	}
	d, err := s.store.DeviceByToken(ctx, hashOf(token))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Device{}, domain.ErrUnauthenticated
	}
	if err != nil {
		return domain.Device{}, fmt.Errorf("load device: %w", err)
	}
	if d.RevokedAt != nil {
		return domain.Device{}, domain.ErrUnauthenticated
	}
	now := s.now()
	s.mu.Lock()
	last, ok := s.touched[d.ID]
	if !ok {
		last = d.LastSeenAt
	}
	due := now.Sub(last) >= TouchInterval
	if due {
		s.touched[d.ID] = now
	}
	s.mu.Unlock()
	if due {
		if err := s.store.TouchDevice(ctx, d.ID, now); err != nil {
			s.log.Warn("cannot update device activity", "err", err)
		} else {
			d.LastSeenAt = now.UTC()
		}
	}
	return d, nil
}

// List returns the active devices, newest first.
func (s *Service) List(ctx context.Context) ([]domain.Device, error) { return s.store.ListDevices(ctx) }

// Revoke revokes a device (domain.ErrNotFound when unknown or already revoked).
func (s *Service) Revoke(ctx context.Context, id string) error {
	err := s.store.RevokeDevice(ctx, id, s.now())
	if err == nil {
		s.mu.Lock()
		delete(s.touched, id)
		s.mu.Unlock()
	}
	return err
}

// Cleanup removes the pairings that expired more than an hour ago.
func (s *Service) Cleanup(ctx context.Context) error {
	_, err := s.store.DeleteOldPairings(ctx, s.now().Add(-time.Hour))
	return err
}
