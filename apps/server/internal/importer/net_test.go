package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestPublicOnly(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "127.8.8.8", "10.0.0.1", "10.255.255.255", "172.16.5.4", "172.31.255.1", "192.168.1.1", "169.254.169.254",
		"0.0.0.0", "100.64.0.1", "224.0.0.1", "255.255.255.255", "240.0.0.1", "198.18.0.1",
		"::1", "::", "fc00::1", "fd12:3456::1", "fe80::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.1.2.3",
		"2002:7f00:0001::1", "2002:c0a8:0101::1", "64:ff9b::7f00:1",
	}
	for _, s := range blocked {
		if err := PublicOnly(netip.MustParseAddr(s)); !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("%s: err = %v, want ErrBlockedAddress", s, err)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "172.32.0.1", "2606:4700:4700::1111", "2002:0808:0808::1"} {
		if err := PublicOnly(netip.MustParseAddr(s)); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestValidateURL(t *testing.T) {
	for _, bad := range []string{
		"http://example.com/a.zip", "ftp://example.com/a.zip", "file:///etc/passwd", "https://", "https:///a.zip",
		"https://user:pw@example.com/a.zip", "example.com/a.zip", "javascript:alert(1)", "",
	} {
		if _, err := ValidateURL(bad, false); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := ValidateURL("https://example.com/a.zip?x=1", false); err != nil {
		t.Error(err)
	}
	if _, err := ValidateURL("http://example.com/a.zip", true); err != nil {
		t.Errorf("http with the setting: %v", err)
	}
	if _, err := ValidateURL("ftp://example.com/a.zip", true); err == nil {
		t.Error("ftp accepted with allowHTTP")
	}
}

// mapResolver answers every name from a table.
type mapResolver map[string][]string

func (m mapResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	ips, ok := m[host]
	if !ok {
		return nil, fmt.Errorf("no such host %s", host)
	}
	var out []netip.Addr
	for _, s := range ips {
		out = append(out, netip.MustParseAddr(s))
	}
	return out, nil
}

// serverPort returns the port of an httptest server.
func serverPort(t *testing.T, s *httptest.Server) string {
	t.Helper()
	_, port, err := net.SplitHostPort(s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestGuardedDialerRefusesPrivateAddresses(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	port := serverPort(t, srv)
	res := mapResolver{
		"loopback.example": {"127.0.0.1"},
		"private.example":  {"10.1.2.3"},
		"metadata.example": {"169.254.169.254"},
		"mixed.example":    {"93.184.216.34", "127.0.0.1"}, // one public and one private address: refused as a whole
		"v6.example":       {"::1"},
	}
	client := newClient(res, PublicOnly, true)
	for host := range res {
		_, err := client.Get("http://" + host + ":" + port + "/")
		if err == nil || !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("%s: err = %v, want ErrBlockedAddress", host, err)
		}
	}
	// An address typed as a literal is checked too.
	for _, lit := range []string{"127.0.0.1", "[::1]", "10.0.0.5", "169.254.169.254"} {
		if _, err := client.Get("http://" + lit + ":" + port + "/"); !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("literal %s: err = %v", lit, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("the server was reached %d times", hits.Load())
	}
}

func TestRedirectsAreCheckedAtEveryHop(t *testing.T) {
	var inner atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { inner.Add(1); _, _ = w.Write([]byte("secret")) }))
	defer target.Close()
	// A public-looking server redirects to a name that points inside the network.
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://internal.example:"+serverPort(t, target)+"/", http.StatusFound)
	}))
	defer front.Close()
	res := mapResolver{"front.example": {"127.0.0.1"}, "internal.example": {"127.0.0.1"}}
	// The policy lets the first hop through (as if its address were public) and refuses the second.
	var calls atomic.Int32
	policy := func(a netip.Addr) error {
		if calls.Add(1) == 1 {
			return nil
		}
		return PublicOnly(a)
	}
	client := newClient(res, policy, true)
	_, err := client.Get("http://front.example:" + serverPort(t, front) + "/")
	if !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("err = %v, want the redirect target refused", err)
	}
	if inner.Load() != 0 {
		t.Error("the internal server was reached through a redirect")
	}
}

func TestRedirectPolicy(t *testing.T) {
	client := newClient(mapResolver{}, PublicOnly, false)
	httpsReq := func(u string) *http.Request { r, _ := http.NewRequest("GET", u, nil); return r }
	via := []*http.Request{httpsReq("https://a.example/x")}
	if err := client.CheckRedirect(httpsReq("http://b.example/x"), via); err == nil {
		t.Error("a redirect from https to http was followed")
	}
	if err := client.CheckRedirect(httpsReq("https://b.example/x"), via); err != nil {
		t.Errorf("https to https: %v", err)
	}
	if err := client.CheckRedirect(httpsReq("file:///etc/passwd"), via); err == nil {
		t.Error("a redirect to file: was followed")
	}
	many := make([]*http.Request, maxRedirects)
	for i := range many {
		many[i] = httpsReq("https://a.example/x")
	}
	if err := client.CheckRedirect(httpsReq("https://b.example/x"), many); err == nil {
		t.Error("too many redirections were followed")
	}
}

// zipBytes builds a zip archive in memory.
func zipBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newTestDownloader(t *testing.T, mod ...func(*Downloader)) *Downloader {
	t.Helper()
	d := &Downloader{
		client: newClient(net.DefaultResolver, allowAll, true), dir: t.TempDir(), maxBytes: 1 << 30, allowHTTP: true,
		free: func(string) (int64, error) { return 1 << 40, nil }, stall: 5 * time.Second,
	}
	for _, m := range mod {
		m(d)
	}
	return d
}

func TestDownloaderRefusesPrivateServers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("the server was reached") }))
	defer srv.Close()
	d := newTestDownloader(t, func(d *Downloader) { d.client = newClient(net.DefaultResolver, PublicOnly, true) })
	_, err := d.Fetch(context.Background(), srv.URL+"/takeout.zip", nil)
	if !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("err = %v, want ErrBlockedAddress", err)
	}
	// https only unless the setting allows http.
	d = newTestDownloader(t, func(d *Downloader) { d.allowHTTP = false })
	if _, err := d.Fetch(context.Background(), srv.URL+"/takeout.zip", nil); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("http without the setting: err = %v", err)
	}
}

// rangeServer serves data and honours Range requests. When cut is set, the first request of a full download
// stops after that many bytes (a dropped connection).
type rangeServer struct {
	data    []byte
	cut     int
	mu      sync.Mutex
	ranges  []string
	cutDone bool
}

func (s *rangeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.ranges = append(s.ranges, r.Header.Get("Range"))
	cut := s.cut > 0 && !s.cutDone
	if cut {
		s.cutDone = true
	}
	s.mu.Unlock()
	w.Header().Set("ETag", `"v1"`)
	w.Header().Set("Content-Disposition", `attachment; filename="takeout-001.zip"`)
	if cut {
		w.Header().Set("Content-Length", strconv.Itoa(len(s.data)))
		_, _ = w.Write(s.data[:s.cut])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		panic(http.ErrAbortHandler) // closes the connection before the body is complete
	}
	http.ServeContent(w, r, "takeout-001.zip", time.Time{}, bytes.NewReader(s.data))
}

func TestDownloadResumesWithRange(t *testing.T) {
	data := zipBytes(t, map[string][]byte{"Takeout/Drive/a.bin": randomBytes(600 << 10)})
	rs := &rangeServer{data: data, cut: 200 << 10}
	srv := httptest.NewServer(rs)
	defer srv.Close()
	d := newTestDownloader(t)

	var last int64
	_, err := d.Fetch(context.Background(), srv.URL+"/a/takeout", func(done, total int64) { last = done })
	if err == nil {
		t.Fatal("the interrupted download succeeded")
	}
	if last == 0 || last >= int64(len(data)) {
		t.Fatalf("progress stopped at %d of %d", last, len(data))
	}

	got, err := d.Fetch(context.Background(), srv.URL+"/a/takeout", nil)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	b, err := os.ReadFile(got.Path)
	if err != nil || !bytes.Equal(b, data) {
		t.Fatalf("the resumed file differs (%d bytes, want %d): %v", len(b), len(data), err)
	}
	if got.Name != "takeout-001.zip" {
		t.Errorf("name = %q", got.Name)
	}
	rs.mu.Lock()
	ranges := append([]string(nil), rs.ranges...)
	rs.mu.Unlock()
	if len(ranges) != 2 || ranges[0] != "" || !strings.HasPrefix(ranges[1], "bytes=") || ranges[1] == "bytes=0-" {
		t.Errorf("Range headers = %q, want the second request to resume", ranges)
	}

	// A complete download is not fetched again.
	if _, err := d.Fetch(context.Background(), srv.URL+"/a/takeout", nil); err != nil {
		t.Fatal(err)
	}
	rs.mu.Lock()
	n := len(rs.ranges)
	rs.mu.Unlock()
	if n != 2 {
		t.Errorf("the server was asked %d times, want 2", n)
	}
}

func TestDownloadLimitsAndWrongContent(t *testing.T) {
	data := zipBytes(t, map[string][]byte{"a": randomBytes(300 << 10)})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>sign in</html>"))
		case "/sniffed": // a page served without a content type
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>sign in</body></html>"))
		case "/err":
			http.Error(w, "nope", http.StatusForbidden)
		case "/chunked": // no Content-Length: the real size is what counts
			w.Header().Set("Content-Type", "application/zip")
			for i := 0; i < len(data); i += 4096 {
				end := min(i+4096, len(data))
				_, _ = w.Write(data[i:end])
				w.(http.Flusher).Flush()
			}
		default:
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			_, _ = w.Write(data)
		}
	}))
	defer srv.Close()

	d := newTestDownloader(t, func(d *Downloader) { d.maxBytes = 100 << 10 })
	if _, err := d.Fetch(context.Background(), srv.URL+"/big", nil); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("announced size over the limit: err = %v", err)
	}
	if _, err := d.Fetch(context.Background(), srv.URL+"/chunked", nil); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("real size over the limit: err = %v", err)
	}
	d = newTestDownloader(t)
	for path, want := range map[string]string{"/page": "web page", "/sniffed": "web page", "/err": "403"} {
		if _, err := d.Fetch(context.Background(), srv.URL+path, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", path, err, want)
		}
	}
	// A destination without room is refused before anything is written.
	d = newTestDownloader(t, func(d *Downloader) { d.free = func(string) (int64, error) { return 10, nil } })
	if _, err := d.Fetch(context.Background(), srv.URL+"/big", nil); err == nil || !strings.Contains(err.Error(), "free space") {
		t.Errorf("no room: err = %v", err)
	}
	// And a stalled server is given up.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		_, _ = w.Write([]byte("PK\x03\x04"))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer slow.Close()
	d = newTestDownloader(t, func(d *Downloader) { d.stall = 200 * time.Millisecond })
	if _, err := d.Fetch(context.Background(), slow.URL+"/x", nil); err == nil || !strings.Contains(err.Error(), "stalled") {
		t.Errorf("stall: err = %v", err)
	}
}

func TestRewriteShareURL(t *testing.T) {
	cases := map[string]string{
		"https://www.dropbox.com/s/abc/takeout.zip?dl=0": "https://www.dropbox.com/s/abc/takeout.zip?dl=1",
		"https://dropbox.com/scl/fi/abc/t.zip?rlkey=k":   "https://dropbox.com/scl/fi/abc/t.zip?dl=1&rlkey=k",
		"https://example.com/t.zip?dl=0":                 "https://example.com/t.zip?dl=0",
	}
	for in, want := range cases {
		u, _ := ValidateURL(in, false)
		if got := rewriteShareURL(u).String(); got != want {
			t.Errorf("rewrite(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCacheKeyDoesNotLeakTheURL(t *testing.T) {
	k := cacheKey("https://example.com/secret-token-123")
	if strings.Contains(k, "secret") || filepath.Base(k) != k || len(k) != 16 {
		t.Errorf("key = %q", k)
	}
}

func TestPlainFilesFromAddresses(t *testing.T) {
	jpg := "\xff\xd8\xff\xe0 not really a picture"
	lastMod := time.Date(2021, 2, 3, 4, 5, 6, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/docs/report.txt": // the name comes from the path
			w.Header().Set("Last-Modified", lastMod.Format(http.TimeFormat))
			_, _ = w.Write([]byte("the report"))
		case "/get": // the name comes from Content-Disposition
			w.Header().Set("Content-Disposition", `attachment; filename="holiday.jpg"`)
			_, _ = w.Write([]byte(jpg))
		case "/docx": // a zip that is a document, not an archive to open
			w.Header().Set("Content-Disposition", `attachment; filename="letter.docx"`)
			_, _ = w.Write(zipBytes(t, map[string][]byte{"word/document.xml": []byte("<w/>")}))
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>sign in</html>"))
		}
	}))
	defer srv.Close()
	e := newTestEnv(t, func(c *Config) { c.AllowHTTP, c.Policy = true, allowAll })
	req := func(dry bool, paths ...string) Request {
		var urls []string
		for _, p := range paths {
			urls = append(urls, srv.URL+p)
		}
		return Request{Source: SourceSpec{Kind: domain.ImportModeURL, URLs: urls}, Rules: Rules{DriveSpace: "d", DriveFolder: "In"}, DryRun: dry}
	}
	sim := e.run(req(true, "/docs/report.txt", "/get", "/docx"))
	if sim.Job.Status != domain.ImportDone || sim.Report.Imported != 3 || sim.Report.Errors != 0 {
		t.Fatalf("simulation = %+v / %+v", sim.Job, sim.Report)
	}
	v := e.run(req(false, "/docs/report.txt", "/get", "/docx"))
	if v.Job.Status != domain.ImportDone || v.Report.Imported != 3 || v.Report.Errors != 0 {
		t.Fatalf("job = %+v report = %+v", v.Job, v.Report)
	}
	want := []string{"In/holiday.jpg", "In/letter.docx", "In/report.txt"}
	if got := e.spaces.paths("d"); !reflect.DeepEqual(got, want) {
		t.Errorf("stored:\n got %v\nwant %v", got, want)
	}
	if f := e.spaces.file("d", "In/report.txt"); f == nil || string(f.data) != "the report" || !f.mod.Equal(lastMod) {
		t.Errorf("report.txt = %+v", f)
	}
	if f := e.spaces.file("d", "In/holiday.jpg"); f == nil || string(f.data) != jpg {
		t.Errorf("holiday.jpg = %+v", f)
	}
	// A page instead of a file fails the job: nothing is imported.
	bad := e.run(req(false, "/page"))
	if bad.Job.Status != domain.ImportFailed || !strings.Contains(bad.Job.Error, "web page") {
		t.Errorf("page: %+v", bad.Job)
	}
}
