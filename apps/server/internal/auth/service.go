package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"e-drive/internal/domain"
)

// Session and setup lifetimes.
const (
	SlidingTTL    = 30 * 24 * time.Hour // renewed by activity
	AbsoluteTTL   = 90 * 24 * time.Hour // hard limit since login
	TouchInterval = time.Minute         // minimum delay between last_seen_at updates

	SetupTokenTTL   = 24 * time.Hour
	pendingSetupTTL = 15 * time.Minute
	maxPending      = 8
	maxSetupTries   = 10

	MinPasswordLen = 10
	MaxPasswordLen = 1024

	issuer  = "e-drive"
	account = "owner"
)

// Errors returned by the service. HTTP maps them to statuses.
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidSetupToken  = errors.New("invalid or expired setup token")
	ErrSetupNotFound      = errors.New("setup not found or expired")
	ErrInvalidCode        = errors.New("invalid verification code")
	ErrAlreadySetup       = fmt.Errorf("the account is already set up: %w", domain.ErrConflict)
)

// WeakPasswordError reports a password outside the length limits.
type WeakPasswordError struct{ Reason string }

func (e *WeakPasswordError) Error() string { return "invalid password: " + e.Reason }
func (e *WeakPasswordError) Unwrap() error { return domain.ErrInvalid }

// RateLimitedError is returned while a key is locked by the brute-force limiter.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("too many failed attempts, retry in %s", e.RetryAfter.Round(time.Second))
}

// Config configures a Service.
type Config struct {
	Store domain.AuthStore
	Now   func() time.Time // defaults to time.Now
	// Params are the Argon2id parameters used until Calibrate runs (DefaultParams when zero).
	Params Params
	Log    *slog.Logger
	// MaxConcurrentHashes bounds simultaneous password hashes (default 2).
	MaxConcurrentHashes int
	// Notify, when set, is told when repeated failed logins lock the sign-in.
	Notify domain.Notifier
}

// ClientInfo describes the caller, for rate limiting and session metadata.
type ClientInfo struct {
	IP        string
	UserAgent string
}

// SetupStart is returned by StartSetup.
type SetupStart struct {
	SetupID    string
	TOTPSecret string
	OTPAuthURI string
}

// Credentials are the login inputs: the password and exactly one second factor.
type Credentials struct {
	Password     string
	TOTPCode     string
	RecoveryCode string
}

// LoginResult is a freshly created session.
type LoginResult struct {
	Token         string // secret cookie value, never stored
	Session       domain.Session
	RecoveryCodes []string // only set by FinishSetup
}

type pendingSetup struct {
	hash     string
	secret   string
	token    string
	expires  time.Time
	attempts int
}

// Service is the authentication use case set.
type Service struct {
	store domain.AuthStore
	now   func() time.Time
	log   *slog.Logger
	sem   chan struct{}

	loginLim *Limiter
	setupLim *Limiter
	notify   domain.Notifier

	mu           sync.Mutex
	params       Params
	setupToken   string
	setupExpires time.Time
	pending      map[string]*pendingSetup
	enrolments   map[string]*pendingTOTP // by id; at most one per session
}

// New builds a Service.
func New(c Config) *Service {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Params == (Params{}) {
		c.Params = DefaultParams
	}
	if c.MaxConcurrentHashes <= 0 {
		c.MaxConcurrentHashes = 2
	}
	return &Service{
		store: c.Store, now: c.Now, log: c.Log, params: c.Params,
		sem:      make(chan struct{}, c.MaxConcurrentHashes),
		loginLim: NewLimiter(c.Now), setupLim: NewLimiter(c.Now), notify: c.Notify,
		pending: make(map[string]*pendingSetup), enrolments: make(map[string]*pendingTOTP),
	}
}

// Calibrate measures this machine and adopts Argon2id parameters whose hash
// takes about target. It returns the chosen parameters.
func (s *Service) Calibrate(target time.Duration) Params {
	p := Calibrate(target, nil)
	s.mu.Lock()
	s.params = p
	s.mu.Unlock()
	return p
}

// Params returns the current Argon2id parameters.
func (s *Service) Params() Params {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.params
}

// HashSecret hashes a secret that is not the account password (the password of a public link) with the
// current Argon2id parameters, under the same concurrency bound as logins.
func (s *Service) HashSecret(ctx context.Context, secret string) (string, error) {
	return s.hashPassword(ctx, secret)
}

// VerifySecret checks a secret against a hash made by HashSecret.
func (s *Service) VerifySecret(ctx context.Context, secret, encoded string) (bool, error) {
	return s.verifyPassword(ctx, secret, encoded)
}

// ValidatePassword enforces the only password rule: a length between 10 and 1024 characters.
func ValidatePassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	switch {
	case n < MinPasswordLen:
		return &WeakPasswordError{fmt.Sprintf("must be at least %d characters", MinPasswordLen)}
	case n > MaxPasswordLen:
		return &WeakPasswordError{fmt.Sprintf("must be at most %d characters", MaxPasswordLen)}
	}
	return nil
}

func (s *Service) hasAccount(ctx context.Context) (bool, error) {
	_, err := s.store.Account(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load account: %w", err)
	}
	return true, nil
}

// SetupRequired reports whether no account exists yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	ok, err := s.hasAccount(ctx)
	return !ok, err
}

// EnsureSetupToken returns the one-time first-run setup token, generating it
// (and logging it at WARN) when there is none or it expired. ok is false when
// an account already exists. The token only lives in memory.
func (s *Service) EnsureSetupToken(ctx context.Context) (token string, ok bool, err error) {
	has, err := s.hasAccount(ctx)
	if err != nil {
		return "", false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if has {
		s.setupToken = ""
		return "", false, nil
	}
	if s.setupToken == "" || !s.now().Before(s.setupExpires) {
		t, err := randomToken(24) // 192 bits
		if err != nil {
			return "", false, err
		}
		s.setupToken, s.setupExpires = t, s.now().Add(SetupTokenTTL)
		s.log.Warn("first-run setup required: open /setup in the web interface and use this one-time token (valid 24h, a restart generates a new one)",
			"setup_token", t, "expires_at", s.setupExpires.UTC().Format(time.RFC3339))
	}
	return s.setupToken, true, nil
}

func (s *Service) tokenValid(tok string) bool {
	return s.setupToken != "" && s.now().Before(s.setupExpires) &&
		subtle.ConstantTimeCompare([]byte(tok), []byte(s.setupToken)) == 1
}

func (s *Service) acquire(ctx context.Context) (release func(), err error) {
	select {
	case s.sem <- struct{}{}:
		return func() { <-s.sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) hashPassword(ctx context.Context, pw string) (string, error) {
	release, err := s.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return Hash(pw, s.Params())
}

func (s *Service) verifyPassword(ctx context.Context, pw, encoded string) (bool, error) {
	release, err := s.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return Verify(pw, encoded)
}

func setupKey(ci ClientInfo) string { return "setup-ip:" + ci.IP }

// StartSetup checks the setup token and the password, and returns a fresh TOTP
// secret to enroll. Nothing is persisted and the token is not consumed.
func (s *Service) StartSetup(ctx context.Context, ci ClientInfo, token, password string) (SetupStart, error) {
	if wait := s.setupLim.Check(setupKey(ci)); wait > 0 {
		return SetupStart{}, &RateLimitedError{wait}
	}
	if has, err := s.hasAccount(ctx); err != nil {
		return SetupStart{}, err
	} else if has {
		return SetupStart{}, ErrAlreadySetup
	}
	s.mu.Lock()
	valid := s.tokenValid(token)
	s.mu.Unlock()
	if !valid {
		s.setupLim.Fail(setupKey(ci))
		return SetupStart{}, ErrInvalidSetupToken
	}
	if err := ValidatePassword(password); err != nil {
		return SetupStart{}, err
	}
	hash, err := s.hashPassword(ctx, password)
	if err != nil {
		return SetupStart{}, err
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		return SetupStart{}, err
	}
	id, err := randomToken(16)
	if err != nil {
		return SetupStart{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, p := range s.pending {
		if !now.Before(p.expires) {
			delete(s.pending, k)
		}
	}
	for len(s.pending) >= maxPending { // evict the oldest
		var oldest string
		for k, p := range s.pending {
			if oldest == "" || p.expires.Before(s.pending[oldest].expires) {
				oldest = k
			}
		}
		delete(s.pending, oldest)
	}
	s.pending[id] = &pendingSetup{hash: hash, secret: secret, token: token, expires: now.Add(pendingSetupTTL)}
	return SetupStart{SetupID: id, TOTPSecret: secret, OTPAuthURI: OTPAuthURI(issuer, account, secret)}, nil
}

// FinishSetup verifies the first TOTP code, creates the account with its
// recovery codes, consumes the setup token and logs the user in.
func (s *Service) FinishSetup(ctx context.Context, ci ClientInfo, setupID, code string) (LoginResult, error) {
	if wait := s.setupLim.Check(setupKey(ci)); wait > 0 {
		return LoginResult{}, &RateLimitedError{wait}
	}
	s.mu.Lock()
	p, ok := s.pending[setupID]
	if !ok || !s.now().Before(p.expires) {
		delete(s.pending, setupID)
		s.mu.Unlock()
		s.setupLim.Fail(setupKey(ci))
		return LoginResult{}, ErrSetupNotFound
	}
	if !s.tokenValid(p.token) {
		delete(s.pending, setupID)
		s.mu.Unlock()
		return LoginResult{}, ErrInvalidSetupToken
	}
	step, ok := ValidateTOTP(p.secret, code, s.now(), 0)
	if !ok {
		if p.attempts++; p.attempts >= maxSetupTries {
			delete(s.pending, setupID)
		}
		s.mu.Unlock()
		s.setupLim.Fail(setupKey(ci))
		return LoginResult{}, ErrInvalidCode
	}
	codes, hashes, err := NewRecoveryCodes()
	if err != nil {
		s.mu.Unlock()
		return LoginResult{}, err
	}
	err = s.store.CreateAccount(ctx, domain.Account{
		PasswordHash: p.hash, TOTPSecret: p.secret, TOTPLastStep: step, CreatedAt: s.now().UTC(),
	}, hashes)
	if errors.Is(err, domain.ErrConflict) {
		s.mu.Unlock()
		return LoginResult{}, ErrAlreadySetup
	}
	if err != nil {
		s.mu.Unlock()
		return LoginResult{}, fmt.Errorf("create account: %w", err)
	}
	s.setupToken = "" // consumed
	clear(s.pending)
	s.mu.Unlock()
	s.setupLim.Reset(setupKey(ci))

	res, err := s.newSession(ctx, ci)
	if err != nil {
		return LoginResult{}, err
	}
	res.RecoveryCodes = codes
	return res, nil
}

const accountKey = "account"

func loginKey(ci ClientInfo) string { return "ip:" + ci.IP }

// loginFailed counts a failed sign-in, and tells the notification center when it locks the client or the account.
func (s *Service) loginFailed(ctx context.Context, ci ClientInfo) {
	if !s.loginLim.Fail(loginKey(ci), accountKey) || s.notify == nil {
		return
	}
	s.notify(ctx, domain.Notification{
		Kind: "auth.lockout", Code: "auth.lockout", Params: map[string]any{"ip": ci.IP}, Severity: domain.SeverityWarning, Title: "Sign-in locked after repeated failures",
		Body: fmt.Sprintf("Too many failed sign-in attempts (last from %s). Sign-in is paused for a while.", ci.IP),
		Link: "/settings/security", DedupKey: "auth.lockout",
	})
}

// Login checks the password and one second factor (TOTP or recovery code) and
// opens a session. All failures return ErrInvalidCredentials, or a
// *RateLimitedError while the client or the account is locked.
func (s *Service) Login(ctx context.Context, ci ClientInfo, c Credentials) (LoginResult, error) {
	if _, err := s.verifyCredentials(ctx, ci, c); err != nil {
		return LoginResult{}, err
	}
	return s.newSession(ctx, ci)
}

// verifyCredentials checks the password and one second factor under the login
// rate limiter, consuming the TOTP step or the recovery code. It is used by
// login and by the sensitive account operations, which share one lockout.
func (s *Service) verifyCredentials(ctx context.Context, ci ClientInfo, c Credentials) (domain.Account, error) {
	if wait := s.loginLim.Check(loginKey(ci), accountKey); wait > 0 {
		return domain.Account{}, &RateLimitedError{wait}
	}
	fail := func() (domain.Account, error) {
		s.loginFailed(ctx, ci)
		return domain.Account{}, ErrInvalidCredentials
	}
	acct, err := s.store.Account(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return fail()
	}
	if err != nil {
		return domain.Account{}, fmt.Errorf("load account: %w", err)
	}
	ok, err := s.verifyPassword(ctx, c.Password, acct.PasswordHash)
	if err != nil {
		return domain.Account{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return fail()
	}
	if c.RecoveryCode != "" {
		used, err := s.store.UseRecoveryCode(ctx, HashRecoveryCode(c.RecoveryCode), s.now())
		if err != nil {
			return domain.Account{}, err
		}
		if !used {
			return fail()
		}
	} else {
		step, ok := ValidateTOTP(acct.TOTPSecret, c.TOTPCode, s.now(), acct.TOTPLastStep)
		if !ok {
			return fail()
		}
		// Atomic: two concurrent logins with the same code cannot both succeed.
		adv, err := s.store.AdvanceTOTPStep(ctx, step)
		if err != nil {
			return domain.Account{}, err
		}
		if !adv {
			return fail()
		}
		acct.TOTPLastStep = step
	}
	s.loginLim.Reset(loginKey(ci), accountKey)
	return acct, nil
}

func (s *Service) newSession(ctx context.Context, ci ClientInfo) (LoginResult, error) {
	tok, err := randomToken(32) // 256 bits
	if err != nil {
		return LoginResult{}, err
	}
	now := s.now().UTC()
	sess := domain.Session{
		ID: tokenID(tok), CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SlidingTTL),
		UserAgent: truncate(ci.UserAgent, 256), IP: ci.IP, Label: deviceLabel(ci.UserAgent),
	}
	if err := s.store.CreateSession(ctx, sess); err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}
	return LoginResult{Token: tok, Session: sess}, nil
}

// Authenticate resolves a session token. It returns domain.ErrUnauthenticated
// for unknown or expired sessions, and slides the expiry (at most once per minute).
func (s *Service) Authenticate(ctx context.Context, token string) (domain.Session, error) {
	if token == "" {
		return domain.Session{}, domain.ErrUnauthenticated
	}
	sess, err := s.store.Session(ctx, tokenID(token))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Session{}, domain.ErrUnauthenticated
	}
	if err != nil {
		return domain.Session{}, fmt.Errorf("load session: %w", err)
	}
	now := s.now()
	absolute := sess.CreatedAt.Add(AbsoluteTTL)
	if !now.Before(sess.ExpiresAt) || !now.Before(absolute) {
		_ = s.store.DeleteSession(ctx, sess.ID)
		return domain.Session{}, domain.ErrUnauthenticated
	}
	if now.Sub(sess.LastSeenAt) >= TouchInterval {
		exp := now.Add(SlidingTTL)
		if exp.After(absolute) {
			exp = absolute
		}
		if err := s.store.TouchSession(ctx, sess.ID, now, exp); err != nil {
			s.log.Warn("cannot update session activity", "err", err)
		} else {
			sess.LastSeenAt, sess.ExpiresAt = now.UTC(), exp.UTC()
		}
	}
	return sess, nil
}

// Sessions lists the live sessions, newest first.
func (s *Service) Sessions(ctx context.Context) ([]domain.Session, error) {
	all, err := s.store.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := all[:0]
	for _, x := range all {
		if now.Before(x.ExpiresAt) && now.Before(x.CreatedAt.Add(AbsoluteTTL)) {
			out = append(out, x)
		}
	}
	return out, nil
}

// Revoke deletes a session by id (domain.ErrNotFound when unknown).
func (s *Service) Revoke(ctx context.Context, id string) error {
	return s.store.DeleteSession(ctx, id)
}

// RevokeToken deletes the session identified by a client token, if any.
func (s *Service) RevokeToken(ctx context.Context, token string) {
	if token != "" {
		_ = s.store.DeleteSession(ctx, tokenID(token))
	}
}

// Cleanup removes expired sessions and pending setups.
func (s *Service) Cleanup(ctx context.Context) error {
	if _, err := s.store.DeleteExpiredSessions(ctx, s.now()); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, p := range s.pending {
		if !s.now().Before(p.expires) {
			delete(s.pending, k)
		}
	}
	return nil
}

// Reset deletes the account, its recovery codes and every session, so the
// first-run setup can run again (CLI, lost authenticator).
func (s *Service) Reset(ctx context.Context) error {
	if err := s.store.DeleteAccount(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	s.setupToken = ""
	clear(s.pending)
	clear(s.enrolments)
	s.mu.Unlock()
	return nil
}

// SessionID returns the stored id of a client token.
func SessionID(token string) string { return tokenID(token) }

func tokenID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// deviceLabel derives a short human label ("Firefox on Windows") from a User-Agent.
func deviceLabel(ua string) string {
	browser := "Browser"
	for _, b := range []struct{ token, name string }{
		{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
	} {
		if strings.Contains(ua, b.token) {
			browser = b.name
			break
		}
	}
	osName := ""
	for _, o := range []struct{ token, name string }{
		{"Android", "Android"}, {"iPhone", "iOS"}, {"iPad", "iOS"}, {"Windows", "Windows"},
		{"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"},
	} {
		if strings.Contains(ua, o.token) {
			osName = o.name
			break
		}
	}
	if ua == "" {
		return "Unknown device"
	}
	if osName == "" {
		return browser
	}
	return browser + " on " + osName
}
