package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/rand"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"e-drive/internal/upload"
)

// tusClient is a minimal tus 1.0.0 client.
type tusClient struct {
	t    *testing.T
	base string // e.g. http://127.0.0.1:1234
}

func meta(kv ...string) string {
	var parts []string
	for i := 0; i+1 < len(kv); i += 2 {
		parts = append(parts, kv[i]+" "+base64.StdEncoding.EncodeToString([]byte(kv[i+1])))
	}
	return strings.Join(parts, ",")
}

func (c tusClient) do(method, url string, hdr map[string]string, body io.Reader, length int64) (*nethttp.Response, error) {
	req, err := nethttp.NewRequest(method, url, body)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Tus-Resumable", "1.0.0")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.ContentLength = length
	}
	return nethttp.DefaultClient.Do(req)
}

func (c tusClient) create(size int, metadata string) (*nethttp.Response, string) {
	resp, err := c.do("POST", c.base+"/api/uploads/", map[string]string{
		"Upload-Length":   strconv.Itoa(size),
		"Upload-Metadata": metadata,
	}, nil, 0)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp, resp.Header.Get("Location")
}

func (c tusClient) offset(loc string) int {
	resp, err := c.do("HEAD", loc, nil, nil, 0)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		c.t.Fatalf("HEAD status = %d", resp.StatusCode)
	}
	n, err := strconv.Atoi(resp.Header.Get("Upload-Offset"))
	if err != nil {
		c.t.Fatal(err)
	}
	return n
}

func (c tusClient) patch(loc string, offset int, data []byte) (*nethttp.Response, error) {
	return c.do("PATCH", loc, map[string]string{
		"Upload-Offset": strconv.Itoa(offset),
		"Content-Type":  "application/offset+octet-stream",
	}, bytes.NewReader(data), int64(len(data)))
}

// resume sends the rest of data from the offset the server reports. Right after a dropped
// connection the server may still be finishing the broken request: it can refuse the PATCH
// with 400 (ERR_UPLOAD_INTERRUPTED, lock still held) or 409 (the offset moved after the
// HEAD), so it reads the offset again and retries until the server has settled.
func (c tusClient) resume(loc string, data []byte) *nethttp.Response {
	c.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		off := c.offset(loc)
		r, err := c.patch(loc, off, data[off:])
		if err == nil && r.StatusCode == 204 {
			return r
		}
		if err == nil {
			r.Body.Close()
		}
		if err != nil || (r.StatusCode != 400 && r.StatusCode != 409) || time.Now().After(deadline) {
			c.t.Fatalf("resume at %d: %v %v", off, r, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// interrupt starts sending data and drops the connection after n bytes, until the server has kept a part of them. When
// the connection drops before the server read anything, nothing was sent as far as it knows: that attempt is made again.
func (c tusClient) interrupt(loc string, data []byte, n int) {
	c.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		r, err := c.do("PATCH", loc, map[string]string{"Upload-Offset": "0", "Content-Type": "application/offset+octet-stream"},
			&breakingReader{data: data, n: n}, int64(len(data)))
		if err == nil { // the server may answer the broken request before the client notices, but never accept it
			r.Body.Close()
			if r.StatusCode < 400 {
				c.t.Fatalf("interrupted patch: status %d", r.StatusCode)
			}
		}
		for range 10 { // the server may still be storing what it read
			if c.offset(loc) > 0 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	c.t.Fatal("the server never kept a part of the interrupted upload")
}

// breakingReader yields n bytes, then fails like a dropped connection.
type breakingReader struct {
	data []byte
	n    int
	pos  int
}

func (r *breakingReader) Read(p []byte) (int, error) {
	if r.pos >= r.n {
		return 0, errors.New("simulated network failure")
	}
	end := min(r.pos+len(p), r.n)
	n := copy(p, r.data[r.pos:end])
	r.pos += n
	return n, nil
}

func newUploadServer(t *testing.T) (e env, core *Core, srv *httptest.Server) {
	t.Helper()
	e = newEnv(t)
	core = e.open(t)
	t.Cleanup(func() { core.Close() })
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv = httptest.NewServer(withTestSession(t, core, h))
	t.Cleanup(srv.Close)
	return e, core, srv
}

func TestUploadResumeAfterInterruption(t *testing.T) {
	ctx := context.Background()
	e, core, srv := newUploadServer(t)
	sp, root := seedSpace(t, e, core)
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		t.Fatal(err)
	}
	c := tusClient{t: t, base: srv.URL}

	data := make([]byte, 3<<20+12345)
	rand.New(rand.NewSource(42)).Read(data)
	const chunk1 = 1 << 20

	resp, loc := c.create(len(data), meta("space_id", sp.ID, "parent_path", "/a", "filename", "report.bin"))
	if resp.StatusCode != 201 || loc == "" {
		t.Fatalf("create: %d %q", resp.StatusCode, loc)
	}

	// Chunk 1: completes normally.
	r1, err := c.patch(loc, 0, data[:chunk1])
	if err != nil || r1.StatusCode != 204 {
		t.Fatalf("patch 1: %v %v", r1, err)
	}
	r1.Body.Close()

	// Chunk 2: the connection drops after 300 KiB.
	if r2, err := c.do("PATCH", loc, map[string]string{
		"Upload-Offset": strconv.Itoa(chunk1),
		"Content-Type":  "application/offset+octet-stream",
	}, &breakingReader{data: data[chunk1:], n: 300 << 10}, int64(len(data)-chunk1)); err == nil {
		r2.Body.Close()
		t.Fatalf("interrupted patch unexpectedly succeeded")
	}

	// Resume: ask the server where it stands, then send the remainder.
	off := c.offset(loc)
	if off < chunk1 || off >= len(data) {
		t.Fatalf("offset after interruption = %d, want in [%d, %d)", off, chunk1, len(data))
	}
	// Nothing visible in the space while the upload is incomplete.
	if _, err := os.Stat(filepath.Join(root, "a", "report.bin")); err == nil {
		t.Fatal("partial file visible in the space")
	}
	r3 := c.resume(loc, data)
	r3.Body.Close()
	if got := r3.Header.Get(upload.PathHeader); got != "a/report.bin" {
		t.Fatalf("%s = %q", upload.PathHeader, got)
	}

	// The real file exists with the real name and identical bytes.
	got, err := os.ReadFile(filepath.Join(root, "a", "report.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("content differs (%d vs %d bytes)", len(got), len(data))
	}
	// The node exists.
	nodes, err := core.Spaces.ListNodes(ctx, sp.ID, "/a")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range nodes {
		if n.Name == "report.bin" && n.Size == int64(len(data)) {
			found = true
		}
	}
	if !found {
		t.Fatalf("node not indexed: %+v", nodes)
	}
	// No leftovers in the upload tmp dir nor temp files in the space.
	left, _ := os.ReadDir(filepath.Join(e.state, "tmp", "uploads"))
	if len(left) != 0 {
		t.Fatalf("leftover upload files: %v", left)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "a"))
	for _, en := range entries {
		if strings.HasPrefix(en.Name(), ".edrive-tmp-") {
			t.Fatalf("temp file left in the space: %s", en.Name())
		}
	}

	// Same name again: collision suffix.
	small := []byte("second upload")
	_, loc2 := c.create(len(small), meta("space_id", sp.ID, "parent_path", "/a", "filename", "report.bin"))
	r4, err := c.patch(loc2, 0, small)
	if err != nil || r4.StatusCode != 204 {
		t.Fatalf("second patch: %v %v", r4, err)
	}
	r4.Body.Close()
	if got := r4.Header.Get(upload.PathHeader); got != "a/report%20%281%29.bin" && got != "a/report%20(1).bin" {
		t.Fatalf("collision path header = %q", got)
	}
	if b, err := os.ReadFile(filepath.Join(root, "a", "report (1).bin")); err != nil || !bytes.Equal(b, small) {
		t.Fatalf("collision file: %q %v", b, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a", "report.bin")); !bytes.Equal(b, data) {
		t.Fatal("original was clobbered by the collision")
	}

	// Download with Range through the API.
	getURL := srv.URL + "/api/spaces/" + sp.ID + "/files?path=" + url.QueryEscape("/a/report.bin")
	req, _ := nethttp.NewRequest("GET", getURL, nil)
	req.Header.Set("Range", "bytes=10-19")
	gr, err := nethttp.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(gr.Body)
	gr.Body.Close()
	if gr.StatusCode != 206 || !bytes.Equal(body, data[10:20]) {
		t.Fatalf("range download: %d %v", gr.StatusCode, body)
	}
	if cr := gr.Header.Get("Content-Range"); cr != fmt.Sprintf("bytes 10-19/%d", len(data)) {
		t.Fatalf("Content-Range = %q", cr)
	}
}

func TestUploadRejectsBadRequests(t *testing.T) {
	e, core, srv := newUploadServer(t)
	sp, _ := seedSpace(t, e, core)
	c := tusClient{t: t, base: srv.URL}
	cases := []struct {
		name string
		meta string
		want int
	}{
		{"missing metadata", meta("space_id", sp.ID), 400},
		{"unknown space", meta("space_id", "nope", "parent_path", "/", "filename", "a"), 404},
		{"missing parent", meta("space_id", sp.ID, "parent_path", "/nope", "filename", "a"), 404},
		{"parent escape", meta("space_id", sp.ID, "parent_path", "/../..", "filename", "a"), 400},
		{"filename with slash", meta("space_id", sp.ID, "parent_path", "/", "filename", "a/b"), 400},
		{"filename dotdot", meta("space_id", sp.ID, "parent_path", "/", "filename", ".."), 400},
		{"reserved temp name", meta("space_id", sp.ID, "parent_path", "/", "filename", ".edrive-tmp-x"), 400},
	}
	for _, tc := range cases {
		resp, _ := c.create(10, tc.meta)
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}

func TestUploadMaxSize(t *testing.T) {
	e := newEnv(t)
	e.cfg.MaxUploadSize = 100
	core := e.open(t)
	defer core.Close()
	sp, _ := seedSpace(t, e, core)
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	c := tusClient{t: t, base: srv.URL}
	resp, _ := c.create(101, meta("space_id", sp.ID, "parent_path", "/", "filename", "big"))
	if resp.StatusCode != nethttp.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
	resp, _ = c.create(100, meta("space_id", sp.ID, "parent_path", "/", "filename", "ok"))
	if resp.StatusCode != 201 {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
}

func TestSpacesAPI(t *testing.T) {
	e, core, srv := newUploadServer(t)
	_ = core
	root := filepath.Join(e.data, "docs")
	writeFile(t, root, "sub/a.txt", "hello")

	post := func(path, body string) (*nethttp.Response, string) {
		resp, err := nethttp.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(b)
	}
	get := func(path string) (*nethttp.Response, string) {
		resp, err := nethttp.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(b)
	}

	if resp, _ := post("/api/spaces", `{"name":"x","root":`+strconv.Quote(t.TempDir())+`}`); resp.StatusCode != 400 {
		t.Fatalf("root outside data dir: %d", resp.StatusCode)
	}
	resp, body := post("/api/spaces", `{"name":"docs","root":`+strconv.Quote(root)+`}`)
	if resp.StatusCode != 201 {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	if resp, _ := post("/api/spaces", `{"name":"docs","root":`+strconv.Quote(root)+`}`); resp.StatusCode != 409 {
		t.Fatalf("duplicate: %d", resp.StatusCode)
	}
	_, list := get("/api/spaces")
	if !strings.Contains(list, `"name":"docs"`) || strings.Contains(list, "db_path") {
		t.Fatalf("list: %s", list)
	}
	id := between(body, `"id":"`, `"`)
	resp, scanBody := post("/api/spaces/"+id+"/scan", ``)
	if resp.StatusCode != 200 || !strings.Contains(scanBody, `"added":2`) {
		t.Fatalf("scan: %d %s", resp.StatusCode, scanBody)
	}
	_, nodes := get("/api/spaces/" + id + "/nodes?path=/sub")
	if !strings.Contains(nodes, `"path":"/sub/a.txt"`) || !strings.Contains(nodes, `"kind":"file"`) {
		t.Fatalf("nodes: %s", nodes)
	}
	if resp, _ := get("/api/spaces/" + id + "/nodes?path=/nope"); resp.StatusCode != 404 {
		t.Fatalf("missing path: %d", resp.StatusCode)
	}
	if resp, _ := get("/api/spaces/" + id + "/files?path=/../x"); resp.StatusCode != 400 {
		t.Fatalf("escape: %d", resp.StatusCode)
	}
	resp, content := get("/api/spaces/" + id + "/files?path=/sub/a.txt")
	if resp.StatusCode != 200 || content != "hello" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %q %q", resp.StatusCode, content, resp.Header.Get("Content-Disposition"))
	}
	if resp, _ := get("/api/spaces/" + id + "/files?path=/sub"); resp.StatusCode != 400 {
		t.Fatalf("directory download: %d", resp.StatusCode)
	}
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	j := strings.Index(s, b)
	if j < 0 {
		return ""
	}
	return s[:j]
}
