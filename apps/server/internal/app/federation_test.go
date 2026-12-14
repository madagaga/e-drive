package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/federation"
)

// fnode is one e-drive instance of a federation test: a server reachable over a real socket (the other instance
// calls it) and a logged-in owner client.
type fnode struct {
	*tclient
	srv   *httptest.Server
	space domain.Space
	root  string
	id    string
	env   env
}

// newFedNode opens an instance with one space holding the given files. All instances of a test share the clock.
func newFedNode(t *testing.T, clk *fakeClock, spaceName string, files map[string]string) *fnode {
	t.Helper()
	e := newEnv(t)
	e.cfg.FederationAllowHTTP = true
	core := e.openWith(t, WithClock(clk.Now), WithAuthClock(clk.Now), WithAuthParams(cheapParams))
	root := filepath.Join(e.data, spaceName)
	if len(files) == 0 {
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for p, c := range files {
		writeFile(t, root, p, c)
	}
	sp, err := core.Spaces.Create(context.Background(), spaceName, root)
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
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	inst, err := core.Store.Instance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return &fnode{tclient: c, srv: srv, space: sp, root: root, id: inst.ID, env: e}
}

var aliceFiles = map[string]string{
	"docs/report.txt":   "quarterly report",
	"docs/sub/deep.txt": "deep content",
	"secret.txt":        "top secret",
	"private/pw.txt":    "hunter2",
}

// share creates a federation link on the node at p of the space and returns the pasteable address and the link id.
func (n *fnode) share(p, role string) (addr, linkID string) {
	n.t.Helper()
	body, _ := json.Marshal(map[string]any{
		"space_id": n.space.ID, "node_id": mustNode(n.t, n.core, n.space.ID, p).UUID,
		"expires_at": n.clk.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339), "allow_federation": true, "role": role,
	})
	rec := n.do("POST", "/api/links", string(body))
	n.status(rec, 201)
	m := n.json(rec)
	return n.srv.URL + "/p/" + m["token"].(string), m["id"].(string)
}

// add pastes an address in the Import view of the node and returns the remote disk.
func (n *fnode) add(addr string) map[string]any {
	n.t.Helper()
	rec := n.do("POST", "/api/remote-disks", `{"url":`+jsonStr(addr)+`}`)
	n.status(rec, 201)
	return n.json(rec)
}

func jsonStr(s string) string { b, _ := json.Marshal(s); return string(b) }

// entries lists a folder of a remote disk by path.
func (n *fnode) entries(diskID, p string, want int) map[string]map[string]any {
	n.t.Helper()
	rec := n.do("GET", "/api/remote-disks/"+diskID+"/list?path="+url.QueryEscape(p), "")
	n.status(rec, want)
	out := map[string]map[string]any{}
	if want != 200 {
		return out
	}
	for _, e := range n.json(rec)["entries"].([]any) {
		m := e.(map[string]any)
		out[m["name"].(string)] = m
	}
	return out
}

func (n *fnode) notifications() []map[string]any {
	n.t.Helper()
	rec := n.do("GET", "/api/notifications", "")
	n.status(rec, 200)
	var out []map[string]any
	for _, it := range n.json(rec)["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func hasCode(ns []map[string]any, code string) int {
	c := 0
	for _, n := range ns {
		if n["code"] == code {
			c++
		}
	}
	return c
}

// signed sends a request to the node, signed as the instance `from` (which may or may not be pinned there).
func (n *fnode) signed(from *fnode, method, target string, body []byte, edit func(*nethttp.Request)) (*nethttp.Response, []byte) {
	n.t.Helper()
	priv, _, err := from.core.Store.Identity(context.Background())
	if err != nil {
		n.t.Fatal(err)
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := nethttp.NewRequest(method, n.srv.URL+target, rd)
	if err != nil {
		n.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	sg := federation.Signer{ID: from.id, Priv: priv, Now: from.clk.Now}
	if err := sg.Sign(req, n.id, body); err != nil {
		n.t.Fatal(err)
	}
	if edit != nil {
		edit(req)
	}
	resp, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		n.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func (n *fnode) grantID(diskID string) string {
	n.t.Helper()
	d, err := n.core.Federation.GetRemote(context.Background(), diskID)
	if err != nil {
		n.t.Fatal(err)
	}
	return d.GrantID
}

func TestFederationDiscoveryClaimAndRead(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", map[string]string{"x.txt": "x"})
	carol := newFedNode(t, clk, "carols", map[string]string{"c.txt": "c"})

	// Discovery: unsigned document with the protocol, the instance id and the public key.
	resp, err := nethttp.Get(alice.srv.URL + "/.well-known/edrive")
	if err != nil {
		t.Fatal(err)
	}
	var wk federation.WellKnown
	if err := json.NewDecoder(resp.Body).Decode(&wk); err != nil || resp.StatusCode != 200 {
		t.Fatalf("well-known: %v %d", err, resp.StatusCode)
	}
	resp.Body.Close()
	if wk.Protocol != federation.ProtocolVersion || wk.InstanceID != alice.id || len(wk.PublicKey) < 40 {
		t.Fatalf("well-known = %+v", wk)
	}

	// Claim: the link is consumed.
	addr, linkID := alice.share("docs", "viewer")
	disk := bob.add(addr)
	if disk["role"] != "viewer" || disk["name"] != "docs" || disk["state"] != "active" {
		t.Fatalf("disk = %v", disk)
	}
	if got := alice.json(alice.do("GET", "/api/links/"+linkID, ""))["status"]; got != "consumed" {
		t.Fatalf("link status = %v, want consumed", got)
	}
	if n := hasCode(alice.notifications(), "federation.claimed"); n != 1 {
		t.Fatalf("claimed notifications = %d", n)
	}
	// ... no longer usable in a browser, nor by another instance.
	token := addr[strings.LastIndex(addr, "/")+1:]
	if rec := alice.do("GET", "/p/"+token, ""); rec.Code != 404 {
		t.Fatalf("browser access to a consumed link = %d", rec.Code)
	}
	rec := carol.do("POST", "/api/remote-disks", `{"url":`+jsonStr(addr)+`}`)
	carol.status(rec, 404)
	if rec := carol.do("GET", "/api/remote-disks", ""); len(carol.json(rec)["items"].([]any)) != 0 {
		t.Fatalf("carol got a disk")
	}
	// The same instance retrying gets the same disk back (a lost answer).
	if again := bob.add(addr); again["id"] != disk["id"] {
		t.Fatalf("retry created another disk: %v", again)
	}

	// Browse and read.
	id := disk["id"].(string)
	top := bob.entries(id, "", 200)
	if top["report.txt"] == nil || top["sub"] == nil || top["secret.txt"] != nil || len(top) != 2 {
		t.Fatalf("top = %v", top)
	}
	if sub := bob.entries(id, "sub", 200); sub["deep.txt"] == nil {
		t.Fatalf("sub = %v", sub)
	}
	rec = bob.do("GET", "/api/remote-disks/"+id+"/content?path=report.txt", "")
	bob.status(rec, 200)
	if rec.Body.String() != "quarterly report" {
		t.Fatalf("content = %q", rec.Body.String())
	}
	rec = bob.do("GET", "/api/remote-disks/"+id+"/content?path=report.txt", "", "Range", "bytes=0-3")
	bob.status(rec, 206)
	if rec.Body.String() != "quar" || !strings.HasPrefix(rec.Header().Get("Content-Range"), "bytes 0-3/16") {
		t.Fatalf("range = %q %v", rec.Body.String(), rec.Header())
	}
	rec = bob.do("GET", "/api/remote-disks/"+id+"/content?path=sub/deep.txt", "", "Range", "bytes=5-")
	bob.status(rec, 206)
	if rec.Body.String() != "content" {
		t.Fatalf("open range = %q", rec.Body.String())
	}

	// Nothing outside the shared folder can be reached.
	for _, p := range []string{"../secret.txt", "sub/../../secret.txt", "..", "/../private/pw.txt", `sub\..\..\secret.txt`, "%2e%2e/secret.txt"} {
		for _, route := range []string{"list", "content"} {
			rec := bob.do("GET", "/api/remote-disks/"+id+"/"+route+"?path="+url.QueryEscape(p), "")
			if rec.Code != 404 {
				t.Errorf("%s of %q = %d, want 404 (%s)", route, p, rec.Code, rec.Body.String())
			}
		}
	}
	// The same through the protocol itself, bypassing the client of the recipient.
	g := bob.grantID(id)
	for _, p := range []string{"../secret.txt", "sub/../../secret.txt", "..", ".vault"} {
		resp, _ := alice.signed(bob, "GET", "/fed/v1/grants/"+g+"/content?path="+url.QueryEscape(p), nil, nil)
		if resp.StatusCode != 404 {
			t.Errorf("fed content %q = %d, want 404", p, resp.StatusCode)
		}
	}
}

func TestFederationSignatures(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	carol := newFedNode(t, clk, "carols", nil)
	addr, _ := alice.share("docs", "viewer")
	disk := bob.add(addr)
	g := bob.grantID(disk["id"].(string))
	list := "/fed/v1/grants/" + g + "/list?path="

	if resp, _ := alice.signed(bob, "GET", list, nil, nil); resp.StatusCode != 200 {
		t.Fatalf("valid signature = %d", resp.StatusCode)
	}
	// No signature at all.
	resp, err := nethttp.Get(alice.srv.URL + list)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("unsigned = %d", resp.StatusCode)
	}
	// A signed request modified in transit (another path) does not verify.
	if resp, _ := alice.signed(bob, "GET", list, nil, func(r *nethttp.Request) { r.URL.RawQuery = "path=sub" }); resp.StatusCode != 401 {
		t.Errorf("tampered query = %d", resp.StatusCode)
	}
	// Replay: the very same signed request twice.
	var captured nethttp.Header
	if resp, _ := alice.signed(bob, "GET", list, nil, func(r *nethttp.Request) { captured = r.Header.Clone() }); resp.StatusCode != 200 {
		t.Fatalf("first = %d", resp.StatusCode)
	}
	if resp, _ := alice.signed(bob, "GET", list, nil, func(r *nethttp.Request) { r.Header = captured }); resp.StatusCode != 401 {
		t.Errorf("replay = %d", resp.StatusCode)
	}
	// A stale signature (outside the time window) is refused.
	old := bob.clk.Now()
	priv, _, _ := bob.core.Store.Identity(context.Background())
	req, _ := nethttp.NewRequest("GET", alice.srv.URL+list, nil)
	_ = federation.Signer{ID: bob.id, Priv: priv, Now: func() time.Time { return old.Add(-time.Hour) }}.Sign(req, alice.id, nil)
	if resp, err := nethttp.DefaultClient.Do(req); err != nil || resp.StatusCode != 401 {
		t.Errorf("stale = %v %v", resp, err)
	}
	// Wrong audience: a request meant for another instance.
	if resp, _ := alice.signed(bob, "GET", list, nil, func(r *nethttp.Request) {
		priv, _, _ := bob.core.Store.Identity(context.Background())
		r.Header = nethttp.Header{}
		_ = federation.Signer{ID: bob.id, Priv: priv, Now: bob.clk.Now}.Sign(r, carol.id, nil)
	}); resp.StatusCode != 401 {
		t.Errorf("wrong audience = %d", resp.StatusCode)
	}
	// An instance that never claimed anything is not pinned: its key is unknown.
	if resp, _ := alice.signed(carol, "GET", list, nil, nil); resp.StatusCode != 401 {
		t.Errorf("unpinned instance = %d", resp.StatusCode)
	}
	// A pinned instance cannot use the grant of another one (403, like an ended grant).
	addr2, _ := alice.share("docs/sub", "viewer")
	d2 := carol.add(addr2)
	g2 := carol.grantID(d2["id"].(string))
	if resp, _ := alice.signed(bob, "GET", "/fed/v1/grants/"+g2+"/list", nil, nil); resp.StatusCode != 403 {
		t.Errorf("another peer's grant = %d", resp.StatusCode)
	}
	// Key pinning: an instance cannot claim with an id that is pinned to another key.
	body, _ := json.Marshal(federation.ClaimRequest{
		Token: strings.Repeat("a", 32), InstanceID: bob.id, InstanceURL: "http://evil.example", PublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	})
	// Signed with carol's key but announcing bob's id and another key: the signature cannot match both.
	if resp, _ := alice.signed(carol, "POST", "/fed/v1/claim", body, nil); resp.StatusCode != 401 {
		t.Errorf("claim with a foreign key = %d", resp.StatusCode)
	}
}

func TestFederationEditor(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	addr, _ := alice.share("docs", "editor")
	disk := bob.add(addr)
	id := disk["id"].(string)
	if disk["role"] != "editor" {
		t.Fatalf("role = %v", disk["role"])
	}

	// The changes cursor starts now and sees what happens in the shared subtree only.
	rec := bob.do("GET", "/api/remote-disks/"+id+"/changes", "")
	bob.status(rec, 200)
	cursor := bob.json(rec)["cursor"].(string)

	// mkdir, upload.
	rec = bob.do("POST", "/api/remote-disks/"+id+"/mkdir", `{"parent":"","name":"new"}`)
	bob.status(rec, 201)
	rec = bob.do("PUT", "/api/remote-disks/"+id+"/upload?path=new&name=hello.txt", "hello from bob")
	bob.status(rec, 201)
	if got, err := os.ReadFile(filepath.Join(alice.root, "docs", "new", "hello.txt")); err != nil || string(got) != "hello from bob" {
		t.Fatalf("uploaded file on alice: %q %v", got, err)
	}
	if bob.entries(id, "new", 200)["hello.txt"] == nil {
		t.Fatalf("uploaded file not listed")
	}
	// A taken name is never overwritten: the upload gets a suffix.
	rec = bob.do("PUT", "/api/remote-disks/"+id+"/upload?path=new&name=hello.txt", "second")
	bob.status(rec, 201)
	if got, _ := os.ReadFile(filepath.Join(alice.root, "docs", "new", "hello.txt")); string(got) != "hello from bob" {
		t.Fatalf("an upload overwrote a file: %q", got)
	}
	// An upload cannot leave the shared folder.
	for _, p := range []string{"../private", "new/../../private", ".."} {
		rec = bob.do("PUT", "/api/remote-disks/"+id+"/upload?path="+url.QueryEscape(p)+"&name=evil.txt", "evil")
		if rec.Code == 201 {
			t.Errorf("upload into %q succeeded", p)
		}
	}
	if _, err := os.Stat(filepath.Join(alice.root, "private", "evil.txt")); err == nil {
		t.Fatal("a file escaped the share")
	}
	rec = bob.do("POST", "/api/remote-disks/"+id+"/mkdir", `{"parent":"../private","name":"evil"}`)
	if rec.Code == 201 {
		t.Fatal("mkdir escaped the share")
	}

	// The changes feed reports them.
	rec = bob.do("GET", "/api/remote-disks/"+id+"/changes?since="+cursor, "")
	bob.status(rec, 200)
	ch := bob.json(rec)
	paths := map[string]bool{}
	for _, c := range ch["changes"].([]any) {
		paths[c.(map[string]any)["path"].(string)] = true
	}
	if !paths["new"] || !paths["new/hello.txt"] || paths["../private/evil.txt"] {
		t.Fatalf("changes = %v", paths)
	}
	// A change outside the shared folder is not visible.
	writeFile(t, alice.root, "secret2.txt", "x")
	mustScan(t, alice.core, alice.space.ID, domain.ScanRequest{Recursive: true})
	rec = bob.do("GET", "/api/remote-disks/"+id+"/changes?since="+ch["cursor"].(string), "")
	if strings.Contains(rec.Body.String(), "secret2") {
		t.Fatalf("a change outside the share leaked: %s", rec.Body.String())
	}
	// A rename inside the share, made by Alice's owner, shows as a move.
	if err := os.Rename(filepath.Join(alice.root, "docs", "report.txt"), filepath.Join(alice.root, "docs", "report2.txt")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, alice.core, alice.space.ID, domain.ScanRequest{Recursive: true})
	rec = bob.do("GET", "/api/remote-disks/"+id+"/changes?since="+ch["cursor"].(string), "")
	if !strings.Contains(rec.Body.String(), `"report2.txt"`) {
		t.Fatalf("rename not in the changes: %s", rec.Body.String())
	}
	// The long poll answers when a change happens.
	cur := bob.json(rec)["cursor"].(string)
	done := make(chan string, 1)
	go func() {
		resp, err := bob.core.Federation.RemoteChanges(context.Background(), mustDisk(t, bob, id), cur, 10*time.Second)
		if err != nil || len(resp.Changes) == 0 {
			done <- fmt.Sprintf("long poll: %v %+v", err, resp)
			return
		}
		done <- ""
	}()
	time.Sleep(700 * time.Millisecond)
	writeFile(t, alice.root, "docs/late.txt", "late")
	mustScan(t, alice.core, alice.space.ID, domain.ScanRequest{Recursive: true})
	select {
	case msg := <-done:
		if msg != "" {
			t.Fatal(msg)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("the long poll did not return")
	}

	// Rename with the listed version; a stale version is a conflict.
	top := bob.entries(id, "", 200)
	v := top["report2.txt"]["version"].(string)
	rec = bob.do("POST", "/api/remote-disks/"+id+"/rename", `{"path":"report2.txt","name":"renamed.txt","version":"`+v+`"}`)
	bob.status(rec, 200)
	if _, err := os.Stat(filepath.Join(alice.root, "docs", "renamed.txt")); err != nil {
		t.Fatalf("renamed file: %v", err)
	}
	rec = bob.do("POST", "/api/remote-disks/"+id+"/rename", `{"path":"renamed.txt","name":"again.txt","version":"`+v+`"}`)
	if rec.Code != 409 {
		t.Fatalf("stale rename = %d %s", rec.Code, rec.Body.String())
	}
	// Alice edits the file meanwhile: Bob's delete with the old version conflicts, nothing is lost.
	top = bob.entries(id, "", 200)
	stale := top["renamed.txt"]["version"].(string)
	writeFile(t, alice.root, "docs/renamed.txt", "edited by alice, longer")
	bump(t, alice.root, "docs/renamed.txt")
	mustScan(t, alice.core, alice.space.ID, domain.ScanRequest{Recursive: true})
	rec = bob.do("DELETE", "/api/remote-disks/"+id+"/nodes?path=renamed.txt&version="+stale, "")
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "version_conflict") {
		t.Fatalf("stale delete = %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(alice.root, "docs", "renamed.txt")); err != nil {
		t.Fatalf("a conflicting delete removed the file: %v", err)
	}
	// Without a version, nothing is deleted either.
	if resp, _ := alice.signed(bob, "DELETE", "/fed/v1/grants/"+bob.grantID(id)+"/nodes?path=renamed.txt", nil, nil); resp.StatusCode != 400 {
		t.Fatalf("delete without If-Match = %d", resp.StatusCode)
	}
	// With the current version it goes to Alice's trash.
	fresh := bob.entries(id, "", 200)["renamed.txt"]["version"].(string)
	rec = bob.do("DELETE", "/api/remote-disks/"+id+"/nodes?path=renamed.txt&version="+fresh, "")
	bob.status(rec, 204)
	if _, err := os.Stat(filepath.Join(alice.root, "docs", "renamed.txt")); err == nil {
		t.Fatal("the file is still in the space")
	}
	items, err := alice.core.Spaces.ListTrash(context.Background(), alice.space.ID)
	if err != nil || len(items) != 1 || items[0].Name != "renamed.txt" {
		t.Fatalf("alice's trash = %+v %v", items, err)
	}
	// The shared item itself cannot be deleted nor renamed.
	if rec := bob.do("DELETE", "/api/remote-disks/"+id+"/nodes?path=&version=x", ""); rec.Code == 204 {
		t.Fatal("deleted the shared folder")
	}
	// The author is recorded.
	rec = alice.do("GET", "/api/audit?action=fed.upload", "")
	alice.status(rec, 200)
	if items := alice.json(rec)["items"].([]any); len(items) == 0 || !strings.HasPrefix(items[0].(map[string]any)["actor"].(string), "peer:") {
		t.Fatalf("upload audit = %s", rec.Body.String())
	}
}

func mustDisk(t *testing.T, n *fnode, id string) domain.RemoteDisk {
	t.Helper()
	d, err := n.core.Federation.GetRemote(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestFederationViewerCannotWrite(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	addr, _ := alice.share("docs", "viewer")
	id := bob.add(addr)["id"].(string)
	g := bob.grantID(id)

	// The recipient refuses at once...
	if rec := bob.do("POST", "/api/remote-disks/"+id+"/mkdir", `{"parent":"","name":"x"}`); rec.Code == 201 {
		t.Fatalf("mkdir on a read-only share = %d", rec.Code)
	}
	// ... and the issuer refuses on its own, whatever the recipient does.
	ver := bob.entries(id, "", 200)["report.txt"]["version"].(string)
	body := []byte(`{"parent":"","name":"x"}`)
	if resp, _ := alice.signed(bob, "POST", "/fed/v1/grants/"+g+"/mkdir", body, nil); resp.StatusCode != 403 {
		t.Errorf("viewer mkdir = %d", resp.StatusCode)
	}
	body = []byte(`{"path":"report.txt","name":"y.txt"}`)
	if resp, _ := alice.signed(bob, "POST", "/fed/v1/grants/"+g+"/rename", body, func(r *nethttp.Request) { r.Header.Set("If-Match", ver) }); resp.StatusCode != 403 {
		t.Errorf("viewer rename = %d", resp.StatusCode)
	}
	if resp, _ := alice.signed(bob, "DELETE", "/fed/v1/grants/"+g+"/nodes?path=report.txt", nil, func(r *nethttp.Request) { r.Header.Set("If-Match", ver) }); resp.StatusCode != 403 {
		t.Errorf("viewer delete = %d", resp.StatusCode)
	}
	if resp, _ := alice.signed(bob, "POST", "/fed/v1/grants/"+g+"/uploads/", nil, func(r *nethttp.Request) {
		r.Header.Set("Tus-Resumable", "1.0.0")
		r.Header.Set("Upload-Length", "3")
	}); resp.StatusCode != 403 {
		t.Errorf("viewer upload = %d", resp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(alice.root, "docs", "report.txt")); err != nil {
		t.Fatal("the file changed")
	}
}

func TestFederationRevokeAndRelease(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)

	// Revoked by Alice: every call is a 403, Bob sees "no longer available" and keeps the entry.
	addr, _ := alice.share("docs", "viewer")
	id := bob.add(addr)["id"].(string)
	g := bob.grantID(id)
	rec := alice.do("GET", "/api/peer-grants", "")
	alice.status(rec, 200)
	items := alice.json(rec)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["state"] != "active" || items[0].(map[string]any)["role"] != "viewer" {
		t.Fatalf("grants = %s", rec.Body.String())
	}
	grantRow := items[0].(map[string]any)["id"].(string)
	alice.status(alice.do("POST", "/api/peer-grants/"+grantRow+"/revoke", ""), 204)
	for _, route := range []string{"list", "content?path=report.txt", "changes", "thumb?path=report.txt"} {
		if resp, _ := alice.signed(bob, "GET", "/fed/v1/grants/"+g+"/"+route, nil, nil); resp.StatusCode != 403 {
			t.Errorf("revoked %s = %d", route, resp.StatusCode)
		}
	}
	if rec := bob.do("GET", "/api/remote-disks/"+id+"/list", ""); rec.Code != 410 {
		t.Fatalf("revoked list on bob = %d %s", rec.Code, rec.Body.String())
	}
	if rec := bob.do("GET", "/api/remote-disks", ""); bob.json(rec)["items"].([]any)[0].(map[string]any)["state"] != "gone" {
		t.Fatalf("disk after revoke = %s", rec.Body.String())
	}
	// Removing a gone disk is local only and not queued.
	rec = bob.do("DELETE", "/api/remote-disks/"+id, "")
	bob.status(rec, 200)
	if m := bob.json(rec); m["released"] != false || m["queued"] != false {
		t.Fatalf("removal of a gone disk = %v", m)
	}
	// The ended grant can be removed from the history.
	alice.status(alice.do("DELETE", "/api/peer-grants/"+grantRow, ""), 204)

	// Released by Bob: the grant is kept as "released" with a notification, and cannot be revived.
	addr, _ = alice.share("docs/sub", "viewer")
	id2 := bob.add(addr)["id"].(string)
	g2 := bob.grantID(id2)
	rec = bob.do("DELETE", "/api/remote-disks/"+id2, "")
	bob.status(rec, 200)
	if m := bob.json(rec); m["released"] != true {
		t.Fatalf("release = %v", m)
	}
	rec = alice.do("GET", "/api/peer-grants", "")
	it := alice.json(rec)["items"].([]any)[0].(map[string]any)
	if it["state"] != "released" || it["ended_at"] == nil {
		t.Fatalf("released grant = %v", it)
	}
	if n := hasCode(alice.notifications(), "federation.released"); n != 1 {
		t.Fatalf("released notifications = %d", n)
	}
	if resp, _ := alice.signed(bob, "GET", "/fed/v1/grants/"+g2+"/list", nil, nil); resp.StatusCode != 403 {
		t.Errorf("released grant = %d", resp.StatusCode)
	}
	if rec := bob.do("GET", "/api/remote-disks", ""); len(bob.json(rec)["items"].([]any)) != 0 {
		t.Fatalf("disks left: %s", rec.Body.String())
	}
	// Releasing again changes nothing (idempotent) and does not notify twice.
	if resp, _ := alice.signed(bob, "DELETE", "/fed/v1/grants/"+g2, nil, nil); resp.StatusCode != 204 {
		t.Errorf("second release = %d", resp.StatusCode)
	}
	if n := hasCode(alice.notifications(), "federation.released"); n != 1 {
		t.Fatalf("released notifications after a second release = %d", n)
	}
	// Revoking the consumed link itself also ends its grant.
	addr, linkID := alice.share("docs", "viewer")
	id3 := bob.add(addr)["id"].(string)
	alice.status(alice.do("DELETE", "/api/links/"+linkID, ""), 204)
	if rec := bob.do("GET", "/api/remote-disks/"+id3+"/list", ""); rec.Code != 410 {
		t.Fatalf("list after the link was revoked = %d", rec.Code)
	}
}

func TestFederationInactivity(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	addr, _ := alice.share("docs", "viewer")
	id := bob.add(addr)["id"].(string)
	ctx := context.Background()
	inactive := func() int { // the session of the owner expires with the fake clock: read through the services
		items, _, err := alice.core.Notify.List(ctx, 0, 50)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, it := range items {
			if it.Code == "federation.inactive" {
				n++
			}
		}
		return n
	}
	state := func() string {
		gs, err := alice.core.Federation.ListGrants(ctx)
		if err != nil || len(gs) != 1 {
			t.Fatalf("grants = %v %v", gs, err)
		}
		return gs[0].State
	}

	if err := alice.core.Federation.CheckGrants(ctx); err != nil {
		t.Fatal(err)
	}
	if inactive() != 0 || state() != "active" {
		t.Fatalf("early mark")
	}
	clk.Advance(31 * 24 * time.Hour)
	for i := 0; i < 2; i++ { // the notification is sent once
		if err := alice.core.Federation.CheckGrants(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := inactive(); n != 1 {
		t.Fatalf("inactive notifications = %d", n)
	}
	if st := state(); st != "inactive" {
		t.Fatalf("state = %v", st)
	}
	// Still usable: inactive is not revoked. A request clears the mark.
	if _, err := bob.core.Federation.RemoteList(ctx, mustDisk(t, bob, id), ""); err != nil {
		t.Fatal(err)
	}
	if st := state(); st != "active" {
		t.Fatalf("state after use = %v", st)
	}
}
func TestFederationCopy(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", map[string]string{"existing/report.txt": "quarterly report"})
	addr, _ := alice.share("docs", "viewer")
	id := bob.add(addr)["id"].(string)

	wait := func(jobID string) map[string]any {
		t.Helper()
		for i := 0; i < 100; i++ {
			rec := bob.do("GET", "/api/remote-copies/"+jobID, "")
			bob.status(rec, 200)
			j := bob.json(rec)
			if j["state"] != "running" {
				return j
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("copy did not finish")
		return nil
	}
	rec := bob.do("POST", "/api/remote-disks/"+id+"/copy", `{"paths":[""],"space_id":"`+bob.space.ID+`","dest_path":"incoming"}`)
	bob.status(rec, 202)
	j := wait(bob.json(rec)["id"].(string))
	if j["state"] != "done" {
		t.Fatalf("job = %v", j)
	}
	// report.txt has the content Bob already holds (existing/report.txt): skipped; deep.txt is copied.
	if j["files"].(float64) != 1 || j["skipped"].(float64) != 1 {
		t.Fatalf("counts = %v", j)
	}
	if got, err := os.ReadFile(filepath.Join(bob.root, "incoming", "docs", "sub", "deep.txt")); err != nil || string(got) != "deep content" {
		t.Fatalf("copied file: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(bob.root, "incoming", "docs", "report.txt")); err == nil {
		t.Fatal("a file Bob already had was copied again")
	}
	// A second run copies nothing.
	rec = bob.do("POST", "/api/remote-disks/"+id+"/copy", `{"paths":["sub"],"space_id":"`+bob.space.ID+`","dest_path":"incoming"}`)
	bob.status(rec, 202)
	if j := wait(bob.json(rec)["id"].(string)); j["files"].(float64) != 0 || j["skipped"].(float64) != 1 {
		t.Fatalf("second copy = %v", j)
	}
	// The copy survives the revocation and the removal of the share.
	alice.status(alice.do("DELETE", "/api/links/"+alice.json(alice.do("GET", "/api/links", ""))["items"].([]any)[0].(map[string]any)["id"].(string), ""), 204)
	bob.status(bob.do("DELETE", "/api/remote-disks/"+id, ""), 200)
	if _, err := os.Stat(filepath.Join(bob.root, "incoming", "docs", "sub", "deep.txt")); err != nil {
		t.Fatalf("the copy was touched: %v", err)
	}
}

// restart closes the core of the node and opens a new one on the same databases (the HTTP server is not reopened).
func (n *fnode) restart(t *testing.T) *Core {
	t.Helper()
	if err := n.core.Close(); err != nil {
		t.Fatal(err)
	}
	n.core = n.env.openWith(t, WithClock(n.clk.Now), WithAuthClock(n.clk.Now), WithAuthParams(cheapParams))
	return n.core
}

// A signed request already verified is refused after the issuer restarted: the replay cache is persistent.
func TestFederationReplayRefusedAfterRestart(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	addr, _ := alice.share("docs", "viewer")
	disk := bob.add(addr)
	list := "/fed/v1/grants/" + bob.grantID(disk["id"].(string)) + "/list?path="
	ctx := context.Background()

	sign := func() *nethttp.Request {
		priv, _, err := bob.core.Store.Identity(ctx)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := nethttp.NewRequest("GET", alice.srv.URL+list, nil)
		if err := (federation.Signer{ID: bob.id, Priv: priv, Now: clk.Now}).Sign(req, alice.id, nil); err != nil {
			t.Fatal(err)
		}
		return req
	}
	req := sign()
	if id, err := alice.core.Federation.VerifyRequest(ctx, req, nil); err != nil || id != bob.id {
		t.Fatalf("first verification: %q %v", id, err)
	}
	if _, err := alice.core.Federation.VerifyRequest(ctx, req, nil); !errors.Is(err, federation.ErrBadSignature) {
		t.Fatalf("replay before the restart: %v", err)
	}

	core := alice.restart(t)
	if _, err := core.Federation.VerifyRequest(ctx, req, nil); !errors.Is(err, federation.ErrBadSignature) {
		t.Fatalf("replay after the restart: %v", err)
	}
	if _, err := core.Federation.VerifyRequest(ctx, sign(), nil); err != nil {
		t.Fatalf("a fresh request after the restart: %v", err)
	}
	// The nonce is dropped once its window is over.
	clk.t = clk.t.Add(federation.MaxSkew + 2*time.Minute)
	if n, err := core.Store.PruneNonces(ctx, clk.Now()); err != nil || n < 2 { // at least the two verified above (adding the disk signed a claim too)
		t.Fatalf("pruned nonces = %d %v", n, err)
	}
	if n, err := core.Store.PruneNonces(ctx, clk.Now()); err != nil || n != 0 {
		t.Fatalf("pruned twice = %d %v", n, err)
	}
}

// Copies left running by a restart are resumed (files already copied are skipped); the ones that cannot be resumed
// fail with an explicit error; old finished ones are forgotten.
func TestFederationCopyJobsSurviveRestart(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	addr, _ := alice.share("docs", "viewer")
	diskID := bob.add(addr)["id"].(string)
	ctx := context.Background()

	job := func(id, disk, state string, finished *time.Time) domain.CopyJob {
		return domain.CopyJob{ID: id, DiskID: disk, Paths: []string{""}, SpaceID: bob.space.ID, DestPath: "incoming", State: state,
			Started: clk.Now().UTC(), Updated: clk.Now().UTC(), Finished: finished}
	}
	old := clk.Now().UTC().Add(-31 * 24 * time.Hour)
	recent := clk.Now().UTC().Add(-time.Hour)
	for _, j := range []domain.CopyJob{
		job("interrupted", diskID, domain.CopyRunning, nil), // a crash left it running
		job("orphan", "no-such-disk", domain.CopyRunning, nil),
		job("old", diskID, domain.CopyDone, &old),
		job("recent", diskID, domain.CopyDone, &recent),
	} {
		if err := bob.core.Store.CreateCopyJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}

	core := bob.restart(t)
	if err := core.Federation.ResumeCopies(ctx); err != nil {
		t.Fatal(err)
	}
	var got federation.CopyJob
	for i := 0; i < 200; i++ {
		var err error
		if got, err = core.Federation.CopyJobByID(ctx, "interrupted"); err != nil {
			t.Fatal(err)
		}
		if got.State != federation.CopyRunning {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got.State != federation.CopyDone || got.Files != 2 {
		t.Fatalf("resumed job = %+v", got)
	}
	if b, err := os.ReadFile(filepath.Join(bob.root, "incoming", "docs", "sub", "deep.txt")); err != nil || string(b) != "deep content" {
		t.Fatalf("resumed copy did not write the files: %q %v", b, err)
	}
	orphan, err := core.Federation.CopyJobByID(ctx, "orphan")
	if err != nil || orphan.State != federation.CopyFailed || !strings.Contains(orphan.Error, "interrupted by a restart") {
		t.Fatalf("orphan job = %+v %v", orphan, err)
	}

	// Pruning keeps the recent finished job and drops the old one.
	if err := core.Federation.PruneCopies(ctx); err != nil {
		t.Fatal(err)
	}
	jobs, err := core.Federation.CopyJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, j := range jobs {
		ids[j.ID] = true
	}
	if ids["old"] || !ids["recent"] || !ids["interrupted"] || !ids["orphan"] {
		t.Fatalf("jobs after the purge: %v", ids)
	}
	// The job is served by the API after a restart too.
	if _, err := core.Federation.CopyJobByID(ctx, "old"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("pruned job: %v", err)
	}
	// Canceling a job that no process runs ends it.
	if err := core.Store.CreateCopyJob(ctx, job("stale", diskID, domain.CopyRunning, nil)); err != nil {
		t.Fatal(err)
	}
	if err := core.Federation.CancelCopy(ctx, "stale"); err != nil {
		t.Fatal(err)
	}
	if j, _ := core.Federation.CopyJobByID(ctx, "stale"); j.State != federation.CopyCanceled {
		t.Fatalf("canceled stale job = %+v", j)
	}
}

func TestFederationUnreachableIssuerOutbox(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	bob := newFedNode(t, clk, "mine", nil)
	addr, _ := alice.share("docs", "viewer")
	id := bob.add(addr)["id"].(string)
	ctx := context.Background()

	// Alice goes away: browsing fails clearly (502), writes are not queued, the disk stays.
	listener := alice.srv.Listener.Addr().String()
	alice.srv.Close()
	if rec := bob.do("GET", "/api/remote-disks/"+id+"/list", ""); rec.Code != 502 || !strings.Contains(rec.Body.String(), "remote_unavailable") {
		t.Fatalf("list while down = %d %s", rec.Code, rec.Body.String())
	}
	// Removal is immediate and the release is queued.
	rec := bob.do("DELETE", "/api/remote-disks/"+id, "")
	bob.status(rec, 200)
	if m := bob.json(rec); m["queued"] != true || m["released"] != false {
		t.Fatalf("removal = %v", m)
	}
	if items, _ := bob.core.Store.DueOutbox(ctx, clk.Now().Add(100*24*time.Hour), 10); len(items) != 1 {
		t.Fatalf("outbox = %v", items)
	}
	// While Alice is down the retry is rescheduled with a longer delay.
	clk.Advance(time.Hour)
	if err := bob.core.Federation.RunOutbox(ctx); err != nil {
		t.Fatal(err)
	}
	if items, _ := bob.core.Store.DueOutbox(ctx, clk.Now(), 10); len(items) != 0 {
		t.Fatalf("not rescheduled: %v", items)
	}
	// Alice comes back: the next retry delivers it.
	ln, err := net.Listen("tcp", listener)
	if err != nil {
		t.Skipf("cannot reuse the port: %v", err)
	}
	srv := httptest.NewUnstartedServer(alice.h)
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	clk.Advance(48 * time.Hour)
	if err := bob.core.Federation.RunOutbox(ctx); err != nil {
		t.Fatal(err)
	}
	if items, _ := bob.core.Store.DueOutbox(ctx, clk.Now().Add(1000*time.Hour), 10); len(items) != 0 {
		t.Fatalf("not delivered: %v", items)
	}
	rec = alice.do("GET", "/api/peer-grants", "")
	if it := alice.json(rec)["items"].([]any)[0].(map[string]any); it["state"] != "released" {
		t.Fatalf("grant after the retry = %v", it)
	}
}

func TestFederationLinkOptions(t *testing.T) {
	clk := newClock()
	alice := newFedNode(t, clk, "share", aliceFiles)
	node := mustNode(t, alice.core, alice.space.ID, "docs").UUID
	exp := clk.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	mk := func(extra string) *httptest.ResponseRecorder {
		return alice.do("POST", "/api/links", `{"space_id":"`+alice.space.ID+`","node_id":"`+node+`","expires_at":"`+exp+`"`+extra+`}`)
	}
	// A password and federation do not go together; the role is validated.
	alice.status(mk(`,"allow_federation":true,"password":"correct horse"`), 400)
	alice.status(mk(`,"allow_federation":true,"role":"owner"`), 400)
	rec := mk(`,"allow_federation":true,"role":"editor"`)
	alice.status(rec, 201)
	m := alice.json(rec)
	if m["allow_federation"] != true || m["role"] != "editor" {
		t.Fatalf("link = %v", m)
	}
	rec = alice.do("PATCH", "/api/links/"+m["id"].(string), `{"role":"viewer"}`)
	alice.status(rec, 200)
	if alice.json(rec)["role"] != "viewer" {
		t.Fatalf("patched = %s", rec.Body.String())
	}
	// A link that is not open to federation cannot be claimed.
	plain := alice.json(mk(``))
	if plain["allow_federation"] != false || plain["role"] != "viewer" {
		t.Fatalf("plain link = %v", plain)
	}
	bob := newFedNode(t, clk, "mine", nil)
	rec = bob.do("POST", "/api/remote-disks", `{"url":`+jsonStr(alice.srv.URL+"/p/"+plain["token"].(string))+`}`)
	bob.status(rec, 404)
	// Garbage addresses are rejected before anything is contacted.
	for _, u := range []string{"not a url", "https://example.com/nothing", "ftp://x/p/" + strings.Repeat("a", 32)} {
		if rec := bob.do("POST", "/api/remote-disks", `{"url":`+jsonStr(u)+`}`); rec.Code != 400 {
			t.Errorf("%q = %d", u, rec.Code)
		}
	}
	// Your own address is refused.
	own := bob.srv.URL + "/p/" + strings.Repeat("a", 32)
	if rec := bob.do("POST", "/api/remote-disks", `{"url":`+jsonStr(own)+`}`); rec.Code != 400 {
		t.Errorf("own link = %d %s", rec.Code, rec.Body.String())
	}
}
