package backup

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/store/sqlite"
	"e-drive/internal/sysinfo"
)

// fakeRunner stands in for rsync and ssh: an rsync call copies its source tree to its destination, any other
// program does nothing. Calls are recorded.
type fakeRunner struct {
	mu    sync.Mutex
	calls [][]string
	// fail returns an error to make a call fail.
	fail func(name string, args []string) error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, onLine func(string)) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string{name}, args...))
	fail := f.fail
	f.mu.Unlock()
	if fail != nil {
		if err := fail(name, args); err != nil {
			return "boom", err
		}
	}
	if name == "rsync" && len(args) >= 2 {
		src, dst := args[len(args)-2], args[len(args)-1]
		if err := copyTree(src, dst); err != nil {
			return err.Error(), err
		}
		if onLine != nil {
			onLine("      1,000 100%    1.00MB/s    0:00:00 (xfr#1, to-chk=0/1)")
			onLine("Total transferred file size: 1,000 bytes")
		}
	}
	return "", nil
}

func (f *fakeRunner) rsyncCalls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out [][]string
	for _, c := range f.calls {
		if c[0] == "rsync" {
			out = append(out, c)
		}
	}
	return out
}

// copyTree copies the file or folder src into dst: a source ending with "/" copies its content, else the item
// itself is created inside dst (rsync semantics, with dst always a folder).
func copyTree(src, dst string) error {
	contentOnly := strings.HasSuffix(src, "/")
	src, dst = filepath.FromSlash(strings.TrimSuffix(src, "/")), filepath.FromSlash(strings.TrimSuffix(dst, "/"))
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		return copyOne(src, filepath.Join(dst, filepath.Base(src)))
	}
	if !contentOnly {
		dst = filepath.Join(dst, filepath.Base(src))
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		return copyOne(p, filepath.Join(dst, rel))
	})
}

func copyOne(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

type fakeSpaces struct{ list []domain.Space }

func (f *fakeSpaces) List(context.Context) ([]domain.Space, error) { return f.list, nil }

// fakeWriter records what a restore writes into a space.
type fakeWriter struct {
	mu      sync.Mutex
	folders []string
	files   map[string]string // "space:parent/name" -> content
	err     error
}

func (w *fakeWriter) Mkdir(_ context.Context, spaceID, parent, name string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	p := spaceID + ":" + strings.TrimPrefix(parent+"/"+name, "/")
	for _, f := range w.folders {
		if f == p {
			return domain.ErrConflict
		}
	}
	w.folders = append(w.folders, p)
	return nil
}

func (w *fakeWriter) Ingest(_ context.Context, spaceID, parent, filename, srcPath string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return w.err
	}
	b, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	_ = os.Remove(srcPath)
	if w.files == nil {
		w.files = map[string]string{}
	}
	w.files[spaceID+":"+strings.TrimPrefix(parent+"/"+filename, "/")] = string(b)
	return nil
}

type env struct {
	t       *testing.T
	svc     *Service
	store   *sqlite.Store
	state   string
	dest    string
	run     *fakeRunner
	writer  *fakeWriter
	spaces  *fakeSpaces
	now     time.Time
	nowLock sync.Mutex
	dbs     []*sqlite.SpaceDB
}

func (e *env) clock() time.Time {
	e.nowLock.Lock()
	defer e.nowLock.Unlock()
	return e.now
}

func (e *env) advance(d time.Duration) {
	e.nowLock.Lock()
	e.now = e.now.Add(d)
	e.nowLock.Unlock()
}

// newEnv builds a service over a real system database in a temporary state directory, with a fake rsync.
func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	base := t.TempDir()
	e := &env{
		t: t, state: filepath.Join(base, "state"), dest: filepath.Join(base, "dest"),
		run: &fakeRunner{}, writer: &fakeWriter{}, spaces: &fakeSpaces{},
		now: time.Date(2026, 12, 8, 3, 0, 0, 0, time.Local),
	}
	if err := os.MkdirAll(e.state, 0o750); err != nil {
		t.Fatal(err)
	}
	st, err := sqlite.Open(ctx, filepath.Join(e.state, "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e.store = st
	tools := &sysinfo.ToolDetector{
		Lookup:  func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Version: func(context.Context, string, []string, bool) string { return "3.4.1" },
	}
	e.svc = New(Deps{
		Store: st, Settings: st, Spaces: e.spaces, Writer: e.writer, StateDir: e.state, Tools: tools,
		Runner: e.run, Now: e.clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		InstanceID: func(context.Context) (string, error) { return "1234abcd-0000-4000-8000-000000000000", nil },
	})
	t.Cleanup(e.svc.Close)
	return e
}

// addSpace registers a space with a root folder holding files (path -> content) and an index database.
func (e *env) addSpace(id, name string, files map[string]string) domain.Space {
	e.t.Helper()
	root := filepath.Join(e.t.TempDir(), name)
	for p, c := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(p))), 0o755); err != nil {
			e.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(p)), []byte(c), 0o644); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		e.t.Fatal(err)
	}
	db, err := sqlite.OpenSpaceDB(context.Background(), filepath.Join(e.state, "spaces", id+".db"))
	if err != nil {
		e.t.Fatal(err)
	}
	e.dbs = append(e.dbs, db)
	e.t.Cleanup(func() { db.Close() })
	sp := domain.Space{ID: id, Name: name, Root: root, Status: domain.SpaceActive, DBPath: filepath.Join(e.state, "spaces", id+".db")}
	e.spaces.list = append(e.spaces.list, sp)
	return sp
}

// enableLocal saves an enabled configuration with the local destination of the environment.
func (e *env) enableLocal(mod func(*Config)) Config {
	e.t.Helper()
	c := DefaultConfig()
	c.Enabled, c.Dest, c.Path = true, DestLocal, e.dest
	if mod != nil {
		mod(&c)
	}
	ch, err := e.svc.SetConfig(context.Background(), c)
	if err != nil {
		e.t.Fatal(err)
	}
	return ch.New
}

func (e *env) instanceRoot() string {
	return filepath.Join(e.dest, instanceDir("1234abcd-0000-4000-8000-000000000000"))
}

func (e *env) snapshotNames() []string {
	des, err := os.ReadDir(filepath.Join(e.instanceRoot(), "snapshots"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	return out
}
