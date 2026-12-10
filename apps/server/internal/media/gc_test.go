package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/store/sqlite"
)

type gcSpaces struct {
	domain.SpaceStore
	spaces []domain.Space
}

func (g *gcSpaces) ListSpaces(context.Context) ([]domain.Space, error) { return g.spaces, nil }

type gcEnv struct {
	t      *testing.T
	ctx    context.Context
	svc    *Service
	spaces *gcSpaces
	stores map[string]domain.NodeStore
}

func newGCEnv(t *testing.T, ids ...string) *gcEnv {
	t.Helper()
	e := &gcEnv{t: t, ctx: context.Background(), spaces: &gcSpaces{}, stores: map[string]domain.NodeStore{}}
	dbs := sqlite.NewSpaceDBs()
	state := t.TempDir() // removed after the databases are closed
	t.Cleanup(func() { _ = dbs.Close() })
	for _, id := range ids {
		sp := domain.Space{ID: id, Name: id, Status: domain.SpaceActive, DBPath: filepath.Join(state, id+".db")}
		e.spaces.spaces = append(e.spaces.spaces, sp)
		ns, err := dbs.For(e.ctx, sp)
		if err != nil {
			t.Fatal(err)
		}
		e.stores[id] = ns
	}
	e.svc = New(Config{Spaces: e.spaces, Nodes: dbs, StateDir: state})
	return e
}

// media adds a processed media row that names content key.
func (e *gcEnv) media(space, name, key string) domain.Node {
	e.t.Helper()
	ns := e.stores[space]
	root, err := ns.Root(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	n, _, err := ns.Upsert(e.ctx, domain.Node{ParentID: &root.ID, Kind: domain.KindFile, Name: name, Size: 10, Mtime: time.Unix(1700000000, 0)})
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := ns.SyncMedia(e.ctx, domain.MediaOriginScan, time.Now()); err != nil {
		e.t.Fatal(err)
	}
	m, err := ns.GetMedia(e.ctx, n.UUID)
	if err != nil {
		e.t.Fatal(err)
	}
	at := time.Now().UTC()
	m.MetaDone, m.TakenAt, m.TakenSource = true, &at, domain.TakenExif
	m.ThumbStatus, m.ContentKey = domain.ThumbDone, key
	if ok, err := ns.UpdateMedia(e.ctx, m); err != nil || !ok {
		e.t.Fatalf("update media: %v %v", ok, err)
	}
	return n
}

// derivative writes a cached thumbnail of size bytes, last modified age ago.
func (e *gcEnv) derivative(key, suffix string, size int, age time.Duration) string {
	e.t.Helper()
	p := filepath.Join(e.svc.cache.dir, key[:2], key+"-"+suffix+".webp")
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o640); err != nil {
		e.t.Fatal(err)
	}
	old := time.Now().Add(-age)
	if err := os.Chtimes(p, old, old); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestCollectGarbageRemovesOnlyOrphans(t *testing.T) {
	e := newGCEnv(t, "a", "b")
	e.media("a", "kept.jpg", "aaaa1111")
	e.media("b", "other.jpg", "bbbb2222") // used by another space: still needed
	moved := e.media("a", "moved.jpg", "cccc3333")
	// A moved or renamed file keeps its row, hence its thumbnails.
	root, _ := e.stores["a"].Root(e.ctx)
	if err := e.stores["a"].Move(e.ctx, moved.ID, root.ID, "renamed.jpg", 10, time.Unix(1700000000, 0), "", ""); err != nil {
		t.Fatal(err)
	}

	keep := []string{
		e.derivative("aaaa1111", "g", 100, 2*time.Hour),
		e.derivative("aaaa1111", "l90", 100, 2*time.Hour),
		e.derivative("bbbb2222", "g", 100, 2*time.Hour),
		e.derivative("cccc3333", "g", 100, 2*time.Hour),
		e.derivative("dddd4444", "g", 100, 10*time.Minute), // orphan, but too young to be sure
	}
	young := filepath.Join(e.svc.cache.dir, "dd", "dddd4444-g.tmp.webp")
	if err := os.WriteFile(young, []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	drop := []string{
		e.derivative("eeee5555", "g", 300, 3*time.Hour),
		e.derivative("eeee5555", "l", 700, 3*time.Hour),
		e.derivative("ffff6666", "g90", 1000, 48*time.Hour),
	}
	stray := filepath.Join(e.svc.cache.dir, "README.txt") // not a derivative: never touched
	if err := os.WriteFile(stray, []byte("hi"), 0o640); err != nil {
		t.Fatal(err)
	}

	rep, err := e.svc.CollectGarbage(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Files != 3 || rep.Bytes != 2000 {
		t.Fatalf("report %+v, want 3 files / 2000 bytes", rep)
	}
	for _, p := range keep {
		if !exists(p) {
			t.Errorf("%s was deleted but is in use or young", filepath.Base(p))
		}
	}
	for _, p := range drop {
		if exists(p) {
			t.Errorf("%s is an orphan and was kept", filepath.Base(p))
		}
	}
	if !exists(young) || !exists(stray) {
		t.Error("a temporary file or a stray file was deleted")
	}
	if exists(filepath.Join(e.svc.cache.dir, "ff")) {
		t.Error("an emptied shard directory was kept")
	}

	// Once the file is deleted from its space, its derivatives are orphans on the next run.
	if err := e.stores["b"].DeleteMany(e.ctx, []int64{mustNodeID(t, e, "b", "other.jpg")}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.stores["b"].SyncMedia(e.ctx, domain.MediaOriginScan, time.Now()); err != nil {
		t.Fatal(err)
	}
	rep, err = e.svc.CollectGarbage(e.ctx)
	if err != nil || rep.Files != 1 {
		t.Fatalf("second run: %+v, %v", rep, err)
	}
	if exists(keep[2]) {
		t.Error("the thumbnail of a deleted file was kept")
	}
	if !exists(keep[0]) || !exists(keep[3]) {
		t.Error("a thumbnail in use was deleted")
	}
}

func mustNodeID(t *testing.T, e *gcEnv, space, name string) int64 {
	t.Helper()
	root, _ := e.stores[space].Root(e.ctx)
	n, err := e.stores[space].GetChild(e.ctx, root.ID, name)
	if err != nil {
		t.Fatal(err)
	}
	return n.ID
}

func TestCollectGarbageBatches(t *testing.T) {
	e := newGCEnv(t, "a")
	used := map[string]bool{}
	for i := 0; i < 3; i++ {
		k := fmt.Sprintf("a%03d0000", i)
		e.media("a", fmt.Sprintf("%d.jpg", i), k)
		used[k] = true
	}
	var orphans, kept []string
	for i := 0; i < gcBatch*2+7; i++ { // more than a few batches, in the same shard directories
		orphans = append(orphans, e.derivative(fmt.Sprintf("b%07x", i), "g", 1, time.Hour*2))
	}
	for k := range used {
		kept = append(kept, e.derivative(k, "g", 1, time.Hour*2))
	}
	rep, err := e.svc.CollectGarbage(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Files != len(orphans) || rep.Scanned != len(orphans)+len(kept) {
		t.Fatalf("report %+v, want %d deleted of %d", rep, len(orphans), len(orphans)+len(kept))
	}
	for _, p := range kept {
		if !exists(p) {
			t.Fatalf("%s was deleted", filepath.Base(p))
		}
	}
	for _, p := range orphans {
		if exists(p) {
			t.Fatalf("%s was kept", filepath.Base(p))
		}
	}
}

func TestCollectGarbageRefusesWhenASpaceIsNotActive(t *testing.T) {
	e := newGCEnv(t, "a", "b")
	p := e.derivative("eeee5555", "g", 10, 3*time.Hour)
	e.spaces.spaces[1].Status = domain.SpaceOffline
	if _, err := e.svc.CollectGarbage(e.ctx); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err %v, want ErrConflict", err)
	}
	if !exists(p) {
		t.Fatal("a derivative was deleted although a space could not be read")
	}
}

func TestCollectGarbageWithoutCache(t *testing.T) {
	e := newGCEnv(t, "a")
	if rep, err := e.svc.CollectGarbage(e.ctx); err != nil || rep != (GCReport{}) {
		t.Fatalf("%+v, %v", rep, err)
	}
}
