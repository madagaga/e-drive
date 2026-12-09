package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"e-drive/internal/auth"
)

const newPassword = "another long passphrase"

// reauth returns the JSON fields of a re-authentication with the current TOTP code.
// It advances the fake clock one step first: the previous code was consumed.
func (c *tclient) reauth(secret string) string {
	c.clk.Advance(31 * time.Second)
	return `"password":"` + testPassword + `","totp_code":"` + c.code(secret) + `"`
}

func TestAccountRoutesNeedSession(t *testing.T) {
	c := newAuthClient(t, nil)
	for _, tc := range []struct{ method, path string }{
		{"POST", "/api/account/password"},
		{"GET", "/api/account/recovery-codes"},
		{"POST", "/api/account/recovery-codes"},
		{"POST", "/api/account/totp/start"},
		{"POST", "/api/account/totp/confirm"},
		{"GET", "/api/account/sessions"},
		{"DELETE", "/api/account/sessions/x"},
		{"DELETE", "/api/account/sessions?others=1"},
	} {
		if rec := c.do(tc.method, tc.path, ""); rec.Code != 401 {
			t.Errorf("%s %s = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}

func TestChangePassword(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()
	other := c.fork()
	other.status(other.login(secret), 200)

	// Wrong current password, wrong code, missing factor, weak new password: all refused.
	c.clk.Advance(31 * time.Second)
	c.status(c.do("POST", "/api/account/password", `{"password":"wrong password","totp_code":"`+c.code(secret)+`","new_password":"`+newPassword+`"}`), 401)
	c.status(c.do("POST", "/api/account/password", `{"password":"`+testPassword+`","totp_code":"000000","new_password":"`+newPassword+`"}`), 401)
	c.status(c.do("POST", "/api/account/password", `{"password":"`+testPassword+`","new_password":"`+newPassword+`"}`), 400)
	c.status(c.do("POST", "/api/account/password", `{"password":"`+testPassword+`","totp_code":"`+c.code(secret)+`","new_password":"short"}`), 400)
	other.status(other.do("GET", "/api/spaces", ""), 200) // nothing changed so far

	rec := c.do("POST", "/api/account/password", `{`+c.reauth(secret)+`,"new_password":"`+newPassword+`"}`)
	c.status(rec, 200)
	if c.json(rec)["revoked_sessions"] != float64(1) {
		t.Fatalf("body: %s", rec.Body.String())
	}
	c.status(c.do("GET", "/api/spaces", ""), 200)         // this session survives
	other.status(other.do("GET", "/api/spaces", ""), 401) // the others are gone

	// The new password works, the old one does not.
	d := c.fork()
	d.clk.Advance(31 * time.Second)
	d.status(d.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+d.code(secret)+`"}`), 401)
	d.clk.Advance(31 * time.Second)
	d.status(d.do("POST", "/api/auth/login", `{"password":"`+newPassword+`","totp_code":"`+d.code(secret)+`"}`), 200)
}

func TestChangePasswordWithRecoveryCode(t *testing.T) {
	c := newAuthClient(t, nil)
	_, recovery := c.setup()
	c.status(c.do("POST", "/api/account/password", `{"password":"`+testPassword+`","recovery_code":"`+recovery[0]+`","new_password":"`+newPassword+`"}`), 200)
	// The code is consumed.
	c.status(c.do("POST", "/api/account/password", `{"password":"`+newPassword+`","recovery_code":"`+recovery[0]+`","new_password":"`+testPassword+`"}`), 401)
	if n, _ := c.core.Auth.UnusedRecoveryCodes(context.Background()); n != 9 {
		t.Fatalf("unused = %d, want 9", n)
	}
}

func TestAccountRateLimit(t *testing.T) {
	c := newAuthClient(t, nil)
	c.setup()
	bad := `{"password":"wrong password!","totp_code":"123456","new_password":"` + newPassword + `"}`
	for range 5 {
		c.status(c.do("POST", "/api/account/password", bad), 401)
	}
	rec := c.do("POST", "/api/account/password", bad)
	c.status(rec, 429)
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	// The lockout is shared with login and covers the other sensitive operations.
	c.status(c.do("POST", "/api/account/recovery-codes", `{"password":"x","totp_code":"123456"}`), 429)
	c.status(c.do("POST", "/api/account/totp/start", `{"password":"x","totp_code":"123456"}`), 429)
}

func TestRegenerateRecoveryCodes(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, old := c.setup()
	rec := c.do("GET", "/api/account/recovery-codes", "")
	c.status(rec, 200)
	if c.json(rec)["unused"] != float64(10) {
		t.Fatalf("count: %s", rec.Body.String())
	}

	c.clk.Advance(31 * time.Second)
	c.status(c.do("POST", "/api/account/recovery-codes", `{"password":"wrong password","totp_code":"`+c.code(secret)+`"}`), 401)
	c.status(c.do("POST", "/api/account/recovery-codes", `{"password":"`+testPassword+`"}`), 400)

	rec = c.do("POST", "/api/account/recovery-codes", `{`+c.reauth(secret)+`}`)
	c.status(rec, 200)
	var fresh []string
	for _, v := range c.json(rec)["recovery_codes"].([]any) {
		fresh = append(fresh, v.(string))
	}
	if len(fresh) != 10 {
		t.Fatalf("codes = %d", len(fresh))
	}

	// Old codes are dead, new ones work.
	d := c.fork()
	d.status(d.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","recovery_code":"`+old[1]+`"}`), 401)
	d.status(d.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","recovery_code":"`+fresh[0]+`"}`), 200)
	rec = c.do("GET", "/api/account/recovery-codes", "")
	if c.json(rec)["unused"] != float64(9) {
		t.Fatalf("count after use: %s", rec.Body.String())
	}
}

func TestTOTPReenrolment(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()

	c.clk.Advance(31 * time.Second)
	c.status(c.do("POST", "/api/account/totp/start", `{"password":"wrong password","totp_code":"`+c.code(secret)+`"}`), 401)
	rec := c.do("POST", "/api/account/totp/start", `{`+c.reauth(secret)+`}`)
	c.status(rec, 200)
	m := c.json(rec)
	newSecret, id := m["totp_secret"].(string), m["enrol_id"].(string)
	if newSecret == secret || !strings.Contains(m["otpauth_uri"].(string), newSecret) {
		t.Fatalf("start: %v", m)
	}

	// Until confirmed, the old secret still logs in and the new one does not.
	d := c.fork()
	d.clk.Advance(31 * time.Second)
	d.status(d.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+d.code(newSecret)+`"}`), 401)
	d.clk.Advance(31 * time.Second)
	d.status(d.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+d.code(secret)+`"}`), 200)

	// A wrong code or an unknown enrolment changes nothing.
	c.status(c.do("POST", "/api/account/totp/confirm", `{"enrol_id":"`+id+`","totp_code":"000000"}`), 400)
	c.status(c.do("POST", "/api/account/totp/confirm", `{"enrol_id":"nope","totp_code":"`+c.code(newSecret)+`"}`), 404)
	// Another session cannot confirm it.
	c.status(d.do("POST", "/api/account/totp/confirm", `{"enrol_id":"`+id+`","totp_code":"`+d.code(newSecret)+`"}`), 404)

	c.status(c.do("POST", "/api/account/totp/confirm", `{"enrol_id":"`+id+`","totp_code":"`+c.code(newSecret)+`"}`), 204)
	c.status(c.do("POST", "/api/account/totp/confirm", `{"enrol_id":"`+id+`","totp_code":"`+c.code(newSecret)+`"}`), 404) // single use

	e := c.fork()
	e.clk.Advance(31 * time.Second)
	e.status(e.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+e.code(secret)+`"}`), 401)
	e.status(e.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+e.code(newSecret)+`"}`), 200)
}

func TestTOTPEnrolmentExpires(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()
	rec := c.do("POST", "/api/account/totp/start", `{`+c.reauth(secret)+`}`)
	c.status(rec, 200)
	m := c.json(rec)
	c.clk.Advance(11 * time.Minute)
	c.status(c.do("GET", "/api/spaces", ""), 200)
	c.status(c.do("POST", "/api/account/totp/confirm", `{"enrol_id":"`+m["enrol_id"].(string)+`","totp_code":"`+c.code(m["totp_secret"].(string))+`"}`), 404)
}

func TestAccountSessions(t *testing.T) {
	c := newAuthClient(t, nil)
	secret, _ := c.setup()
	b := c.fork()
	b.status(b.login(secret), 200)
	b2 := c.fork()
	b2.status(b2.login(secret), 200)

	rec := c.do("GET", "/api/account/sessions", "")
	c.status(rec, 200)
	// No token of any session appears in the listing.
	for _, tok := range []string{c.cookie, b.cookie, b2.cookie} {
		if strings.Contains(rec.Body.String(), tok) {
			t.Fatal("the session list leaks a session token")
		}
	}
	items := c.json(rec)["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("sessions = %d", len(items))
	}
	for _, it := range items {
		s := it.(map[string]any)
		for _, k := range []string{"id", "label", "user_agent", "ip", "created_at", "last_seen_at", "expires_at", "current"} {
			if _, ok := s[k]; !ok {
				t.Fatalf("missing %q in %v", k, s)
			}
		}
		if s["current"] == true && s["id"] != auth.SessionID(c.cookie) {
			t.Fatalf("wrong current session: %v", s)
		}
	}

	// Revoking one logs that device out.
	c.status(c.do("DELETE", "/api/account/sessions/"+auth.SessionID(b.cookie), ""), 204)
	b.status(b.do("GET", "/api/spaces", ""), 401)
	b2.status(b2.do("GET", "/api/spaces", ""), 200)

	// "Sign out all others".
	c.status(c.do("DELETE", "/api/account/sessions", ""), 400)
	rec = c.do("DELETE", "/api/account/sessions?others=1", "")
	c.status(rec, 200)
	if c.json(rec)["revoked_sessions"] != float64(1) {
		t.Fatalf("body: %s", rec.Body.String())
	}
	b2.status(b2.do("GET", "/api/spaces", ""), 401)
	c.status(c.do("GET", "/api/spaces", ""), 200)
}

func TestAccountCSRFAndNoStore(t *testing.T) {
	c := newAuthClient(t, nil)
	c.setup()
	c.noCSRF = true
	c.status(c.do("DELETE", "/api/account/sessions?others=1", ""), 403)
	c.status(c.do("POST", "/api/account/password", `{}`), 403)
	c.noCSRF = false
	if got := c.do("GET", "/api/account/sessions", "").Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}
