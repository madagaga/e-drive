//go:build load

package app

// Load and concurrency test of the whole server (real HTTP, real tus endpoint).
//
//	go test -tags load -run Load -v -timeout 30m ./internal/app
//
// Sizes come from environment variables (defaults in parentheses):
//
//	LOAD_FILES (50000)       small files of the big space "A"
//	LOAD_FOLDERS (2000)      folders of A (depth <= 6)
//	LOAD_BIG_FILES (3)       big files per space
//	LOAD_BIG_MB (50)         size of a big file
//	LOAD_FILES_B (5000)      files of the second space "B" (folders = files/25)
//	LOAD_UPLOADERS (4)       tus clients
//	LOAD_BROWSERS (8)        browsing / mutating clients
//	LOAD_DOWNLOADERS (2)     clients reading big files with Range requests
//	LOAD_BIG_EVERY (5)       every n-th upload of a client is a 20 MB one (others: 100 KB)
//	LOAD_STEADY_SECONDS (10) how long the clients run between the two scans
//	LOAD_MOD_PERCENT (1)     share of the files changed on disk before the incremental scan
//	LOAD_MAX_HEAP_MB (256)   threshold for the peak HeapInuse
//	LOAD_MINISCAN (1)        0 disables the mini-scan of opened folders
//	LOAD_DIR               base directory (default: a temp dir)

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/upload"
)

// ---- parameters ------------------------------------------------------------

type loadParams struct {
	files, folders, bigFiles, bigMB  int
	filesB                           int
	uploaders, browsers, downloaders int
	bigEvery, modPercent, maxHeapMB  int
	steady                           time.Duration
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func loadParamsFromEnv() loadParams {
	return loadParams{
		files: envInt("LOAD_FILES", 50000), folders: envInt("LOAD_FOLDERS", 2000),
		bigFiles: envInt("LOAD_BIG_FILES", 3), bigMB: envInt("LOAD_BIG_MB", 50),
		filesB:    envInt("LOAD_FILES_B", 5000),
		uploaders: envInt("LOAD_UPLOADERS", 4), browsers: envInt("LOAD_BROWSERS", 8), downloaders: envInt("LOAD_DOWNLOADERS", 2),
		bigEvery: max(1, envInt("LOAD_BIG_EVERY", 5)), modPercent: max(1, envInt("LOAD_MOD_PERCENT", 1)),
		maxHeapMB: envInt("LOAD_MAX_HEAP_MB", 256),
		steady:    time.Duration(envInt("LOAD_STEADY_SECONDS", 10)) * time.Second,
	}
}

// ---- deterministic content -------------------------------------------------

// patByte is byte off of the pseudo-random content identified by seed.
func patByte(seed, off int64) byte {
	return byte((uint64(off)*2654435761)>>13) + byte(seed*131)
}

// patReader streams the bytes [off, end) of the content identified by seed.
type patReader struct{ seed, off, end int64 }

func (r *patReader) Read(p []byte) (int, error) {
	if r.off >= r.end {
		return 0, io.EOF
	}
	n := min(int64(len(p)), r.end-r.off)
	for i := int64(0); i < n; i++ {
		p[i] = patByte(r.seed, r.off+i)
	}
	r.off += n
	return int(n), nil
}

// verifyPattern checks that r yields exactly the bytes [off, off+n) of the content of seed.
func verifyPattern(r io.Reader, seed, off, n int64) error {
	buf := make([]byte, 64<<10)
	var pos int64
	for {
		m, err := r.Read(buf)
		for i := 0; i < m; i++ {
			if buf[i] != patByte(seed, off+pos+int64(i)) {
				return fmt.Errorf("byte %d differs", off+pos+int64(i))
			}
		}
		pos += int64(m)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if pos != n {
		return fmt.Errorf("read %d bytes, want %d", pos, n)
	}
	return nil
}

// ---- data tree -------------------------------------------------------------

type seedFile struct {
	rel  string // slash-separated, relative to the space root
	idx  int
	size int64
}

type loadSpace struct {
	tag, mount, id, root string
	folders              []string // relative paths, "" is the root
	files                []seedFile
	bigs                 []seedFile
}

var (
	folderWords = []string{"Photos été", "Vacances", "Résumés", "Café Crème", "Mañana", "Projets 2024", "Déclarations", "Musique", "Où ça", "Œuvres", "Zoë", "Façade"}
	fileWords   = []string{"Rapport", "Résumé", "Photo été", "Facture", "Café", "Señor", "Naïve", "Compte rendu", "IMG", "Déclaration"}
	fileExts    = []string{".txt", ".jpg", ".pdf", ".docx", ".md", ".csv"}
	searchWords = []string{"rapport", "résumé", "resume", "été", "photo", "facture", "café", "cafe", "señor", "naive", "img", "déclaration", "vacances", "musique", "0012", "0345", "9"}
)

const (
	uploadsDir = "Uploads"
	bigDir     = "Média volumineux"
	maxDepth   = 6
)

func smallSize(idx int) int64 { return 20 + int64(idx*37)%3000 }

func genTree(t *testing.T, sp *loadSpace, nFiles, nFolders, nBig, bigMB int, rng *rand.Rand) {
	t.Helper()
	sp.folders = []string{""}
	depth := []int{0}
	mk := func(rel string) {
		if err := os.MkdirAll(filepath.Join(sp.root, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= nFolders; i++ {
		var p int
		for {
			p = rng.Intn(len(sp.folders))
			if depth[p] < maxDepth {
				break
			}
		}
		rel := path.Join(sp.folders[p], fmt.Sprintf("%s %03d", folderWords[rng.Intn(len(folderWords))], i))
		sp.folders = append(sp.folders, rel)
		depth = append(depth, depth[p]+1)
		mk(rel)
	}
	for _, extra := range []string{uploadsDir, bigDir} {
		sp.folders = append(sp.folders, extra)
		mk(extra)
	}
	for i := 0; i < nFiles; i++ {
		dir := sp.folders[rng.Intn(len(sp.folders)-2)] // not the two special folders
		name := fmt.Sprintf("%s %05d%s", fileWords[rng.Intn(len(fileWords))], i, fileExts[rng.Intn(len(fileExts))])
		sp.files = append(sp.files, seedFile{rel: path.Join(dir, name), idx: i, size: smallSize(i)})
	}
	for i := 0; i < nBig; i++ {
		sp.bigs = append(sp.bigs, seedFile{rel: path.Join(bigDir, fmt.Sprintf("big-%d.bin", i)), idx: 1_000_000 + i, size: int64(bigMB) << 20})
	}
	writeSeed := func(f seedFile) error {
		fh, err := os.Create(filepath.Join(sp.root, filepath.FromSlash(f.rel)))
		if err != nil {
			return err
		}
		if _, err := io.Copy(fh, &patReader{seed: int64(f.idx), end: f.size}); err != nil {
			fh.Close()
			return err
		}
		return fh.Close()
	}
	ch := make(chan seedFile, 256)
	var wg sync.WaitGroup
	var firstErr atomic.Value
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range ch {
				if err := writeSeed(f); err != nil {
					firstErr.CompareAndSwap(nil, err)
				}
			}
		}()
	}
	for _, f := range sp.files {
		ch <- f
	}
	for _, f := range sp.bigs {
		ch <- f
	}
	close(ch)
	wg.Wait()
	if err := firstErr.Load(); err != nil {
		t.Fatalf("seed %s: %v", sp.tag, err)
	}
}

// ---- log capture -----------------------------------------------------------

type logState struct {
	mu      sync.Mutex
	counts  map[slog.Level]int
	bad     []string
	warns   map[string]int
	samples map[string]string
}

type logCapture struct {
	st    *logState
	attrs []slog.Attr
}

func (h *logCapture) Enabled(context.Context, slog.Level) bool { return true }

func (h *logCapture) Handle(_ context.Context, r slog.Record) error {
	var sb strings.Builder
	sb.WriteString(r.Message)
	add := func(a slog.Attr) bool {
		sb.WriteString(" " + a.Key + "=" + a.Value.String())
		return true
	}
	for _, a := range h.attrs {
		add(a)
	}
	r.Attrs(add)
	text := sb.String()
	lower := strings.ToLower(text)
	h.st.mu.Lock()
	defer h.st.mu.Unlock()
	h.st.counts[r.Level]++
	if strings.Contains(lower, "database is locked") || strings.Contains(lower, "sqlite_busy") ||
		strings.Contains(lower, "sqlite_locked") || strings.Contains(lower, "database table is locked") {
		if len(h.st.bad) < 20 {
			h.st.bad = append(h.st.bad, text)
		}
	}
	if r.Level >= slog.LevelWarn {
		key := r.Level.String() + " " + r.Message
		h.st.warns[key]++
		if _, ok := h.st.samples[key]; !ok {
			h.st.samples[key] = text
		}
	}
	return nil
}

func (h *logCapture) WithAttrs(a []slog.Attr) slog.Handler {
	return &logCapture{st: h.st, attrs: append(append([]slog.Attr{}, h.attrs...), a...)}
}

func (h *logCapture) WithGroup(string) slog.Handler { return h }

// ---- statistics ------------------------------------------------------------

const (
	phaseFirstScan  = 0
	phaseSteady     = 1
	phaseSecondScan = 2
	phaseWindDown   = 3
)

var phaseNames = []string{"first scan of A", "steady", "second scan", "wind down"}

type collector struct {
	mu        sync.Mutex
	lat       map[string][]time.Duration // label
	latDetail map[string][]time.Duration // label/space/phase
	status    map[string]map[string]int  // label -> status key -> count
	// statusPhase is status counted by label@phase.
	statusPhase map[string]map[string]int
	unexpected  []string
	isolation   []string
	fiveXX      int
	failures    []string // content mismatches and the like
}

func newCollector() *collector {
	return &collector{lat: map[string][]time.Duration{}, latDetail: map[string][]time.Duration{}, status: map[string]map[string]int{}, statusPhase: map[string]map[string]int{}}
}

// mutationTable shows, per phase, how many mutations succeeded or were refused with 409 scan_running.
func (c *collector) mutationTable() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var sb strings.Builder
	for _, ph := range phaseNames {
		ok, busy := 0, 0
		for _, l := range []string{"rename", "move", "trash", "restore", "upload_final"} {
			m := c.statusPhase[l+"@"+ph]
			for k, n := range m {
				switch {
				case k == "409 scan_running":
					busy += n
				case strings.HasPrefix(k, "2"):
					ok += n
				}
			}
		}
		fmt.Fprintf(&sb, "  %-16s mutations ok=%d refused(scan_running)=%d\n", ph, ok, busy)
	}
	return sb.String()
}

func (c *collector) fail(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.failures) < 30 {
		c.failures = append(c.failures, fmt.Sprintf(format, args...))
	}
}

func isScanRunningBody(body []byte) bool {
	s := string(body)
	return strings.Contains(s, "scan_running") || strings.Contains(s, "already running") || strings.Contains(s, "is busy (")
}

type resp struct {
	status int
	body   []byte
	hdr    http.Header
	err    error
}

type loadEnv struct {
	t     *testing.T
	p     loadParams
	core  *Core
	base  string
	hc    *http.Client
	col   *collector
	phase atomic.Int32
	stop  atomic.Bool
	A, B  *loadSpace

	counter atomic.Int64
	upMu    sync.Mutex
	uploads map[string]upRec // key: tag/path
	upFail  atomic.Int64     // uploads that did not complete

	scanRefused atomic.Int64
}

type upRec struct {
	sp   *loadSpace
	path string
	seed int64
	size int64
}

func (l *loadEnv) running() bool { return !l.stop.Load() }

func (l *loadEnv) other(sp *loadSpace) *loadSpace {
	if sp == l.A {
		return l.B
	}
	return l.A
}

func (l *loadEnv) record(label string, sp *loadSpace, status int, body []byte, d time.Duration, err error) {
	tag := "-"
	if sp != nil {
		tag = sp.tag
	}
	phase := int(l.phase.Load())
	scanRunning := status == http.StatusConflict && isScanRunningBody(body)
	var key string
	expected := true
	switch {
	case err != nil:
		key, expected = "transport", false
	case status >= 200 && status < 300:
		key = strconv.Itoa(status)
	case scanRunning:
		key = "409 scan_running"
	case status == http.StatusNotFound && phase == phaseFirstScan && tag == "A":
		key = "404 not_indexed_yet"
	default:
		key, expected = strconv.Itoa(status), false
	}
	c := l.col
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lat[label] = append(c.lat[label], d)
	dk := label + "/" + tag + "/" + phaseNames[phase]
	c.latDetail[dk] = append(c.latDetail[dk], d)
	if c.status[label] == nil {
		c.status[label] = map[string]int{}
	}
	c.status[label][key]++
	pk := label + "@" + phaseNames[phase]
	if c.statusPhase[pk] == nil {
		c.statusPhase[pk] = map[string]int{}
	}
	c.statusPhase[pk][key]++
	if status >= 500 {
		c.fiveXX++
	}
	if !expected && len(c.unexpected) < 30 {
		msg := string(body)
		if len(msg) > 160 {
			msg = msg[:160]
		}
		c.unexpected = append(c.unexpected, fmt.Sprintf("%s [%s] %s err=%v body=%q", label, tag, key, err, msg))
	}
	if scanRunning && sp != nil && strings.Contains(string(body), l.other(sp).id) && len(c.isolation) < 10 {
		c.isolation = append(c.isolation, fmt.Sprintf("%s on %s refused because of the other space: %s", label, tag, body))
	}
}

// do performs one request. rd may be nil; clen is the body length for streamed bodies.
func (l *loadEnv) do(label string, sp *loadSpace, method, target string, rd io.Reader, clen int64, hdr ...string) resp {
	if !strings.HasPrefix(target, "http") {
		target = l.base + target
	}
	req, err := http.NewRequest(method, target, rd)
	if err != nil {
		l.t.Fatal(err)
	}
	if rd != nil {
		req.ContentLength = clen
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	start := time.Now()
	res, err := l.hc.Do(req)
	var out resp
	if err == nil {
		out.status, out.hdr = res.StatusCode, res.Header
		out.body, err = io.ReadAll(io.LimitReader(res.Body, 16<<20))
		res.Body.Close()
	}
	out.err = err
	l.record(label, sp, out.status, out.body, time.Since(start), err)
	return out
}

func (l *loadEnv) jsonCall(label string, sp *loadSpace, method, target string, body any) resp {
	if body == nil {
		return l.do(label, sp, method, target, nil, 0)
	}
	b, _ := json.Marshal(body)
	return l.do(label, sp, method, target, bytes.NewReader(b), int64(len(b)), "Content-Type", "application/json")
}

func (sp *loadSpace) api(suffix string) string { return "/api/spaces/" + sp.id + suffix }

func pathQuery(p string) string { return url.Values{"path": {"/" + p}}.Encode() }

// ---- scans -----------------------------------------------------------------

type scanRes struct {
	Added, Updated, Removed, Missing, Moved, Unchanged, Pending int
	DurationMs                                                  int64 `json:"duration_ms"`
}

func (s scanRes) String() string {
	return fmt.Sprintf("added=%d updated=%d removed=%d missing=%d moved=%d unchanged=%d pending=%d", s.Added, s.Updated, s.Removed, s.Missing, s.Moved, s.Unchanged, s.Pending)
}

func (s scanRes) changes() int {
	return s.Added + s.Updated + s.Removed + s.Missing + s.Moved + s.Pending
}

// scan runs a full scan over HTTP, retrying while another scan or a mini-scan
// of the same space holds the lock (409 scan_running). It returns the wall time.
func (l *loadEnv) scan(sp *loadSpace) (scanRes, time.Duration) {
	start := time.Now()
	for {
		r := l.jsonCall("scan", sp, "POST", sp.api("/scan"), map[string]any{})
		if r.err != nil {
			l.t.Fatalf("scan %s: %v", sp.tag, r.err)
		}
		if r.status == http.StatusConflict && isScanRunningBody(r.body) {
			l.scanRefused.Add(1)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if r.status != 200 {
			l.t.Errorf("scan %s: status %d: %s", sp.tag, r.status, r.body)
			return scanRes{}, time.Since(start)
		}
		var res scanRes
		if err := json.Unmarshal(r.body, &res); err != nil {
			l.t.Fatalf("scan %s: %v", sp.tag, err)
		}
		return res, time.Since(start)
	}
}

// ---- clients ---------------------------------------------------------------

type nodeItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Favorite bool   `json:"favorite"`
}

type own struct {
	rel     string
	idx     int
	size    int64
	trashID string
}

type browser struct {
	l     *loadEnv
	k     int
	rng   *rand.Rand
	owned map[*loadSpace][]*own
	last  map[*loadSpace][]nodeItem
	favs  map[string]bool
}

func (l *loadEnv) newBrowser(k int) *browser {
	b := &browser{l: l, k: k, rng: rand.New(rand.NewSource(int64(k + 1))),
		owned: map[*loadSpace][]*own{}, last: map[*loadSpace][]nodeItem{}, favs: map[string]bool{}}
	for _, sp := range []*loadSpace{l.A, l.B} {
		for _, f := range sp.files {
			// Files changed on disk by the test (idx%step == step-1) are never touched by the clients.
			if f.idx%l.modStep() != l.modStep()-1 && f.idx%l.p.browsers == k {
				b.owned[sp] = append(b.owned[sp], &own{rel: f.rel, idx: f.idx, size: f.size})
			}
		}
	}
	return b
}

func (l *loadEnv) modStep() int { return 100 / min(100, l.p.modPercent) }

func (b *browser) run() {
	for b.l.running() {
		sp := b.l.A
		if b.rng.Intn(100) < 35 {
			sp = b.l.B
		}
		switch r := b.rng.Intn(100); {
		case r < 35:
			b.browse(sp)
		case r < 50:
			b.search(sp)
		case r < 60:
			b.favorite(sp)
		case r < 68:
			b.rename(sp)
		case r < 76:
			b.move(sp)
		case r < 84:
			b.trash(sp)
		case r < 92:
			b.restore(sp)
		default:
			b.rangeRead(sp)
		}
	}
}

func (b *browser) browse(sp *loadSpace) {
	folder := sp.folders[b.rng.Intn(len(sp.folders))]
	r := b.l.do("browse", sp, "GET", sp.api("/nodes?"+pathQuery(folder)), nil, 0)
	if r.status != 200 {
		return
	}
	var out struct {
		Items []nodeItem `json:"items"`
	}
	if err := json.Unmarshal(r.body, &out); err != nil {
		b.l.col.fail("browse: bad JSON: %v", err)
		return
	}
	b.last[sp] = out.Items
}

func (b *browser) search(sp *loadSpace) {
	q := searchWords[b.rng.Intn(len(searchWords))]
	target := "/api/search?q=" + url.QueryEscape(q) + "&limit=50"
	if b.rng.Intn(3) == 0 {
		target += "&space=" + sp.id
	}
	b.l.do("search", sp, "GET", target, nil, 0)
}

func (b *browser) favorite(sp *loadSpace) {
	var files []nodeItem
	for _, it := range b.last[sp] {
		if it.Kind == domain.KindFile {
			files = append(files, it)
		}
	}
	if len(files) == 0 {
		b.browse(sp)
		return
	}
	it := files[b.rng.Intn(len(files))]
	method := "PUT"
	if b.favs[it.ID] {
		method = "DELETE"
	}
	r := b.l.do("favorite", sp, method, sp.api("/favorites/"+it.ID), nil, 0)
	if r.status == 204 {
		b.favs[it.ID] = method == "PUT"
	}
}

// pick returns a random owned file that is not in the trash.
func (b *browser) pick(sp *loadSpace, trashed bool) *own {
	list := b.owned[sp]
	for i := 0; i < 20 && len(list) > 0; i++ {
		o := list[b.rng.Intn(len(list))]
		if (o.trashID != "") == trashed {
			return o
		}
	}
	return nil
}

func (b *browser) rename(sp *loadSpace) {
	o := b.pick(sp, false)
	if o == nil {
		return
	}
	name := fmt.Sprintf("Renommé %d-%d%s", b.k, b.l.counter.Add(1), path.Ext(o.rel))
	r := b.l.jsonCall("rename", sp, "PATCH", sp.api("/nodes"), map[string]any{"path": "/" + o.rel, "name": name})
	if r.status == 200 {
		o.rel = b.newPath(r, o.rel)
	}
}

func (b *browser) move(sp *loadSpace) {
	o := b.pick(sp, false)
	if o == nil {
		return
	}
	dest := sp.folders[b.rng.Intn(len(sp.folders))]
	r := b.l.jsonCall("move", sp, "PATCH", sp.api("/nodes"), map[string]any{"path": "/" + o.rel, "parent_path": "/" + dest})
	if r.status == 200 {
		o.rel = b.newPath(r, o.rel)
	}
}

func (b *browser) newPath(r resp, old string) string {
	var out struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(r.body, &out); err != nil || out.Path == "" {
		b.l.col.fail("bad mutation response for %q: %s", old, r.body)
		return old
	}
	return strings.TrimPrefix(out.Path, "/")
}

func (b *browser) trash(sp *loadSpace) {
	o := b.pick(sp, false)
	if o == nil {
		return
	}
	r := b.l.do("trash", sp, "DELETE", sp.api("/nodes?"+pathQuery(o.rel)), nil, 0)
	if r.status == 200 {
		var out struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(r.body, &out); err != nil || out.ID == "" {
			b.l.col.fail("bad trash response for %q: %s", o.rel, r.body)
			return
		}
		o.trashID = out.ID
	}
}

func (b *browser) restore(sp *loadSpace) {
	o := b.pick(sp, true)
	if o == nil {
		return
	}
	r := b.l.do("restore", sp, "POST", sp.api("/trash/"+o.trashID+"/restore"), nil, 0)
	if r.status == 200 {
		o.rel = b.newPath(r, o.rel)
		o.trashID = ""
	}
}

func (b *browser) rangeRead(sp *loadSpace) {
	o := b.pick(sp, false)
	if o == nil {
		return
	}
	r := b.l.do("download_range", sp, "GET", sp.api("/files?"+pathQuery(o.rel)), nil, 0, "Range", "bytes=0-15")
	if r.status == http.StatusPartialContent {
		if err := verifyPattern(bytes.NewReader(r.body), int64(o.idx), 0, 16); err != nil {
			b.l.col.fail("range read of %q: %v", o.rel, err)
		}
	}
}

// downloader reads the big files with Range requests (and sometimes whole).
func (l *loadEnv) downloader(k int) {
	rng := rand.New(rand.NewSource(int64(5000 + k)))
	for l.running() {
		sp := l.A
		if rng.Intn(100) < 35 {
			sp = l.B
		}
		if len(sp.bigs) == 0 {
			return
		}
		bf := sp.bigs[rng.Intn(len(sp.bigs))]
		off, n := int64(0), bf.size
		var hdr []string
		label := "download_full"
		if rng.Intn(8) != 0 {
			n = 1 << 20
			off = rng.Int63n(bf.size - n)
			hdr = []string{"Range", fmt.Sprintf("bytes=%d-%d", off, off+n-1)}
			label = "download_range_big"
		}
		l.streamGet(label, sp, sp.api("/files?"+pathQuery(bf.rel)), hdr, int64(bf.idx), off, n)
	}
}

func (l *loadEnv) streamGet(label string, sp *loadSpace, target string, hdr []string, seed, off, n int64) {
	req, _ := http.NewRequest("GET", l.base+target, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	start := time.Now()
	res, err := l.hc.Do(req)
	if err != nil {
		l.record(label, sp, 0, nil, time.Since(start), err)
		return
	}
	var body []byte
	status := res.StatusCode
	if status == 200 || status == 206 {
		if err := verifyPattern(res.Body, seed, off, n); err != nil {
			l.col.fail("%s %s: %v", label, target, err)
		}
	} else {
		body, _ = io.ReadAll(io.LimitReader(res.Body, 4096))
	}
	res.Body.Close()
	l.record(label, sp, status, body, time.Since(start), nil)
}

// ---- uploads ---------------------------------------------------------------

const tusChunk = 4 << 20

func tusMeta(kv ...string) string { return meta(kv...) }

func (l *loadEnv) uploader(k int) {
	rng := rand.New(rand.NewSource(int64(1000 + k)))
	for seq := 1; l.running(); seq++ {
		sp := l.A
		if rng.Intn(100) < 30 {
			sp = l.B
		}
		size := int64(100<<10) + int64(rng.Intn(1000))
		if seq%l.p.bigEvery == 0 {
			size = 20<<20 + int64(rng.Intn(1000))
		}
		var parent, name, conflict string
		switch rng.Intn(3) {
		case 0: // root: goes to the Inbox
			name = fmt.Sprintf("Reçu été %d-%d.bin", k, seq)
		case 1:
			parent, name = uploadsDir, fmt.Sprintf("Scan %d-%d.bin", k, seq)
		default:
			conflict = "replace"
			if rng.Intn(2) == 0 {
				parent = uploadsDir
			}
			name = fmt.Sprintf("Remplacé %d.bin", k)
		}
		l.tus(sp, parent, name, conflict, int64(k*100000+seq), size)
	}
}

func (l *loadEnv) tus(sp *loadSpace, parent, name, conflict string, seed, size int64) {
	kv := []string{"space_id", sp.id, "parent_path", parent, "filename", name}
	if conflict != "" {
		kv = append(kv, "on_conflict", conflict)
	}
	r := l.do("upload_create", sp, "POST", "/api/uploads/", nil, 0,
		"Tus-Resumable", "1.0.0", "Upload-Length", strconv.FormatInt(size, 10), "Upload-Metadata", tusMeta(kv...))
	if r.err != nil || r.status != http.StatusCreated {
		l.upFail.Add(1)
		return
	}
	loc := r.hdr.Get("Location")
	for off := int64(0); off < size; {
		n := min(int64(tusChunk), size-off)
		label := "upload_patch"
		if off+n == size {
			label = "upload_final"
		}
		p := l.do(label, sp, "PATCH", loc, &patReader{seed: seed, off: off, end: off + n}, n,
			"Tus-Resumable", "1.0.0", "Upload-Offset", strconv.FormatInt(off, 10), "Content-Type", "application/offset+octet-stream")
		if p.err != nil || p.status != http.StatusNoContent {
			l.upFail.Add(1)
			return
		}
		off += n
		if label == "upload_final" {
			final, err := url.PathUnescape(p.hdr.Get(upload.PathHeader))
			if err != nil || final == "" {
				l.col.fail("upload %s: bad %s header %q", name, upload.PathHeader, p.hdr.Get(upload.PathHeader))
				return
			}
			l.upMu.Lock()
			l.uploads[sp.tag+"/"+final] = upRec{sp: sp, path: final, seed: seed, size: size}
			l.upMu.Unlock()
		}
	}
}

// ---- changes made behind the server's back ----------------------------------

type diskChange struct{ modified, deleted, added int }

// changeDisk modifies, deletes and adds files directly on disk (about modPercent of the files).
func (l *loadEnv) changeDisk(sp *loadSpace, rng *rand.Rand) diskChange {
	var ch diskChange
	step := l.modStep()
	n := 0
	for _, f := range sp.files {
		if f.idx%step != step-1 {
			continue
		}
		p := filepath.Join(sp.root, filepath.FromSlash(f.rel))
		switch n % 3 {
		case 0: // grow
			fh, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				l.t.Fatal(err)
			}
			_, _ = fh.WriteString("appended behind the server's back")
			fh.Close()
			ch.modified++
		case 1:
			if err := os.Remove(p); err != nil {
				l.t.Fatal(err)
			}
			ch.deleted++
		}
		n++
	}
	for i := 0; i < len(sp.files)/step; i++ {
		dir := sp.folders[rng.Intn(len(sp.folders)-2)]
		p := filepath.Join(sp.root, filepath.FromSlash(dir), fmt.Sprintf("Nouveau dépôt %05d.txt", i))
		if err := os.WriteFile(p, []byte("new on disk"), 0o644); err != nil {
			l.t.Fatal(err)
		}
		ch.added++
	}
	return ch
}

// ---- verification ----------------------------------------------------------

func diskTree(t *testing.T, sp *loadSpace) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(sp.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(sp.root, p)
		if rel == "." {
			return nil
		}
		if d.Name() == scan.VaultDir {
			return filepath.SkipDir
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out[rel] = domain.KindFolder
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[rel] = fmt.Sprintf("%s %d", domain.KindFile, info.Size())
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", sp.tag, err)
	}
	return out
}

func indexTree(t *testing.T, core *Core, sp *loadSpace) map[string]string {
	t.Helper()
	out := map[string]string{}
	var rec func(dir string)
	rec = func(dir string) {
		nodes, err := core.Spaces.ListNodes(context.Background(), sp.id, dir)
		if err != nil {
			t.Fatalf("ListNodes(%q): %v", dir, err)
		}
		for _, n := range nodes {
			p := path.Join(dir, n.Name)
			if n.Kind == domain.KindFolder {
				out[p] = domain.KindFolder
				rec(p)
			} else {
				out[p] = fmt.Sprintf("%s %d", domain.KindFile, n.Size)
			}
		}
	}
	rec("")
	return out
}

func diffTrees(disk, idx map[string]string) []string {
	var d []string
	for p, v := range disk {
		if iv, ok := idx[p]; !ok {
			d = append(d, "not indexed: "+p+" ("+v+")")
		} else if iv != v {
			d = append(d, fmt.Sprintf("differs: %s disk=%q index=%q", p, v, iv))
		}
	}
	for p := range idx {
		if _, ok := disk[p]; !ok {
			d = append(d, "indexed but not on disk: "+p)
		}
	}
	sort.Strings(d)
	return d
}

// ---- summary ---------------------------------------------------------------

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	i := int(float64(len(d))*p/100+0.999999) - 1
	return d[max(0, min(len(d)-1, i))]
}

func sortedCopy(d []time.Duration) []time.Duration {
	c := append([]time.Duration(nil), d...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f", float64(d.Microseconds())/1000) }

func (c *collector) table() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var sb strings.Builder
	labels := make([]string, 0, len(c.lat))
	for k := range c.lat {
		labels = append(labels, k)
	}
	sort.Strings(labels)
	fmt.Fprintf(&sb, "%-22s %8s %9s %9s %9s %9s  %s\n", "endpoint", "count", "p50 ms", "p95 ms", "p99 ms", "max ms", "statuses")
	for _, k := range labels {
		d := sortedCopy(c.lat[k])
		var st []string
		keys := make([]string, 0)
		for s := range c.status[k] {
			keys = append(keys, s)
		}
		sort.Strings(keys)
		for _, s := range keys {
			st = append(st, fmt.Sprintf("%s:%d", s, c.status[k][s]))
		}
		fmt.Fprintf(&sb, "%-22s %8d %9s %9s %9s %9s  %s\n", k, len(d), ms(pct(d, 50)), ms(pct(d, 95)), ms(pct(d, 99)), ms(d[len(d)-1]), strings.Join(st, " "))
	}
	return sb.String()
}

func (c *collector) phaseTable(labels ...string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var sb strings.Builder
	fmt.Fprintf(&sb, "%-34s %8s %9s %9s %9s\n", "endpoint/space/phase", "count", "p50 ms", "p95 ms", "p99 ms")
	keys := make([]string, 0)
	for k := range c.latDetail {
		for _, l := range labels {
			if strings.HasPrefix(k, l+"/") {
				keys = append(keys, k)
			}
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		d := sortedCopy(c.latDetail[k])
		fmt.Fprintf(&sb, "%-34s %8d %9s %9s %9s\n", k, len(d), ms(pct(d, 50)), ms(pct(d, 95)), ms(pct(d, 99)))
	}
	return sb.String()
}

func dbSizes(stateDir string) string {
	var sb strings.Builder
	var total int64
	_ = filepath.WalkDir(stateDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		if strings.Contains(d.Name(), ".db") {
			rel, _ := filepath.Rel(stateDir, p)
			fmt.Fprintf(&sb, "  %-60s %8.1f MiB\n", filepath.ToSlash(rel), float64(info.Size())/(1<<20))
		}
		return nil
	})
	fmt.Fprintf(&sb, "  (whole state dir: %.1f MiB)\n", float64(total)/(1<<20))
	return sb.String()
}

func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

// ---- the test --------------------------------------------------------------

func TestLoad(t *testing.T) {
	p := loadParamsFromEnv()
	baseDir := os.Getenv("LOAD_DIR")
	if baseDir == "" {
		baseDir = t.TempDir()
	} else if err := os.MkdirAll(baseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	baselineGoroutines := runtime.NumGoroutine()
	ctx := context.Background()
	var summary strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&summary, format+"\n", args...) }

	e := env{state: filepath.Join(baseDir, "state"), data: filepath.Join(baseDir, "data")}
	e.cfg = newEnvConfig(e)
	e.cfg.MiniScan = envInt("LOAD_MINISCAN", 1) != 0 // on by default, like in production

	// --- data trees
	rng := rand.New(rand.NewSource(20260101))
	A := &loadSpace{tag: "A", mount: "hdA", root: filepath.Join(e.data, "hdA")}
	B := &loadSpace{tag: "B", mount: "hdB", root: filepath.Join(e.data, "hdB")}
	t0 := time.Now()
	genTree(t, A, p.files, p.folders, p.bigFiles, p.bigMB, rng)
	genTree(t, B, p.filesB, max(10, p.filesB/25), p.bigFiles, p.bigMB, rng)
	t.Logf("seeded %d+%d files, %d+%d folders, %d big files in %s", len(A.files), len(B.files), len(A.folders), len(B.folders), 2*p.bigFiles, time.Since(t0).Round(time.Millisecond))

	// --- server
	logs := &logState{counts: map[slog.Level]int{}, warns: map[string]int{}, samples: map[string]string{}}
	core, err := Open(ctx, e.cfg, slog.New(&logCapture{st: logs}), WithAuthParams(cheapParams))
	if err != nil {
		t.Fatal(err)
	}
	coreClosed := false
	defer func() {
		if !coreClosed {
			core.Close()
		}
	}()
	h, err := core.Handler("load", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	srvClosed := false
	defer func() {
		if !srvClosed {
			srv.Close()
		}
	}()
	tr := &http.Transport{MaxIdleConnsPerHost: 64, MaxConnsPerHost: 0, DisableCompression: true}
	l := &loadEnv{t: t, p: p, core: core, base: srv.URL, hc: &http.Client{Transport: tr}, col: newCollector(),
		A: A, B: B, uploads: map[string]upRec{}}
	for _, sp := range []*loadSpace{A, B} {
		s, err := core.Spaces.Create(ctx, "Space "+sp.tag, sp.mount)
		if err != nil {
			t.Fatal(err)
		}
		sp.id = s.ID
	}

	// B is indexed first, so that it is browsable while A is being scanned.
	l.phase.Store(phaseSteady)
	resB0, durB0 := l.scan(B)
	say("initial scan of B (%d files):  %8s  %s", len(B.files), durB0.Round(time.Millisecond), resB0)
	l.phase.Store(phaseFirstScan)

	// --- memory sampler
	runtime.GC()
	var peakInuse, peakSys, peakAlloc uint64
	var peakGoroutines int
	var peakStacks string
	var heapMu sync.Mutex
	stopSampler := make(chan struct{})
	samplerDone := make(chan struct{})
	go func() {
		defer close(samplerDone)
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		var ms runtime.MemStats
		for {
			runtime.ReadMemStats(&ms)
			heapMu.Lock()
			peakInuse, peakSys, peakAlloc = max(peakInuse, ms.HeapInuse), max(peakSys, ms.Sys), max(peakAlloc, ms.HeapAlloc)
			if n := runtime.NumGoroutine(); n > peakGoroutines {
				peakGoroutines = n
				if n > 500 { // keep the stacks of an unusually high peak, for diagnosis
					var sb strings.Builder
					_ = pprof.Lookup("goroutine").WriteTo(&sb, 1)
					peakStacks = sb.String()
				}
			}
			heapMu.Unlock()
			select {
			case <-stopSampler:
				return
			case <-tk.C:
			}
		}
	}()

	// --- clients
	var clients sync.WaitGroup
	start := func(f func()) {
		clients.Add(1)
		go func() { defer clients.Done(); f() }()
	}
	for k := 0; k < p.uploaders; k++ {
		start(func() { l.uploader(k) })
	}
	for k := 0; k < p.browsers; k++ {
		b := l.newBrowser(k)
		start(b.run)
	}
	for k := 0; k < p.downloaders; k++ {
		start(func() { l.downloader(k) })
	}
	start(func() { // a UI polling the scan status
		for l.running() {
			l.do("scan_status", A, "GET", A.api("/scan/status"), nil, 0)
			time.Sleep(500 * time.Millisecond)
		}
	})

	// --- phase 1: first full scan of A, plus a rescan of B at the same time
	var resA1, resB1 scanRes
	var durA1, durB1 time.Duration
	var scanWG sync.WaitGroup
	scanWG.Add(2)
	go func() { defer scanWG.Done(); resA1, durA1 = l.scan(A) }()
	go func() {
		defer scanWG.Done()
		time.Sleep(time.Second) // A is well under way
		resB1, durB1 = l.scan(B)
	}()
	scanWG.Wait()
	say("first scan of A (%d files):    %8s  %s", len(A.files), durA1.Round(time.Millisecond), resA1)
	say("rescan of B during A's scan:   %8s  %s", durB1.Round(time.Millisecond), resB1)

	// --- phase 2: steady state, then changes on disk and an incremental scan of both spaces
	l.phase.Store(phaseSteady)
	time.Sleep(p.steady)
	chA, chB := l.changeDisk(A, rng), l.changeDisk(B, rng)
	l.phase.Store(phaseSecondScan)
	var resA2, resB2 scanRes
	var durA2, durB2 time.Duration
	scanWG.Add(2)
	go func() { defer scanWG.Done(); resA2, durA2 = l.scan(A) }()
	go func() { defer scanWG.Done(); resB2, durB2 = l.scan(B) }()
	scanWG.Wait()
	say("incremental scan of A:         %8s  %s   (disk: %+v)", durA2.Round(time.Millisecond), resA2, chA)
	say("incremental scan of B:         %8s  %s   (disk: %+v)", durB2.Round(time.Millisecond), resB2, chB)
	l.phase.Store(phaseWindDown)
	time.Sleep(2 * time.Second)

	// --- stop the clients
	l.stop.Store(true)
	clients.Wait()
	// --- duplicates: one round over the whole index (the groups from the stored hashes), inside the memory sampling
	tDedup := time.Now()
	if err := core.Dedup.Refresh(ctx); err != nil {
		t.Errorf("duplicates round: %v", err)
	}
	ds := core.Dedup.Summary()
	say("duplicates round:              %8s  %d exact, %d similar groups, %.1f MiB reclaimable", time.Since(tDedup).Round(time.Millisecond),
		ds.ExactGroups, ds.SimilarGroups, float64(ds.ReclaimableBytes)/(1<<20))
	close(stopSampler)
	<-samplerDone
	l.phase.Store(phaseSteady)

	// --- final scans: the second one must find nothing
	resA3, durA3 := l.scan(A)
	resB3, durB3 := l.scan(B)
	resA4, _ := l.scan(A)
	resB4, _ := l.scan(B)
	say("settling scan of A / B:        %8s / %s  %s / %s", durA3.Round(time.Millisecond), durB3.Round(time.Millisecond), resA3, resB3)
	say("final scan of A / B:           %s / %s", resA4, resB4)

	// --- assertions: consistency
	for _, sp := range []*loadSpace{A, B} {
		if d := diffTrees(diskTree(t, sp), indexTree(t, core, sp)); len(d) > 0 {
			t.Errorf("space %s: index differs from disk (%d differences), first: %v", sp.tag, len(d), d[:min(10, len(d))])
		}
	}
	if resA4.changes() != 0 || resB4.changes() != 0 {
		t.Errorf("final scans report changes: A: %s, B: %s", resA4, resB4)
	}
	// Uploads and mini-scans index some entries before the scan reaches them (counted as
	// unchanged); a few seeded files may have been trashed before it saw them.
	if want := (len(A.files) + len(A.bigs) + len(A.folders) - 1) * 99 / 100; resA1.Added+resA1.Unchanged < want {
		t.Errorf("first scan of A saw %d entries (added+unchanged), want at least %d", resA1.Added+resA1.Unchanged, want)
	}
	// The incremental scans may find fewer changes than were made: the mini-scan
	// of a folder opened in between already picked some up. The consistency
	// check above and the final scans cover the rest.
	l.upMu.Lock()
	ups := make([]upRec, 0, len(l.uploads))
	for _, u := range l.uploads {
		ups = append(ups, u)
	}
	l.upMu.Unlock()
	var upBytes int64
	for _, u := range ups {
		upBytes += u.size
		f, err := os.Open(filepath.Join(u.sp.root, filepath.FromSlash(u.path)))
		if err != nil {
			t.Errorf("uploaded file %s/%s: %v", u.sp.tag, u.path, err)
			continue
		}
		if err := verifyPattern(f, u.seed, 0, u.size); err != nil {
			t.Errorf("uploaded file %s/%s: content: %v", u.sp.tag, u.path, err)
		}
		f.Close()
		if n, ok := nodeAt(t, core, u.sp.id, u.path); !ok || n.Size != u.size {
			t.Errorf("uploaded file %s/%s: index node %v (found=%v), want size %d", u.sp.tag, u.path, n.Size, ok, u.size)
		}
	}
	leftovers := countFiles(filepath.Join(e.state, "tmp", "uploads"))
	say("uploads verified: %d files (%.0f MiB), %d uploads not completed, %d files left in tmp/uploads", len(ups), float64(upBytes)/(1<<20), l.upFail.Load(), leftovers)

	// --- shutdown and leak check
	tr.CloseIdleConnections()
	srv.Close()
	srvClosed = true
	if err := core.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
	coreClosed = true
	endGoroutines := 0
	for i := 0; i < 100; i++ {
		runtime.GC()
		endGoroutines = runtime.NumGoroutine()
		if endGoroutines <= baselineGoroutines+1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if endGoroutines > baselineGoroutines+1 {
		var sb strings.Builder
		_ = pprof.Lookup("goroutine").WriteTo(&sb, 1)
		t.Errorf("goroutine leak: %d at start, %d after shutdown\n%s", baselineGoroutines, endGoroutines, sb.String())
	}

	// --- report
	heapMu.Lock()
	inuse, sys, alloc, gor := peakInuse, peakSys, peakAlloc, peakGoroutines
	stacks := peakStacks
	heapMu.Unlock()
	if stacks != "" {
		t.Logf("goroutine stacks at the peak (%d goroutines):\n%s", gor, stacks)
	}
	logs.mu.Lock()
	say("")
	say("peak HeapInuse %.1f MiB (limit %d), peak HeapAlloc %.1f MiB, peak Sys %.1f MiB, peak goroutines %d, goroutines at start/end %d/%d",
		float64(inuse)/(1<<20), p.maxHeapMB, float64(alloc)/(1<<20), float64(sys)/(1<<20), gor, baselineGoroutines, endGoroutines)
	say("logs: %d info, %d warn, %d error", logs.counts[slog.LevelInfo], logs.counts[slog.LevelWarn], logs.counts[slog.LevelError])
	keys := make([]string, 0, len(logs.warns))
	for k := range logs.warns {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s := logs.samples[k]
		if len(s) > 220 {
			s = s[:220] + "..."
		}
		say("  %5dx %s", logs.warns[k], s)
	}
	bad := append([]string(nil), logs.bad...)
	logs.mu.Unlock()
	say("scan requests refused with 409 while another scan or mini-scan ran: %d", l.scanRefused.Load())
	say("SQLite files:\n%s", dbSizes(e.state))
	l.col.mu.Lock()
	five, unexpected, isolation, failures := l.col.fiveXX, append([]string(nil), l.col.unexpected...), append([]string(nil), l.col.isolation...), append([]string(nil), l.col.failures...)
	l.col.mu.Unlock()
	t.Logf("\n%s\nLatency by phase:\n%s\nMutations by phase:\n%s\n%s", l.col.table(), l.col.phaseTable("browse", "search", "move", "trash", "upload_final"), l.col.mutationTable(), summary.String())

	// --- assertions
	if five > 0 {
		t.Errorf("%d responses with a 5xx status", five)
	}
	if len(bad) > 0 {
		t.Errorf("database lock errors in the logs: %v", bad)
	}
	if len(isolation) > 0 {
		t.Errorf("per-space isolation broken: %v", isolation)
	}
	if len(unexpected) > 0 {
		t.Errorf("unexpected responses (first %d): %s", len(unexpected), strings.Join(unexpected, "\n"))
	}
	if len(failures) > 0 {
		t.Errorf("failures: %s", strings.Join(failures, "\n"))
	}
	if limit := uint64(p.maxHeapMB) << 20; inuse > limit {
		t.Errorf("peak HeapInuse %.1f MiB exceeds %d MiB", float64(inuse)/(1<<20), p.maxHeapMB)
	}
}
