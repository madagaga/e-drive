package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
)

// ---- helpers ---------------------------------------------------------------

func (e env) openWith(t testing.TB, opts ...Option) *Core {
	t.Helper()
	core, err := Open(context.Background(), e.cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), opts...)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := core.Jobs.Start(context.Background()); err != nil {
		t.Fatalf("start jobs: %v", err)
	}
	t.Cleanup(func() { core.Close() })
	return core
}

// nodeAt returns the indexed node at a slash-separated path.
func nodeAt(t testing.TB, core *Core, spaceID, p string) (domain.Node, bool) {
	t.Helper()
	dir, name := path.Split(strings.Trim(p, "/"))
	nodes, err := core.Spaces.ListNodes(context.Background(), spaceID, dir)
	if err != nil {
		t.Fatalf("ListNodes(%q): %v", dir, err)
	}
	for _, n := range nodes {
		if n.Name == name {
			return n, true
		}
	}
	return domain.Node{}, false
}

func mustNode(t testing.TB, core *Core, spaceID, p string) domain.Node {
	t.Helper()
	n, ok := nodeAt(t, core, spaceID, p)
	if !ok {
		t.Fatalf("%q is not indexed", p)
	}
	return n
}

func mustScan(t testing.TB, core *Core, spaceID string, req domain.ScanRequest) domain.ScanStats {
	t.Helper()
	st, err := core.Spaces.ScanPath(context.Background(), spaceID, req)
	if err != nil {
		t.Fatalf("ScanPath(%+v): %v", req, err)
	}
	return st
}

func osPath(root, rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }

func rename(t testing.TB, root, from, to string) {
	t.Helper()
	if err := os.Rename(osPath(root, from), osPath(root, to)); err != nil {
		t.Fatal(err)
	}
}

// noIDDriver hides the stable file identity: the quick hash fallback must carry
// move detection.
type noIDDriver struct{ *local.Driver }

func strip(o storage.Object) storage.Object { o.FileID = ""; return o }

func (d noIDDriver) Stat(ctx context.Context, p string) (storage.Object, error) {
	o, err := d.Driver.Stat(ctx, p)
	return strip(o), err
}

func (d noIDDriver) List(ctx context.Context, p, cursor string) ([]storage.Object, string, error) {
	objs, next, err := d.Driver.List(ctx, p, cursor)
	for i := range objs {
		objs[i] = strip(objs[i])
	}
	return objs, next, err
}

func (d noIDDriver) FileID(context.Context, string) (string, error) { return "", nil }

func (d noIDDriver) Capabilities() storage.Caps {
	c := d.Driver.Capabilities()
	c.StableIDs = false
	return c
}

func (d noIDDriver) Walk(ctx context.Context, root string, fn storage.WalkFunc) error {
	return d.Driver.Walk(ctx, root, func(o storage.Object) error { return fn(strip(o)) })
}

func noIDFactory(s domain.Space) (storage.Driver, error) {
	d, err := local.Factory(s)
	if err != nil {
		return nil, err
	}
	return noIDDriver{d.(*local.Driver)}, nil
}

// gateDriver blocks the first Walk until released, to hold a scan open.
type gateDriver struct {
	*local.Driver
	started chan struct{}
	release chan struct{}
	once    *sync.Once
}

func (d *gateDriver) Walk(ctx context.Context, root string, fn storage.WalkFunc) error {
	d.once.Do(func() {
		close(d.started)
		select {
		case <-d.release:
		case <-ctx.Done():
		}
	})
	return d.Driver.Walk(ctx, root, fn)
}

// fakeClock is a manually advanced clock.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *fakeClock { return &fakeClock{t: time.Now()} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// ---- targeted scan ---------------------------------------------------------

func TestTargetedScanRecursiveAndShallow(t *testing.T) {
	e := newEnv(t)
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})

	writeFile(t, root, "a/y.txt", "y")
	writeFile(t, root, "a/deep/z.txt", "z")
	writeFile(t, root, "top.txt", "top")

	st := mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/a"}) // direct children only
	if st.Added != 2 || st.Removed != 0 {                          // y.txt + folder deep
		t.Fatalf("shallow scan of /a: %+v", st)
	}
	if _, ok := nodeAt(t, core, sp.ID, "a/y.txt"); !ok {
		t.Fatal("a/y.txt not indexed")
	}
	if _, ok := nodeAt(t, core, sp.ID, "a/deep/z.txt"); ok {
		t.Fatal("a shallow scan must not descend")
	}
	if _, ok := nodeAt(t, core, sp.ID, "top.txt"); ok {
		t.Fatal("a scan of /a must not index the root")
	}
	if got, _ := core.Spaces.Get(context.Background(), sp.ID); got.LastScanAt == nil {
		t.Fatal("last_scan_at must be kept from the full scan")
	}

	st = mustScan(t, core, sp.ID, domain.ScanRequest{Path: "a", Recursive: true})
	if st.Added != 1 {
		t.Fatalf("recursive scan of /a: %+v", st)
	}
	if _, ok := nodeAt(t, core, sp.ID, "a/deep/z.txt"); !ok {
		t.Fatal("a/deep/z.txt not indexed by the recursive scan")
	}
	if _, ok := nodeAt(t, core, sp.ID, "top.txt"); ok {
		t.Fatal("top.txt must wait for a scan of the root")
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/", Recursive: false})
	if _, ok := nodeAt(t, core, sp.ID, "top.txt"); !ok {
		t.Fatal("top.txt not indexed by a shallow scan of the root")
	}

	// A folder that vanished is reconciled through its parent.
	for i := 0; i < 10; i++ { // enough siblings for the removal guard to apply
		writeFile(t, root, "a/p"+strconv.Itoa(i)+".txt", "p")
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Path: "a"})
	if err := os.RemoveAll(osPath(root, "a/deep")); err != nil {
		t.Fatal(err)
	}
	st = mustScan(t, core, sp.ID, domain.ScanRequest{Path: "a/deep", Recursive: true})
	if st.Missing != 1 || st.Removed != 0 {
		t.Fatalf("scan of a vanished folder: %+v", st)
	}
	if _, ok := nodeAt(t, core, sp.ID, "a/deep"); ok {
		t.Fatal("vanished folder still indexed")
	}
	if _, err := core.Spaces.ScanPath(context.Background(), sp.ID, domain.ScanRequest{Path: "never/was"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown path: %v", err)
	}
	if _, err := core.Spaces.ScanPath(context.Background(), sp.ID, domain.ScanRequest{Path: "f1.txt"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("file path: %v", err)
	}
}

// A scan of a sub-folder never deletes: it tombstones what vanished. Only a
// full scan purges, and the removal guard counts those purges.
func TestTargetedScanTombstonesAndFullScanPurges(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core) // 12 nodes
	for i := 0; i < 12; i++ {
		writeFile(t, root, "g/"+strconv.Itoa(i)+".txt", "g")
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true}) // 25 nodes
	for i := 0; i < 4; i++ {
		if err := os.Remove(osPath(root, "g/"+strconv.Itoa(i)+".txt")); err != nil {
			t.Fatal(err)
		}
	}
	st := mustScan(t, core, sp.ID, domain.ScanRequest{Path: "g", Recursive: true})
	if st.Missing != 4 || st.Removed != 0 {
		t.Fatalf("scan of g: %+v", st)
	}
	if got, _ := core.Spaces.Get(ctx, sp.ID); got.Status != domain.SpaceActive {
		t.Fatalf("tombstoning must not suspend the space, status = %q", got.Status)
	}
	if n, _ := core.Spaces.ListNodes(ctx, sp.ID, "g"); len(n) != 8 {
		t.Fatalf("tombstoned nodes must be hidden: %d nodes in g", len(n))
	}
	if n := len(missingNodes(t, core, sp.ID)); n != 4 {
		t.Fatalf("%d tombstones kept", n)
	}
	// Scanning again, or only the parent, neither purges nor re-counts them.
	if st = mustScan(t, core, sp.ID, domain.ScanRequest{Path: "g", Recursive: true}); st.Missing != 0 || st.Removed != 0 {
		t.Fatalf("second scan of g: %+v", st)
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/", Recursive: false})
	if n := len(missingNodes(t, core, sp.ID)); n != 4 {
		t.Fatalf("a partial scan purged tombstones: %d left", n)
	}
	// The full scan purges them (4 of 25 nodes: under the guard).
	if st = mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true}); st.Removed != 4 || st.Missing != 0 {
		t.Fatalf("full scan: %+v", st)
	}
	if n := len(missingNodes(t, core, sp.ID)); n != 0 {
		t.Fatalf("%d tombstones survived the full scan", n)
	}

	// The guard counts purges: tombstoned nodes are counted when the full scan purges them.
	for i := 4; i < 10; i++ { // 6 of 21 known nodes (28 %)
		if err := os.Remove(osPath(root, "g/"+strconv.Itoa(i)+".txt")); err != nil {
			t.Fatal(err)
		}
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Path: "g"})
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); !errors.Is(err, domain.ErrSuspended) {
		t.Fatalf("full scan purging 28 %%: %v", err)
	}
	if n := len(missingNodes(t, core, sp.ID)); n != 6 {
		t.Fatalf("the guard must keep the tombstones: %d", n)
	}
	if st, err := core.Spaces.Scan(ctx, sp.ID, true); err != nil || st.Removed != 6 {
		t.Fatalf("forced: %+v, %v", st, err)
	}
}

// missingNodes returns the tombstones of a space.
func missingNodes(t testing.TB, core *Core, spaceID string) []domain.Node {
	t.Helper()
	ctx := context.Background()
	sp, err := core.Spaces.Get(ctx, spaceID)
	if err != nil {
		t.Fatal(err)
	}
	ns, err := core.nodes.For(ctx, sp)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ns.ListMissing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A file moved from folder A to folder B keeps its node even when A is scanned
// (mini-scan) before B: A tombstones it, the scan of B revives it.
func tombstoneMoveScenario(t *testing.T, withFileID bool, opts ...Option) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg.MiniScan = true
	core := e.openWith(t, opts...)
	root := filepath.Join(e.data, "hd1")
	writeFile(t, root, "Photos/a.jpg", "photo bytes, long enough to be told apart")
	writeFile(t, root, "Photos/keep.jpg", "keep")
	writeFile(t, root, "Docs/readme.txt", "readme")
	writeFile(t, root, "Albums/2024/one.jpg", "folder content one")
	writeFile(t, root, "Albums/2024/two.jpg", "folder content two!")
	sp, err := core.Spaces.Create(ctx, "hd1", root)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	a, folder, one := mustNode(t, core, sp.ID, "Photos/a.jpg"), mustNode(t, core, sp.ID, "Albums/2024"),
		mustNode(t, core, sp.ID, "Albums/2024/one.jpg")

	rename(t, root, "Photos/a.jpg", "Docs/moved.jpg")
	rename(t, root, "Albums/2024", "Docs/2024")

	// Open the source folders first: the entries disappear from the listing...
	l, err := core.Spaces.Browse(ctx, sp.ID, "/Photos")
	if err != nil || !l.Refreshed {
		t.Fatalf("browse Photos: %+v, %v", l, err)
	}
	for _, n := range l.Nodes {
		if n.Name == "a.jpg" {
			t.Fatal("moved file still listed in its old folder")
		}
	}
	if _, err := core.Spaces.Browse(ctx, sp.ID, "/Albums"); err != nil {
		t.Fatal(err)
	}
	if _, ok := nodeAt(t, core, sp.ID, "Albums/2024"); ok {
		t.Fatal("moved folder still listed in its old parent")
	}
	if n := len(missingNodes(t, core, sp.ID)); n < 1 {
		t.Fatal("the vanished file must be kept as a tombstone, not deleted")
	}
	// ...then the destinations are scanned.
	if _, err := core.Spaces.Browse(ctx, sp.ID, "/Docs"); err != nil {
		t.Fatal(err)
	}
	if got := mustNode(t, core, sp.ID, "Docs/moved.jpg"); got.UUID != a.UUID || got.ID != a.ID {
		t.Fatalf("file moved between folders lost its identity: %+v vs %+v", got, a)
	}
	if withFileID {
		if got := mustNode(t, core, sp.ID, "Docs/2024"); got.UUID != folder.UUID {
			t.Fatalf("folder moved between folders lost its identity: %+v vs %+v", got, folder)
		}
		if got := mustNode(t, core, sp.ID, "Docs/2024/one.jpg"); got.UUID != one.UUID {
			t.Fatalf("content of the moved folder lost its identity: %+v vs %+v", got, one)
		}
	} else {
		// Without file ids only files are matched, by size, mtime and quick hash.
		mustScan(t, core, sp.ID, domain.ScanRequest{Path: "Docs", Recursive: true})
		if got := mustNode(t, core, sp.ID, "Docs/2024/one.jpg"); got.UUID != one.UUID {
			t.Fatalf("file of the moved folder lost its identity: %+v vs %+v", got, one)
		}
	}
	if n := len(missingNodes(t, core, sp.ID)); n != 0 && withFileID {
		t.Fatalf("%d tombstones left after the moves were recognized", n)
	}
	// A full scan has nothing left to purge and nothing is lost.
	st, err := core.Spaces.Scan(ctx, sp.ID, false)
	if err != nil {
		t.Fatalf("full scan: %v", err)
	}
	if got := mustNode(t, core, sp.ID, "Docs/moved.jpg"); got.UUID != a.UUID {
		t.Fatal("identity lost by the full scan")
	}
	if withFileID && (st.Removed != 0 || st.Missing != 0) {
		t.Fatalf("full scan: %+v", st)
	}
}

func TestMoveBetweenFoldersWithFileID(t *testing.T) { tombstoneMoveScenario(t, true) }

func TestMoveBetweenFoldersQuickHashFallback(t *testing.T) {
	tombstoneMoveScenario(t, false, WithDrivers(noIDFactory))
}

// A vanished entry that is found nowhere is purged by the next full scan only.
func TestTombstonesArePurgedOnlyByFullScan(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg.MiniScan = true
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if err := os.Remove(osPath(root, "a/x.txt")); err != nil {
		t.Fatal(err)
	}
	for _, scan := range []func(){
		func() { core.Spaces.Browse(ctx, sp.ID, "/a") },
		func() { mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/a"}) },
		func() { mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/a", Recursive: true}) },
		func() { mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/", Recursive: false}) },
	} {
		scan()
		if n := len(missingNodes(t, core, sp.ID)); n != 1 {
			t.Fatalf("expected the tombstone to survive a partial scan, found %d", n)
		}
	}
	// If it comes back in place it is simply revived.
	writeFile(t, root, "a/x.txt", "x")
	if _, err := core.Spaces.Browse(ctx, sp.ID, "/a"); err != nil {
		t.Fatal(err)
	}
	if n := len(missingNodes(t, core, sp.ID)); n != 0 {
		t.Fatalf("a returning file must clear its tombstone, %d left", n)
	}
	// Vanish again, then a full scan finds it nowhere: purged.
	if err := os.Remove(osPath(root, "a/x.txt")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Path: "/a"})
	st := mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Removed != 1 || len(missingNodes(t, core, sp.ID)) != 0 {
		t.Fatalf("full scan: %+v", st)
	}
}

// ---- mini-scan -------------------------------------------------------------

func TestMiniScanReflectsExternalChanges(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg.MiniScan = true
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})

	writeFile(t, root, "a/new.txt", "new")
	if err := os.Remove(osPath(root, "a/x.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "other/ignored.txt", "not in the opened folder")

	if n, _ := core.Spaces.ListNodes(ctx, sp.ID, "a"); len(n) != 1 || n[0].Name != "x.txt" {
		t.Fatalf("the pure index listing must stay stale: %v", n)
	}
	l, err := core.Spaces.Browse(ctx, sp.ID, "/a")
	if err != nil {
		t.Fatal(err)
	}
	if !l.Refreshed || l.SpaceStatus != domain.SpaceActive || len(l.Nodes) != 1 || l.Nodes[0].Name != "new.txt" {
		t.Fatalf("browse: %+v", l)
	}
	if _, ok := nodeAt(t, core, sp.ID, "other"); ok {
		t.Fatal("the mini-scan must only look at the opened folder")
	}
	// A folder created outside, opened by its path, is indexed on the fly.
	writeFile(t, root, "fresh/inside.txt", "i")
	l, err = core.Spaces.Browse(ctx, sp.ID, "fresh")
	if err != nil || len(l.Nodes) != 1 || l.Nodes[0].Name != "inside.txt" {
		t.Fatalf("browse of an unindexed folder: %+v, %v", l, err)
	}
	if _, err := core.Spaces.Browse(ctx, sp.ID, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown folder: %v", err)
	}
	// A folder deleted outside is gone after the parent is opened.
	if err := os.RemoveAll(osPath(root, "fresh")); err != nil {
		t.Fatal(err)
	}
	if l, err = core.Spaces.Browse(ctx, sp.ID, ""); err != nil {
		t.Fatal(err)
	}
	for _, n := range l.Nodes {
		if n.Name == "fresh" {
			t.Fatal("deleted folder still listed")
		}
	}
	// It is not a full scan.
	got, _ := core.Spaces.Get(ctx, sp.ID)
	before := got.LastScanAt
	if _, err := core.Spaces.Browse(ctx, sp.ID, "a"); err != nil {
		t.Fatal(err)
	}
	if got, _ = core.Spaces.Get(ctx, sp.ID); !got.LastScanAt.Equal(*before) {
		t.Fatal("a mini-scan must not move last_scan_at")
	}
}

func TestMiniScanDisabled(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg.MiniScan = false
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	writeFile(t, root, "a/new.txt", "new")
	l, err := core.Spaces.Browse(ctx, sp.ID, "a")
	if err != nil || l.Refreshed || len(l.Nodes) != 1 || l.Nodes[0].Name != "x.txt" {
		t.Fatalf("browse with the mini-scan disabled: %+v, %v", l, err)
	}
}

func TestMiniScanDoesNotBlockOnUnavailableSpace(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.cfg.MiniScan = true
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	before := snapshot(t, core, sp.ID)

	away := root + "-away"
	rename(t, e.data, "hd1", "hd1-away")
	l, err := core.Spaces.Browse(ctx, sp.ID, "a")
	if err != nil || l.Refreshed || l.SpaceStatus != domain.SpaceOffline || len(l.Nodes) != 1 {
		t.Fatalf("browse of an absent mount: %+v, %v", l, err)
	}
	l, err = core.Spaces.Browse(ctx, sp.ID, "a") // already offline: no disk access at all
	if err != nil || l.Refreshed || l.SpaceStatus != domain.SpaceOffline || len(l.Nodes) != 1 {
		t.Fatalf("second browse: %+v, %v", l, err)
	}
	if err := os.Rename(away, root); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, core, sp.ID); strings.Join(after, "|") != strings.Join(before, "|") {
		t.Fatal("index changed while the space was offline")
	}
}

func TestMiniScanOverHTTP(t *testing.T) {
	e := newEnv(t)
	e.cfg.MiniScan = true
	core := e.openWith(t)
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	writeFile(t, root, "a/http.txt", "h")

	resp, err := nethttp.Get(srv.URL + "/api/spaces/" + sp.ID + "/nodes?path=/a")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := string(b)
	if resp.StatusCode != 200 || !strings.Contains(body, `"refreshed":true`) || !strings.Contains(body, `"space_status":"active"`) ||
		!strings.Contains(body, `"path":"/a/http.txt"`) {
		t.Fatalf("nodes: %d %s", resp.StatusCode, body)
	}

	// Targeted scan through the API, then its status.
	post := func(p, payload string) (int, string) {
		r, err := nethttp.Post(srv.URL+p, "application/json", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	writeFile(t, root, "a/deeper/q.txt", "q")
	code, out := post("/api/spaces/"+sp.ID+"/scan", `{"path":"/a","recursive":false}`)
	if code != 200 || !strings.Contains(out, `"added":1`) || !strings.Contains(out, `"moved":0`) {
		t.Fatalf("scan: %d %s", code, out)
	}
	r, _ := nethttp.Get(srv.URL + "/api/spaces/" + sp.ID + "/scan/status")
	b, _ = io.ReadAll(r.Body)
	r.Body.Close()
	if !strings.Contains(string(b), `"running":false`) || !strings.Contains(string(b), `"last_result":{"path":"/a","recursive":false`) {
		t.Fatalf("status: %s", b)
	}
	if code, out = post("/api/spaces/"+sp.ID+"/scan", `{"path":"/a","bogus":1}`); code != 400 {
		t.Fatalf("unknown field: %d %s", code, out)
	}
	if code, out = post("/api/spaces/"+sp.ID+"/scan", `{"path":"/../x"}`); code != 400 {
		t.Fatalf("escape: %d %s", code, out)
	}

	// An absent mount is a typed 409.
	rename(t, e.data, "hd1", "hd1-away")
	code, out = post("/api/spaces/"+sp.ID+"/scan", ``)
	if code != 409 || !strings.Contains(out, `"code":"offline"`) {
		t.Fatalf("offline scan: %d %s", code, out)
	}
}

// ---- move detection --------------------------------------------------------

// moveScenario runs the move checks. Without a stable file id (quick hash
// fallback) only files are recognized, not folders, and the "same size and
// mtime but other content" replacement is told apart by the hash. With file
// ids, a replacement that reuses the id of a deleted file is by design a move.
func moveScenario(t *testing.T, withFileID bool, opts ...Option) {
	e := newEnv(t)
	core := e.openWith(t, opts...)
	sp, root := seedSpace(t, e, core)
	writeFile(t, root, "a/sub/c.txt", "child of a folder that will move; big enough to be distinct")
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	x, f1, aNode, child := mustNode(t, core, sp.ID, "a/x.txt"), mustNode(t, core, sp.ID, "f1.txt"),
		mustNode(t, core, sp.ID, "a"), mustNode(t, core, sp.ID, "a/sub/c.txt")

	// Rename in place.
	rename(t, root, "a/x.txt", "a/x-renamed.txt")
	st := mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Moved != 1 || st.Added != 0 || st.Removed != 0 {
		t.Fatalf("rename: %+v", st)
	}
	if got := mustNode(t, core, sp.ID, "a/x-renamed.txt"); got.UUID != x.UUID || got.ID != x.ID {
		t.Fatalf("rename changed the identity: %+v vs %+v", got, x)
	}
	if _, ok := nodeAt(t, core, sp.ID, "a/x.txt"); ok {
		t.Fatal("old name still indexed")
	}

	// Move to another folder.
	rename(t, root, "f1.txt", "a/f1.txt")
	st = mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Moved != 1 || st.Added != 0 || st.Removed != 0 {
		t.Fatalf("move: %+v", st)
	}
	if got := mustNode(t, core, sp.ID, "a/f1.txt"); got.UUID != f1.UUID {
		t.Fatalf("move changed the identity: %+v vs %+v", got, f1)
	}

	// Move of a whole folder: it and its content keep their identity.
	rename(t, root, "a", "b")
	st = mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if withFileID {
		if st.Moved != 1 || st.Added != 0 || st.Removed != 0 {
			t.Fatalf("folder move: %+v", st)
		}
		if got := mustNode(t, core, sp.ID, "b"); got.UUID != aNode.UUID {
			t.Fatalf("folder identity lost: %+v vs %+v", got, aNode)
		}
	} else if st.Moved != 3 || st.Added != 2 || st.Removed != 2 { // 3 files moved; folders b and b/sub new, a and a/sub gone
		t.Fatalf("folder move without file ids: %+v", st)
	}
	if got := mustNode(t, core, sp.ID, "b/sub/c.txt"); got.UUID != child.UUID {
		t.Fatalf("content of the moved folder lost its identity: %+v vs %+v", got, child)
	}

	if withFileID {
		return
	}
	// A delete plus an unrelated new file is not a move, even with the same size and mtime.
	old := mustNode(t, core, sp.ID, "f2.txt")
	mt := old.Mtime
	if err := os.Remove(osPath(root, "f2.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "other.txt", "CONTENT 2") // same length as "content 2"
	if err := os.Chtimes(osPath(root, "other.txt"), mt, mt); err != nil {
		t.Fatal(err)
	}
	st = mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Moved != 0 || st.Added != 1 || st.Removed != 1 {
		t.Fatalf("unrelated replacement: %+v", st)
	}
	if got := mustNode(t, core, sp.ID, "other.txt"); got.UUID == old.UUID {
		t.Fatal("an unrelated file inherited an identity")
	}
}

func TestMoveDetectionWithFileID(t *testing.T) { moveScenario(t, true) }

func TestMoveDetectionQuickHashFallback(t *testing.T) {
	moveScenario(t, false, WithDrivers(noIDFactory))
}

func TestMovesDoNotTripTheRemovalGuard(t *testing.T) {
	e := newEnv(t)
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core) // 12 nodes
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	for i := 0; i < 6; i++ { // 50 % of the nodes change place
		rename(t, root, "f"+strconv.Itoa(i)+".txt", "a/m"+strconv.Itoa(i)+".txt")
	}
	st, err := core.Spaces.Scan(context.Background(), sp.ID, false)
	if err != nil || st.Moved != 6 || st.Removed != 0 {
		t.Fatalf("scan after moves: %+v, %v", st, err)
	}
	if got, _ := core.Spaces.Get(context.Background(), sp.ID); got.Status != domain.SpaceActive {
		t.Fatalf("status = %q", got.Status)
	}
}

// ---- files being written ---------------------------------------------------

func TestRecentlyModifiedFilesArePending(t *testing.T) {
	ctx := context.Background()
	clk := newClock()
	e := newEnv(t)
	e.cfg.ScanStableAfter = 10 * time.Second
	core := e.openWith(t, WithClock(clk.Now))
	root := filepath.Join(e.data, "hd1")
	writeFile(t, root, "old.txt", "old")
	long := clk.Now().Add(-time.Hour)
	if err := os.Chtimes(osPath(root, "old.txt"), long, long); err != nil {
		t.Fatal(err)
	}
	sp, err := core.Spaces.Create(ctx, "hd1", root)
	if err != nil {
		t.Fatal(err)
	}
	if st := mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true}); st.Added != 1 || st.Pending != 0 {
		t.Fatalf("first scan: %+v", st)
	}

	// A new file written 2 s ago is not indexed yet.
	writeFile(t, root, "growing.bin", "partial")
	two := clk.Now().Add(-2 * time.Second)
	if err := os.Chtimes(osPath(root, "growing.bin"), two, two); err != nil {
		t.Fatal(err)
	}
	st := mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Pending != 1 || st.Added != 0 || st.Removed != 0 {
		t.Fatalf("young new file: %+v", st)
	}
	if _, ok := nodeAt(t, core, sp.ID, "growing.bin"); ok {
		t.Fatal("pending file indexed")
	}
	// A known file modified 2 s ago keeps its previous state and is not removed.
	writeFile(t, root, "old.txt", "old, then appended")
	if err := os.Chtimes(osPath(root, "old.txt"), two, two); err != nil {
		t.Fatal(err)
	}
	st = mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Pending != 2 || st.Updated != 0 || st.Removed != 0 {
		t.Fatalf("young modified file: %+v", st)
	}
	if n := mustNode(t, core, sp.ID, "old.txt"); n.Size != 3 {
		t.Fatalf("size of a pending file changed to %d", n.Size)
	}

	// The window elapses: both are picked up.
	clk.Advance(11 * time.Second)
	st = mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if st.Pending != 0 || st.Added != 1 || st.Updated != 1 {
		t.Fatalf("after the window: %+v", st)
	}
	if n := mustNode(t, core, sp.ID, "old.txt"); n.Size != int64(len("old, then appended")) {
		t.Fatalf("size = %d", n.Size)
	}
}

// ---- absent mount ----------------------------------------------------------

func TestOfflineWhenRootIsMissingThenRecovers(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	if sp.FsID == "" {
		t.Fatal("the filesystem identity must be recorded at creation")
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	before := snapshot(t, core, sp.ID)

	rename(t, e.data, "hd1", "hd1-unmounted")
	_, err := core.Spaces.Scan(ctx, sp.ID, false)
	if !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("scan of a missing root: %v", err)
	}
	if got, _ := core.Spaces.Get(ctx, sp.ID); got.Status != domain.SpaceOffline {
		t.Fatalf("status = %q", got.Status)
	}
	if after := snapshot(t, core, sp.ID); strings.Join(after, "|") != strings.Join(before, "|") {
		t.Fatal("the index changed while offline")
	}
	if ss, _ := core.Spaces.ScanStatus(ctx, sp.ID); ss.LastError == "" || ss.Running {
		t.Fatalf("scan status after the failure: %+v", ss)
	}
	if err := core.Spaces.ValidateUpload(ctx, sp.ID, "", "x.txt", false); !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("upload to an offline space: %v", err)
	}

	rename(t, e.data, "hd1-unmounted", "hd1")
	st, err := core.Spaces.Scan(ctx, sp.ID, false)
	if err != nil || st.Removed != 0 || st.Unchanged != 12 {
		t.Fatalf("scan after recovery: %+v, %v", st, err)
	}
	if got, _ := core.Spaces.Get(ctx, sp.ID); got.Status != domain.SpaceActive {
		t.Fatalf("status after recovery = %q", got.Status)
	}
	if ss, _ := core.Spaces.ScanStatus(ctx, sp.ID); ss.LastError != "" {
		t.Fatalf("last error not cleared: %+v", ss)
	}
	if _, err := os.Stat(root); err != nil { // no sentinel, nothing written: only the original entries
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 11 {
		t.Fatalf("the space folder was modified: %d entries", len(entries))
	}
}

func TestOfflineWhenRootIsEmptiedAndRecoversWithForce(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.openWith(t)
	sp, root := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	entries, _ := os.ReadDir(root)
	for _, en := range entries {
		if err := os.RemoveAll(filepath.Join(root, en.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("emptied root: %v", err)
	}
	if got, _ := core.Spaces.Get(ctx, sp.ID); got.Status != domain.SpaceOffline {
		t.Fatalf("status = %q", got.Status)
	}
	if n := len(snapshot(t, core, sp.ID)); n != 12 {
		t.Fatalf("index purged: %d", n)
	}
	// The owner really emptied the folder: force accepts it.
	st, err := core.Spaces.Scan(ctx, sp.ID, true)
	if err != nil || st.Removed != 12 {
		t.Fatalf("forced scan: %+v, %v", st, err)
	}
	if got, _ := core.Spaces.Get(ctx, sp.ID); got.Status != domain.SpaceActive {
		t.Fatalf("status = %q", got.Status)
	}
}

func TestOfflineWhenFilesystemChanges(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.openWith(t)
	sp, _ := seedSpace(t, e, core)
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	if err := core.Store.SetSpaceFsID(ctx, sp.ID, "another-disk"); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("changed filesystem: %v", err)
	}
	if n := len(snapshot(t, core, sp.ID)); n != 12 {
		t.Fatalf("index purged: %d", n)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, true); err != nil { // explicit acceptance
		t.Fatal(err)
	}
	got, _ := core.Spaces.Get(ctx, sp.ID)
	if got.Status != domain.SpaceActive || got.FsID != sp.FsID {
		t.Fatalf("after force: %+v (want fs_id %q)", got, sp.FsID)
	}
}

// ---- concurrency and status ------------------------------------------------

// A scan of a space that is already being scanned is refused at once with
// ErrScanRunning (HTTP 409, code scan_running); it does not queue.
func TestConcurrentScansOfTheSameSpace(t *testing.T) {
	ctx := context.Background()
	started, release, once := make(chan struct{}), make(chan struct{}), new(sync.Once)
	e := newEnv(t)
	core := e.openWith(t, WithDrivers(func(s domain.Space) (storage.Driver, error) {
		d, err := local.Factory(s)
		if err != nil {
			return nil, err
		}
		return &gateDriver{Driver: d.(*local.Driver), started: started, release: release, once: once}, nil
	}))
	sp, _ := seedSpace(t, e, core)

	done := make(chan error, 1)
	go func() {
		_, err := core.Spaces.ScanPath(ctx, sp.ID, domain.ScanRequest{Path: "a", Recursive: true})
		done <- err
	}()
	<-started

	ss, err := core.Spaces.ScanStatus(ctx, sp.ID)
	if err != nil || !ss.Running || ss.Path != "/a" || !ss.Recursive || ss.StartedAt == nil {
		t.Fatalf("status while running: %+v, %v", ss, err)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); !errors.Is(err, domain.ErrScanRunning) || !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second scan: %v", err)
	}
	// The mini-scan and the scheduler skip instead of waiting or failing.
	if l, err := core.Spaces.Browse(ctx, sp.ID, ""); err != nil || l.Refreshed {
		t.Fatalf("browse during a scan: %+v, %v", l, err)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatalf("first scan: %v", err)
	}
	ss, _ = core.Spaces.ScanStatus(ctx, sp.ID)
	if ss.Running || ss.Last == nil || ss.Last.Path != "/a" || ss.Last.Stats.Added != 1 || ss.LastError != "" {
		t.Fatalf("status after the scan: %+v", ss)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil { // the lock is released
		t.Fatal(err)
	}
}

func TestSchedulerScansDueSpacesAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clk := newClock()
	e := newEnv(t)
	e.cfg.ScanInterval = time.Hour
	core := e.openWith(t, WithClock(clk.Now), WithSchedulerTick(5*time.Millisecond))
	sp, root := seedSpace(t, e, core)
	if sp.ScanInterval != time.Hour {
		t.Fatalf("a new space must get the default interval, got %v", sp.ScanInterval)
	}
	off := filepath.Join(e.data, "hd2")
	writeFile(t, off, "unscanned.txt", "u")
	spOff, err := core.Spaces.Create(ctx, "hd2", off)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.SetScanInterval(ctx, spOff.ID, 0); err != nil {
		t.Fatal(err)
	}

	stopped := make(chan struct{})
	go func() { core.Spaces.RunScheduler(ctx); close(stopped) }()
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		for i := 0; i < 1000; i++ {
			if cond() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for %s", what)
	}
	waitFor("the first scheduled scan", func() bool { _, ok := nodeAt(t, core, sp.ID, "f1.txt"); return ok })

	writeFile(t, root, "later.txt", "l")
	time.Sleep(50 * time.Millisecond) // not due: the interval has not elapsed
	if _, ok := nodeAt(t, core, sp.ID, "later.txt"); ok {
		t.Fatal("scanned before the interval elapsed")
	}
	clk.Advance(2 * time.Hour)
	waitFor("the second scheduled scan", func() bool { _, ok := nodeAt(t, core, sp.ID, "later.txt"); return ok })
	if _, ok := nodeAt(t, core, spOff.ID, "unscanned.txt"); ok {
		t.Fatal("a space with interval 0 was scanned")
	}

	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the scheduler did not stop")
	}
}
