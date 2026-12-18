package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/domain"
	"e-drive/internal/photos"
	"e-drive/internal/search"
	"e-drive/internal/settings"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
)

// testDriver is a local driver that counts the bytes read through OpenRange (what the hashing uses) and whose
// mount state is switched by the test.
type testDriver struct {
	*local.Driver
	ro   *atomic.Bool
	read *atomic.Int64
}

func (d testDriver) ReadOnly(context.Context) (bool, error) { return d.ro.Load(), nil }

func (d testDriver) OpenRange(ctx context.Context, p string, off, length int64) (io.ReadCloser, error) {
	rc, err := d.Driver.OpenRange(ctx, p, off, length)
	if err != nil {
		return nil, err
	}
	return countingReader{rc, d.read}, nil
}

type countingReader struct {
	io.ReadCloser
	n *atomic.Int64
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n.Add(int64(n))
	return n, err
}

type dedupEnv struct {
	t    *testing.T
	e    env
	core *Core
	read *atomic.Int64
	ro   *atomic.Bool
	ctx  context.Context
	// drivers is the driver factory of the core: local drivers that count the bytes read.
	drivers storage.Factory
}

func newDedupEnv(t *testing.T) *dedupEnv {
	t.Helper()
	d := &dedupEnv{t: t, e: newEnv(t), read: new(atomic.Int64), ro: new(atomic.Bool), ctx: context.Background()}
	d.drivers = func(s domain.Space) (storage.Driver, error) {
		drv, err := local.Factory(s)
		if err != nil {
			return nil, err
		}
		return testDriver{Driver: drv.(*local.Driver), ro: d.ro, read: d.read}, nil
	}
	d.core = d.e.openWith(t, WithDrivers(d.drivers))
	return d
}

// blob returns size deterministic pseudo-random bytes for a seed.
func blob(seed int64, size int) string {
	b := make([]byte, size)
	rand.New(rand.NewSource(seed)).Read(b)
	return string(b)
}

// withMiddle returns s with a byte of the middle changed: same size, same first and last 64 KiB.
func withMiddle(s string) string {
	b := []byte(s)
	b[len(b)/2] ^= 0xff
	return string(b)
}

func (d *dedupEnv) space(name string, files map[string]string) domain.Space {
	d.t.Helper()
	root := d.e.data + "/" + name
	if err := os.MkdirAll(root, 0o755); err != nil {
		d.t.Fatal(err)
	}
	for rel, content := range files {
		writeFile(d.t, root, rel, content)
		// Same modification time everywhere: the choice of the original must not depend on the write order.
		fixed := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(osPath(root, rel), fixed, fixed); err != nil {
			d.t.Fatal(err)
		}
	}
	sp, err := d.core.Spaces.Create(d.ctx, name, root)
	if err != nil {
		d.t.Fatal(err)
	}
	mustScan(d.t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	return sp
}

// refresh hashes the files that have no content hash yet (the worker of the server), then runs a round of the
// duplicates service.
func (d *dedupEnv) refresh() {
	d.t.Helper()
	d.hasher(noPause).HashAll(d.ctx)
	if err := d.core.Dedup.Refresh(d.ctx); err != nil {
		d.t.Fatalf("Refresh: %v", err)
	}
}

func (d *dedupEnv) groups(kind string) []dedup.GroupView {
	d.t.Helper()
	page, err := d.core.Dedup.List(d.ctx, dedup.ListRequest{Kind: kind, Limit: dedup.MaxLimit})
	if err != nil {
		d.t.Fatal(err)
	}
	return page.Items
}

func memberRef(t *testing.T, g dedup.GroupView, spaceName, p string) domain.NodeRef {
	t.Helper()
	for _, m := range g.Members {
		if m.SpaceName == spaceName && m.Path == p {
			return m.Ref()
		}
	}
	t.Fatalf("%s:%s is not in the group", spaceName, p)
	return domain.NodeRef{}
}

func TestDedupGroupsFromContentHashes(t *testing.T) {
	d := newDedupEnv(t)
	d.space("a", map[string]string{
		"u1.bin": blob(1, 3000), "u2.bin": blob(2, 3001), // unique sizes: never read
		"d1.bin": blob(3, 200_000), "d2.bin": blob(3, 200_000), // real copies
		"p1.bin": blob(4, 200_000), "p2.bin": withMiddle(blob(4, 200_000)), // same ends, other middle
		"s1.bin": blob(5, 200_001), "s2.bin": blob(6, 200_001), // same size only
		"e1.bin": "", "e2.bin": "", // empty files never form groups
		"t1.txt": "tiny file", "t2.txt": "tiny file", // nor do tiny ones
	})
	d.read.Store(0)
	d.refresh()
	// Every file is read once, by the hash worker (the duplicates round itself reads nothing).
	if want := int64(3000 + 3001 + 4*200_000 + 2*200_001 + 2*len("tiny file")); d.read.Load() != want {
		t.Fatalf("read %d bytes, want %d", d.read.Load(), want)
	}
	gs := d.groups(domain.DupExact)
	if len(gs) != 1 || len(gs[0].Members) != 2 || gs[0].Size != 200_000 || gs[0].Reclaimable != 200_000 {
		t.Fatalf("groups = %+v", gs)
	}
	for _, m := range gs[0].Members {
		if m.Path != "d1.bin" && m.Path != "d2.bin" {
			t.Errorf("unexpected member %s", m.Path)
		}
	}
	if sum := d.core.Dedup.Summary(); sum.ExactGroups != 1 || sum.ReclaimableBytes != 200_000 || sum.HashingPending != 0 {
		t.Fatalf("summary = %+v", sum)
	}
	// Nothing changed: nothing is read again.
	d.read.Store(0)
	d.refresh()
	if d.read.Load() != 0 {
		t.Fatalf("second round read %d bytes", d.read.Load())
	}
}

func TestDedupExactGroupsAcrossSpaces(t *testing.T) {
	d := newDedupEnv(t)
	d.space("a", map[string]string{"photos/x.dat": blob(1, 5000), "only-a.dat": blob(2, 5000)})
	d.space("b", map[string]string{"backup/x-copy.dat": blob(1, 5000), "doc.txt": blob(9, 4000)})
	d.refresh()
	gs := d.groups(domain.DupExact)
	if len(gs) != 1 {
		t.Fatalf("groups = %+v", gs)
	}
	spaces := map[string]bool{}
	for _, m := range gs[0].Members {
		spaces[m.SpaceName] = true
	}
	if !spaces["a"] || !spaces["b"] || len(gs[0].Members) != 2 {
		t.Fatalf("members = %+v", gs[0].Members)
	}
	// The space filter keeps groups that have a file in it.
	page, _ := d.core.Dedup.List(d.ctx, dedup.ListRequest{Space: "no-such-space"})
	if len(page.Items) != 0 {
		t.Fatalf("filter by space: %+v", page.Items)
	}
}

func TestDedupChangedFileInvalidatesItsHash(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000)})
	d.refresh()
	if len(d.groups(domain.DupExact)) != 1 {
		t.Fatal("no group before the change")
	}
	root := d.e.data + "/a"
	writeFile(t, root, "y.dat", blob(2, 5000)) // same size, other content
	bump(t, root, "y.dat")
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	d.read.Store(0)
	d.refresh()
	if gs := d.groups(domain.DupExact); len(gs) != 0 {
		t.Fatalf("the changed file is still in a group: %+v", gs)
	}
	if d.read.Load() == 0 {
		t.Error("the changed file was not hashed again")
	}
}

func TestDedupKeepMovesOthersToTheTrash(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000), "z.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	if len(g.Members) != 3 {
		t.Fatalf("members = %d", len(g.Members))
	}
	keep := memberRef(t, g, "a", "x.dat")

	// Guard rails: nothing kept, everything kept, a stranger.
	if _, err := d.core.Dedup.Keep(d.ctx, g.ID, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("keeping nothing: %v", err)
	}
	if _, err := d.core.Dedup.Keep(d.ctx, g.ID, g.Group.Refs()); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("keeping everything: %v", err)
	}
	if _, err := d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{{SpaceID: sp.ID, NodeUUID: "nope"}}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("keeping a stranger: %v", err)
	}
	if _, err := d.core.Dedup.Keep(d.ctx, "e-unknown", []domain.NodeRef{keep}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown group: %v", err)
	}
	for _, f := range []string{"x.dat", "y.dat", "z.dat"} {
		if !exists(d.e.data+"/a", f) {
			t.Fatalf("%s was removed by a refused request", f)
		}
	}

	res, err := d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{keep})
	if err != nil || len(res.Trashed) != 2 || res.FreedBytes != 10_000 || len(res.Failed) != 0 {
		t.Fatalf("Keep = %+v, %v", res, err)
	}
	if !exists(d.e.data+"/a", "x.dat") || exists(d.e.data+"/a", "y.dat") || exists(d.e.data+"/a", "z.dat") {
		t.Fatal("wrong files removed from the disk")
	}
	items, err := d.core.Spaces.ListTrash(d.ctx, sp.ID)
	if err != nil || len(items) != 2 {
		t.Fatalf("trash = %+v, %v", items, err)
	}
	if got := d.groups(domain.DupExact); len(got) != 0 {
		t.Fatalf("the group is still listed: %+v", got)
	}
	// Undo: the trashed copies come back, and are a group again.
	for _, tr := range res.Trashed {
		if _, err := d.core.Spaces.Restore(d.ctx, tr.SpaceID, tr.TrashID); err != nil {
			t.Fatal(err)
		}
	}
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	d.refresh()
	if gs := d.groups(domain.DupExact); len(gs) != 1 || len(gs[0].Members) != 3 {
		t.Fatalf("after undo: %+v", gs)
	}
}

func TestDedupHashIsVerifiedBeforeTrashing(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	root := d.e.data + "/a"

	// The file that would go to the trash changed on disk since the analysis (the index still has the old size and
	// mtime: only reading it can tell): it is refused.
	writeFile(t, root, "y.dat", blob(2, 5000))
	res, err := d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{memberRef(t, g, "a", "x.dat")})
	if !errors.Is(err, domain.ErrConflict) || len(res.Trashed) != 0 || len(res.Failed) != 1 {
		t.Fatalf("Keep with a changed file = %+v, %v", res, err)
	}
	if !exists(root, "y.dat") || !exists(root, "x.dat") {
		t.Fatal("a file was removed")
	}

	// The file to keep changed: the others could be the last good copies, nothing is touched.
	writeFile(t, root, "y.dat", blob(1, 5000))
	writeFile(t, root, "x.dat", blob(3, 5000))
	res, err = d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{memberRef(t, g, "a", "x.dat")})
	if !errors.Is(err, domain.ErrConflict) || len(res.Trashed) != 0 {
		t.Fatalf("Keep with a changed keeper = %+v, %v", res, err)
	}
	if items, _ := d.core.Spaces.ListTrash(d.ctx, sp.ID); len(items) != 0 {
		t.Fatalf("trash = %+v", items)
	}
}

func TestDedupTrashAllMovesEveryCopyAndVerifiesEach(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000), "z.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	root := d.e.data + "/a"

	// An empty keep list is still refused: trashing a whole group needs the explicit TrashAll.
	if _, err := d.core.Dedup.Keep(d.ctx, g.ID, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("empty keep: %v", err)
	}
	if _, err := d.core.Dedup.TrashAll(d.ctx, "e-unknown"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown group: %v", err)
	}

	// A copy that changed since the scan is not trashed; the others are.
	writeFile(t, root, "z.dat", blob(2, 5000))
	res, err := d.core.Dedup.TrashAll(d.ctx, g.ID)
	if err != nil || len(res.Trashed) != 2 || len(res.Failed) != 1 || res.FreedBytes != 10_000 {
		t.Fatalf("TrashAll = %+v, %v", res, err)
	}
	if exists(root, "x.dat") || exists(root, "y.dat") || !exists(root, "z.dat") {
		t.Fatal("wrong files removed from the disk")
	}
	if items, err := d.core.Spaces.ListTrash(d.ctx, sp.ID); err != nil || len(items) != 2 {
		t.Fatalf("trash = %+v, %v", items, err)
	}
}

func TestDedupTrashAllTakesTheWholeGroup(t *testing.T) {
	d := newDedupEnv(t)
	d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	res, err := d.core.Dedup.TrashAll(d.ctx, g.ID)
	if err != nil || len(res.Trashed) != 2 || len(res.Failed) != 0 {
		t.Fatalf("TrashAll = %+v, %v", res, err)
	}
	if exists(d.e.data+"/a", "x.dat") || exists(d.e.data+"/a", "y.dat") {
		t.Fatal("a copy is still on the disk")
	}
	if got := d.groups(domain.DupExact); len(got) != 0 {
		t.Fatalf("the group is still listed: %+v", got)
	}
	var refs []space.TrashRef
	for _, tr := range res.Trashed {
		refs = append(refs, space.TrashRef{SpaceID: tr.SpaceID, TrashID: tr.TrashID})
	}
	failed, err := d.core.Spaces.RestoreTrashItems(d.ctx, refs)
	if err != nil || len(failed) != 0 || !exists(d.e.data+"/a", "x.dat") || !exists(d.e.data+"/a", "y.dat") {
		t.Fatalf("undo: %+v, %v", failed, err)
	}
}
func TestDedupDismissUntilANewCopyJoins(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	if err := d.core.Dedup.Dismiss(d.ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	if len(d.groups(domain.DupExact)) != 0 {
		t.Fatal("the dismissed group is still listed")
	}
	d.refresh()
	if len(d.groups(domain.DupExact)) != 0 || d.core.Dedup.Summary().ExactGroups != 0 {
		t.Fatal("the dismissed group came back after a refresh")
	}
	// A new identical file joins: the group is back, with the three files.
	writeFile(t, d.e.data+"/a", "z.dat", blob(1, 5000))
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	d.refresh()
	gs := d.groups(domain.DupExact)
	if len(gs) != 1 || len(gs[0].Members) != 3 {
		t.Fatalf("after a new copy: %+v", gs)
	}
	// Dismiss that one, then lose a file: still hidden (only a new file brings it back).
	if err := d.core.Dedup.Dismiss(d.ctx, gs[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(osPath(d.e.data+"/a", "z.dat")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	d.refresh()
	if len(d.groups(domain.DupExact)) != 0 {
		t.Fatal("a smaller group must stay dismissed")
	}
}

func TestDedupReadOnlySpaceRefusesTrashing(t *testing.T) {
	d := newDedupEnv(t)
	d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	d.ro.Store(true) // the disk is remounted read-only
	res, err := d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{memberRef(t, g, "a", "x.dat")})
	if !errors.Is(err, domain.ErrReadOnly) || len(res.Trashed) != 0 || len(res.Failed) != 1 {
		t.Fatalf("Keep on a read-only disk = %+v, %v", res, err)
	}
	if !exists(d.e.data+"/a", "y.dat") {
		t.Fatal("a file was removed from a read-only disk")
	}
}

func TestDedupApplySuggestionsPreviewAndRun(t *testing.T) {
	d := newDedupEnv(t)
	d.space("a", map[string]string{
		"keep/short.dat": blob(1, 5000), "copies/a-much-longer-name.dat": blob(1, 5000),
		"p.dat": blob(2, 7000), "q-longer.dat": blob(2, 7000),
	})
	d.refresh()
	prev, err := d.core.Dedup.ApplySuggestions(d.ctx, dedup.BatchRequest{DryRun: true})
	if err != nil || prev.Groups != 2 || prev.Files != 2 || prev.Bytes != 12_000 || len(prev.Trashed) != 0 {
		t.Fatalf("preview = %+v, %v", prev, err)
	}
	if !exists(d.e.data+"/a", "p.dat") || !exists(d.e.data+"/a", "q-longer.dat") {
		t.Fatal("the preview removed files")
	}
	res, err := d.core.Dedup.ApplySuggestions(d.ctx, dedup.BatchRequest{})
	if err != nil || res.Groups != 2 || res.Files != 2 || res.Bytes != 12_000 || res.Failed != 0 {
		t.Fatalf("apply = %+v, %v", res, err)
	}
	// Shortest path wins among identical copies.
	if !exists(d.e.data+"/a", "keep/short.dat") || exists(d.e.data+"/a", "copies/a-much-longer-name.dat") ||
		!exists(d.e.data+"/a", "p.dat") || exists(d.e.data+"/a", "q-longer.dat") {
		t.Fatal("the suggested originals were not the ones kept")
	}
}

// ---- hidden and archived ------------------------------------------------------

// makePhoto turns an indexed .jpg into a processed picture row (the thumbnail workers do not run in these tests).
func makePhoto(t *testing.T, core *Core, sp domain.Space, rel string, phash uint64, w, h int) domain.Node {
	t.Helper()
	ctx := context.Background()
	ns := spaceDB(t, core, sp)
	if _, err := ns.SyncMedia(ctx, domain.MediaOriginScan, time.Now()); err != nil {
		t.Fatal(err)
	}
	n := mustNode(t, core, sp.ID, rel)
	m, err := ns.GetMedia(ctx, n.UUID)
	if err != nil {
		t.Fatal(err)
	}
	taken := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	m.MetaDone, m.TakenAt, m.TakenSource, m.Width, m.Height, m.PHash = true, &taken, domain.TakenExif, w, h, &phash
	m.ThumbStatus, m.ContentKey = domain.ThumbDone, "key-"+n.UUID
	if ok, err := ns.UpdateMedia(ctx, m); err != nil || !ok {
		t.Fatalf("UpdateMedia: %v %v", ok, err)
	}
	return n
}

func TestMaskedAndArchivedFilesLeaveTheViews(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"holiday-1.jpg": blob(1, 3000), "holiday-2.jpg": blob(2, 3000), "notes.txt": blob(3, 3000)})
	n1 := makePhoto(t, d.core, sp, "holiday-1.jpg", 1, 100, 100)
	n2 := makePhoto(t, d.core, sp, "holiday-2.jpg", 2, 100, 100)
	txt := mustNode(t, d.core, sp.ID, "notes.txt")
	timeline := func(archived bool) int {
		page, err := d.core.Photos.List(d.ctx, photos.Request{Archived: archived})
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Items)
	}
	names := func() int {
		ns, _ := d.core.Spaces.ListNodes(d.ctx, sp.ID, "")
		return len(ns)
	}
	hits := func() int {
		res, err := d.core.Search.Search(d.ctx, search.Request{Query: "holiday"})
		if err != nil {
			t.Fatal(err)
		}
		return len(res.Hits)
	}
	if timeline(false) != 2 || names() != 3 || hits() != 2 {
		t.Fatalf("before: timeline %d, drive %d, search %d", timeline(false), names(), hits())
	}

	// Masked: gone from the drive listing, the timeline and the search, still on disk, listed as hidden.
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, n1.UUID, true); err != nil {
		t.Fatal(err)
	}
	if timeline(false) != 1 || names() != 2 || hits() != 1 {
		t.Fatalf("masked: timeline %d, drive %d, search %d", timeline(false), names(), hits())
	}
	if !exists(d.e.data+"/a", "holiday-1.jpg") {
		t.Fatal("masking touched the file")
	}
	hidden, err := d.core.Dedup.ListHidden(d.ctx, 100)
	if err != nil || len(hidden) != 1 || hidden[0].Node.UUID != n1.UUID || hidden[0].Path != "holiday-1.jpg" || hidden[0].Media == nil {
		t.Fatalf("hidden = %+v, %v", hidden, err)
	}
	// A scan neither reveals nor loses the mark.
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	if names() != 2 {
		t.Fatal("a scan revealed a masked file")
	}
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, n1.UUID, false); err != nil {
		t.Fatal(err)
	}
	if timeline(false) != 2 || names() != 3 || hits() != 2 {
		t.Fatalf("unmasked: timeline %d, drive %d, search %d", timeline(false), names(), hits())
	}

	// Archived: only the timeline is affected; the drive and the search still show the file.
	if err := d.core.Spaces.SetArchived(d.ctx, sp.ID, n2.UUID, true); err != nil {
		t.Fatal(err)
	}
	if timeline(false) != 1 || timeline(true) != 1 || names() != 3 || hits() != 2 {
		t.Fatalf("archived: timeline %d, archive %d, drive %d, search %d", timeline(false), timeline(true), names(), hits())
	}
	if err := d.core.Spaces.SetArchived(d.ctx, sp.ID, n2.UUID, false); err != nil {
		t.Fatal(err)
	}
	if timeline(false) != 2 || timeline(true) != 0 {
		t.Fatalf("unarchived: timeline %d, archive %d", timeline(false), timeline(true))
	}

	// Only files, only known nodes.
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, "nope", true); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown node: %v", err)
	}
	root, _ := spaceDB(t, d.core, sp).Root(d.ctx)
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, root.UUID, true); !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("the root: %v", err)
	}
	_ = txt
}

func TestMaskedFilesLeaveTheDuplicateGroups(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 5000), "y.dat": blob(1, 5000)})
	d.refresh()
	g := d.groups(domain.DupExact)[0]
	if err := d.core.Spaces.SetMasked(d.ctx, sp.ID, g.Members[0].UUID, true); err != nil {
		t.Fatal(err)
	}
	d.refresh()
	if len(d.groups(domain.DupExact)) != 0 {
		t.Fatal("a group with a single visible member is still listed")
	}
}

func TestDedupSimilarPictures(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{
		"big.jpg": blob(1, 9000), "small.jpg": blob(2, 3000), "other.jpg": blob(3, 4000), "unrelated.jpg": blob(4, 4001),
	})
	const base = uint64(0xf0f0f0f00f0f0f0f)
	makePhoto(t, d.core, sp, "big.jpg", base, 4000, 3000)
	makePhoto(t, d.core, sp, "small.jpg", base^0b10110, 1000, 750)
	makePhoto(t, d.core, sp, "other.jpg", base^1<<40, 2000, 1500)
	makePhoto(t, d.core, sp, "unrelated.jpg", ^base, 4000, 3000)
	d.refresh()
	gs := d.groups(domain.DupSimilar)
	if len(gs) != 1 || len(gs[0].Members) != 3 {
		t.Fatalf("similar groups = %+v", gs)
	}
	g := gs[0]
	if g.Similarity < 90 || g.Members[g.SuggestedIndex].Path != "big.jpg" || g.Members[g.SuggestedIndex].Reason != dedup.ReasonResolution {
		t.Fatalf("group = %+v, suggested %+v", g, g.Members[g.SuggestedIndex])
	}
	if g.Reclaimable != 3000+4000 {
		t.Fatalf("reclaimable = %d", g.Reclaimable)
	}
	// Keeping the suggested original trashes the other two; nothing else is touched.
	res, err := d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{g.Members[g.SuggestedIndex].Ref()})
	if err != nil || len(res.Trashed) != 2 {
		t.Fatalf("Keep = %+v, %v", res, err)
	}
	if !exists(d.e.data+"/a", "big.jpg") || !exists(d.e.data+"/a", "unrelated.jpg") || exists(d.e.data+"/a", "small.jpg") {
		t.Fatal("wrong files left on disk")
	}
}

func TestDedupSimilarKeepRefusesAChangedPicture(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"a.jpg": blob(1, 5000), "b.jpg": blob(2, 3000)})
	makePhoto(t, d.core, sp, "a.jpg", 7, 100, 100)
	makePhoto(t, d.core, sp, "b.jpg", 7, 100, 100)
	d.refresh()
	g := d.groups(domain.DupSimilar)[0]
	// b.jpg is replaced by a file of another size after the analysis.
	writeFile(t, d.e.data+"/a", "b.jpg", blob(9, 3500))
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	keep := memberRef(t, g, "a", "a.jpg")
	res, err := d.core.Dedup.Keep(d.ctx, g.ID, []domain.NodeRef{keep})
	if !errors.Is(err, domain.ErrConflict) || len(res.Trashed) != 0 {
		t.Fatalf("Keep = %+v, %v", res, err)
	}
	if got, _ := os.ReadFile(osPath(d.e.data+"/a", "b.jpg")); !bytes.Equal(got, []byte(blob(9, 3500))) {
		t.Fatal("the changed file was touched")
	}
}

func TestChangingTheSimilarityThresholdRecomputesSimilarGroups(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{
		"a.jpg": blob(1, 5000), "b.jpg": blob(2, 3000), "x1.dat": blob(7, 6000), "x2.dat": blob(7, 6000),
	})
	const base = uint64(0xf0f0f0f00f0f0f0f)
	makePhoto(t, d.core, sp, "a.jpg", base, 100, 100)
	makePhoto(t, d.core, sp, "b.jpg", base^0b1010101010, 100, 100) // 5 bits apart: 92 %, grouped by default
	d.refresh()
	if len(d.groups(domain.DupSimilar)) != 1 {
		t.Fatalf("default threshold: groups = %+v", d.groups(domain.DupSimilar))
	}
	exactBefore := d.groups(domain.DupExact)
	if len(exactBefore) != 1 {
		t.Fatalf("exact groups = %+v", exactBefore)
	}

	ctx, cancel := context.WithCancel(d.ctx)
	done := make(chan struct{})
	go func() { defer close(done); d.core.Dedup.Run(ctx) }()
	defer func() { cancel(); <-done }()

	// 98 % allows a single differing bit: the pair is no longer similar, and nobody asked for a round.
	if _, err := d.core.Settings.Set(d.ctx, settings.KeySimilarThreshold, "98"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for len(d.groups(domain.DupSimilar)) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the similar groups were not recomputed after the threshold changed")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := d.groups(domain.DupExact); len(got) != 1 || got[0].ID != exactBefore[0].ID {
		t.Fatalf("exact groups changed: %+v", got)
	}
}
