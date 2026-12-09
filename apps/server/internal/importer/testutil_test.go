package importer

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"lukechampine.com/blake3"

	"e-drive/internal/domain"
	"e-drive/internal/store/sqlite"
)

// zentry is an entry of a synthetic archive.
type zentry struct {
	name string
	data string
	mod  time.Time
	mode fs.FileMode // 0 = regular file
}

// writeZip writes a zip archive made of the entries.
func writeZip(t *testing.T, p string, entries ...zentry) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if !e.mod.IsZero() {
			h.Modified = e.mod
		}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// sidecarJSON is the text of a Takeout JSON file.
func sidecarText(title string, taken int64, lat, lon float64, desc string) string {
	return fmt.Sprintf(`{"title":%q,"description":%q,"photoTakenTime":{"timestamp":"%d","formatted":"x"},"geoData":{"latitude":%v,"longitude":%v,"altitude":0}}`,
		title, desc, taken, lat, lon)
}

// fakeSpaces is an in-memory Spaces.
type fakeSpaces struct {
	mu       sync.Mutex
	readOnly map[string]bool
	files    map[string]*fakeFile // space + "/" + path
	dirs     map[string]bool
	sidecars map[string]domain.Sidecar
	ingests  int
	// onIngest is called after each stored file with the number of files stored so far.
	onIngest func(n int)
	free     int64
	// failName makes the ingest of a file with this name fail.
	failName string
}

type fakeFile struct {
	uuid string
	data []byte
	mod  time.Time
	hash string
}

func newFakeSpaces() *fakeSpaces {
	return &fakeSpaces{readOnly: map[string]bool{}, files: map[string]*fakeFile{}, dirs: map[string]bool{}, sidecars: map[string]domain.Sidecar{}, free: 1 << 40}
}

func (f *fakeSpaces) Check(_ context.Context, id string, write bool) (string, error) {
	if id == "missing" {
		return "", fmt.Errorf("space: %w", domain.ErrNotFound)
	}
	if write && f.readOnly[id] {
		return id, domain.ErrReadOnly
	}
	return "space-" + id, nil
}

func (f *fakeSpaces) FreeBytes(context.Context, string) (int64, error) { return f.free, nil }

func (f *fakeSpaces) EnsureDir(_ context.Context, id, rel string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(rel, "/")
	for i := range parts {
		f.dirs[id+"/"+strings.Join(parts[:i+1], "/")] = true
	}
	return nil
}

func (f *fakeSpaces) Ingest(_ context.Context, id, folder, name, src string, mod time.Time) (Stored, error) {
	if f.failName != "" && name == f.failName {
		return Stored{}, fmt.Errorf("disk says no: %w", domain.ErrInvalid)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return Stored{}, err
	}
	_ = os.Remove(src) // consumed
	st, n, err := f.store(id, folder, name, data, mod)
	if err != nil {
		return Stored{}, err
	}
	if f.onIngest != nil {
		f.onIngest(n)
	}
	return st, nil
}

func (f *fakeSpaces) store(id, folder, name string, data []byte, mod time.Time) (Stored, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if folder != "" && !f.dirs[id+"/"+folder] {
		return Stored{}, 0, fmt.Errorf("parent %q does not exist: %w", folder, domain.ErrNotFound)
	}
	p := path.Join(folder, name)
	for i := 1; f.files[id+"/"+p] != nil; i++ {
		ext := path.Ext(name)
		p = path.Join(folder, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
	}
	f.ingests++
	ff := &fakeFile{uuid: fmt.Sprintf("uuid-%d", f.ingests), data: data, mod: mod}
	f.files[id+"/"+p] = ff
	return Stored{NodeUUID: ff.uuid, Path: p}, f.ingests, nil
}

func (f *fakeSpaces) FilesOfSize(_ context.Context, id string, size int64) ([]Existing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Existing
	for k, ff := range f.files {
		if strings.HasPrefix(k, id+"/") && int64(len(ff.data)) == size {
			out = append(out, Existing{NodeUUID: ff.uuid, Path: strings.TrimPrefix(k, id+"/")})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (f *fakeSpaces) HashFile(_ context.Context, id, p string, size int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ff := f.files[id+"/"+p]
	if ff == nil {
		return "", domain.ErrNotFound
	}
	return dedupHash(ff.data), nil
}

func (f *fakeSpaces) SetSidecar(_ context.Context, id string, sc domain.Sidecar) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sidecars[id+"/"+sc.NodeUUID] = sc
	return nil
}

// paths lists the stored files of a space, sorted.
func (f *fakeSpaces) paths(id string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for k := range f.files {
		if strings.HasPrefix(k, id+"/") {
			out = append(out, strings.TrimPrefix(k, id+"/"))
		}
	}
	sort.Strings(out)
	return out
}

func (f *fakeSpaces) file(id, p string) *fakeFile {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.files[id+"/"+p]
}

// fakeAlbums is an in-memory Albums.
type fakeAlbums struct {
	mu     sync.Mutex
	byName map[string]*fakeAlbum
	nextID int
}

type fakeAlbum struct {
	id    string
	name  string
	items []domain.NodeRef
}

func newFakeAlbums() *fakeAlbums { return &fakeAlbums{byName: map[string]*fakeAlbum{}} }

func (a *fakeAlbums) ByName(_ context.Context, name string) (domain.Album, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if al, ok := a.byName[strings.ToLower(name)]; ok {
		return domain.Album{ID: al.id, Name: al.name}, true, nil
	}
	return domain.Album{}, false, nil
}

func (a *fakeAlbums) Create(_ context.Context, name string, items []domain.NodeRef) (domain.Album, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nextID++
	al := &fakeAlbum{id: fmt.Sprintf("album-%d", a.nextID), name: name, items: items}
	a.byName[strings.ToLower(name)] = al
	return domain.Album{ID: al.id, Name: name}, nil
}

func (a *fakeAlbums) Add(_ context.Context, id string, refs []domain.NodeRef) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, al := range a.byName {
		if al.id != id {
			continue
		}
		n := 0
	next:
		for _, r := range refs {
			for _, have := range al.items {
				if have == r {
					continue next
				}
			}
			al.items = append(al.items, r)
			n++
		}
		return n, nil
	}
	return 0, domain.ErrNotFound
}

func (a *fakeAlbums) items(name string) []domain.NodeRef {
	a.mu.Lock()
	defer a.mu.Unlock()
	if al := a.byName[strings.ToLower(name)]; al != nil {
		return append([]domain.NodeRef(nil), al.items...)
	}
	return nil
}

// testEnv is a service on a fake space with a real system database.
type testEnv struct {
	t         *testing.T
	svc       *Service
	store     *sqlite.Store
	spaces    *fakeSpaces
	albums    *fakeAlbums
	importDir string
	dataDir   string
	state     string
}

func newTestEnv(t *testing.T, mod ...func(*Config)) *testEnv {
	t.Helper()
	root := t.TempDir()
	e := &testEnv{
		t: t, spaces: newFakeSpaces(), albums: newFakeAlbums(),
		importDir: filepath.Join(root, "import"), dataDir: filepath.Join(root, "data"), state: filepath.Join(root, "state"),
	}
	for _, d := range []string{e.importDir, e.dataDir, e.state} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st, err := sqlite.Open(context.Background(), filepath.Join(e.state, "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	e.store = st
	cfg := Config{
		Store: st, Spaces: e.spaces, Albums: e.albums, StateDir: e.state, ImportDir: e.importDir, DataDir: e.dataDir,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, m := range mod {
		m(&cfg)
	}
	e.svc = New(cfg)
	t.Cleanup(func() { e.svc.Close(); st.Close() })
	return e
}

// reopen builds a new service on the same database (a restart of the server).
func (e *testEnv) reopen() {
	e.t.Helper()
	e.svc.Close()
	e.svc = New(Config{
		Store: e.store, Spaces: e.spaces, Albums: e.albums, StateDir: e.state, ImportDir: e.importDir, DataDir: e.dataDir,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

// wait blocks until no job runs, and returns the job.
func (e *testEnv) wait(id string) JobView {
	e.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if e.svc.Running() == nil {
			v, err := e.svc.Job(context.Background(), id)
			if err != nil {
				e.t.Fatal(err)
			}
			if v.Job.Status != domain.ImportRunning {
				return v
			}
		}
		if time.Now().After(deadline) {
			e.t.Fatal("the job did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// run starts a job and waits for it.
func (e *testEnv) run(req Request) JobView {
	e.t.Helper()
	j, err := e.svc.Start(context.Background(), req)
	if err != nil {
		e.t.Fatalf("Start: %v", err)
	}
	return e.wait(j.ID)
}

func (e *testEnv) zip(name string, entries ...zentry) string {
	e.t.Helper()
	p := filepath.Join(e.importDir, name)
	writeZip(e.t, p, entries...)
	return name
}

func folderReq(paths []string, rules Rules, dry bool) Request {
	return Request{Source: SourceSpec{Kind: domain.ImportModeFolder, Root: RootImport, Paths: paths}, Rules: rules, DryRun: dry}
}

func allowAll(netip.Addr) error { return nil }

func dedupHash(b []byte) string {
	sum := blake3.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}
