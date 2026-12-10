package app

import (
	"context"
	nethttp "net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"e-drive/internal/auth"
	edhttp "e-drive/internal/http"
)

func TestSetupFlow(t *testing.T) {
	c := newAuthClient(t, nil)
	ctx := context.Background()

	m := c.json(c.do("GET", "/api/auth/me", ""))
	if m["authenticated"] != false || m["setup_required"] != true {
		t.Fatalf("me before setup: %v", m)
	}
	tok, ok, err := c.core.Auth.EnsureSetupToken(ctx)
	if err != nil || !ok || len(tok) < 22 { // >= 128 bits of URL-safe base64
		t.Fatalf("token: %q %v %v", tok, ok, err)
	}

	// Wrong token, short password.
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"nope","password":"`+testPassword+`"}`), 403)
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"short"}`), 400)

	rec := c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"`+testPassword+`"}`)
	c.status(rec, 200)
	m = c.json(rec)
	secret, id := m["totp_secret"].(string), m["setup_id"].(string)
	if !strings.HasPrefix(m["otpauth_uri"].(string), "otpauth://totp/") || !strings.Contains(m["otpauth_uri"].(string), secret) {
		t.Fatalf("otpauth_uri = %v", m["otpauth_uri"])
	}
	// Nothing is created until finish: the token is still usable.
	if need, _ := c.core.Auth.SetupRequired(ctx); !need {
		t.Fatal("account created by start")
	}

	c.status(c.do("POST", "/api/auth/setup/finish", `{"setup_id":"`+id+`","totp_code":"000000"}`), 400)
	c.status(c.do("POST", "/api/auth/setup/finish", `{"setup_id":"unknown","totp_code":"`+c.code(secret)+`"}`), 404)
	rec = c.do("POST", "/api/auth/setup/finish", `{"setup_id":"`+id+`","totp_code":"`+c.code(secret)+`"}`)
	c.status(rec, 200)
	codes := c.json(rec)["recovery_codes"].([]any)
	if len(codes) != 10 {
		t.Fatalf("recovery codes = %d", len(codes))
	}
	// The cookie attributes.
	var ck *nethttp.Cookie
	for _, x := range rec.Result().Cookies() {
		if x.Name == edhttp.SessionCookie {
			ck = x
		}
	}
	if ck == nil || !ck.HttpOnly || !ck.Secure || ck.SameSite != nethttp.SameSiteLaxMode || ck.Path != "/" {
		t.Fatalf("cookie = %+v", ck)
	}
	if m := c.json(c.do("GET", "/api/auth/me", "")); m["authenticated"] != true || m["setup_required"] != false {
		t.Fatalf("me after setup: %v", m)
	}

	// Consumed: no second account, with or without the old token.
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"`+testPassword+`"}`), 409)
	if _, ok, _ := c.core.Auth.EnsureSetupToken(ctx); ok {
		t.Fatal("a setup token is offered while an account exists")
	}
}

func TestSetupTokenExpiresAndIsRenewed(t *testing.T) {
	c := newAuthClient(t, nil)
	tok, _, _ := c.core.Auth.EnsureSetupToken(context.Background())
	c.clk.Advance(25 * time.Hour)
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"`+testPassword+`"}`), 403)
	// /me regenerates a token once the previous one expired.
	c.status(c.do("GET", "/api/auth/me", ""), 200)
	tok2, ok, _ := c.core.Auth.EnsureSetupToken(context.Background())
	if !ok || tok2 == tok {
		t.Fatalf("token not renewed: %q %q", tok, tok2)
	}
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"`+tok2+`","password":"`+testPassword+`"}`), 200)
}

func TestSetupTokenConsumedAfterReset(t *testing.T) {
	c := newAuthClient(t, nil)
	tok, _, _ := c.core.Auth.EnsureSetupToken(context.Background())
	c.setup()
	if err := c.core.Auth.Reset(context.Background()); err != nil { // what `edrive auth reset` does
		t.Fatal(err)
	}
	// The old token is gone; the session died with the account.
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"`+testPassword+`"}`), 403)
	c.status(c.do("GET", "/api/spaces", ""), 401)
	if m := c.json(c.do("GET", "/api/auth/me", "")); m["setup_required"] != true {
		t.Fatalf("me: %v", m)
	}
}

func TestLogin(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, recovery := c.setup()
	c.status(c.do("POST", "/api/auth/logout", ""), 204)
	if c.cookie != "" {
		t.Fatal("cookie not cleared")
	}

	// The code used to finish the setup cannot be replayed.
	c.status(c.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+c.code(secret)+`"}`), 401)
	c.clk.Advance(31 * time.Second)
	c.status(c.do("POST", "/api/auth/login", `{"password":"wrong password","totp_code":"`+c.code(secret)+`"}`), 401)
	c.status(c.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"123456"}`), 401)
	c.status(c.do("POST", "/api/auth/login", `{"password":"`+testPassword+`"}`), 400)
	c.status(c.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"1","recovery_code":"2"}`), 400)

	good := `{"password":"` + testPassword + `","totp_code":"` + c.code(secret) + `"}`
	c.status(c.do("POST", "/api/auth/login", good), 200)
	c.status(c.do("GET", "/api/spaces", ""), 200)
	// The same code is refused a second time (another client, same step).
	c2 := c.fork()
	c2.status(c2.do("POST", "/api/auth/login", good), 401)

	// A recovery code works exactly once and needs the password too.
	c2.status(c2.do("POST", "/api/auth/login", `{"password":"nope nope nope","recovery_code":"`+recovery[0]+`"}`), 401)
	rc := `{"password":"` + testPassword + `","recovery_code":"` + strings.ToLower(recovery[0]) + `"}` // case-insensitive
	c2.status(c2.do("POST", "/api/auth/login", rc), 200)
	c3 := c.fork()
	c3.status(c3.do("POST", "/api/auth/login", rc), 401)
	if c3.cookie != "" {
		t.Fatal("failed login set a cookie")
	}
}

func TestLoginRotatesSession(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()
	old := c.cookie
	c.status(c.login(secret), 200)
	if c.cookie == "" || c.cookie == old {
		t.Fatal("session token was not rotated")
	}
	// The previous token is no longer valid.
	stale := c.fork()
	stale.cookie = old
	stale.status(stale.do("GET", "/api/spaces", ""), 401)
}

func TestProtectedAndPublicRoutes(t *testing.T) {
	c := newAuthClient(t, nil)
	c.setup()
	c.status(c.do("POST", "/api/auth/logout", ""), 204)

	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/spaces"},
		{"POST", "/api/spaces"},
		{"GET", "/api/spaces/x/nodes"},
		{"GET", "/api/spaces/x/files?path=/a"},
		{"POST", "/api/uploads/"},
		{"HEAD", "/api/uploads/abc"},
		{"PATCH", "/api/uploads/abc"},
		{"GET", "/api/account/sessions"},
		{"DELETE", "/api/account/sessions/abc"},
		{"POST", "/api/auth/logout"},
		{"GET", "/api/does-not-exist"},
		{"GET", "/api/auth/setup/start"}, // only the POST is public
		{"GET", "/api/auth/me/../spaces"},
	} {
		rec := c.do(tc.method, tc.path, "")
		if rec.Code != 401 || strings.TrimSpace(rec.Body.String()) != `{"code":"unauthenticated","error":"unauthenticated"}` {
			t.Errorf("%s %s = %d %q, want 401 unauthenticated", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	// A garbage cookie is the same as none.
	c.cookie = "garbage"
	c.status(c.do("GET", "/api/spaces", ""), 401)
	c.cookie = ""

	for _, p := range []string{"/healthz", "/api/version", "/api/auth/me", "/", "/some/spa/route", "/assets/x.js"} {
		if rec := c.do("GET", p, ""); rec.Code != 200 {
			t.Errorf("GET %s = %d, want public 200", p, rec.Code)
		}
	}
}

func TestCSRF(t *testing.T) {
	c := newAuthClient(t, nil)
	c.setup()
	c.status(c.do("GET", "/api/spaces", ""), 200) // safe methods need nothing

	body := `{"name":"x","root":"/nonexistent"}`
	c.noCSRF = true
	rec := c.do("POST", "/api/spaces", body)
	c.status(rec, 403)
	if c.json(rec)["error"] != "csrf" {
		t.Fatalf("body: %s", rec.Body.String())
	}
	c.status(c.do("POST", "/api/spaces", body, edhttp.CSRFHeader, "other"), 403)
	c.status(c.do("DELETE", "/api/account/sessions/x", ""), 403)
	c.status(c.do("POST", "/api/auth/login", `{"password":"x","totp_code":"1"}`), 403) // login needs it too
	c.noCSRF = false

	// Origin must match the host being served.
	c.status(c.do("POST", "/api/spaces", body, "Origin", "https://evil.example"), 403)
	c.status(c.do("POST", "/api/spaces", body, "Origin", "null"), 403)
	if rec := c.do("POST", "/api/spaces", body, "Origin", "http://example.com"); rec.Code == 403 { // httptest Host
		t.Fatalf("matching origin refused: %s", rec.Body.String())
	}
	// X-Forwarded-Host is ignored from an untrusted peer...
	c.status(c.do("POST", "/api/spaces", body, "Origin", "https://drive.example.org", "X-Forwarded-Host", "drive.example.org"), 403)

	// ...and honoured from a trusted proxy.
	p := newAuthClient(t, func(e *env) { e.cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")} })
	p.setup()
	rec = p.do("POST", "/api/spaces", body, "Origin", "https://drive.example.org", "X-Forwarded-Host", "drive.example.org")
	if rec.Code == 403 {
		t.Fatalf("trusted X-Forwarded-Host refused: %s", rec.Body.String())
	}
	p.status(p.do("POST", "/api/spaces", body, "Origin", "https://evil.example", "X-Forwarded-Host", "drive.example.org"), 403)
}

func TestLogoutAndSessions(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()
	other := c.fork()
	other.status(other.login(secret), 200)

	rec := c.do("GET", "/api/account/sessions", "")
	c.status(rec, 200)
	items := c.json(rec)["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("sessions = %d", len(items))
	}
	var currentID, otherID string
	for _, it := range items {
		s := it.(map[string]any)
		if s["current"] == true {
			currentID = s["id"].(string)
		} else {
			otherID = s["id"].(string)
		}
		if s["label"] != "Firefox on Windows" || s["ip"] != "198.51.100.7" {
			t.Fatalf("session metadata: %v", s)
		}
	}
	if currentID == "" || otherID == "" || currentID != auth.SessionID(c.cookie) {
		t.Fatalf("current flag: current=%q other=%q", currentID, otherID)
	}

	// Revoke the other session.
	c.status(c.do("DELETE", "/api/account/sessions/"+otherID, ""), 204)
	other.status(other.do("GET", "/api/spaces", ""), 401)
	c.status(c.do("DELETE", "/api/account/sessions/"+otherID, ""), 404)
	c.status(c.do("GET", "/api/spaces", ""), 200)

	// Revoking the current session logs out.
	c.status(c.do("DELETE", "/api/account/sessions/"+currentID, ""), 204)
	if c.cookie != "" {
		t.Fatal("cookie not cleared")
	}
	c.status(c.do("GET", "/api/spaces", ""), 401)

	// Logout.
	c.status(c.login(secret), 200)
	c.status(c.do("POST", "/api/auth/logout", ""), 204)
	c.status(c.do("GET", "/api/spaces", ""), 401)
}

func TestSessionExpiry(t *testing.T) {
	day := 24 * time.Hour
	t.Run("sliding", func(t *testing.T) {
		c := newAuthClient(t, nil)
		c.setup()
		c.clk.Advance(29 * day)
		c.status(c.do("GET", "/api/spaces", ""), 200) // renews until day 59
		c.clk.Advance(29 * day)
		c.status(c.do("GET", "/api/spaces", ""), 200) // day 58, renews until day 88
		c.clk.Advance(31 * day)
		c.status(c.do("GET", "/api/spaces", ""), 401) // idle for 31 days
	})
	t.Run("absolute", func(t *testing.T) {
		c := newAuthClient(t, nil)
		c.setup()
		for range 3 { // days 29, 58, 87: always active
			c.clk.Advance(29 * day)
			c.status(c.do("GET", "/api/spaces", ""), 200)
		}
		c.clk.Advance(4 * day) // day 91 > 90 although active 4 days ago
		c.status(c.do("GET", "/api/spaces", ""), 401)
	})
	t.Run("cleanup", func(t *testing.T) {
		c := newAuthClient(t, nil)
		c.setup()
		c.clk.Advance(31 * day)
		if err := c.core.Auth.Cleanup(context.Background()); err != nil {
			t.Fatal(err)
		}
		if l, _ := c.core.Store.ListSessions(context.Background()); len(l) != 0 {
			t.Fatalf("%d sessions left", len(l))
		}
	})
	t.Run("last_seen throttled", func(t *testing.T) {
		c := newAuthClient(t, nil)
		c.setup()
		id := auth.SessionID(c.cookie)
		seen := func() time.Time {
			s, err := c.core.Store.Session(context.Background(), id)
			if err != nil {
				t.Fatal(err)
			}
			return s.LastSeenAt
		}
		start := seen()
		c.clk.Advance(30 * time.Second)
		c.do("GET", "/api/spaces", "")
		if !seen().Equal(start) {
			t.Fatal("last_seen_at updated within a minute")
		}
		c.clk.Advance(31 * time.Second)
		c.do("GET", "/api/spaces", "")
		if !seen().After(start) {
			t.Fatal("last_seen_at not updated after a minute")
		}
	})
}

func TestBruteForce429(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()
	c.status(c.do("POST", "/api/auth/logout", ""), 204)
	bad := `{"password":"wrong password!","totp_code":"123456"}`
	for i := range 5 {
		c.status(c.do("POST", "/api/auth/login", bad), 401)
		_ = i
	}
	rec := c.do("POST", "/api/auth/login", bad)
	c.status(rec, 429)
	if ra, _ := strconv.Atoi(rec.Header().Get("Retry-After")); ra < 1 || ra > 60 {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// Even correct credentials are refused while locked, from any address (account lock).
	other := c.fork()
	other.remote = "203.0.113.9:1"
	c.clk.Advance(5 * time.Second)
	other.status(other.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+c.code(secret)+`"}`), 429)

	// After the lock a failure locks again for twice as long.
	c.clk.Advance(61 * time.Second)
	c.status(c.do("POST", "/api/auth/login", bad), 401)
	rec = c.do("POST", "/api/auth/login", bad)
	c.status(rec, 429)
	if ra, _ := strconv.Atoi(rec.Header().Get("Retry-After")); ra <= 60 || ra > 120 {
		t.Fatalf("second lock Retry-After = %d, want ~120", ra)
	}
	// A correct login after the lock resets the counters.
	c.clk.Advance(121 * time.Second)
	c.status(c.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+c.code(secret)+`"}`), 200)
	c.status(c.do("POST", "/api/auth/logout", ""), 204)
	c.status(c.do("POST", "/api/auth/login", bad), 401)
}

func TestSetupBruteForce(t *testing.T) {
	c := newAuthClient(t, nil)
	c.core.Auth.EnsureSetupToken(context.Background())
	for range 5 {
		c.status(c.do("POST", "/api/auth/setup/start", `{"token":"guess","password":"`+testPassword+`"}`), 403)
	}
	c.status(c.do("POST", "/api/auth/setup/start", `{"token":"guess","password":"`+testPassword+`"}`), 429)
}

func TestSecurityHeaders(t *testing.T) {
	c := newAuthClient(t, nil)
	for _, p := range []string{"/healthz", "/", "/api/spaces", "/api/auth/me", "/api/version"} {
		rec := c.do("GET", p, "")
		for k, v := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "same-origin",
			"X-Frame-Options":         "DENY",
			"Content-Security-Policy": "default-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; style-src 'self'; script-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'",
		} {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s %s = %q, want %q", p, k, got, v)
			}
		}
	}
	if got := c.do("GET", "/api/auth/me", "").Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("auth Cache-Control = %q", got)
	}
}

func TestInsecureCookiesOption(t *testing.T) {
	c := newAuthClient(t, func(e *env) { e.cfg.InsecureCookies = true })
	tok, _, _ := c.core.Auth.EnsureSetupToken(context.Background())
	rec := c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"`+testPassword+`"}`)
	secret := c.json(rec)["totp_secret"].(string)
	id := c.json(rec)["setup_id"].(string)
	rec = c.do("POST", "/api/auth/setup/finish", `{"setup_id":"`+id+`","totp_code":"`+c.code(secret)+`"}`)
	c.status(rec, 200)
	if !strings.Contains(rec.Header().Get("Set-Cookie"), edhttp.SessionCookie) || strings.Contains(rec.Header().Get("Set-Cookie"), "Secure") {
		t.Fatalf("Set-Cookie = %q", rec.Header().Get("Set-Cookie"))
	}
}

func TestForwardedForBruteForceKey(t *testing.T) {
	// Behind a trusted proxy the forwarded client address is used (and logged).
	c := newAuthClient(t, func(e *env) { e.cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("198.51.100.0/24")} })
	c.setup()
	c.status(c.do("POST", "/api/auth/logout", ""), 204)
	bad := `{"password":"wrong password!","totp_code":"123456"}`
	for range 5 {
		c.status(c.do("POST", "/api/auth/login", bad, "X-Forwarded-For", "203.0.113.5"), 401)
	}
	c.status(c.do("POST", "/api/auth/login", bad, "X-Forwarded-For", "203.0.113.5"), 429)
}
