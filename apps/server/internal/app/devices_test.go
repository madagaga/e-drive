package app

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

// newDeviceClient returns a logged-in owner client whose server runs on a fake clock (auth and devices).
func newDeviceClient(t *testing.T) *tclient {
	t.Helper()
	e := newEnv(t)
	clk := newClock()
	core := e.openWith(t, WithAuthClock(clk.Now), WithAuthParams(cheapParams), WithClock(clk.Now))
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &tclient{t: t, h: h, core: core, clk: clk, remote: "198.51.100.7:4000"}
	c.setup()
	return c
}

type pairingStart struct{ id, code, qr string }

func (c *tclient) startPairing() pairingStart {
	c.t.Helper()
	rec := c.do("POST", "/api/devices/pairings", "")
	c.status(rec, 201)
	m := c.json(rec)
	return pairingStart{id: m["id"].(string), code: m["code"].(string), qr: m["qr"].(string)}
}

func (c *tclient) pairingState(id string) string {
	c.t.Helper()
	rec := c.do("GET", "/api/devices/pairings/"+id, "")
	c.status(rec, 200)
	return c.json(rec)["state"].(string)
}

// phone is a client without cookie, as the mobile app.
func (c *tclient) phone() *tclient { p := c.fork(); p.remote = "203.0.113.9:5000"; return p }

func (c *tclient) claim(code, name string) (pairingID, poll string) {
	c.t.Helper()
	rec := c.do("POST", "/api/devices/pair/claim", `{"code":"`+code+`","name":"`+name+`","platform":"android"}`)
	c.status(rec, 200)
	m := c.json(rec)
	return m["pairing_id"].(string), m["poll_token"].(string)
}

func (c *tclient) poll(pollToken string) map[string]any {
	c.t.Helper()
	rec := c.do("POST", "/api/devices/pair/poll", `{"poll_token":"`+pollToken+`"}`)
	c.status(rec, 200)
	return c.json(rec)
}

// pairDevice runs the complete flow and returns the device token and id.
func pairDevice(t *testing.T, owner *tclient, name string) (token, deviceID string) {
	t.Helper()
	ps := owner.startPairing()
	ph := owner.phone()
	_, poll := ph.claim(ps.code, name)
	if st := owner.pairingState(ps.id); st != "claimed" {
		t.Fatalf("state = %s, want claimed", st)
	}
	owner.status(owner.do("POST", "/api/devices/pairings/"+ps.id+"/approve", ""), 204)
	res := ph.poll(poll)
	if res["state"] != "approved" || res["token"] == nil {
		t.Fatalf("poll after approval = %v", res)
	}
	return res["token"].(string), res["device_id"].(string)
}

func TestPairingFlowAndBearerAuth(t *testing.T) {
	owner := newDeviceClient(t)
	ps := owner.startPairing()
	u, err := url.Parse(ps.qr)
	if err != nil || u.Scheme != "edrive" || u.Host != "pair" || u.Query().Get("c") != ps.code || u.Query().Get("u") != "http://example.com" {
		t.Fatalf("qr = %q (%v)", ps.qr, err)
	}
	if len(ps.code) != 26 {
		t.Fatalf("code %q is not a base32 128-bit code", ps.code)
	}
	if st := owner.pairingState(ps.id); st != "pending" {
		t.Fatalf("state = %s", st)
	}

	// The phone sends neither cookie nor CSRF header.
	ph := owner.phone()
	ph.noCSRF = true
	_, poll := ph.claim(ps.code, "Pixel 8")
	if st := ph.poll(poll)["state"]; st != "claimed" {
		t.Fatalf("poll before decision = %v", st)
	}
	rec := owner.do("GET", "/api/devices/pairings/"+ps.id, "")
	if m := owner.json(rec); m["state"] != "claimed" || m["device_name"] != "Pixel 8" {
		t.Fatalf("pairing = %v", m)
	}
	owner.status(owner.do("POST", "/api/devices/pairings/"+ps.id+"/approve", ""), 204)

	res := ph.poll(poll)
	tok, _ := res["token"].(string)
	if res["state"] != "approved" || !strings.HasPrefix(tok, "edv_") || res["device_id"] == nil {
		t.Fatalf("poll = %v", res)
	}
	again := ph.poll(poll) // the token is returned exactly once
	if again["token"] != nil || again["state"] != "collected" {
		t.Fatalf("second poll = %v", again)
	}

	// The token is not stored, only its hash.
	db, err := sql.Open("sqlite", filepath.Join(owner.core.cfg.StateDir, "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM devices WHERE token_hash = ?`, tok).Scan(&n); err != nil || n != 0 {
		t.Fatalf("raw token found in the database: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM device_pairings WHERE code_hash = ? OR poll_hash = ?`, ps.code, poll).Scan(&n); err != nil || n != 0 {
		t.Fatalf("raw code or poll token found in the database: %d %v", n, err)
	}

	// Bearer requests work without cookie and without the CSRF header, also when mutating.
	api := owner.phone()
	api.noCSRF = true
	bearer := []string{"Authorization", "Bearer " + tok}
	api.status(api.do("GET", "/api/spaces", "", bearer...), 200)
	if m := api.json(api.do("GET", "/api/auth/me", "", bearer...)); m["authenticated"] != true {
		t.Fatalf("me = %v", m)
	}
	api.status(api.do("POST", "/api/uploads/check", `{"hashes":[]}`, bearer...), 200)
	// A cookie request still needs the CSRF header.
	owner.noCSRF = true
	owner.status(owner.do("POST", "/api/uploads/check", `{"hashes":[]}`), 403)
	owner.noCSRF = false

	// What stays reserved to the browser session.
	api.status(api.do("GET", "/api/account/sessions", "", bearer...), 403)
	api.status(api.do("POST", "/api/devices/pairings", "", bearer...), 403)
	api.status(api.do("GET", "/api/devices", "", bearer...), 403)
	// A bad bearer is refused even when a valid cookie comes along.
	rec = owner.do("GET", "/api/spaces", "", "Authorization", "Bearer edv_nope")
	owner.status(rec, 401)

	// Pairing, approval and the use of the token are audited.
	acts := map[string]bool{}
	evs, err := owner.core.Audit.List(context.Background(), domainAuditAll())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		acts[e.Action] = true
	}
	for _, a := range []string{"device.pair_claim", "device.pair_approve", "device.pair"} {
		if !acts[a] {
			t.Errorf("no audit event %s (have %v)", a, acts)
		}
	}
}

func TestPairingCodeIsSingleUse(t *testing.T) {
	owner := newDeviceClient(t)
	ps := owner.startPairing()
	ph := owner.phone()
	ph.claim(ps.code, "First")
	owner.status(ph.do("POST", "/api/devices/pair/claim", `{"code":"`+ps.code+`","name":"Second","platform":"android"}`), 404)
	if m := owner.json(owner.do("GET", "/api/devices/pairings/"+ps.id, "")); m["device_name"] != "First" {
		t.Fatalf("the first claim was overwritten: %v", m)
	}
}

func TestPairingExpiry(t *testing.T) {
	owner := newDeviceClient(t)
	ps := owner.startPairing()
	owner.clk.Advance(5*time.Minute + time.Second)
	if st := owner.pairingState(ps.id); st != "expired" {
		t.Fatalf("state = %s", st)
	}
	owner.status(owner.phone().do("POST", "/api/devices/pair/claim", `{"code":"`+ps.code+`","name":"Late","platform":"android"}`), 404)

	// Claimed in time but never decided: the owner can no longer approve it and the phone sees it expired.
	ps = owner.startPairing()
	ph := owner.phone()
	_, poll := ph.claim(ps.code, "Slow")
	owner.clk.Advance(5*time.Minute + time.Second)
	owner.status(owner.do("POST", "/api/devices/pairings/"+ps.id+"/approve", ""), 409)
	if st := ph.poll(poll)["state"]; st != "expired" {
		t.Fatalf("poll = %v", st)
	}
	if st := owner.pairingState(ps.id); st != "expired" {
		t.Fatalf("state = %s", st)
	}
}

func TestPairingDeny(t *testing.T) {
	owner := newDeviceClient(t)
	ps := owner.startPairing()
	ph := owner.phone()
	_, poll := ph.claim(ps.code, "Intruder")
	owner.status(owner.do("POST", "/api/devices/pairings/"+ps.id+"/deny", ""), 204)
	res := ph.poll(poll)
	if res["state"] != "denied" || res["token"] != nil {
		t.Fatalf("poll = %v", res)
	}
	owner.status(owner.do("POST", "/api/devices/pairings/"+ps.id+"/approve", ""), 409) // a decision is final
	if res := ph.poll(poll); res["state"] != "denied" || res["token"] != nil {
		t.Fatalf("poll after a late approval = %v", res)
	}
	owner.status(owner.do("POST", "/api/devices/pairings/nothing/approve", ""), 404)
	if len(owner.json(owner.do("GET", "/api/devices", ""))["items"].([]any)) != 0 {
		t.Fatal("a denied pairing created a device")
	}
}

func TestPairingRequiresSessionAndIsRateLimited(t *testing.T) {
	owner := newDeviceClient(t)
	anon := owner.phone()
	anon.status(anon.do("POST", "/api/devices/pairings", ""), 401)
	anon.status(anon.do("GET", "/api/devices", ""), 401)
	anon.status(anon.do("POST", "/api/devices/pairings/x/approve", ""), 401)
	for i := 0; i < 5; i++ {
		anon.status(anon.do("POST", "/api/devices/pair/claim", `{"code":"WRONG","name":"x","platform":"android"}`), 404)
	}
	rec := anon.do("POST", "/api/devices/pair/claim", `{"code":"WRONG","name":"x","platform":"android"}`)
	anon.status(rec, 429)
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	// Even a valid code is refused while the address is locked.
	ps := owner.startPairing()
	anon.status(anon.do("POST", "/api/devices/pair/claim", `{"code":"`+ps.code+`","name":"x","platform":"android"}`), 429)
	anon.status(anon.do("POST", "/api/devices/pair/poll", `{"poll_token":"nope"}`), 429)
}

func TestDeviceRevocation(t *testing.T) {
	owner := newDeviceClient(t)
	tok, id := pairDevice(t, owner, "Pixel")
	tok2, id2 := pairDevice(t, owner, "Galaxy")
	api := owner.phone()
	bearer := func(tk string) []string { return []string{"Authorization", "Bearer " + tk} }
	api.status(api.do("GET", "/api/spaces", "", bearer(tok)...), 200)

	items := owner.json(owner.do("GET", "/api/devices", ""))["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("devices = %v", items)
	}
	owner.status(owner.do("DELETE", "/api/devices/"+id, ""), 204)
	api.status(api.do("GET", "/api/spaces", "", bearer(tok)...), 401)
	api.status(api.do("GET", "/api/spaces", "", bearer(tok2)...), 200)
	owner.status(owner.do("DELETE", "/api/devices/"+id, ""), 404)
	if n := len(owner.json(owner.do("GET", "/api/devices", ""))["items"].([]any)); n != 1 {
		t.Fatalf("devices after revoke = %d", n)
	}

	// A device can unpair itself, and only itself.
	api.status(api.do("DELETE", "/api/devices/"+id, "", bearer(tok2)...), 403)
	api.status(api.do("DELETE", "/api/devices/"+id2, "", bearer(tok2)...), 204)
	api.status(api.do("GET", "/api/spaces", "", bearer(tok2)...), 401)
}

func TestDeviceLastSeenIsThrottled(t *testing.T) {
	owner := newDeviceClient(t)
	tok, _ := pairDevice(t, owner, "Pixel")
	api := owner.phone()
	seen := func() time.Time {
		t.Helper()
		ds, err := owner.core.Devices.List(context.Background())
		if err != nil || len(ds) != 1 {
			t.Fatalf("list: %v %v", ds, err)
		}
		return ds[0].LastSeenAt
	}
	hit := func() { api.status(api.do("GET", "/api/spaces", "", "Authorization", "Bearer "+tok), 200) }
	first := seen()
	owner.clk.Advance(30 * time.Second)
	hit()
	if !seen().Equal(first) {
		t.Fatal("last_seen_at written twice within a minute")
	}
	owner.clk.Advance(40 * time.Second)
	hit()
	if got := seen(); !got.After(first) {
		t.Fatalf("last_seen_at not refreshed: %v then %v", first, got)
	}
}

func TestUploadsCheck(t *testing.T) {
	d := newDedupEnv(t)
	content := blob(1, 3<<20)
	d.space("photos", map[string]string{"a.bin": content, "b.bin": content, "other.bin": blob(2, 3<<20)})
	d.refresh()
	groups := d.groups(domain.DupExact)
	if len(groups) != 1 {
		t.Fatalf("exact groups = %d", len(groups))
	}
	known := groups[0].Hash

	e := d.core
	h, err := e.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	h = withTestSession(t, e, h)
	c := &tclient{t: t, h: h, core: e, remote: "198.51.100.7:4000"}
	unknown := strings.Repeat("ab", 32)
	rec := c.do("POST", "/api/uploads/check", `{"hashes":["`+strings.ToUpper(known)+`","`+unknown+`","`+known+`"]}`)
	c.status(rec, 200)
	var out struct {
		Present []string `json:"present"`
	}
	decodeJSON(t, rec.Body.Bytes(), &out)
	if len(out.Present) != 1 || out.Present[0] != known {
		t.Fatalf("present = %v, want [%s]", out.Present, known)
	}

	c.status(c.do("POST", "/api/uploads/check", `{"hashes":["not-a-hash"]}`), 400)
	many := make([]string, 1001)
	for i := range many {
		many[i] = unknown
	}
	c.status(c.do("POST", "/api/uploads/check", `{"hashes":["`+strings.Join(many, `","`)+`"]}`), 400)
	ok := make([]string, 1000)
	for i := range ok {
		ok[i] = unknown
	}
	c.status(c.do("POST", "/api/uploads/check", `{"hashes":["`+strings.Join(ok, `","`)+`"]}`), 200)
}

// TestBadBearerIsDeniedOnEveryRoute: a missing, malformed, unknown or revoked device token never opens a route,
// even next to a valid session cookie.
func TestBadBearerIsDeniedOnEveryRoute(t *testing.T) {
	owner := newDeviceClient(t)
	tok, id := pairDevice(t, owner, "Pixel")
	owner.status(owner.do("DELETE", "/api/devices/"+id, ""), 204)
	routes := apiRoutes(t)
	api := owner.phone()
	for _, auth := range []string{"Bearer " + tok, "Bearer edv_garbage", "Bearer ", "Bearer " + strings.Repeat("x", 40)} {
		for _, route := range routes {
			if publicAPI[route] {
				continue
			}
			method, p, _ := strings.Cut(route, " ")
			if rec := api.do(method, p, "", "Authorization", auth); rec.Code != 401 {
				t.Errorf("[%q] %s: status %d, want 401", auth, route, rec.Code)
			}
		}
	}
}

// deviceMayCall is the exact list of what a paired phone can reach (see deviceRoutes in the http package).
var deviceMayCall = map[string]bool{
	"GET /api/app/android": true, "GET /api/app/android/apk": true,
	"GET /api/spaces": true, "GET /api/spaces/x/nodes": true, "GET /api/spaces/x/files": true,
	"GET /api/spaces/x/nodes/x/thumb": true, "GET /api/spaces/x/nodes/x/info": true,
	"GET /api/search": true, "GET /api/recent": true, "GET /api/browse": true, "GET /api/stats/kinds": true,
	"GET /api/photos": true, "GET /api/photos/summary": true, "GET /api/favorites": true,
	"GET /api/albums": true, "GET /api/albums/x": true, "GET /api/albums/folders": true, "GET /api/links": true, "GET /api/receiving-folder": true,
	"POST /api/spaces/x/folders": true, "POST /api/uploads/check": true,
	"GET /api/inbox": true, "POST /api/spaces/x/inbox/x/accept": true, "POST /api/spaces/x/inbox/x/dismiss": true,
	"POST /api/spaces/x/inbox/x/undo": true, "POST /api/spaces/x/inbox/x/trash": true, "POST /api/spaces/x/trash/x/restore": true,
}

// TestDeviceIsConfinedToItsRoutes goes through every route of the server: a new one is refused to phones by default.
func TestDeviceIsConfinedToItsRoutes(t *testing.T) {
	owner := newDeviceClient(t)
	tok, _ := pairDevice(t, owner, "Pixel")
	api := owner.phone()
	seen := 0
	for _, route := range apiRoutes(t) {
		if publicAPI[route] && !deviceMayCall[route] {
			continue
		}
		method, p, _ := strings.Cut(route, " ")
		allowed := deviceMayCall[route] || strings.HasPrefix(p, "/api/uploads/")
		if deviceMayCall[route] {
			seen++
		}
		rec := api.do(method, p, "", "Authorization", "Bearer "+tok)
		refused := rec.Code == 403 && strings.Contains(rec.Body.String(), "forbidden_for_device")
		if refused == allowed {
			t.Errorf("%s: allowed = %v, got %d %s", route, allowed, rec.Code, rec.Body.String())
		}
	}
	if seen != len(deviceMayCall) {
		t.Errorf("%d of the %d allowed routes exist", seen, len(deviceMayCall))
	}
	// An escaped slash does not turn a forbidden route into an allowed one.
	for _, p := range []string{"/api/links%2F..%2Fuploads%2F", "/api/spaces/x%2Ffolders", "/api/albums/x%2F..%2Fspaces%2Fx%2Ffolders"} {
		if rec := api.do("POST", p, "", "Authorization", "Bearer "+tok); rec.Code != 403 {
			t.Errorf("POST %s: status %d, want 403", p, rec.Code)
		}
	}
}

// TestDeviceSortsTheReceivingFolderOnly: a phone trashes and restores what waits there, and nothing else.
func TestDeviceSortsTheReceivingFolderOnly(t *testing.T) {
	owner := newDeviceClient(t)
	tok, _ := pairDevice(t, owner, "Pixel")
	root := filepath.Join(owner.core.cfg.DataDir, "photos")
	if err := os.MkdirAll(filepath.Join(root, toSort), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := owner.do("POST", "/api/spaces", `{"name":"photos","root":"`+filepath.ToSlash(root)+`"}`)
	owner.status(rec, 201)
	id := owner.json(rec)["id"].(string)
	mustScan(t, owner.core, id, domain.ScanRequest{Recursive: true})
	enableReceiving(t, owner.core, id, toSort, false)
	waiting := mustIngest(t, owner.core, id, toSort, "a.txt", "x", "").Node.UUID
	kept := mustIngest(t, owner.core, id, "", "b.txt", "y", "").Node.UUID

	phone, bearer := owner.phone(), []string{"Authorization", "Bearer " + tok}
	entry := "/api/spaces/" + id + "/inbox/"
	phone.status(phone.do("POST", entry+kept+"/trash", "", bearer...), 404)
	phone.status(phone.do("DELETE", "/api/spaces/"+id+"/nodes?path=/b.txt", "", bearer...), 403)
	rec = phone.do("POST", entry+waiting+"/trash", "", bearer...)
	phone.status(rec, 200)
	trashed := phone.json(rec)["id"].(string)
	phone.status(phone.do("DELETE", "/api/spaces/"+id+"/trash/"+trashed, "", bearer...), 403)
	phone.status(phone.do("POST", "/api/spaces/"+id+"/trash/"+trashed+"/restore", "", bearer...), 200)
	phone.status(phone.do("POST", entry+waiting+"/accept", `{"destination_path":"/"}`, bearer...), 200)
	phone.status(phone.do("POST", entry+waiting+"/undo", "", bearer...), 200)
	phone.status(phone.do("POST", entry+waiting+"/dismiss", "", bearer...), 204)
	if !exists(root, "b.txt") || !exists(root, toSort+"/a.txt") {
		t.Fatal("a file is missing")
	}
}

// TestDeviceUploadCannotReplace: a phone adds files, it never overwrites one.
func TestDeviceUploadCannotReplace(t *testing.T) {
	owner := newDeviceClient(t)
	tok, _ := pairDevice(t, owner, "Pixel")
	root := filepath.Join(owner.core.cfg.DataDir, "photos")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := owner.do("POST", "/api/spaces", `{"name":"photos","root":"`+filepath.ToSlash(root)+`"}`)
	owner.status(rec, 201)
	id := owner.json(rec)["id"].(string)
	create := func(c *tclient, mode string, hdr ...string) int {
		md := []string{"space_id", id, "parent_path", "/", "filename", "a.jpg"}
		if mode != "" {
			md = append(md, "on_conflict", mode)
		}
		hdr = append(hdr, "Tus-Resumable", "1.0.0", "Upload-Length", "3", "Upload-Metadata", meta(md...))
		return c.do("POST", "/api/uploads/", "", hdr...).Code
	}
	phone, bearer := owner.phone(), []string{"Authorization", "Bearer " + tok}
	for mode, want := range map[string]int{"": 201, "rename": 201, "replace": 403} {
		if got := create(phone, mode, bearer...); got != want {
			t.Errorf("phone, on_conflict=%q: status %d, want %d", mode, got, want)
		}
	}
	if got := create(owner, "replace"); got != 201 {
		t.Errorf("owner, on_conflict=replace: status %d, want 201", got)
	}
}
