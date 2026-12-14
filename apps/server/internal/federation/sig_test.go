package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func newPair(t *testing.T) (Signer, *Verifier, KeyLookup, *time.Time) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	clock := &now
	sg := Signer{ID: "peer-0001", Priv: priv, Now: func() time.Time { return *clock }}
	v := &Verifier{Audience: func() string { return "me-00000001" }, Now: func() time.Time { return *clock }}
	lookup := func(_ context.Context, id string) (ed25519.PublicKey, error) {
		if id != "peer-0001" {
			return nil, errors.New("unknown")
		}
		return pub, nil
	}
	return sg, v, lookup, clock
}

func TestSignVerify(t *testing.T) {
	sg, v, lookup, clock := newPair(t)
	ctx := context.Background()
	mk := func(body []byte) *http.Request {
		var r *http.Request
		if body != nil {
			r, _ = http.NewRequest("POST", "http://x/fed/v1/claim?a=b", strings.NewReader(string(body)))
		} else {
			r, _ = http.NewRequest("GET", "http://x/fed/v1/grants/1/list?path=a%20b", nil)
		}
		if err := sg.Sign(r, "me-00000001", body); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if id, err := v.Verify(ctx, mk(nil), nil, lookup); err != nil || id != "peer-0001" {
		t.Fatalf("valid: %v %v", id, err)
	}
	body := []byte(`{"a":1}`)
	if _, err := v.Verify(ctx, mk(body), body, lookup); err != nil {
		t.Fatalf("valid body: %v", err)
	}
	// The body must be covered and match.
	r := mk(body)
	if _, err := v.Verify(ctx, r, []byte(`{"a":2}`), lookup); !errors.Is(err, ErrBadSignature) {
		t.Errorf("modified body: %v", err)
	}
	r = mk(nil)
	if _, err := v.Verify(ctx, r, []byte(`{}`), lookup); !errors.Is(err, ErrBadSignature) {
		t.Errorf("uncovered body: %v", err)
	}
	// Replay, tampering, audience, window.
	r = mk(nil)
	if _, err := v.Verify(ctx, r, nil, lookup); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(ctx, r, nil, lookup); !errors.Is(err, ErrBadSignature) {
		t.Errorf("replay: %v", err)
	}
	r = mk(nil)
	r.URL.Path = "/fed/v1/grants/2/list"
	if _, err := v.Verify(ctx, r, nil, lookup); !errors.Is(err, ErrBadSignature) {
		t.Errorf("tampered path: %v", err)
	}
	r = mk(nil)
	r.Header.Set(HeaderAudience, "other")
	if _, err := v.Verify(ctx, r, nil, lookup); !errors.Is(err, ErrBadSignature) {
		t.Errorf("audience: %v", err)
	}
	r = mk(nil)
	*clock = clock.Add(MaxSkew + time.Minute)
	if _, err := v.Verify(ctx, r, nil, lookup); !errors.Is(err, ErrBadSignature) {
		t.Errorf("late: %v", err)
	}
	r = mk(nil) // signed at the new time: fine again
	if _, err := v.Verify(ctx, r, nil, lookup); err != nil {
		t.Errorf("fresh: %v", err)
	}
	// A key that is not pinned.
	r = mk(nil)
	if _, err := v.Verify(ctx, r, nil, func(context.Context, string) (ed25519.PublicKey, error) { return nil, errors.New("no") }); !errors.Is(err, ErrBadSignature) {
		t.Errorf("unknown key: %v", err)
	}
}

func TestVersionAndOutboxDelay(t *testing.T) {
	if d := outboxDelay(0); d != 10*time.Minute {
		t.Errorf("first delay = %v", d)
	}
	if outboxDelay(3) <= outboxDelay(2) || outboxDelay(30) != 24*time.Hour {
		t.Errorf("delays do not grow up to a day")
	}
}

// memNonces is a NonceStore that outlives the verifiers using it (a database).
type memNonces struct {
	seen map[string]time.Time
	err  error
}

func (m *memNonces) RememberNonce(_ context.Context, keyID, nonce string, expires time.Time) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	k := keyID + "|" + nonce
	if _, ok := m.seen[k]; ok {
		return false, nil
	}
	m.seen[k] = expires
	return true, nil
}

func TestPersistentNoncesSurviveANewVerifier(t *testing.T) {
	sg, v, lookup, clock := newPair(t)
	store := &memNonces{seen: map[string]time.Time{}}
	v.Nonces = store
	ctx := context.Background()
	r, _ := http.NewRequest("GET", "http://x/fed/v1/grants/1/list", nil)
	if err := sg.Sign(r, "me-00000001", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(ctx, r, nil, lookup); err != nil {
		t.Fatal(err)
	}
	// A restart: a new verifier, the same store.
	v2 := &Verifier{Audience: v.Audience, Now: v.Now, Nonces: store}
	if _, err := v2.Verify(ctx, r, nil, lookup); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("replay after a restart: %v", err)
	}
	// The nonce is kept until the end of the time window of its signature.
	for _, exp := range store.seen {
		if want := clock.Add(MaxSkew); !exp.After(want) || exp.After(want.Add(2*time.Minute)) {
			t.Errorf("nonce expires at %v, want slightly after %v", exp, want)
		}
	}
	// A store failure refuses the request without calling it a bad signature (fail closed).
	r2, _ := http.NewRequest("GET", "http://x/fed/v1/grants/1/list", nil)
	_ = sg.Sign(r2, "me-00000001", nil)
	store.err = errors.New("disk full")
	if _, err := v2.Verify(ctx, r2, nil, lookup); err == nil || errors.Is(err, ErrBadSignature) {
		t.Fatalf("store failure: %v", err)
	}
}
