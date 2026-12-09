package app

import (
	"context"
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
)

// lenv is a server with one space ("share") and a logged-in owner, for the public link tests.
//
//	docs/report.txt     quarterly report
//	docs/sub/deep.txt   deep content
//	secret.txt          outside every shared folder
//	private/pw.txt      outside every shared folder
type lenv struct {
	*tclient
	space domain.Space
	root  string
}

func newLinkEnv(t *testing.T) *lenv {
	t.Helper()
	e := newEnv(t)
	clk := newClock()
	core := e.openWith(t, WithClock(clk.Now), WithAuthClock(clk.Now), WithAuthParams(cheapParams))
	root := filepath.Join(e.data, "share")
	writeFile(t, root, "docs/report.txt", "quarterly report")
	writeFile(t, root, "docs/sub/deep.txt", "deep content")
	writeFile(t, root, "secret.txt", "top secret")
	writeFile(t, root, "private/pw.txt", "hunter2")
	sp, err := core.Spaces.Create(context.Background(), "share", root)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	web := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) { _, _ = io.WriteString(w, "spa") })
	h, err := core.Handler("test", web)
	if err != nil {
		t.Fatal(err)
	}
	c := &tclient{t: t, h: h, core: core, clk: clk, remote: "198.51.100.7:4000"}
	c.setup()
	return &lenv{tclient: c, space: sp, root: root}
}

// mkLink creates a link on the node at p and returns its id and token.
func (l *lenv) mkLink(p string, over map[string]any) (id, token string) {
	l.t.Helper()
	body := map[string]any{
		"space_id": l.space.ID, "node_id": mustNode(l.t, l.core, l.space.ID, p).UUID,
		"expires_at": l.clk.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339),
	}
	for k, v := range over {
		body[k] = v
	}
	b, _ := json.Marshal(body)
	rec := l.do("POST", "/api/links", string(b))
	l.status(rec, 201)
	m := l.json(rec)
	return m["id"].(string), m["token"].(string)
}

// pub sends a request without any session; cookies are the link grants to present.
func (l *lenv) pub(method, target, remote string, cookies ...*nethttp.Cookie) *httptest.ResponseRecorder {
	l.t.Helper()
	return l.pubBody(method, target, "", remote, cookies...)
}

func (l *lenv) pubBody(method, target, body, remote string, cookies ...*nethttp.Cookie) *httptest.ResponseRecorder {
	l.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	if remote == "" {
		remote = "203.0.113.9:5555"
	}
	req.RemoteAddr = remote
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, req)
	return rec
}

func (l *lenv) unlock(token, password, remote string) *httptest.ResponseRecorder {
	l.t.Helper()
	return l.pubBody("POST", "/p/"+token+"/unlock", url.Values{"password": {password}}.Encode(), remote)
}

func grantCookie(t *testing.T, rec *httptest.ResponseRecorder) *nethttp.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "edrive_link" {
			return c
		}
	}
	t.Fatalf("no grant cookie in %v", rec.Result().Header)
	return nil
}

func (l *lenv) linkInfo(id string) map[string]any {
	l.t.Helper()
	rec := l.do("GET", "/api/links/"+id, "")
	l.status(rec, 200)
	return l.json(rec)
}

func TestPublicFileLinkLifecycle(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", nil)

	rec := l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	if !strings.Contains(rec.Body.String(), "report.txt") || !strings.Contains(rec.Body.String(), "/content") {
		t.Fatalf("page: %s", rec.Body.String())
	}
	rec = l.pub("GET", "/p/"+token+"/content", "")
	l.status(rec, 200)
	if rec.Body.String() != "quarterly report" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %q %v", rec.Body.String(), rec.Header())
	}
	if got := l.linkInfo(id)["downloads"].(float64); got != 1 {
		t.Fatalf("downloads = %v, want 1", got)
	}

	// The link follows the node: a rename does not break it.
	rec = l.do("PATCH", "/api/spaces/"+l.space.ID+"/nodes", `{"path":"/docs/report.txt","name":"renamed.txt"}`)
	l.status(rec, 200)
	rec = l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	if !strings.Contains(rec.Body.String(), "renamed.txt") {
		t.Fatalf("renamed page: %s", rec.Body.String())
	}

	// Revoked: the same page as a token that never existed.
	l.status(l.do("DELETE", "/api/links/"+id, ""), 204)
	dead := l.pub("GET", "/p/"+token, "")
	unknown := l.pub("GET", "/p/"+strings.Repeat("A", 32), "")
	short := l.pub("GET", "/p/short", "")
	for _, r := range []*httptest.ResponseRecorder{dead, unknown, short} {
		if r.Code != 404 || r.Body.String() != unknown.Body.String() || r.Header().Get("Content-Type") != unknown.Header().Get("Content-Type") {
			t.Fatalf("dead link answer differs: %d %q", r.Code, r.Body.String())
		}
	}
	l.status(l.pub("GET", "/p/"+token+"/content", ""), 404)
	if st := l.linkInfo(id)["status"]; st != "revoked" {
		t.Fatalf("status = %v", st)
	}
}

func TestPublicLinkHeadersAndNoInlineCode(t *testing.T) {
	l := newLinkEnv(t)
	_, token := l.mkLink("docs", nil)
	rec := l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	h := rec.Header()
	if h.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(h.Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("headers: %v", h)
	}
	csp := h.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Fatalf("CSP: %q", csp)
	}
	body := rec.Body.String()
	for _, bad := range []string{"<script", "style=", "onclick", "javascript:"} {
		if strings.Contains(strings.ToLower(body), bad) {
			t.Fatalf("page contains %q:\n%s", bad, body)
		}
	}
	if !strings.Contains(body, "/pub-static/public.css") || l.pub("GET", "/pub-static/public.css", "").Code != 200 {
		t.Fatal("stylesheet is not served")
	}
	if cc := h.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q", cc)
	}
}

func TestPublicLinkStoresOnlyAHashOfTheToken(t *testing.T) {
	l := newLinkEnv(t)
	_, token := l.mkLink("docs/report.txt", map[string]any{"password": "swordfish-1"})
	all, err := l.core.Store.ListLinks(context.Background())
	if err != nil || len(all) != 1 {
		t.Fatalf("links: %v %v", all, err)
	}
	b, _ := json.Marshal(all[0])
	if strings.Contains(string(b), token) || strings.Contains(string(b), "swordfish") {
		t.Fatalf("link row holds a secret: %s", b)
	}
	if !strings.HasPrefix(all[0].PasswordHash, "$argon2id$") || len(all[0].TokenHash) != 64 {
		t.Fatalf("row: %+v", all[0])
	}
	// The listing never returns the token again.
	rec := l.do("GET", "/api/links", "")
	l.status(rec, 200)
	if strings.Contains(rec.Body.String(), token) {
		t.Fatal("listing leaks the token")
	}
}

func TestPublicLinkMaxDownloadsUnderConcurrency(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", map[string]any{"max_downloads": 3})
	var (
		wg sync.WaitGroup
		mu sync.Mutex
		ok int
	)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest("GET", "/p/"+token+"/content", nil)
			req.RemoteAddr = "203.0.113.9:5555"
			rec := httptest.NewRecorder()
			l.h.ServeHTTP(rec, req)
			if rec.Code == 200 {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 3 {
		t.Fatalf("%d downloads succeeded, want exactly 3", ok)
	}
	info := l.linkInfo(id)
	if info["downloads"].(float64) != 3 || info["status"] != "exhausted" {
		t.Fatalf("info: %v", info)
	}
	l.status(l.pub("GET", "/p/"+token, ""), 404) // an exhausted link looks like any dead link
	// A range request counts as a download too: it cannot be used to read the file around the quota.
	_, token2 := l.mkLink("docs/report.txt", map[string]any{"max_downloads": 1})
	req := httptest.NewRequest("GET", "/p/"+token2+"/content", nil)
	req.Header.Set("Range", "bytes=5-")
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, req)
	l.status(rec, 206)
	l.status(l.pub("GET", "/p/"+token2+"/content", ""), 404)
}

func TestPublicLinkRangeAndHead(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", map[string]any{"max_downloads": 5})
	req := httptest.NewRequest("GET", "/p/"+token+"/content", nil)
	req.Header.Set("Range", "bytes=0-3")
	rec := httptest.NewRecorder()
	l.h.ServeHTTP(rec, req)
	l.status(rec, 206)
	if rec.Body.String() != "quar" {
		t.Fatalf("range body %q", rec.Body.String())
	}
	l.status(l.pub("HEAD", "/p/"+token+"/content", ""), 200)
	if got := l.linkInfo(id)["downloads"].(float64); got != 1 {
		t.Fatalf("downloads = %v (HEAD must not count)", got)
	}
}

func TestPublicLinkExpiryAndExtension(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", map[string]any{
		"expires_at": l.clk.Now().Add(time.Hour).UTC().Format(time.RFC3339),
	})
	l.status(l.pub("GET", "/p/"+token, ""), 200)
	l.clk.Advance(2 * time.Hour)
	l.status(l.pub("GET", "/p/"+token, ""), 404)
	l.status(l.pub("GET", "/p/"+token+"/content", ""), 404)
	if st := l.linkInfo(id)["status"]; st != "expired" {
		t.Fatalf("status = %v", st)
	}
	// The owner can extend it, within the maximum.
	ext := l.clk.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	l.status(l.do("PATCH", "/api/links/"+id, `{"expires_at":"`+ext+`"}`), 200)
	l.status(l.pub("GET", "/p/"+token, ""), 200)
	tooFar := l.clk.Now().Add(200 * 24 * time.Hour).UTC().Format(time.RFC3339)
	l.status(l.do("PATCH", "/api/links/"+id, `{"expires_at":"`+tooFar+`"}`), 400)
	// An expiry is mandatory and must lie in the future.
	rec := l.do("POST", "/api/links", `{"space_id":"`+l.space.ID+`","node_id":"`+mustNode(t, l.core, l.space.ID, "secret.txt").UUID+`"}`)
	l.status(rec, 400)
	past := l.clk.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	rec = l.do("POST", "/api/links", `{"space_id":"`+l.space.ID+`","node_id":"`+mustNode(t, l.core, l.space.ID, "secret.txt").UUID+`","expires_at":"`+past+`"}`)
	l.status(rec, 400)
}

func TestPublicLinkPassword(t *testing.T) {
	l := newLinkEnv(t)
	_, token := l.mkLink("docs/report.txt", map[string]any{"password": "swordfish-1"})
	_, other := l.mkLink("docs/sub/deep.txt", map[string]any{"password": "another-pass-2"})

	rec := l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	if b := rec.Body.String(); !strings.Contains(b, "password") || strings.Contains(b, "report.txt") || strings.Contains(b, "quarterly") {
		t.Fatalf("locked page leaks: %s", b)
	}
	l.status(l.pub("GET", "/p/"+token+"/content", ""), 404) // no grant, no content
	l.status(l.pub("GET", "/p/"+token+"/thumb", ""), 404)
	l.status(l.unlock(token, "wrong-password", ""), 401)

	ok := l.unlock(token, "swordfish-1", "")
	l.status(ok, 303)
	ck := grantCookie(t, ok)
	if !ck.HttpOnly || !ck.Secure || ck.SameSite != nethttp.SameSiteLaxMode || ck.Path != "/p/"+token {
		t.Fatalf("grant cookie: %+v", ck)
	}
	if ck.Expires.IsZero() || ck.Expires.Sub(l.clk.Now()) > 3*time.Hour {
		t.Fatalf("grant must be short-lived: %v", ck.Expires)
	}
	l.status(l.pub("GET", "/p/"+token+"/content", "", ck), 200)

	// A grant of another link, even a genuine one, opens nothing here.
	okOther := l.unlock(other, "another-pass-2", "")
	l.status(okOther, 303)
	ckOther := grantCookie(t, okOther)
	l.status(l.pub("GET", "/p/"+token+"/content", "", ckOther), 404)
	forged := &nethttp.Cookie{Name: "edrive_link", Value: ckOther.Value}
	l.status(l.pub("GET", "/p/"+token, "", forged), 200) // the locked page, not the file
	if strings.Contains(l.pub("GET", "/p/"+token, "", forged).Body.String(), "report.txt") {
		t.Fatal("a grant of another link unlocked the page")
	}
	for _, v := range []string{"", "garbage", "1.00", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10) + ".00"} {
		l.status(l.pub("GET", "/p/"+token+"/content", "", &nethttp.Cookie{Name: "edrive_link", Value: v}), 404)
	}
	// The grant expires.
	l.clk.Advance(3 * time.Hour)
	l.status(l.pub("GET", "/p/"+token+"/content", "", ck), 404)
	// Changing the password ends the grants.
	id := mustLinkID(t, l, token)
	ck2 := grantCookie(t, l.unlock(token, "swordfish-1", ""))
	l.status(l.pub("GET", "/p/"+token+"/content", "", ck2), 200)
	l.status(l.do("PATCH", "/api/links/"+id, `{"password":"brand-new-pass"}`), 200)
	l.status(l.pub("GET", "/p/"+token+"/content", "", ck2), 404)
	l.status(l.unlock(token, "swordfish-1", ""), 401)
	l.status(l.unlock(token, "brand-new-pass", ""), 303)
	// Removing the password opens the link.
	l.status(l.do("PATCH", "/api/links/"+id, `{"password":""}`), 200)
	l.status(l.pub("GET", "/p/"+token+"/content", ""), 200)
}

func mustLinkID(t *testing.T, l *lenv, token string) string {
	t.Helper()
	a, err := l.core.Links.Open(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	return a.Link.ID
}

func TestPublicLinkPasswordRateLimit(t *testing.T) {
	l := newLinkEnv(t)
	_, token := l.mkLink("docs/report.txt", map[string]any{"password": "swordfish-1"})
	const attacker = "203.0.113.50:1111"
	for i := 0; i < 5; i++ {
		l.status(l.unlock(token, "guess-"+strconv.Itoa(i)+"-xxxx", attacker), 401)
	}
	rec := l.unlock(token, "swordfish-1", attacker) // even the right one is refused while locked
	l.status(rec, 429)
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	// Another visitor is not locked out by it.
	l.status(l.unlock(token, "swordfish-1", "203.0.113.51:2222"), 303)
	// The lock ends.
	l.clk.Advance(2 * time.Minute)
	l.status(l.unlock(token, "swordfish-1", attacker), 303)
}

func TestPublicFolderLinkIsConfinedToTheFolder(t *testing.T) {
	l := newLinkEnv(t)
	_, token := l.mkLink("docs", nil)

	rec := l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	b := rec.Body.String()
	if !strings.Contains(b, "report.txt") || !strings.Contains(b, "sub") || strings.Contains(b, "secret.txt") || strings.Contains(b, "private") {
		t.Fatalf("root listing: %s", b)
	}
	l.status(l.pub("GET", "/p/"+token+"?path=sub", ""), 200)
	rec = l.pub("GET", "/p/"+token+"/content?path="+url.QueryEscape("sub/deep.txt"), "")
	l.status(rec, 200)
	if rec.Body.String() != "deep content" {
		t.Fatalf("deep: %q", rec.Body.String())
	}
	attacks := []string{
		"../secret.txt", "..", "sub/../../secret.txt", "../private/pw.txt", "..%2fsecret.txt", "%2e%2e/secret.txt",
		`..\secret.txt`, `sub\..\..\secret.txt`, "/secret.txt", "/etc/passwd", "sub//deep.txt", "./report.txt", "sub/./deep.txt",
		"secret.txt", "private", "private/pw.txt", "docs/report.txt", "report.txt/..", "sub/deep.txt/x", "..;/secret.txt",
		".vault", ".vault/x", "sub/..", "\x00", "report.txt\x00", strings.Repeat("../", 20) + "etc/passwd",
		"C:/Windows/win.ini", "C:\\Windows\\win.ini", "sub/../report.txt", "%252e%252e/secret.txt",
	}
	for _, a := range attacks {
		q := "?path=" + url.QueryEscape(a)
		for _, route := range []string{"", "/content", "/thumb"} {
			rec := l.pub("GET", "/p/"+token+route+q, "")
			if rec.Code == 200 && route != "" || strings.Contains(rec.Body.String(), "top secret") || strings.Contains(rec.Body.String(), "hunter2") {
				t.Errorf("path %q on %q: status %d body %q", a, route, rec.Code, rec.Body.String())
			}
			if route == "" && rec.Code != 404 {
				t.Errorf("path %q on the page: status %d", a, rec.Code)
			}
		}
	}
	// Raw (unescaped) traversal in the URL path itself.
	for _, raw := range []string{"/p/" + token + "/../secret.txt", "/p/" + token + "/content/../../x", "/p/../api/spaces"} {
		rec := l.pub("GET", raw, "")
		if rec.Code == 200 && strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("%s leaked: %q", raw, rec.Body.String())
		}
	}
	// A file link has nothing but the file.
	_, ftoken := l.mkLink("docs/report.txt", nil)
	l.status(l.pub("GET", "/p/"+ftoken+"?path=sub", ""), 404)
	l.status(l.pub("GET", "/p/"+ftoken+"/content?path=../secret.txt", ""), 404)
	// The folder moves: the link follows.
	l.status(l.do("PATCH", "/api/spaces/"+l.space.ID+"/nodes", `{"path":"/docs","name":"documents"}`), 200)
	rec = l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	if !strings.Contains(rec.Body.String(), "documents") {
		t.Fatalf("moved folder page: %s", rec.Body.String())
	}
}

func TestPublicLinkDiesWithItsTarget(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", nil)
	_, ftoken := l.mkLink("docs", nil)
	l.status(l.pub("GET", "/p/"+token, ""), 200)

	rec := l.do("DELETE", "/api/spaces/"+l.space.ID+"/nodes?path="+url.QueryEscape("/docs/report.txt"), "")
	l.status(rec, 200)
	trashID := l.json(rec)["id"].(string)
	l.status(l.pub("GET", "/p/"+token, ""), 404)
	l.status(l.pub("GET", "/p/"+token+"/content", ""), 404)
	if st := l.linkInfo(id)["status"]; st != "broken" {
		t.Fatalf("status = %v", st)
	}
	// The folder link no longer lists the trashed file.
	if strings.Contains(l.pub("GET", "/p/"+ftoken, "").Body.String(), "report.txt") {
		t.Fatal("trashed file is still listed")
	}
	l.status(l.pub("GET", "/p/"+ftoken+"/content?path=report.txt", ""), 404)

	// Restoring the file brings the same node (same uuid) back: the link is dormant while it is in the trash.
	l.status(l.do("POST", "/api/spaces/"+l.space.ID+"/trash/"+trashID+"/restore", ""), 200)
	l.status(l.pub("GET", "/p/"+token, ""), 200)

	// A trashed folder kills its link too.
	rec = l.do("DELETE", "/api/spaces/"+l.space.ID+"/nodes?path="+url.QueryEscape("/docs"), "")
	l.status(rec, 200)
	l.status(l.pub("GET", "/p/"+ftoken, ""), 404)
	l.status(l.pub("GET", "/p/"+token, ""), 404) // and the file link inside it: its node is gone from the index
}

func TestPublicLinkViewOnly(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", map[string]any{"allow_download": false, "max_downloads": 2})
	rec := l.pub("GET", "/p/"+token, "")
	l.status(rec, 200)
	if strings.Contains(rec.Body.String(), "Download") {
		t.Fatalf("view-only page offers a download: %s", rec.Body.String())
	}
	l.status(l.pub("GET", "/p/"+token+"/content", ""), 404)
	rec = l.pub("GET", "/p/"+token+"/content?inline=1", "")
	l.status(rec, 200)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("inline headers: %v", rec.Header())
	}
	if got := l.linkInfo(id)["downloads"].(float64); got != 0 {
		t.Fatalf("a view counted as a download: %v", got)
	}
}

func TestPublicLinkRotateRevokeAndList(t *testing.T) {
	l := newLinkEnv(t)
	id, token := l.mkLink("docs/report.txt", nil)
	rec := l.do("POST", "/api/links/"+id+"/token", "")
	l.status(rec, 200)
	fresh := l.json(rec)["token"].(string)
	if fresh == token {
		t.Fatal("token unchanged")
	}
	l.status(l.pub("GET", "/p/"+token, ""), 404)
	l.status(l.pub("GET", "/p/"+fresh, ""), 200)
	rec = l.do("GET", "/api/links", "")
	l.status(rec, 200)
	items := l.json(rec)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["path"] != "/docs/report.txt" || items[0].(map[string]any)["has_password"] != false {
		t.Fatalf("list: %v", items)
	}
	l.status(l.do("DELETE", "/api/links/"+id, ""), 204)
	l.status(l.do("DELETE", "/api/links/"+id, ""), 204) // idempotent
	l.status(l.do("POST", "/api/links/"+id+"/token", ""), 409)
	l.status(l.do("DELETE", "/api/links/unknown", ""), 404)
	l.status(l.pub("GET", "/p/"+fresh, ""), 404)
}

func TestCreateLinkValidation(t *testing.T) {
	l := newLinkEnv(t)
	exp := l.clk.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	uuid := mustNode(t, l.core, l.space.ID, "docs").UUID
	for name, body := range map[string]string{
		"unknown node":    `{"space_id":"` + l.space.ID + `","node_id":"nope","expires_at":"` + exp + `"}`,
		"unknown space":   `{"space_id":"nope","node_id":"` + uuid + `","expires_at":"` + exp + `"}`,
		"short password":  `{"space_id":"` + l.space.ID + `","node_id":"` + uuid + `","expires_at":"` + exp + `","password":"abc"}`,
		"negative quota":  `{"space_id":"` + l.space.ID + `","node_id":"` + uuid + `","expires_at":"` + exp + `","max_downloads":-1}`,
		"bad date":        `{"space_id":"` + l.space.ID + `","node_id":"` + uuid + `","expires_at":"tomorrow"}`,
		"unknown field":   `{"space_id":"` + l.space.ID + `","node_id":"` + uuid + `","expires_at":"` + exp + `","token":"x"}`,
		"password in key": `{"space_id":"` + l.space.ID + `","node_id":"` + uuid + `","expires_at":"` + exp + `","password":"has\u0007bell-xx"}`,
	} {
		rec := l.do("POST", "/api/links", body)
		if rec.Code != 400 && rec.Code != 404 {
			t.Errorf("%s: status %d, body %s", name, rec.Code, rec.Body.String())
		}
	}
	// The root of a space cannot be shared.
	ns, err := l.core.nodes.For(context.Background(), l.space)
	if err != nil {
		t.Fatal(err)
	}
	rootNode, err := ns.Root(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	rec := l.do("POST", "/api/links", `{"space_id":"`+l.space.ID+`","node_id":"`+rootNode.UUID+`","expires_at":"`+exp+`"}`)
	if rec.Code != 400 && rec.Code != 404 {
		t.Fatalf("sharing the root of a space: status %d", rec.Code)
	}
}
