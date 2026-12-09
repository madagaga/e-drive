package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

// seedSpace creates data/hd1 with a/x.txt plus 10 files, and adopts it.
func seedSpace(t *testing.T, e env, core *Core) (domain.Space, string) {
	t.Helper()
	root := filepath.Join(e.data, "hd1")
	writeFile(t, root, "a/x.txt", "x")
	for i := 0; i < 10; i++ {
		writeFile(t, root, "f"+strconv.Itoa(i)+".txt", "content "+strconv.Itoa(i))
	}
	sp, err := core.Spaces.Create(context.Background(), "hd1", root)
	if err != nil {
		t.Fatalf("Create space: %v", err)
	}
	return sp, root
}

func TestScanAddModifyDeleteRename(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	sp, root := seedSpace(t, e, core)

	st, err := core.Spaces.Scan(ctx, sp.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Added != 12 || st.Updated != 0 || st.Removed != 0 { // folder a, a/x.txt, 10 files
		t.Fatalf("first scan: %+v", st)
	}
	st, err = core.Spaces.Scan(ctx, sp.ID, false)
	if err != nil || st.Added != 0 || st.Updated != 0 || st.Removed != 0 || st.Unchanged != 12 {
		t.Fatalf("idempotent rescan: %+v, %v", st, err)
	}

	// External changes: add, modify (size), touch (mtime only), delete.
	writeFile(t, root, "new.txt", "brand new")
	writeFile(t, root, "f1.txt", "changed content!!")
	bump(t, root, "f2.txt")
	if err := os.Remove(filepath.Join(root, "f3.txt")); err != nil {
		t.Fatal(err)
	}
	st, err = core.Spaces.Scan(ctx, sp.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Added != 1 || st.Updated != 2 || st.Removed != 1 {
		t.Fatalf("after external changes: %+v", st)
	}
	got := snapshot(t, core, sp.ID)
	for _, want := range []string{"/new.txt file 9", "/f1.txt file 17"} {
		if !contains(got, want) {
			t.Errorf("snapshot misses %q: %v", want, got)
		}
	}
	if contains(got, "/f3.txt file 9") {
		t.Errorf("deleted file still indexed: %v", got)
	}

	// A rename is a move: same node, new name, no add or remove.
	if err := os.Rename(filepath.Join(root, "new.txt"), filepath.Join(root, "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	st, err = core.Spaces.Scan(ctx, sp.ID, false)
	if err != nil || st.Moved != 1 || st.Added != 0 || st.Removed != 0 || st.Updated != 0 {
		t.Fatalf("rename scan: %+v, %v", st, err)
	}

	// Last scan time is recorded.
	got2, err := core.Spaces.Get(ctx, sp.ID)
	if err != nil || got2.LastScanAt == nil {
		t.Fatalf("last_scan_at not recorded: %+v, %v", got2, err)
	}
}

func TestScanSkipsTempAndVault(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	sp, root := seedSpace(t, e, core)
	writeFile(t, root, ".vault/secret.bin", "secret")
	writeFile(t, root, ".edrive-tmp-123", "partial")
	writeFile(t, root, "a/.vault", "a file named like the vault")
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		t.Fatal(err)
	}
	snap := snapshot(t, core, sp.ID)
	if len(snap) != 12 {
		t.Errorf("expected 12 nodes, got %d: %v", len(snap), snap)
	}
	for _, line := range snap {
		if strings.Contains(line, ".vault") || strings.Contains(line, ".edrive-tmp-") {
			t.Errorf("reserved entry indexed: %q", line)
		}
	}
}
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestScanMassDisappearanceGuard(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	sp, root := seedSpace(t, e, core)
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, core, sp.ID)

	// 5 of 12 nodes vanish (41 % > 20 %).
	for i := 0; i < 5; i++ {
		if err := os.Remove(filepath.Join(root, "f"+strconv.Itoa(i)+".txt")); err != nil {
			t.Fatal(err)
		}
	}
	_, err := core.Spaces.Scan(ctx, sp.ID, false)
	if !errors.Is(err, domain.ErrSuspended) {
		t.Fatalf("expected ErrSuspended, got %v", err)
	}
	got, _ := core.Spaces.Get(ctx, sp.ID)
	if got.Status != domain.SpaceSuspended {
		t.Fatalf("status = %q", got.Status)
	}
	if after := snapshot(t, core, sp.ID); !reflect.DeepEqual(before, after) {
		t.Fatalf("index was purged despite the guard:\nbefore %v\nafter  %v", before, after)
	}
	// Still suspended: a normal scan refuses to run.
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); !errors.Is(err, domain.ErrSuspended) {
		t.Fatalf("scan of a suspended space without force: %v", err)
	}
	// Uploads are refused too.
	if err := core.Spaces.ValidateUpload(ctx, sp.ID, "", "x.txt", false); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("upload into suspended space: %v", err)
	}
	// Confirmation: force.
	st, err := core.Spaces.Scan(ctx, sp.ID, true)
	if err != nil || st.Removed != 5 {
		t.Fatalf("forced scan: %+v, %v", st, err)
	}
	got, _ = core.Spaces.Get(ctx, sp.ID)
	if got.Status != domain.SpaceActive {
		t.Fatalf("status after force = %q", got.Status)
	}
}

func TestScanEmptyRootIsOfflineNotPurged(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	sp, root := seedSpace(t, e, core)
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(root)
	for _, en := range entries {
		if err := os.RemoveAll(filepath.Join(root, en.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("empty root: %v", err)
	}
	if n := len(snapshot(t, core, sp.ID)); n != 12 {
		t.Fatalf("index purged: %d nodes left", n)
	}
}

func TestCreateSpaceValidation(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	outside := t.TempDir()
	inside := filepath.Join(e.data, "ok")
	if err := os.MkdirAll(filepath.Join(inside, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, e.data, "file.txt", "x")
	cases := []struct {
		name, root string
		want       error
	}{
		{"outside", outside, domain.ErrInvalid},
		{"datadir", e.data, domain.ErrInvalid},
		{"escape", filepath.Join(inside, "..", ".."), domain.ErrInvalid},
		{"missing", filepath.Join(e.data, "missing"), domain.ErrNotFound},
		{"file", filepath.Join(e.data, "file.txt"), domain.ErrInvalid},
		{"", inside, domain.ErrInvalid},
	}
	for _, c := range cases {
		if _, err := core.Spaces.Create(ctx, c.name, c.root); !errors.Is(err, c.want) {
			t.Errorf("Create(%q, %q) = %v, want %v", c.name, c.root, err, c.want)
		}
	}
	if _, err := core.Spaces.Create(ctx, "ok", inside); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.Create(ctx, "ok", filepath.Join(e.data, "other")); err == nil {
		t.Error("duplicate name accepted")
	}
	if _, err := core.Spaces.Create(ctx, "nested", filepath.Join(inside, "sub")); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("overlapping root: %v", err)
	}
	// Adoption writes nothing in the folder.
	entries, _ := os.ReadDir(inside)
	if len(entries) != 1 || entries[0].Name() != "sub" {
		t.Errorf("adoption modified the folder: %v", entries)
	}
}
