package auth

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
)

var testParams = Params{Memory: 64, Time: 1, Parallelism: 1}

func TestArgon2idEncodeVerify(t *testing.T) {
	enc, err := Hash("correct horse battery", testParams)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=64,t=1,p=1$") || strings.Count(enc, "$") != 5 {
		t.Fatalf("encoding = %q", enc)
	}
	if ok, err := Verify("correct horse battery", enc); err != nil || !ok {
		t.Fatalf("verify good: %v %v", ok, err)
	}
	if ok, err := Verify("Correct horse battery", enc); err != nil || ok {
		t.Fatalf("verify bad: %v %v", ok, err)
	}
	enc2, _ := Hash("correct horse battery", testParams)
	if enc == enc2 {
		t.Fatal("salt is not random")
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=64,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=64,t=0,p=1$AAAA$AAAA",
		"$argon2id$v=19$m=x$AAAA$AAAA", "$argon2id$v=19$m=64,t=1,p=1$!!$AAAA", "$argon2id$v=18$m=64,t=1,p=1$AAAA$AAAA"} {
		if _, err := Verify("x", bad); !errors.Is(err, ErrBadHash) {
			t.Errorf("Verify(%q) err = %v, want ErrBadHash", bad, err)
		}
	}
}

func TestCalibrate(t *testing.T) {
	// A linear fake cost model: 10 ms per iteration per 19 MiB.
	measure := func(p Params) time.Duration {
		return time.Duration(p.Time) * time.Duration(p.Memory) * 10 * time.Millisecond / minMemoryKiB
	}
	p := Calibrate(50*time.Millisecond, measure)
	if p.Memory != minMemoryKiB || p.Time != 5 || p.Parallelism != 1 {
		t.Fatalf("params = %+v", p)
	}
	// Too slow already at t=1: the cheapest candidate wins.
	if p := Calibrate(time.Millisecond, measure); p.Time != 1 || p.Memory != minMemoryKiB {
		t.Fatalf("slow machine: %+v", p)
	}
	// Too fast for 19 MiB: moves to 32 MiB.
	if p := Calibrate(130*time.Millisecond, measure); p.Memory != maxMemoryKiB {
		t.Fatalf("fast machine: %+v", p)
	}
	// Unreachable target: capped.
	if p := Calibrate(time.Hour, measure); p.Memory != maxMemoryKiB || p.Time != maxTime {
		t.Fatalf("capped: %+v", p)
	}
}

// RFC 6238 appendix B test vectors (SHA-1, secret "12345678901234567890", 8 digits).
func TestTOTPRFC6238Vectors(t *testing.T) {
	key := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		code string
	}{
		{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"},
		{1234567890, "89005924"}, {2000000000, "69279037"}, {20000000000, "65353130"},
	} {
		if got := hotp(key, uint64(v.unix/30), 8); got != v.code {
			t.Errorf("T=%d: %s, want %s", v.unix, got, v.code)
		}
		// The 6-digit code is the last 6 digits of the 8-digit one.
		secret := b32.EncodeToString(key)
		if got, _ := TOTPCode(secret, time.Unix(v.unix, 0)); got != v.code[2:] {
			t.Errorf("T=%d 6-digit: %s, want %s", v.unix, got, v.code[2:])
		}
	}
}

func TestValidateTOTPWindowAndReuse(t *testing.T) {
	secret, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_010, 0)
	step := TOTPStep(now)
	at := func(d time.Duration) string { c, _ := TOTPCode(secret, now.Add(d)); return c }

	if s, ok := ValidateTOTP(secret, at(0), now, 0); !ok || s != step {
		t.Fatalf("current: %d %v", s, ok)
	}
	if _, ok := ValidateTOTP(secret, at(-30*time.Second), now, 0); !ok {
		t.Fatal("previous step refused")
	}
	if _, ok := ValidateTOTP(secret, at(30*time.Second), now, 0); !ok {
		t.Fatal("next step refused")
	}
	if _, ok := ValidateTOTP(secret, at(-60*time.Second), now, 0); ok {
		t.Fatal("two steps back accepted")
	}
	if _, ok := ValidateTOTP(secret, at(60*time.Second), now, 0); ok {
		t.Fatal("two steps ahead accepted")
	}
	// Reuse: a step already consumed (or older) is refused.
	if _, ok := ValidateTOTP(secret, at(0), now, step); ok {
		t.Fatal("same step accepted twice")
	}
	if _, ok := ValidateTOTP(secret, at(-30*time.Second), now, step); ok {
		t.Fatal("older step accepted after a newer one")
	}
	if _, ok := ValidateTOTP(secret, at(30*time.Second), now, step); !ok {
		t.Fatal("newer step refused")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if _, ok := ValidateTOTP(secret, bad, now, 0); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	if !strings.HasPrefix(OTPAuthURI("e-drive", "owner", secret), "otpauth://totp/e-drive:owner?") {
		t.Fatal("bad otpauth URI")
	}
}

// memStore is an in-memory domain.AuthStore.
type memStore struct {
	mu       sync.Mutex
	acct     *domain.Account
	recovery map[string]bool // hash -> used
	sessions map[string]domain.Session
}

func newMemStore() *memStore {
	return &memStore{recovery: map[string]bool{}, sessions: map[string]domain.Session{}}
}

func (m *memStore) Account(context.Context) (domain.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.acct == nil {
		return domain.Account{}, domain.ErrNotFound
	}
	return *m.acct, nil
}

func (m *memStore) CreateAccount(_ context.Context, a domain.Account, hashes []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.acct != nil {
		return domain.ErrConflict
	}
	m.acct = &a
	for _, h := range hashes {
		m.recovery[h] = false
	}
	return nil
}

func (m *memStore) AdvanceTOTPStep(_ context.Context, step int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.acct.TOTPLastStep >= step {
		return false, nil
	}
	m.acct.TOTPLastStep = step
	return true, nil
}

func (m *memStore) UseRecoveryCode(_ context.Context, h string, _ time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	used, ok := m.recovery[h]
	if !ok || used {
		return false, nil
	}
	m.recovery[h] = true
	return true, nil
}

func (m *memStore) DeleteAccount(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acct, m.recovery, m.sessions = nil, map[string]bool{}, map[string]domain.Session{}
	return nil
}

func (m *memStore) SetPasswordHash(_ context.Context, h string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acct.PasswordHash = h
	return nil
}

func (m *memStore) ReplaceTOTP(_ context.Context, secret string, step int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acct.TOTPSecret, m.acct.TOTPLastStep = secret, step
	return nil
}

func (m *memStore) ReplaceRecoveryCodes(_ context.Context, hashes []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recovery = map[string]bool{}
	for _, h := range hashes {
		m.recovery[h] = false
	}
	return nil
}

func (m *memStore) UnusedRecoveryCodes(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, used := range m.recovery {
		if !used {
			n++
		}
	}
	return n, nil
}

func (m *memStore) DeleteSessionsExcept(_ context.Context, keep string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id := range m.sessions {
		if id != keep {
			delete(m.sessions, id)
			n++
		}
	}
	return n, nil
}

func (m *memStore) CreateSession(_ context.Context, s domain.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[s.ID] = s
	return nil
}

func (m *memStore) Session(_ context.Context, id string) (domain.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return domain.Session{}, domain.ErrNotFound
	}
	return s, nil
}

func (m *memStore) TouchSession(_ context.Context, id string, seen, exp time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	s.LastSeenAt, s.ExpiresAt = seen, exp
	m.sessions[id] = s
	return nil
}

func (m *memStore) ListSessions(context.Context) ([]domain.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Session
	for _, s := range m.sessions {
		out = append(out, s)
	}
	return out, nil
}

func (m *memStore) DeleteSession(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.sessions, id)
	return nil
}

func (m *memStore) DeleteExpiredSessions(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id, s := range m.sessions {
		if !now.Before(s.ExpiresAt) {
			delete(m.sessions, id)
			n++
		}
	}
	return n, nil
}

func TestRecoveryCodeSingleUse(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	svc := New(Config{Store: newMemStore(), Now: func() time.Time { return now }, Params: testParams})
	ctx := context.Background()
	ci := ClientInfo{IP: "192.0.2.1"}

	tok, _, _ := svc.EnsureSetupToken(ctx)
	st, err := svc.StartSetup(ctx, ci, tok, "a long enough password")
	if err != nil {
		t.Fatal(err)
	}
	code, _ := TOTPCode(st.TOTPSecret, now)
	res, err := svc.FinishSetup(ctx, ci, st.SetupID, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.RecoveryCodes) != 10 {
		t.Fatalf("codes = %d", len(res.RecoveryCodes))
	}
	seen := map[string]bool{}
	for _, c := range res.RecoveryCodes {
		if seen[c] || len(c) != 19 {
			t.Fatalf("bad or duplicate code %q", c)
		}
		seen[c] = true
	}

	rc := res.RecoveryCodes[3]
	if _, err := svc.Login(ctx, ci, Credentials{Password: "a long enough password", RecoveryCode: rc}); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if _, err := svc.Login(ctx, ci, Credentials{Password: "a long enough password", RecoveryCode: rc}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("second use: %v", err)
	}
	// Another code still works.
	if _, err := svc.Login(ctx, ci, Credentials{Password: "a long enough password", RecoveryCode: res.RecoveryCodes[4]}); err != nil {
		t.Fatalf("other code: %v", err)
	}
	// A recovery code alone (wrong password) does not burn the code.
	rc2 := res.RecoveryCodes[5]
	if _, err := svc.Login(ctx, ci, Credentials{Password: "wrong password!!", RecoveryCode: rc2}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("wrong password accepted")
	}
	if _, err := svc.Login(ctx, ci, Credentials{Password: "a long enough password", RecoveryCode: rc2}); err != nil {
		t.Fatalf("code burnt by a wrong-password attempt: %v", err)
	}
}

func TestValidatePassword(t *testing.T) {
	for pw, ok := range map[string]bool{
		"":                               false,
		"123456789":                      false,
		"1234567890":                     true,
		"mot de passe tr\u00e8s secret!": true,
		strings.Repeat("\u00e9", 1024):   true,
		strings.Repeat("\u00e9", 1025):   false,
	} {
		if err := ValidatePassword(pw); (err == nil) != ok {
			t.Errorf("ValidatePassword(len %d) = %v, want ok=%v", len(pw), err, ok)
		}
	}
	if err := ValidatePassword("short"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("not an ErrInvalid: %v", err)
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := NewLimiter(func() time.Time { return now })
	for range 4 {
		l.Fail("a")
	}
	if l.Check("a") != 0 {
		t.Fatal("locked before the threshold")
	}
	l.Fail("a") // 5th -> 1 minute
	if got := l.Check("a"); got != time.Minute {
		t.Fatalf("first lock = %v", got)
	}
	if l.Check("b") != 0 || l.Check("b", "a") != time.Minute {
		t.Fatal("keys are not independent / combined")
	}
	now = now.Add(59 * time.Second)
	if got := l.Check("a"); got != time.Second {
		t.Fatalf("remaining = %v", got)
	}
	now = now.Add(2 * time.Second)
	if l.Check("a") != 0 {
		t.Fatal("still locked after the delay")
	}
	// Doubling: 2, 4, 8, ... capped at 1 hour.
	want := []time.Duration{2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour}
	for i, w := range want {
		l.Fail("a")
		got := l.Check("a")
		if got != w {
			t.Fatalf("lock #%d = %v, want %v", i+2, got, w)
		}
		now = now.Add(got + time.Second)
	}
	// Quiet for a whole window: forgotten.
	now = now.Add(16 * time.Minute)
	l.Fail("a")
	if l.Check("a") != 0 {
		t.Fatal("state survived a quiet window")
	}
	// Failures spread over more than the window do not accumulate.
	for range 4 {
		l.Fail("slow")
		now = now.Add(6 * time.Minute)
	}
	l.Fail("slow")
	if l.Check("slow") != 0 {
		t.Fatal("slow failures locked the key")
	}
	// Success resets.
	for range 5 {
		l.Fail("c")
	}
	l.Reset("c")
	if l.Check("c") != 0 {
		t.Fatal("reset did not unlock")
	}
}

func TestClientIP(t *testing.T) {
	trusted, err := ParseTrustedProxies("172.18.0.0/16, 10.0.0.1 ,fd00::/8")
	if err != nil || len(trusted) != 3 {
		t.Fatalf("parse: %v %v", trusted, err)
	}
	if _, err := ParseTrustedProxies("172.18.0.0/16, nope"); err == nil {
		t.Fatal("garbage accepted")
	}
	for _, tc := range []struct {
		name, remote, xff string
		trusted           []netip.Prefix
		want              string
	}{
		{"no proxies, header ignored", "203.0.113.5:4000", "1.2.3.4", nil, "203.0.113.5"},
		{"untrusted peer, header ignored", "203.0.113.5:4000", "1.2.3.4", trusted, "203.0.113.5"},
		{"trusted peer, last hop", "172.18.0.2:4000", "1.2.3.4, 198.51.100.9", trusted, "198.51.100.9"},
		{"trusted single ip", "10.0.0.1:1", "198.51.100.9", trusted, "198.51.100.9"},
		{"trusted peer, no header", "172.18.0.2:4000", "", trusted, "172.18.0.2"},
		{"trusted peer, garbage header", "172.18.0.2:4000", "garbage", trusted, "172.18.0.2"},
		{"trusted ipv6 peer", "[fd00::5]:80", "2001:db8::1", trusted, "2001:db8::1"},
		{"ipv4-mapped peer", "[::ffff:172.18.0.9]:80", "198.51.100.9", trusted, "198.51.100.9"},
		{"ipv6 untrusted", "[2001:db8::7]:80", "1.1.1.1", trusted, "2001:db8::7"},
		{"spoofed client-supplied header only", "203.0.113.5:4000", "172.18.0.2", trusted, "203.0.113.5"},
	} {
		if got := ClientIP(tc.remote, tc.xff, tc.trusted); got != tc.want {
			t.Errorf("%s: ClientIP = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSessionLifecycleAndLabel(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	svc := New(Config{Store: newMemStore(), Now: clock, Params: testParams})
	ctx := context.Background()
	res, err := svc.newSession(ctx, ClientInfo{IP: "192.0.2.1", UserAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/120.0 Mobile Safari/537.36"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Session.Label != "Chrome on Android" || len(res.Token) < 43 {
		t.Fatalf("session = %+v token len %d", res.Session, len(res.Token))
	}
	if res.Session.ID == res.Token || res.Session.ID != SessionID(res.Token) {
		t.Fatal("the stored id must be the hash of the token")
	}
	if _, err := svc.Authenticate(ctx, res.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, "bogus"); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("bogus token: %v", err)
	}
	now = now.Add(SlidingTTL + time.Second)
	if _, err := svc.Authenticate(ctx, res.Token); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("expired token: %v", err)
	}
}
