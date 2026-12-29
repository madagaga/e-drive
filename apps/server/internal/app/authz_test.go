package app

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"e-drive/internal/auth"
	edhttp "e-drive/internal/http"
)

// publicAPI are the only /api routes that answer without a session (see isPublicAPI in the http package).
var publicAPI = map[string]bool{
	"GET /api/version": true, "HEAD /api/version": true, "GET /api/auth/me": true,
	"POST /api/auth/login": true, "POST /api/auth/setup/start": true, "POST /api/auth/setup/finish": true,
	// The phone has no credential yet while it pairs (see isPublicAPI).
	"POST /api/devices/pair/claim": true, "POST /api/devices/pair/poll": true,
	// The Android app, for a phone that has none yet.
	"GET /api/app/android": true, "GET /api/app/android/apk": true,
}

var (
	routeRe = regexp.MustCompile(`mux\.Handle(?:Func)?\("([A-Z]+) (/api/[^"]*)"`)
	paramRe = regexp.MustCompile(`\{[^}]*\}`)
)

// apiRoutes lists every /api route registered by the http package, read from its sources so that a new route
// cannot escape the authorization test. The tus endpoint is registered through a constant and is added by hand.
func apiRoutes(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "http", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot read the http package: %v", err)
	}
	set := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range routeRe.FindAllStringSubmatch(string(b), -1) {
			set[m[1]+" "+paramRe.ReplaceAllString(m[2], "x")] = true
		}
	}
	for _, m := range []string{"POST", "HEAD", "PATCH", "DELETE", "GET", "OPTIONS"} {
		set[m+" /api/uploads/"] = true
		set[m+" /api/uploads/abc"] = true
	}
	// The catch-all of unknown API paths must not answer anonymous callers either.
	set["GET /api/does-not-exist"] = true
	set["POST /api/does-not-exist"] = true
	set["GET /api/"] = true
	var out []string
	for r := range set {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// denied sends every protected route with the given Cookie header (none when empty) and reports the routes
// that do not answer with want.
func (l *lenv) denied(name, cookie string, want int, routes []string) {
	l.t.Helper()
	for _, route := range routes {
		if publicAPI[route] {
			continue
		}
		method, p, _ := strings.Cut(route, " ")
		var hdr []string
		if cookie != "" {
			hdr = []string{"Cookie", cookie}
		}
		if rec := l.fork().do(method, p, "", hdr...); rec.Code != want {
			l.t.Errorf("[%s] %s: status %d, want %d (body %q)", name, route, rec.Code, want, rec.Body.String())
		}
	}
}

// TestEveryAPIRouteRequiresASession is the authorization exit criterion of L5: no /api route (other than the
// listed public ones) answers without a valid session, whatever else the request carries.
func TestEveryAPIRouteRequiresASession(t *testing.T) {
	l := newLinkEnv(t)
	routes := apiRoutes(t)
	if len(routes) < 60 {
		t.Fatalf("only %d routes found: the source scan is broken", len(routes))
	}
	_, token := l.mkLink("docs/report.txt", map[string]any{"password": "swordfish-1"})
	grant := grantCookie(t, l.unlock(token, "swordfish-1", ""))
	owner := l.cookie

	l.denied("no cookie", "", 401, routes)
	l.denied("garbage session cookie", edhttp.SessionCookie+"=not-a-session", 401, routes)
	l.denied("empty session cookie", edhttp.SessionCookie+"=", 401, routes)
	l.denied("link grant sent as the session cookie", edhttp.SessionCookie+"="+grant.Value, 401, routes)
	l.denied("link grant under its own name", grant.Name+"="+grant.Value, 401, routes)
	l.denied("link token as the session cookie", edhttp.SessionCookie+"="+token, 401, routes)
	l.denied("hash of a session as the cookie", edhttp.SessionCookie+"="+auth.SessionID(owner), 401, routes)

	// A mutating request without the CSRF header is refused even with a valid session.
	nc := l.fork()
	nc.cookie, nc.noCSRF = owner, true
	for _, route := range routes {
		method, p, _ := strings.Cut(route, " ")
		if publicAPI[route] || method == "GET" || method == "HEAD" || method == "OPTIONS" {
			continue
		}
		if rec := nc.do(method, p, ""); rec.Code != 403 {
			t.Errorf("[no CSRF header] %s: status %d, want 403", route, rec.Code)
		}
	}
	// A cross-site Origin is refused too.
	l.status(l.do("POST", "/api/links", `{}`, "Origin", "https://evil.example"), 403)

	// The session is honoured while valid...
	l.status(l.do("GET", "/api/spaces", ""), 200)
	l.status(l.do("GET", "/api/audit", ""), 200)
	// ...and once the owner logs out the old cookie is dead everywhere.
	l.status(l.do("POST", "/api/auth/logout", ""), 204)
	l.denied("logged out", edhttp.SessionCookie+"="+owner, 401, routes)
}

func TestExpiredSessionIsDeniedOnEveryRoute(t *testing.T) {
	routes := apiRoutes(t)
	l := newLinkEnv(t)
	owner := l.cookie
	l.status(l.do("GET", "/api/spaces", ""), 200)
	l.clk.Advance(auth.AbsoluteTTL + time.Hour)
	l.denied("expired session", edhttp.SessionCookie+"="+owner, 401, routes)

	// Idle: the sliding window runs out first when nothing touches the session.
	l2 := newLinkEnv(t)
	o2 := l2.cookie
	l2.clk.Advance(auth.SlidingTTL + time.Hour)
	l2.denied("idle session", edhttp.SessionCookie+"="+o2, 401, routes)
}

// TestPublicRoutesNeverExposeTheAPI checks that a link opens no /api route and that the public routes refuse
// what they are not meant to do.
func TestPublicRoutesNeverExposeTheAPI(t *testing.T) {
	l := newLinkEnv(t)
	_, token := l.mkLink("docs", nil)
	for _, p := range []string{
		"/p/" + token + "/../../api/spaces", "/p/" + token + "/api/spaces", "/p/" + token + "/unlock/../../../api/links",
		"/p/" + token + "/content?path=../../api/spaces",
	} {
		rec := l.pub("GET", p, "")
		if rec.Code == 200 && strings.Contains(rec.Body.String(), `"items"`) {
			t.Errorf("%s exposed the API: %s", p, rec.Body.String())
		}
	}
	for _, m := range []string{"PUT", "PATCH", "DELETE"} {
		if rec := l.pub(m, "/p/"+token, ""); rec.Code == 200 && strings.Contains(rec.Body.String(), "report") {
			t.Errorf("%s on a link page answered with its content", m)
		}
	}
	// The unlock form refuses a post made from another site, accepts the same origin.
	_, ptoken := l.mkLink("docs/report.txt", map[string]any{"password": "swordfish-1"})
	req := httptest.NewRequest("POST", "/p/"+ptoken+"/unlock", strings.NewReader("password=swordfish-1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, req)
	l.status(rec, 404)
	if len(rec.Result().Cookies()) != 0 {
		t.Error("a cross-site unlock set a cookie")
	}
	l.status(l.unlock(ptoken, "swordfish-1", ""), 303)
}
