package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/media"
	"e-drive/internal/media/mediatest"
	"e-drive/internal/space"
)

// fakeThumbs is a Thumbnailer that writes a stub file instead of running libvips.
type fakeThumbs struct {
	mu       sync.Mutex
	calls    []string // base names of the sources, in call order
	noTools  bool
	gate     chan struct{} // when set, every call waits for it to be closed
	failName string        // sources with this base name fail
	reqs     []media.ThumbRequest
	// largeFails makes the large derivatives fail.
	largeFails bool
	// webp maps the base name of a source to a mediatest WebP fixture written instead of the stub, so that the
	// perceptual hash can be computed.
	webp map[string]string
	// data is the content of every source at the time of the call.
	data [][]byte
}

func (f *fakeThumbs) Supports(string) bool { return !f.noTools }

// failLarge makes the large derivatives fail from now on.
func (f *fakeThumbs) failLarge(v bool) {
	f.mu.Lock()
	f.largeFails = v
	f.mu.Unlock()
}

func (f *fakeThumbs) Thumbnail(ctx context.Context, req media.ThumbRequest) error {
	f.mu.Lock()
	f.calls = append(f.calls, filepath.Base(req.Src))
	f.reqs = append(f.reqs, req)
	if b, err := os.ReadFile(req.Src); err == nil {
		f.data = append(f.data, b)
	} else {
		f.data = append(f.data, nil)
	}
	fixture := f.webp[filepath.Base(req.Src)]
	gate := f.gate
	fail := f.largeFails && req.Large
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if fail {
		return errors.New("vipsthumbnail: corrupt image")
	}
	if f.failName != "" && filepath.Base(req.Src) == f.failName {
		return errors.New("vipsthumbnail: corrupt image")
	}
	if fixture != "" {
		return os.WriteFile(req.Dst, mediatest.WebP(fixture), 0o600)
	}
	return os.WriteFile(req.Dst, []byte("RIFF....WEBPfake"), 0o600)
}

// sources returns the content of the sources received so far, parallel to requests.
func (f *fakeThumbs) sources() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.data...)
}

// requests returns the thumbnail requests received so far.
func (f *fakeThumbs) requests() []media.ThumbRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]media.ThumbRequest(nil), f.reqs...)
}

func (f *fakeThumbs) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// mediaEnv is a core with a running media service, a space "photos" and an HTTP handler.
type mediaEnv struct {
	t     *testing.T
	e     env
	core  *Core
	h     nethttp.Handler
	space domain.Space
	root  string
}

func newMediaEnv(t *testing.T, tn media.Thumbnailer, workers int) *mediaEnv {
	t.Helper()
	e := newEnv(t)
	core := e.openWith(t, WithThumbnailer(tn), WithMediaWorkers(workers))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); core.Media.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done }) // runs before core.Close (registered later)
	root := filepath.Join(e.data, "photos")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	sp, err := core.Spaces.Create(context.Background(), "photos", "photos")
	if err != nil {
		t.Fatal(err)
	}
	h, err := core.Handler("test", nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) { _, _ = io.WriteString(w, "spa") }))
	if err != nil {
		t.Fatal(err)
	}
	return &mediaEnv{t: t, e: e, core: core, h: withTestSession(t, core, h), space: sp, root: root}
}

func (m *mediaEnv) write(rel string, data []byte) {
	m.t.Helper()
	p := filepath.Join(m.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		m.t.Fatal(err)
	}
}

func (m *mediaEnv) scan() {
	m.t.Helper()
	if _, err := m.core.Spaces.Scan(context.Background(), m.space.ID, false); err != nil {
		m.t.Fatalf("scan: %v", err)
	}
}

func (m *mediaEnv) get(url string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(nethttp.MethodGet, url, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	m.h.ServeHTTP(rec, req)
	return rec
}

// send runs a request with a JSON body and returns the recorder.
func (m *mediaEnv) send(method, url, body string) *httptest.ResponseRecorder {
	m.t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	m.h.ServeHTTP(rec, req)
	return rec
}

type listedNode struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Media *struct {
		Kind        string  `json:"kind"`
		TakenAt     *string `json:"taken_at"`
		TakenSource *string `json:"taken_source"`
		Width       *int    `json:"width"`
		Height      *int    `json:"height"`
		DurationMs  *int64  `json:"duration_ms"`
		HasThumb    bool    `json:"has_thumb"`
		ThumbStatus string  `json:"thumb_status"`
		ThumbKey    *string `json:"thumb_key"`
	} `json:"media"`
}

func (m *mediaEnv) list() map[string]listedNode {
	m.t.Helper()
	rec := m.get("/api/spaces/" + m.space.ID + "/nodes?path=/")
	if rec.Code != 200 {
		m.t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []listedNode `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		m.t.Fatal(err)
	}
	out := map[string]listedNode{}
	for _, n := range body.Items {
		out[n.Name] = n
	}
	return out
}

func (m *mediaEnv) thumbURL(id string) string {
	return "/api/spaces/" + m.space.ID + "/nodes/" + id + "/thumb"
}

// waitStatus waits until the listed media of name has the given thumbnail status.
func (m *mediaEnv) waitStatus(name, status string) listedNode {
	m.t.Helper()
	var n listedNode
	eventually(m.t, func() bool {
		n = m.list()[name]
		return n.Media != nil && n.Media.ThumbStatus == status
	})
	return n
}

func eventually(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not reached in time")
}

func TestMediaThumbnailFlow(t *testing.T) {
	fk := &fakeThumbs{}
	m := newMediaEnv(t, fk, 1)
	taken := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	m.write("a.jpg", mediatest.JPEG(32, 16, 1, &mediatest.EXIF{Make: "Cam", Model: "One", Orientation: 6, Taken: taken}))
	m.write("clip.mp4", mediatest.MP4(taken, 7*time.Second, 1280, 720, 0))
	m.write("notes.txt", []byte("hello"))
	m.scan()

	a := m.waitStatus("a.jpg", "done")
	if a.Media.Kind != "image" || !a.Media.HasThumb || a.Media.ThumbKey == nil {
		t.Fatalf("unexpected media: %+v", a.Media)
	}
	// 32x16 with orientation 6 is displayed 16x32.
	if *a.Media.Width != 16 || *a.Media.Height != 32 {
		t.Errorf("size = %dx%d, want 16x32", *a.Media.Width, *a.Media.Height)
	}
	if a.Media.TakenAt == nil || *a.Media.TakenAt != taken.Format(time.RFC3339) || *a.Media.TakenSource != "exif" {
		t.Errorf("taken = %v %v", a.Media.TakenAt, a.Media.TakenSource)
	}
	v := m.waitStatus("clip.mp4", "done")
	if v.Media.Kind != "video" || *v.Media.DurationMs != 7000 || *v.Media.Width != 1280 || *v.Media.Height != 720 {
		t.Errorf("video media: %+v", v.Media)
	}
	if n := m.list()["notes.txt"]; n.Media != nil {
		t.Errorf("a text file must have no media, got %+v", n.Media)
	}

	// The thumbnail itself.
	rec := m.get(m.thumbURL(a.ID))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("thumb: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	etag := rec.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`+*a.Media.ThumbKey) {
		t.Errorf("ETag %q must derive from the content key %q", etag, *a.Media.ThumbKey)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("without ?v the cache must revalidate, got %q", cc)
	}
	if rec := m.get(m.thumbURL(a.ID), "If-None-Match", etag); rec.Code != 304 {
		t.Errorf("If-None-Match: %d, want 304", rec.Code)
	}
	rec = m.get(m.thumbURL(a.ID) + "?v=" + *a.Media.ThumbKey)
	if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", cc)
	}
	// The cache lives in the state directory, never in the space.
	if _, err := os.Stat(filepath.Join(m.e.state, "cache", "thumbs", (*a.Media.ThumbKey)[:2], *a.Media.ThumbKey+"-g.webp")); err != nil {
		t.Errorf("cache file: %v", err)
	}
	entries, _ := os.ReadDir(m.root)
	if len(entries) != 3 {
		t.Errorf("the space must stay untouched, has %d entries", len(entries))
	}
	// Not a media file, unknown node, unknown space.
	if rec := m.get(m.thumbURL(m.list()["notes.txt"].ID)); rec.Code != 404 {
		t.Errorf("text file thumb: %d", rec.Code)
	}
	if rec := m.get(m.thumbURL("nope")); rec.Code != 404 {
		t.Errorf("unknown node thumb: %d", rec.Code)
	}
}

func TestMediaThumbnailOnDemand202(t *testing.T) {
	gate := make(chan struct{})
	fk := &fakeThumbs{gate: gate}
	m := newMediaEnv(t, fk, 1)
	m.write("a.jpg", mediatest.JPEG(16, 16, 1, nil))
	m.scan()
	n := m.list()["a.jpg"]

	rec := m.get(m.thumbURL(n.ID))
	if rec.Code != 202 || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("pending thumb: %d retry-after %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	close(gate)
	eventually(t, func() bool { return m.get(m.thumbURL(n.ID)).Code == 200 })
}

func TestMediaOnDemandJumpsTheQueue(t *testing.T) {
	gate := make(chan struct{})
	fk := &fakeThumbs{gate: gate}
	m := newMediaEnv(t, fk, 1) // one image worker: the order is the queue order
	for i, name := range []string{"a.jpg", "b.jpg", "c.jpg", "d.jpg", "e.jpg"} {
		m.write(name, mediatest.JPEG(16, 16, uint8(i), nil))
	}
	m.scan()
	eventually(t, func() bool { return len(fk.called()) == 1 }) // the worker holds the first one
	first := fk.called()[0]
	// Ask for a file that is still in the backfill queue.
	want := "e.jpg"
	if first == want {
		want = "d.jpg"
	}
	if rec := m.get(m.thumbURL(m.list()[want].ID)); rec.Code != 202 {
		t.Fatalf("on-demand request: %d", rec.Code)
	}
	close(gate)
	eventually(t, func() bool { return len(fk.called()) == 5 })
	if got := fk.called()[1]; got != want {
		t.Errorf("order = %v: the requested %s must come right after the running one", fk.called(), want)
	}
}

func TestMediaToolsMissingKeepsAppWorking(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{noTools: true}, 1)
	m.write("a.jpg", mediatest.JPEG(16, 8, 1, &mediatest.EXIF{Make: "Cam"}))
	m.scan()
	n := m.waitStatus("a.jpg", "unsupported")
	if n.Media.HasThumb || n.Media.Width == nil || *n.Media.Width != 16 {
		t.Errorf("metadata must be extracted even without tools: %+v", n.Media)
	}
	rec := m.get(m.thumbURL(n.ID))
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"unsupported"`) {
		t.Errorf("thumb without tools: %d %s", rec.Code, rec.Body.String())
	}
}

// Regression: with more files than the queue capacity and no tools, the feeder used to stop after the
// first batch (the "queue ran dry" wake-up fed no space), leaving thousands of rows pending forever.
func TestMediaBacklogBeyondQueueCapacityCompletes(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{noTools: true}, 2)
	const n = 2000
	for i := 0; i < n; i++ {
		m.write("gen/p"+itoa(int64(i))+".jpg", mediatest.JPEG(8, 8, uint8(i), nil))
	}
	if _, err := m.core.Spaces.Scan(context.Background(), m.space.ID, false); err != nil {
		t.Fatal(err)
	}
	ns, err := m.core.nodes.For(context.Background(), m.space)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		pend, err := ns.ListPendingMedia(context.Background(), 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(pend) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("media rows still pending after 60s: the feeder stalled")
		}
		time.Sleep(20 * time.Millisecond)
	}
	dir, ok := nodeAt(t, m.core, m.space.ID, "gen")
	if !ok {
		t.Fatal("gen folder not indexed")
	}
	rows, err := ns.MediaIn(context.Background(), dir.ID)
	if err != nil || len(rows) != n {
		t.Fatalf("media rows = %d, %v; want %d", len(rows), err, n)
	}
	for _, r := range rows {
		if !r.MetaDone || r.ThumbStatus != domain.ThumbUnsupported || r.Width != 8 {
			t.Fatalf("row not completed: %+v", r)
		}
	}
}

func TestMediaFailedThumbnail(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{failName: "bad.jpg"}, 1)
	m.write("bad.jpg", mediatest.JPEG(16, 8, 1, nil))
	m.write("good.jpg", mediatest.JPEG(16, 8, 2, nil))
	m.scan()
	bad := m.waitStatus("bad.jpg", "failed")
	m.waitStatus("good.jpg", "done")
	rec := m.get(m.thumbURL(bad.ID))
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "thumb_failed") {
		t.Errorf("failed thumb: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMediaChangedFileIsRegenerated(t *testing.T) {
	fk := &fakeThumbs{}
	m := newMediaEnv(t, fk, 1)
	m.write("a.jpg", mediatest.JPEG(16, 8, 1, nil))
	m.scan()
	first := *m.waitStatus("a.jpg", "done").Media.ThumbKey

	m.write("a.jpg", mediatest.JPEG(32, 8, 9, nil))
	bump(t, m.root, "a.jpg")
	m.scan()
	eventually(t, func() bool {
		n := m.list()["a.jpg"]
		return n.Media != nil && n.Media.ThumbStatus == "done" && *n.Media.ThumbKey != first
	})
	if w := *m.list()["a.jpg"].Media.Width; w != 32 {
		t.Errorf("metadata must be refreshed: width %d", w)
	}
	if got := len(fk.called()); got != 2 {
		t.Errorf("thumbnailer called %d times, want 2", got)
	}
}

func TestMediaCacheLossIsRepaired(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	m.write("a.jpg", mediatest.JPEG(16, 8, 1, nil))
	m.scan()
	n := m.waitStatus("a.jpg", "done")
	key := *n.Media.ThumbKey
	if err := os.RemoveAll(filepath.Join(m.e.state, "cache")); err != nil {
		t.Fatal(err)
	}
	if rec := m.get(m.thumbURL(n.ID)); rec.Code != 202 {
		t.Fatalf("after cache loss: %d, want 202", rec.Code)
	}
	eventually(t, func() bool { return m.get(m.thumbURL(n.ID)).Code == 200 })
	if got := *m.list()["a.jpg"].Media.ThumbKey; got != key {
		t.Errorf("key changed from %s to %s", key, got)
	}
}

func TestMediaUploadIsIndexedAsRecent(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	m.scan() // first full scan done: later arrivals are "recent", not backfill
	src := filepath.Join(m.e.state, "incoming.jpg")
	if err := os.WriteFile(src, mediatest.JPEG(16, 8, 4, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.core.Spaces.Ingest(context.Background(), space.IngestRequest{
		SpaceID: m.space.ID, ParentPath: "", Filename: "up.jpg", SrcPath: src,
	}); err != nil {
		t.Fatal(err)
	}
	m.waitStatus("up.jpg", "done")
	ns, err := m.core.nodes.For(context.Background(), m.space)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := nodeAt(t, m.core, m.space.ID, "up.jpg")
	row, err := ns.GetMedia(context.Background(), n.UUID)
	if err != nil || row.Origin != domain.MediaOriginUpload {
		t.Errorf("row = %+v, %v", row, err)
	}
}

func TestMediaToolsAppearingLaterRetriesUnsupported(t *testing.T) {
	e := newEnv(t)
	root := filepath.Join(e.data, "photos")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.jpg"), mediatest.JPEG(16, 8, 1, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	status := func(core *Core, sp domain.Space) string {
		ns, err := core.nodes.For(context.Background(), sp)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := nodeAt(t, core, sp.ID, "a.jpg")
		row, err := ns.GetMedia(context.Background(), n.UUID)
		if err != nil {
			return "none"
		}
		return row.ThumbStatus
	}
	var sp domain.Space
	run := func(tn media.Thumbnailer, want string) {
		core := e.openWith(t, WithThumbnailer(tn), WithMediaWorkers(1))
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); core.Media.Run(ctx) }()
		defer func() { cancel(); <-done }()
		if sp.ID == "" {
			var err error
			if sp, err = core.Spaces.Create(ctx, "photos", "photos"); err != nil {
				t.Fatal(err)
			}
			if _, err = core.Spaces.Scan(ctx, sp.ID, false); err != nil {
				t.Fatal(err)
			}
		}
		eventually(t, func() bool { return status(core, sp) == want })
	}
	run(&fakeThumbs{noTools: true}, "unsupported")
	run(&fakeThumbs{}, "done") // a restart with the tools installed
}
