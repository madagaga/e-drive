package app

import (
	"context"
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"e-drive/internal/auth"
	edhttp "e-drive/internal/http"
)

const testPassword = "correct horse battery"

// cheapParams keeps Argon2id fast in tests.
var cheapParams = auth.Params{Memory: 64, Time: 1, Parallelism: 1}

// withTestSession wraps h for the pre-existing API tests: it enrolls a real
// account through the auth service (the production code path, no bypass) and
// adds the resulting session cookie and the CSRF header to every request that
// lacks them. Tests of authentication itself do not use it.
func withTestSession(t testing.TB, core *Core, h nethttp.Handler) nethttp.Handler {
	t.Helper()
	ctx := context.Background()
	ci := auth.ClientInfo{IP: "192.0.2.1", UserAgent: "test"}
	tok, ok, err := core.Auth.EnsureSetupToken(ctx)
	if err != nil || !ok {
		t.Fatalf("setup token: %v %v", ok, err)
	}
	st, err := core.Auth.StartSetup(ctx, ci, tok, testPassword)
	if err != nil {
		t.Fatalf("start setup: %v", err)
	}
	code, _ := auth.TOTPCode(st.TOTPSecret, time.Now())
	res, err := core.Auth.FinishSetup(ctx, ci, st.SetupID, code)
	if err != nil {
		t.Fatalf("finish setup: %v", err)
	}
	cookie := edhttp.SessionCookie + "=" + res.Token
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.Header.Get("Cookie") == "" {
			r.Header.Set("Cookie", cookie)
		}
		if r.Header.Get(edhttp.CSRFHeader) == "" {
			r.Header.Set(edhttp.CSRFHeader, edhttp.CSRFValue)
		}
		h.ServeHTTP(w, r)
	})
}

// tclient is a minimal cookie-keeping HTTP client talking to the handler directly.
type tclient struct {
	t      *testing.T
	h      nethttp.Handler
	core   *Core
	clk    *fakeClock
	cookie string
	remote string // RemoteAddr of the requests
	noCSRF bool   // do not add X-Requested-With
}

func newAuthClient(t *testing.T, mut func(*env)) *tclient {
	t.Helper()
	e := newEnv(t)
	if mut != nil {
		mut(&e)
	}
	clk := newClock()
	core := e.openWith(t, WithAuthClock(clk.Now), WithAuthParams(cheapParams))
	web := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) { _, _ = io.WriteString(w, "spa") })
	h, err := core.Handler("test", web)
	if err != nil {
		t.Fatal(err)
	}
	return &tclient{t: t, h: h, core: core, clk: clk, remote: "198.51.100.7:4000"}
}

// fork returns a client with its own cookie jar on the same server.
func (c *tclient) fork() *tclient { n := *c; n.cookie = ""; return &n }

func (c *tclient) do(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = c.remote
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0) Gecko/20100101 Firefox/130.0")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != "" {
		req.Header.Set("Cookie", edhttp.SessionCookie+"="+c.cookie)
	}
	if !c.noCSRF && method != nethttp.MethodGet && method != nethttp.MethodHead {
		req.Header.Set(edhttp.CSRFHeader, edhttp.CSRFValue)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == edhttp.SessionCookie {
			if ck.MaxAge < 0 || ck.Value == "" {
				c.cookie = ""
			} else {
				c.cookie = ck.Value
			}
		}
	}
	return rec
}

func (c *tclient) json(rec *httptest.ResponseRecorder) map[string]any {
	c.t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		c.t.Fatalf("not JSON (%d): %q", rec.Code, rec.Body.String())
	}
	return m
}

func (c *tclient) status(rec *httptest.ResponseRecorder, want int) {
	c.t.Helper()
	if rec.Code != want {
		c.t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body.String())
	}
}

// code returns the TOTP code of secret at the current fake time.
func (c *tclient) code(secret string) string {
	v, err := auth.TOTPCode(secret, c.clk.Now())
	if err != nil {
		c.t.Fatal(err)
	}
	return v
}

// setup runs the whole first-run flow over HTTP; the client ends up logged in.
func (c *tclient) setup() (secret string, recovery []string) {
	c.t.Helper()
	tok, ok, err := c.core.Auth.EnsureSetupToken(context.Background())
	if err != nil || !ok {
		c.t.Fatalf("setup token: %v %v", ok, err)
	}
	rec := c.do("POST", "/api/auth/setup/start", `{"token":"`+tok+`","password":"`+testPassword+`"}`)
	c.status(rec, 200)
	m := c.json(rec)
	secret = m["totp_secret"].(string)
	rec = c.do("POST", "/api/auth/setup/finish", `{"setup_id":"`+m["setup_id"].(string)+`","totp_code":"`+c.code(secret)+`"}`)
	c.status(rec, 200)
	for _, v := range c.json(rec)["recovery_codes"].([]any) {
		recovery = append(recovery, v.(string))
	}
	return secret, recovery
}

// login advances the clock one TOTP step (the previous code is consumed) then logs in.
func (c *tclient) login(secret string) *httptest.ResponseRecorder {
	c.t.Helper()
	c.clk.Advance(31 * time.Second)
	return c.do("POST", "/api/auth/login", `{"password":"`+testPassword+`","totp_code":"`+c.code(secret)+`"}`)
}
