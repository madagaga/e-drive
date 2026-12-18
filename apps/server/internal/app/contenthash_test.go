package app

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"lukechampine.com/blake3"

	"e-drive/internal/contenthash"
	"e-drive/internal/domain"
)

func blake3Hex(s string) string {
	sum := blake3.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type checkAnswer struct {
	Present  []string `json:"present"`
	Pending  int      `json:"pending"`
	Complete bool     `json:"complete"`
}

// checkHashes calls POST /api/uploads/check on a server that adds the owner session.
func checkHashes(t *testing.T, srv *httptest.Server, hashes ...string) checkAnswer {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"hashes": hashes})
	resp, err := nethttp.Post(srv.URL+"/api/uploads/check", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("check: %d %s", resp.StatusCode, body)
	}
	var out checkAnswer
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (d *dedupEnv) server() *httptest.Server {
	d.t.Helper()
	h, err := d.core.Handler("test", nil)
	if err != nil {
		d.t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(d.t, d.core, h))
	d.t.Cleanup(srv.Close)
	return srv
}

func (d *dedupEnv) unhashed(sp domain.Space) int {
	d.t.Helper()
	ns, err := d.core.nodes.For(d.ctx, sp)
	if err != nil {
		d.t.Fatal(err)
	}
	n, err := ns.CountUnhashed(d.ctx)
	if err != nil {
		d.t.Fatal(err)
	}
	return n
}

// hasher builds a worker of its own (the Core only runs its worker inside Serve) on the test driver.
func (d *dedupEnv) hasher(pause func(time.Duration) time.Duration) *contenthash.Service {
	return contenthash.New(contenthash.Config{
		Spaces: d.core.Store, Nodes: d.core.nodes, Drivers: d.drivers, Pause: pause,
	})
}

func noPause(time.Duration) time.Duration { return 0 }

func TestUploadRecordsItsHashWithoutReadingTheFileAgain(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("docs", map[string]string{"seed.txt": "seed"})
	srv := d.server()
	c := tusClient{t: t, base: srv.URL}

	data := make([]byte, 3<<20+777)
	rand.New(rand.NewSource(7)).Read(data)
	want := blake3Hex(string(data))
	chunk := 1 << 20

	d.read.Store(0)
	resp, loc := c.create(len(data), meta("space_id", sp.ID, "parent_path", "/", "filename", "photo.bin"))
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d", resp.StatusCode)
	}
	for off := 0; off < len(data); off += chunk {
		r, err := c.patch(loc, off, data[off:min(off+chunk, len(data))])
		if err != nil || r.StatusCode != 204 {
			t.Fatalf("patch at %d: %v %v", off, r, err)
		}
		r.Body.Close()
	}
	if n := d.read.Load(); n != 0 {
		t.Fatalf("the file was read %d bytes after its upload", n)
	}
	// Only the file that was there before the upload still waits for its hash.
	if n := d.unhashed(sp); n != 1 {
		t.Fatalf("unhashed = %d, want 1 (seed.txt)", n)
	}
	got := checkHashes(t, srv, want, blake3Hex("seed"), blake3Hex("nothing"))
	if len(got.Present) != 1 || got.Present[0] != want || got.Pending != 1 || got.Complete {
		t.Fatalf("check = %+v", got)
	}

	// The worker has nothing left to read for the uploaded file.
	h := d.hasher(noPause)
	d.read.Store(0)
	h.HashAll(d.ctx)
	if h.Hashed() != 1 || d.read.Load() != int64(len("seed")) {
		t.Fatalf("worker hashed %d files and read %d bytes, want 1 file and 4 bytes", h.Hashed(), d.read.Load())
	}
	got = checkHashes(t, srv, want, blake3Hex("seed"), blake3Hex("nothing"))
	if len(got.Present) != 2 || got.Pending != 0 || !got.Complete {
		t.Fatalf("check after the worker = %+v", got)
	}
}

func TestInterruptedUploadIsHashedByTheWorker(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("docs", map[string]string{"seed.txt": "seed"})
	srv := d.server()
	c := tusClient{t: t, base: srv.URL}
	data := make([]byte, 2<<20)
	rand.New(rand.NewSource(9)).Read(data)

	_, loc := c.create(len(data), meta("space_id", sp.ID, "parent_path", "/", "filename", "resumed.bin"))
	// The connection drops in the first chunk: the hash of what was streamed cannot be trusted.
	if r, err := c.do("PATCH", loc, map[string]string{"Upload-Offset": "0", "Content-Type": "application/offset+octet-stream"},
		&breakingReader{data: data, n: 300 << 10}, int64(len(data))); err == nil {
		r.Body.Close()
		t.Fatal("interrupted patch succeeded")
	}
	off := c.offset(loc)
	r, err := c.patch(loc, off, data[off:])
	if err != nil || r.StatusCode != 204 {
		t.Fatalf("resume: %v %v", r, err)
	}
	r.Body.Close()
	h := want(data)
	if got := checkHashes(t, srv, h); len(got.Present) != 0 || got.Complete {
		t.Fatalf("hash known before the worker ran: %+v", got)
	}
	d.hasher(noPause).HashAll(d.ctx)
	if got := checkHashes(t, srv, h); len(got.Present) != 1 || !got.Complete {
		t.Fatalf("check after the worker = %+v", got)
	}
}

func want(b []byte) string { return blake3Hex(string(b)) }

func TestWorkerHashesScannedFilesAndResumes(t *testing.T) {
	d := newDedupEnv(t)
	files := map[string]string{}
	for i := 0; i < 8; i++ {
		files[fmt.Sprintf("f%d.txt", i)] = fmt.Sprintf("content number %d", i)
	}
	sp := d.space("docs", files)
	srv := d.server()
	if n := d.unhashed(sp); n != 8 {
		t.Fatalf("unhashed = %d", n)
	}
	var all []string
	for _, c := range files {
		all = append(all, blake3Hex(c))
	}
	if got := checkHashes(t, srv, all...); len(got.Present) != 0 || got.Pending != 8 || got.Complete {
		t.Fatalf("before: %+v", got)
	}

	// A worker that is stopped after three files...
	ctx, cancel := context.WithCancel(d.ctx)
	done := 0
	first := contenthash.New(contenthash.Config{
		Spaces: d.core.Store, Nodes: d.core.nodes, Drivers: d.drivers,
		Pause: func(time.Duration) time.Duration {
			if done++; done == 3 {
				cancel()
			}
			return 0
		},
	})
	first.HashAll(ctx)
	if n := d.unhashed(sp); n != 5 {
		t.Fatalf("after the interrupted pass unhashed = %d, want 5", n)
	}
	// ...is continued by the next one, which skips what is done.
	second := d.hasher(noPause)
	d.read.Store(0)
	second.HashAll(d.ctx)
	if second.Hashed() != 5 {
		t.Fatalf("second pass hashed %d files, want 5", second.Hashed())
	}
	again := d.hasher(noPause)
	again.HashAll(d.ctx)
	if again.Hashed() != 0 {
		t.Fatalf("a finished space was hashed again (%d)", again.Hashed())
	}
	if got := checkHashes(t, srv, all...); len(got.Present) != 8 || got.Pending != 0 || !got.Complete {
		t.Fatalf("after: %+v", got)
	}
}

func TestChangedFileGetsANewHash(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("docs", map[string]string{"a.txt": "first version", "keep.txt": "keep"})
	srv := d.server()
	d.hasher(noPause).HashAll(d.ctx)
	old := blake3Hex("first version")
	if got := checkHashes(t, srv, old); len(got.Present) != 1 {
		t.Fatalf("not hashed: %+v", got)
	}

	root := filepath.Join(d.e.data, "docs")
	p := filepath.Join(root, "a.txt")
	if err := os.WriteFile(p, []byte("second, longer version"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	// Until the worker ran, the old content is gone from the index and the new one is not there yet.
	got := checkHashes(t, srv, old, blake3Hex("second, longer version"))
	if len(got.Present) != 0 || got.Pending != 1 || got.Complete {
		t.Fatalf("after the change: %+v", got)
	}
	d.hasher(noPause).HashAll(d.ctx)
	got = checkHashes(t, srv, old, blake3Hex("second, longer version"))
	if len(got.Present) != 1 || got.Present[0] != blake3Hex("second, longer version") || !got.Complete {
		t.Fatalf("after the worker: %+v", got)
	}

	// A deleted file no longer counts as stored.
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	if got := checkHashes(t, srv, blake3Hex("second, longer version")); len(got.Present) != 0 {
		t.Fatalf("deleted file still present: %+v", got)
	}
}

func TestDuplicatesReuseTheStoredHash(t *testing.T) {
	d := newDedupEnv(t)
	content := blob(11, 2<<20)
	d.space("docs", map[string]string{"a.bin": content, "b.bin": content})
	d.hasher(noPause).HashAll(d.ctx)
	d.read.Store(0)
	d.refresh()
	groups := d.groups(domain.DupExact)
	if len(groups) != 1 || len(groups[0].Members) != 2 || groups[0].Hash != blake3Hex(content) {
		t.Fatalf("groups = %+v", groups)
	}
	// Only the two quick hashes (first and last 64 KiB of each file) were read, not the 4 MiB of content.
	if n := d.read.Load(); n > 4*64<<10 {
		t.Fatalf("duplicates read %d bytes although the content hashes were stored", n)
	}
}

// TestContentHashThroughput measures the worker; it only runs when EDRIVE_HASH_BENCH names the number of files.
func TestContentHashThroughput(t *testing.T) {
	nStr := os.Getenv("EDRIVE_HASH_BENCH")
	if nStr == "" {
		t.Skip("set EDRIVE_HASH_BENCH=<files> to run")
	}
	n, _ := strconv.Atoi(nStr)
	sizeKB, _ := strconv.Atoi(os.Getenv("EDRIVE_HASH_BENCH_KB"))
	if sizeKB == 0 {
		sizeKB = 1024
	}
	d := newDedupEnv(t)
	root := filepath.Join(d.e.data, "bench")
	buf := make([]byte, sizeKB<<10)
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < n; i++ {
		rnd.Read(buf)
		writeFile(t, root, fmt.Sprintf("d%d/f%d.bin", i%50, i), string(buf))
	}
	sp, err := d.core.Spaces.Create(d.ctx, "bench", root)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	for _, mode := range []string{"default pause", "no pause"} {
		pause := noPause
		if mode == "default pause" {
			pause = nil
		}
		h := d.hasher(pause)
		start := time.Now()
		h.HashAll(d.ctx)
		el := time.Since(start)
		mb := float64(h.Hashed()) * float64(sizeKB) / 1024
		t.Logf("%s: %d files of %d KiB in %s: %.0f files/s, %.0f MiB/s", mode, h.Hashed(), sizeKB, el.Round(time.Millisecond),
			float64(h.Hashed())/el.Seconds(), mb/el.Seconds())
		// Forget the hashes for the second mode.
		if mode == "default pause" {
			for i := 0; i < n; i++ {
				p := filepath.Join(root, fmt.Sprintf("d%d/f%d.bin", i%50, i))
				now := time.Now().Add(time.Duration(i+1) * time.Second)
				_ = os.Chtimes(p, now, now)
			}
			mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
		}
	}
}
