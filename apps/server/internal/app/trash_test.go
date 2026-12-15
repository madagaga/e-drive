package app

import (
	"context"
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
)

func sp(s string) *string { return &s }

// scanned returns a core with the seeded space (folder a, a/x.txt, f0..f9.txt) already indexed.
func scanned(t *testing.T, opts ...Option) (env, *Core, domain.Space, string) {
	t.Helper()
	e := newEnv(t)
	core := e.openWith(t, opts...)
	s, root := seedSpace(t, e, core)
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	return e, core, s, root
}

func exists(root, rel string) bool {
	_, err := os.Lstat(osPath(root, rel))
	return err == nil
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, de := range des {
		out = append(out, de.Name())
	}
	return out
}

func trashItems(t *testing.T, core *Core, id string) []domain.TrashItem {
	t.Helper()
	items, err := core.Spaces.ListTrash(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// ---- rename ----------------------------------------------------------------

func TestRenameFileAndFolderKeepUUIDs(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	f := mustNode(t, core, s.ID, "f1.txt")
	dir := mustNode(t, core, s.ID, "a")
	x := mustNode(t, core, s.ID, "a/x.txt")

	res, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/f1.txt", Name: sp("renamed.txt")})
	if err != nil || res.Path != "renamed.txt" || res.Node.UUID != f.UUID {
		t.Fatalf("rename file: %+v, %v", res, err)
	}
	if exists(root, "f1.txt") || !exists(root, "renamed.txt") {
		t.Fatal("disk not renamed")
	}
	if _, ok := nodeAt(t, core, s.ID, "f1.txt"); ok {
		t.Fatal("old name still indexed")
	}
	if n := mustNode(t, core, s.ID, "renamed.txt"); n.UUID != f.UUID || n.Size != f.Size {
		t.Fatalf("renamed node: %+v vs %+v", n, f)
	}

	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "a", Name: sp("b")}); err != nil {
		t.Fatalf("rename folder: %v", err)
	}
	if n := mustNode(t, core, s.ID, "b"); n.UUID != dir.UUID {
		t.Fatalf("folder uuid changed: %+v", n)
	}
	if n := mustNode(t, core, s.ID, "b/x.txt"); n.UUID != x.UUID || n.ID != x.ID {
		t.Fatalf("descendant changed: %+v vs %+v", n, x)
	}
	if _, ok := nodeAt(t, core, s.ID, "a"); ok {
		t.Fatal("old folder name still indexed")
	}
	// The index agrees with a scan of the disk: nothing to add, move or remove.
	if st := mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true, Force: true}); st.Added != 0 || st.Moved != 0 || st.Removed != 0 || st.Missing != 0 {
		t.Fatalf("scan after rename: %+v", st)
	}
}

func TestRenameRules(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)

	// Target taken: 409, nothing suffixed, nothing changed.
	_, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", Name: sp("f3.txt")})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("rename onto an existing name: %v", err)
	}
	if !exists(root, "f2.txt") || !exists(root, "f3.txt") {
		t.Fatal("a refused rename changed the disk")
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "x\x00y", strings.Repeat("n", 300), ".vault"} {
		if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", Name: sp(bad)}); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("rename to %q: %v", bad, err)
		}
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("nothing to do: %v", err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "", Name: sp("x")}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("rename root: %v", err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "../f2.txt", Name: sp("x")}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("escaping path: %v", err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "nope.txt", Name: sp("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing source: %v", err)
	}
	// A name that is not NFC is stored in NFC.
	res, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", Name: sp("cafe" + string(rune(0x301)) + ".txt")})
	if err != nil || res.Path != "caf"+string(rune(0xe9))+".txt" {
		t.Fatalf("NFC rename: %+v, %v", res, err)
	}
	// A sibling that differs only by case is a case collision, unless allowed.
	writeFile(t, root, "Case.txt", "c")
	_, err = core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f4.txt", Name: sp("case.txt")})
	if !errors.Is(err, domain.ErrCaseCollision) && !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("case collision: %v", err)
	}
}

func TestRenameCaseOnly(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	f := mustNode(t, core, s.ID, "f5.txt")
	res, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f5.txt", Name: sp("F5.TXT")})
	if err != nil || res.Node.UUID != f.UUID {
		t.Fatalf("case-only rename: %+v, %v", res, err)
	}
	found := false
	for _, n := range listDir(t, root) {
		if strings.HasPrefix(n, storage.TempPrefix) {
			t.Fatalf("temporary name left: %s", n)
		}
		found = found || n == "F5.TXT"
		if n == "f5.txt" {
			t.Fatal("old capitalization still on disk")
		}
	}
	if !found {
		t.Fatal("F5.TXT not on disk")
	}
	if _, ok := nodeAt(t, core, s.ID, "F5.TXT"); !ok {
		t.Fatal("new capitalization not indexed")
	}
	if _, ok := nodeAt(t, core, s.ID, "f5.txt"); ok {
		t.Fatal("old capitalization still indexed")
	}
}

// ---- move ------------------------------------------------------------------

func TestMoveFileAndFolder(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	writeFile(t, root, "docs/deep/y.txt", "y")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	f := mustNode(t, core, s.ID, "f1.txt")
	docs := mustNode(t, core, s.ID, "docs")
	y := mustNode(t, core, s.ID, "docs/deep/y.txt")

	res, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f1.txt", ParentPath: sp("/a")})
	if err != nil || res.Path != "a/f1.txt" || res.Node.UUID != f.UUID {
		t.Fatalf("move file: %+v, %v", res, err)
	}
	if !exists(root, "a/f1.txt") || exists(root, "f1.txt") {
		t.Fatal("disk not moved")
	}
	if n := mustNode(t, core, s.ID, "a/f1.txt"); n.UUID != f.UUID {
		t.Fatalf("uuid changed: %+v", n)
	}

	// Name and parent together; the folder takes its descendants along.
	res, err = core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "docs", ParentPath: sp("a"), Name: sp("papers")})
	if err != nil || res.Path != "a/papers" || res.Node.UUID != docs.UUID {
		t.Fatalf("move folder: %+v, %v", res, err)
	}
	if n := mustNode(t, core, s.ID, "a/papers/deep/y.txt"); n.UUID != y.UUID || n.ID != y.ID {
		t.Fatalf("descendant: %+v vs %+v", n, y)
	}
	if _, ok := nodeAt(t, core, s.ID, "docs"); ok {
		t.Fatal("old folder still indexed")
	}
	if st := mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true, Force: true}); st.Added != 0 || st.Moved != 0 || st.Removed != 0 {
		t.Fatalf("scan after move: %+v", st)
	}
	// Back to the root.
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "a/f1.txt", ParentPath: sp("")}); err != nil {
		t.Fatalf("move to root: %v", err)
	}
	if n := mustNode(t, core, s.ID, "f1.txt"); n.UUID != f.UUID {
		t.Fatalf("uuid after round trip: %+v", n)
	}
}

func TestMoveRefusals(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	writeFile(t, root, "a/sub/z.txt", "z")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})

	for _, dest := range []string{"a", "/a/sub"} { // itself, then a descendant
		if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "a", ParentPath: sp(dest)}); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("move a into %q: %v", dest, err)
		}
	}
	if !exists(root, "a/sub/z.txt") {
		t.Fatal("tree damaged by a refused move")
	}
	// Destination collision: 409, both sides untouched.
	writeFile(t, root, "a/f1.txt", "other")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f1.txt", ParentPath: sp("a")}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("destination collision: %v", err)
	}
	if b, _ := os.ReadFile(osPath(root, "a/f1.txt")); string(b) != "other" {
		t.Fatalf("destination clobbered: %q", b)
	}
	if !exists(root, "f1.txt") {
		t.Fatal("source lost")
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", ParentPath: sp("nope")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing destination folder: %v", err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", ParentPath: sp("f3.txt")}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("destination is a file: %v", err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", ParentPath: sp("../x")}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("escaping destination: %v", err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", ParentPath: sp(".vault")}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("vault destination: %v", err)
	}
	_, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", ParentPath: sp("a"), DestSpaceID: "another"})
	if !errors.Is(err, domain.ErrCrossSpace) || !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("cross-space move: %v", err)
	}
}

func TestMoveOfAnItemTheIndexDoesNotKnow(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.openWith(t)
	s, root := seedSpace(t, e, core) // never scanned: the index is empty
	res, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f1.txt", ParentPath: sp("a")})
	if err != nil || res.Node.UUID == "" {
		t.Fatalf("move of an unindexed file: %+v, %v", res, err)
	}
	if !exists(root, "a/f1.txt") {
		t.Fatal("disk not moved")
	}
	mustNode(t, core, s.ID, "a/f1.txt")
}

// ---- trash -----------------------------------------------------------------

func TestTrashListRestoreKeepsUUID(t *testing.T) {
	ctx := context.Background()
	e, core, s, root := scanned(t)
	f := mustNode(t, core, s.ID, "f1.txt")

	it, err := core.Spaces.Trash(ctx, s.ID, "/f1.txt")
	if err != nil {
		t.Fatal(err)
	}
	if exists(root, "f1.txt") {
		t.Fatal("file still in the space")
	}
	if _, ok := nodeAt(t, core, s.ID, "f1.txt"); ok {
		t.Fatal("trashed file still indexed")
	}
	if it.NodeUUID != f.UUID || it.OriginalPath != "f1.txt" || it.Name != "f1.txt" || it.IsDir || it.Size != f.Size {
		t.Fatalf("item: %+v", it)
	}
	if d := it.PurgeAfter.Sub(it.TrashedAt); d != domain.TrashRetention {
		t.Fatalf("retention = %v", d)
	}
	// The data is in the state directory, never in the space.
	data := filepath.Join(e.state, "spaces-data", s.ID, "trash", it.ID, "f1.txt")
	if b, err := os.ReadFile(data); err != nil || string(b) != "content 1" {
		t.Fatalf("trash data: %q, %v", b, err)
	}
	for _, n := range listDir(t, root) {
		if strings.Contains(n, "trash") {
			t.Fatalf("trash artefact in the space: %s", n)
		}
	}
	if items := trashItems(t, core, s.ID); len(items) != 1 || items[0].ID != it.ID {
		t.Fatalf("list: %+v", items)
	}
	// A scan does not see the trash, and does not resurrect the file.
	if st := mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true}); st.Added != 0 {
		t.Fatalf("scan after trash: %+v", st)
	}

	res, err := core.Spaces.Restore(ctx, s.ID, it.ID)
	if err != nil || res.Path != "f1.txt" || res.Node.UUID != f.UUID {
		t.Fatalf("restore: %+v, %v", res, err)
	}
	if n := mustNode(t, core, s.ID, "f1.txt"); n.UUID != f.UUID {
		t.Fatalf("uuid after restore: %+v want %s", n, f.UUID)
	}
	if b, _ := os.ReadFile(osPath(root, "f1.txt")); string(b) != "content 1" {
		t.Fatalf("restored content: %q", b)
	}
	if len(trashItems(t, core, s.ID)) != 0 {
		t.Fatal("record left after restore")
	}
	if _, err := os.Stat(filepath.Dir(data)); !os.IsNotExist(err) {
		t.Fatalf("trash folder left after restore: %v", err)
	}
	if _, err := core.Spaces.Restore(ctx, s.ID, it.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("restore twice: %v", err)
	}
}

func TestRestoreCollisionSuffixAndRecreatedParent(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)

	// Name taken meanwhile: " (1)", then " (2)".
	it, err := core.Spaces.Trash(ctx, s.ID, "f1.txt")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "f1.txt", "newcomer")
	res, err := core.Spaces.Restore(ctx, s.ID, it.ID)
	if err != nil || res.Path != "f1 (1).txt" {
		t.Fatalf("restore with collision: %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(osPath(root, "f1.txt")); string(b) != "newcomer" {
		t.Fatalf("the newcomer was replaced: %q", b)
	}
	if b, _ := os.ReadFile(osPath(root, "f1 (1).txt")); string(b) != "content 1" {
		t.Fatalf("restored content: %q", b)
	}
	mustNode(t, core, s.ID, "f1 (1).txt")
	it, err = core.Spaces.Trash(ctx, s.ID, "f1 (1).txt")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "f1 (1).txt", "again")
	if res, err = core.Spaces.Restore(ctx, s.ID, it.ID); err != nil || res.Path != "f1 (1) (1).txt" {
		t.Fatalf("second restore: %+v, %v", res, err)
	}

	// The parent folder is gone: it is recreated.
	x := mustNode(t, core, s.ID, "a/x.txt")
	it, err = core.Spaces.Trash(ctx, s.ID, "a/x.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(osPath(root, "a")); err != nil {
		t.Fatal(err)
	}
	res, err = core.Spaces.Restore(ctx, s.ID, it.ID)
	if err != nil || res.Path != "a/x.txt" || res.Node.UUID != x.UUID {
		t.Fatalf("restore into a missing parent: %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(osPath(root, "a/x.txt")); string(b) != "x" {
		t.Fatalf("content: %q", b)
	}
	if n := mustNode(t, core, s.ID, "a/x.txt"); n.UUID != x.UUID {
		t.Fatalf("uuid: %+v", n)
	}
}

func TestTrashAndRestoreFolder(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	writeFile(t, root, "a/sub/deep.txt", "deep!")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	dir := mustNode(t, core, s.ID, "a")

	it, err := core.Spaces.Trash(ctx, s.ID, "a")
	if err != nil {
		t.Fatal(err)
	}
	if !it.IsDir || it.NodeUUID != dir.UUID || it.Size != int64(len("x")+len("deep!")) {
		t.Fatalf("item: %+v", it)
	}
	if exists(root, "a") {
		t.Fatal("folder still in the space")
	}
	for _, p := range []string{"a", "a/x.txt", "a/sub/deep.txt"} {
		if indexed(core, s.ID, p) {
			t.Fatalf("%s still indexed", p)
		}
	}
	if n, err := core.Spaces.ListNodes(ctx, s.ID, ""); err != nil || len(n) != 10 {
		t.Fatalf("root listing after trash: %d, %v", len(n), err)
	}

	writeFile(t, root, "a/blocker.txt", "b") // the folder name is taken: "a (1)"
	res, err := core.Spaces.Restore(ctx, s.ID, it.ID)
	if err != nil || res.Path != "a (1)" || res.Node.UUID != dir.UUID {
		t.Fatalf("restore folder: %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(osPath(root, "a (1)/sub/deep.txt")); string(b) != "deep!" {
		t.Fatalf("restored tree: %q", b)
	}
	if n := mustNode(t, core, s.ID, "a (1)"); n.UUID != dir.UUID {
		t.Fatalf("folder uuid: %+v", n)
	}
	mustNode(t, core, s.ID, "a (1)/x.txt") // re-indexed by the targeted scan
	mustNode(t, core, s.ID, "a (1)/sub/deep.txt")
}

func TestTrashRefusals(t *testing.T) {
	ctx := context.Background()
	_, core, s, _ := scanned(t)
	for _, p := range []string{"", "/", "../x", ".vault", "a/.vault/z"} {
		if _, err := core.Spaces.Trash(ctx, s.ID, p); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Trash(%q): %v", p, err)
		}
	}
	if _, err := core.Spaces.Trash(ctx, s.ID, "missing.txt"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Trash of a missing file: %v", err)
	}
	if _, err := core.Spaces.Restore(ctx, s.ID, "unknown"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Restore unknown: %v", err)
	}
}

func TestPurgeAndEmptyTrash(t *testing.T) {
	ctx := context.Background()
	e, core, s, _ := scanned(t)
	var ids []string
	for _, p := range []string{"f1.txt", "f2.txt", "a"} {
		it, err := core.Spaces.Trash(ctx, s.ID, p)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, it.ID)
	}
	itemDir := func(id string) string { return filepath.Join(e.state, "spaces-data", s.ID, "trash", id) }

	if err := core.Spaces.PurgeTrashItem(ctx, s.ID, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(itemDir(ids[0])); !os.IsNotExist(err) {
		t.Fatalf("purged data still there: %v", err)
	}
	if items := trashItems(t, core, s.ID); len(items) != 2 {
		t.Fatalf("after purge: %+v", items)
	}
	if err := core.Spaces.PurgeTrashItem(ctx, s.ID, ids[0]); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("purge twice: %v", err)
	}
	if _, err := core.Spaces.Restore(ctx, s.ID, ids[0]); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("restore of a purged item: %v", err)
	}
	n, err := core.Spaces.EmptyTrash(ctx, s.ID)
	if err != nil || n != 2 {
		t.Fatalf("empty: %d, %v", n, err)
	}
	for _, id := range ids {
		if _, err := os.Stat(itemDir(id)); !os.IsNotExist(err) {
			t.Fatalf("data left for %s: %v", id, err)
		}
	}
	if len(trashItems(t, core, s.ID)) != 0 {
		t.Fatal("trash not empty")
	}
	if n, err := core.Spaces.EmptyTrash(ctx, s.ID); err != nil || n != 0 {
		t.Fatalf("empty twice: %d, %v", n, err)
	}
}

func TestExpiredTrashIsPurged(t *testing.T) {
	ctx := context.Background()
	clk := newClock()
	e, core, s, _ := scanned(t, WithClock(clk.Now))
	old, err := core.Spaces.Trash(ctx, s.ID, "f1.txt")
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(20 * 24 * time.Hour)
	young, err := core.Spaces.Trash(ctx, s.ID, "f2.txt")
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(10*24*time.Hour - time.Minute) // old: 30d - 1m, not yet expired
	if n, err := core.Spaces.PurgeExpiredTrash(ctx); err != nil || n != 0 {
		t.Fatalf("early purge: %d, %v", n, err)
	}
	clk.Advance(time.Minute) // old expires exactly now
	n, err := core.Spaces.PurgeExpiredTrash(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purge: %d, %v", n, err)
	}
	items := trashItems(t, core, s.ID)
	if len(items) != 1 || items[0].ID != young.ID {
		t.Fatalf("remaining: %+v", items)
	}
	if _, err := os.Stat(filepath.Join(e.state, "spaces-data", s.ID, "trash", old.ID)); !os.IsNotExist(err) {
		t.Fatalf("expired data left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.state, "spaces-data", s.ID, "trash", young.ID)); err != nil {
		t.Fatalf("young data lost: %v", err)
	}
}

func TestSchedulerPurgesExpiredTrash(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clk := newClock()
	_, core, s, _ := scanned(t, WithClock(clk.Now), WithSchedulerTick(5*time.Millisecond))
	if _, err := core.Spaces.Trash(ctx, s.ID, "f1.txt"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(domain.TrashRetention + time.Hour)
	done := make(chan struct{})
	go func() { core.Spaces.RunScheduler(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	for i := 0; i < 1000; i++ {
		if len(trashItems(t, core, s.ID)) == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the scheduler did not purge the expired item")
}

// A rename that fails because the trash is on another volume falls back to a
// streamed copy, then removes the original.
func TestTrashAcrossVolumesFallsBackToCopy(t *testing.T) {
	ctx := context.Background()
	calls := 0
	e, core, s, root := scanned(t, WithTrashRename(func(oldpath, newpath string) error {
		calls++
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: space.ErrCrossDevice}
	}))
	writeFile(t, root, "a/sub/deep.txt", "deep!")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	dir := mustNode(t, core, s.ID, "a")

	it, err := core.Spaces.Trash(ctx, s.ID, "a")
	if err != nil || calls != 1 {
		t.Fatalf("trash folder: %+v, calls=%d, %v", it, calls, err)
	}
	if exists(root, "a") {
		t.Fatal("original not removed")
	}
	data := filepath.Join(e.state, "spaces-data", s.ID, "trash", it.ID, "a")
	if b, _ := os.ReadFile(filepath.Join(data, "sub", "deep.txt")); string(b) != "deep!" {
		t.Fatalf("copied content: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(data, "x.txt")); string(b) != "x" {
		t.Fatalf("copied content: %q", b)
	}
	// Single file too.
	var copied int64
	f, err := core.Spaces.Trash(space.WithProgress(ctx, func(n int64) { copied += n }), s.ID, "f3.txt")
	if err != nil {
		t.Fatal(err)
	}
	if copied != int64(len("content 3")) {
		t.Fatalf("progress reported %d bytes", copied)
	}
	if b, _ := os.ReadFile(filepath.Join(e.state, "spaces-data", s.ID, "trash", f.ID, "f3.txt")); string(b) != "content 3" {
		t.Fatalf("copied file: %q", b)
	}
	if exists(root, "f3.txt") {
		t.Fatal("original file not removed")
	}
	res, err := core.Spaces.Restore(ctx, s.ID, it.ID)
	if err != nil || res.Node.UUID != dir.UUID {
		t.Fatalf("restore: %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(osPath(root, "a/sub/deep.txt")); string(b) != "deep!" {
		t.Fatalf("restored: %q", b)
	}
}

// Any other rename failure is an error and leaves the original untouched.
func TestTrashRenameFailureKeepsTheOriginal(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t, WithTrashRename(func(string, string) error { return errors.New("disk on fire") }))
	if _, err := core.Spaces.Trash(ctx, s.ID, "f1.txt"); err == nil {
		t.Fatal("expected an error")
	}
	if !exists(root, "f1.txt") {
		t.Fatal("original lost")
	}
	mustNode(t, core, s.ID, "f1.txt")
	if len(trashItems(t, core, s.ID)) != 0 {
		t.Fatal("a record was left behind")
	}
}

// ---- offline and locking ---------------------------------------------------

func TestMutationsRefusedWhenOffline(t *testing.T) {
	ctx := context.Background()
	e, core, s, _ := scanned(t)
	it, err := core.Spaces.Trash(ctx, s.ID, "f1.txt")
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string) {
		t.Helper()
		if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f2.txt", Name: sp("g.txt")}); !errors.Is(err, domain.ErrOffline) {
			t.Errorf("%s: move: %v", what, err)
		}
		if _, err := core.Spaces.Trash(ctx, s.ID, "f2.txt"); !errors.Is(err, domain.ErrOffline) {
			t.Errorf("%s: trash: %v", what, err)
		}
		if _, err := core.Spaces.Restore(ctx, s.ID, it.ID); !errors.Is(err, domain.ErrOffline) {
			t.Errorf("%s: restore: %v", what, err)
		}
	}
	// Disk away.
	rename(t, e.data, "hd1", "hd1-away")
	check("root missing")
	if got, _ := core.Spaces.Get(ctx, s.ID); got.Status != domain.SpaceOffline {
		t.Fatalf("status = %q", got.Status)
	}
	// The trash can still be listed and purged while offline (its data is in the state dir).
	if len(trashItems(t, core, s.ID)) != 1 {
		t.Fatal("trash not listable while offline")
	}
	rename(t, e.data, "hd1-away", "hd1")
	// A different filesystem under the same path.
	if _, err := core.Spaces.Scan(ctx, s.ID, false); err != nil { // back online
		t.Fatal(err)
	}
	if err := core.Store.SetSpaceFsID(ctx, s.ID, "another-disk"); err != nil {
		t.Fatal(err)
	}
	check("filesystem changed")
	if err := core.Spaces.PurgeTrashItem(ctx, s.ID, it.ID); err != nil {
		t.Fatalf("purge while offline: %v", err)
	}
}

func TestMutationsAreRefusedDuringAScan(t *testing.T) {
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
	s, root := seedSpace(t, e, core)
	done := make(chan error, 1)
	go func() {
		_, err := core.Spaces.Scan(ctx, s.ID, false)
		done <- err
	}()
	<-started
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f1.txt", Name: sp("z.txt")}); !errors.Is(err, domain.ErrScanRunning) {
		t.Errorf("move during a scan: %v", err)
	}
	if _, err := core.Spaces.Trash(ctx, s.ID, "f1.txt"); !errors.Is(err, domain.ErrScanRunning) {
		t.Errorf("trash during a scan: %v", err)
	}
	if !exists(root, "f1.txt") {
		t.Error("a refused mutation changed the disk")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f1.txt", Name: sp("z.txt")}); err != nil {
		t.Fatalf("move after the scan: %v", err)
	}
	// The mutation lock is released (and a mutation is not reported as a scan).
	if ss, _ := core.Spaces.ScanStatus(ctx, s.ID); ss.Running {
		t.Fatalf("status: %+v", ss)
	}
	if _, err := core.Spaces.Scan(ctx, s.ID, false); err != nil {
		t.Fatalf("scan after the mutation: %v", err)
	}
}

// ---- HTTP ------------------------------------------------------------------

func TestTrashRoutesOverHTTP(t *testing.T) {
	e, core, s, root := scanned(t)
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	base := srv.URL + "/api/spaces/" + s.ID
	do := func(method, url, body string) (int, string) {
		t.Helper()
		req, err := nethttp.NewRequest(method, url, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := nethttp.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	expect := func(code int, contains string, gotCode int, body string) {
		t.Helper()
		if gotCode != code || !strings.Contains(body, contains) {
			t.Fatalf("got %d %s; want %d containing %q", gotCode, body, code, contains)
		}
	}

	// Rename.
	c, b := do("PATCH", base+"/nodes", `{"path":"/f1.txt","name":"one.txt"}`)
	expect(200, `"path":"/one.txt"`, c, b)
	if !strings.Contains(b, `"id":"`+mustNode(t, core, s.ID, "one.txt").UUID+`"`) {
		t.Fatalf("rename response lacks the node uuid: %s", b)
	}
	c, b = do("PATCH", base+"/nodes", `{"path":"/f2.txt","name":"f3.txt"}`)
	expect(409, `"error"`, c, b)
	c, b = do("PATCH", base+"/nodes", `{"path":"/f2.txt","name":"a/b"}`)
	expect(400, `"error"`, c, b)
	c, b = do("PATCH", base+"/nodes", `{"path":"/f2.txt"}`)
	expect(400, `"error"`, c, b)
	c, b = do("PATCH", base+"/nodes", `{"path":"/f2.txt","bogus":1}`)
	expect(400, `"error"`, c, b)
	c, b = do("PATCH", base+"/nodes", `{"path":"/nope.txt","name":"x"}`)
	expect(404, `"error"`, c, b)
	// Move.
	c, b = do("PATCH", base+"/nodes", `{"path":"/f2.txt","parent_path":"/a"}`)
	expect(200, `"path":"/a/f2.txt"`, c, b)
	c, b = do("PATCH", base+"/nodes", `{"path":"/a","parent_path":"/a"}`)
	expect(400, `"error"`, c, b)
	c, b = do("PATCH", base+"/nodes", `{"path":"/f4.txt","parent_path":"/a","space_id":"other"}`)
	expect(400, `"code":"cross_space_not_supported"`, c, b)

	// Trash, list, restore.
	c, b = do("DELETE", base+"/nodes?path=/f5.txt", "")
	expect(200, `"original_path":"/f5.txt"`, c, b)
	c, b = do("DELETE", base+"/nodes?path=/nope.txt", "")
	expect(404, `"error"`, c, b)
	c, b = do("DELETE", base+"/nodes?path=/", "")
	expect(400, `"error"`, c, b)
	items := trashItems(t, core, s.ID)
	if len(items) != 1 {
		t.Fatalf("trash: %+v", items)
	}
	c, b = do("GET", base+"/trash", "")
	expect(200, `"id":"`+items[0].ID+`"`, c, b)
	if !strings.Contains(b, `"purge_after"`) || !strings.Contains(b, `"is_dir":false`) {
		t.Fatalf("trash list: %s", b)
	}
	c, b = do("POST", base+"/trash/"+items[0].ID+"/restore", "")
	expect(200, `"path":"/f5.txt"`, c, b)
	c, b = do("POST", base+"/trash/"+items[0].ID+"/restore", "")
	expect(404, `"error"`, c, b)

	// Purge one, empty the rest.
	c, _ = do("DELETE", base+"/nodes?path=/f6.txt", "")
	do("DELETE", base+"/nodes?path=/f7.txt", "")
	do("DELETE", base+"/nodes?path=/f8.txt", "")
	items = trashItems(t, core, s.ID)
	if c != 200 || len(items) != 3 {
		t.Fatalf("trash before purge: %d %+v", c, items)
	}
	c, b = do("DELETE", base+"/trash/"+items[0].ID, "")
	if c != 204 || b != "" {
		t.Fatalf("purge: %d %s", c, b)
	}
	c, b = do("DELETE", base+"/trash/"+items[0].ID, "")
	expect(404, `"error"`, c, b)
	c, b = do("DELETE", base+"/trash", "")
	expect(200, `"purged":2`, c, b)
	c, b = do("GET", base+"/trash", "")
	expect(200, `"items":[]`, c, b)
	c, b = do("GET", srv.URL+"/api/spaces/unknown/trash", "")
	expect(404, `"error"`, c, b)

	// A scan holding the lock: 409 scan_running is covered by the service test; here, offline.
	rename(t, e.data, "hd1", "hd1-away")
	_ = root
	c, b = do("PATCH", base+"/nodes", `{"path":"/f9.txt","name":"nine.txt"}`)
	expect(409, `"code":"offline"`, c, b)
	c, b = do("DELETE", base+"/nodes?path=/f9.txt", "")
	expect(409, `"code":"offline"`, c, b)
	c, b = do("POST", base+"/trash/whatever/restore", "")
	expect(409, `"code":"offline"`, c, b)
}

// indexed reports whether a path is in the index (a missing parent folder is not an error).
func indexed(core *Core, spaceID, p string) bool {
	dir, name := path.Split(strings.Trim(p, "/"))
	nodes, err := core.Spaces.ListNodes(context.Background(), spaceID, dir)
	if err != nil {
		return false
	}
	for _, n := range nodes {
		if n.Name == name {
			return true
		}
	}
	return false
}
