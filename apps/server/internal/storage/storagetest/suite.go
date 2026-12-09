// Package storagetest is the conformance suite every storage.Driver must pass.
package storagetest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// Run executes the suite. newDriver must return a fresh, empty driver.
func Run(t *testing.T, newDriver func(t *testing.T) storage.Driver) {
	t.Helper()
	cases := map[string]func(*testing.T, storage.Driver){
		"CreateStatOpen":     testCreateStatOpen,
		"OpenRange":          testOpenRange,
		"ListAndWalk":        testListAndWalk,
		"RenameAndRemove":    testRenameAndRemove,
		"RenameNoReplace":    testRenameNoReplace,
		"RenameCaseOnly":     testRenameCaseOnly,
		"Conflicts":          testConflicts,
		"PathEscape":         testPathEscape,
		"AtomicWrite":        testAtomicWrite,
		"ImportExclusive":    testImportExclusive,
		"CreateSizeMismatch": testCreateSizeMismatch,
	}
	names := make([]string, 0, len(cases))
	for n := range cases {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fn := cases[n]
		t.Run(n, func(t *testing.T) { fn(t, newDriver(t)) })
	}
}

func mustCreate(t *testing.T, d storage.Driver, p, content string) storage.Object {
	t.Helper()
	o, err := d.Create(context.Background(), p, strings.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatalf("Create(%q): %v", p, err)
	}
	return o
}

func mustMkdir(t *testing.T, d storage.Driver, p string) {
	t.Helper()
	if err := d.Mkdir(context.Background(), p); err != nil {
		t.Fatalf("Mkdir(%q): %v", p, err)
	}
}

func readAll(t *testing.T, rc io.ReadCloser) string {
	t.Helper()
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func testCreateStatOpen(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustMkdir(t, d, "docs")
	o := mustCreate(t, d, "docs/a.txt", "hello world")
	if o.Name != "a.txt" || o.Size != 11 || o.IsDir || o.Path != "docs/a.txt" {
		t.Fatalf("unexpected object: %+v", o)
	}
	st, err := d.Stat(ctx, "docs/a.txt")
	if err != nil || st.Size != 11 || time.Since(st.ModTime) > time.Hour {
		t.Fatalf("Stat: %+v, %v", st, err)
	}
	dir, err := d.Stat(ctx, "docs")
	if err != nil || !dir.IsDir {
		t.Fatalf("Stat dir: %+v, %v", dir, err)
	}
	root, err := d.Stat(ctx, "")
	if err != nil || !root.IsDir {
		t.Fatalf("Stat root: %+v, %v", root, err)
	}
	f, _, err := d.Open(ctx, "docs/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, f); got != "hello world" {
		t.Fatalf("content = %q", got)
	}
	// Create replaces atomically.
	mustCreate(t, d, "docs/a.txt", "v2")
	f, _, _ = d.Open(ctx, "docs/a.txt")
	if got := readAll(t, f); got != "v2" {
		t.Fatalf("content after replace = %q", got)
	}
	if _, err := d.Stat(ctx, "docs/missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Stat missing: %v", err)
	}
	if _, _, err := d.Open(ctx, "docs"); err == nil {
		t.Fatal("Open on a directory must fail")
	}
	if _, err := d.Create(ctx, "nodir/x.txt", strings.NewReader("x"), 1); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Create without parent: %v", err)
	}
}

func testOpenRange(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustCreate(t, d, "r.bin", "0123456789")
	for _, c := range []struct {
		off, n int64
		want   string
	}{{0, -1, "0123456789"}, {3, 4, "3456"}, {8, 100, "89"}, {10, -1, ""}} {
		rc, err := d.OpenRange(ctx, "r.bin", c.off, c.n)
		if err != nil {
			t.Fatal(err)
		}
		if got := readAll(t, rc); got != c.want {
			t.Fatalf("range(%d,%d) = %q, want %q", c.off, c.n, got, c.want)
		}
	}
	f, _, err := d.Open(ctx, "r.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Seek(5, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	if string(b) != "56789" {
		t.Fatalf("seek read = %q", b)
	}
}

func names(objs []storage.Object) []string {
	out := make([]string, len(objs))
	for i, o := range objs {
		out[i] = o.Path
	}
	sort.Strings(out)
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func testListAndWalk(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustMkdir(t, d, "a")
	mustMkdir(t, d, "a/b")
	mustCreate(t, d, "a/b/c.txt", "c")
	mustCreate(t, d, "a/x.txt", "x")
	mustCreate(t, d, "top.txt", "t")

	objs, next, err := d.List(ctx, "", "")
	if err != nil || next != "" {
		t.Fatalf("List: %v next=%q", err, next)
	}
	if got, want := names(objs), []string{"a", "top.txt"}; !equal(got, want) {
		t.Fatalf("List root = %v, want %v", got, want)
	}
	objs, _, _ = d.List(ctx, "a", "")
	if got, want := names(objs), []string{"a/b", "a/x.txt"}; !equal(got, want) {
		t.Fatalf("List a = %v, want %v", got, want)
	}
	if _, _, err := d.List(ctx, "nope", ""); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("List missing: %v", err)
	}

	var seen []string
	err = d.Walk(ctx, "", func(o storage.Object) error {
		seen = append(seen, o.Path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := seen, []string{"a", "a/b", "a/b/c.txt", "a/x.txt", "top.txt"}; !equal(got, want) {
		t.Fatalf("Walk = %v, want %v (parents first, lexical order)", got, want)
	}

	seen = nil
	_ = d.Walk(ctx, "", func(o storage.Object) error {
		seen = append(seen, o.Path)
		if o.Path == "a/b" {
			return storage.SkipDir
		}
		return nil
	})
	if got, want := seen, []string{"a", "a/b", "a/x.txt", "top.txt"}; !equal(got, want) {
		t.Fatalf("Walk with SkipDir = %v, want %v", got, want)
	}

	stop := errors.New("stop")
	if err := d.Walk(ctx, "", func(storage.Object) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("Walk must propagate callback errors, got %v", err)
	}
}

func testRenameAndRemove(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustMkdir(t, d, "d")
	mustCreate(t, d, "d/old.txt", "data")
	if err := d.Rename(ctx, "d/old.txt", "d/new.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Stat(ctx, "d/old.txt"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("old name still present: %v", err)
	}
	if err := d.Rename(ctx, "d", "e"); err != nil {
		t.Fatal(err)
	}
	f, _, err := d.Open(ctx, "e/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, f); got != "data" {
		t.Fatalf("content after rename = %q", got)
	}
	if err := d.Rename(ctx, "nope", "x"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Rename missing: %v", err)
	}
	if err := d.Remove(ctx, "e/new.txt"); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(ctx, "e/new.txt"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Remove twice: %v", err)
	}
	if err := d.Remove(ctx, "e"); err != nil {
		t.Fatalf("Remove empty dir: %v", err)
	}
	mustMkdir(t, d, "full")
	mustCreate(t, d, "full/f", "1")
	if err := d.Remove(ctx, "full"); err == nil {
		t.Fatal("Remove of a non-empty directory must fail")
	}
}

// testRenameNoReplace checks that Rename never replaces an existing target,
// whether a file or a directory, and leaves both sides untouched.
func testRenameNoReplace(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustMkdir(t, d, "src")
	mustCreate(t, d, "src/f", "from")
	mustMkdir(t, d, "dst")
	mustCreate(t, d, "dst/g", "to")
	if err := d.Rename(ctx, "src", "dst"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Rename dir onto existing dir: %v", err)
	}
	if err := d.Rename(ctx, "src/f", "dst"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Rename file onto existing dir: %v", err)
	}
	for _, p := range []string{"src/f", "dst/g"} {
		if _, err := d.Stat(ctx, p); err != nil {
			t.Fatalf("%s lost after a refused rename: %v", p, err)
		}
	}
	mustCreate(t, d, "other", "x")
	if err := d.Rename(ctx, "other", "src/f"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Rename file onto existing file: %v", err)
	}
	f, _, _ := d.Open(ctx, "src/f")
	if got := readAll(t, f); got != "from" {
		t.Fatalf("src/f was clobbered: %q", got)
	}
}

// testRenameCaseOnly checks that a rename that only changes the capitalization
// works, also on case-insensitive filesystems, for files and directories.
func testRenameCaseOnly(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustCreate(t, d, "case.txt", "data")
	mustMkdir(t, d, "folder")
	mustCreate(t, d, "folder/in.txt", "in")
	if err := d.Rename(ctx, "case.txt", "CASE.txt"); err != nil {
		t.Fatalf("case-only file rename: %v", err)
	}
	if err := d.Rename(ctx, "folder", "Folder"); err != nil {
		t.Fatalf("case-only dir rename: %v", err)
	}
	objs, _, err := d.List(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(objs); !equal(got, []string{"CASE.txt", "Folder"}) {
		t.Fatalf("listing after case-only renames = %v", got)
	}
	f, _, err := d.Open(ctx, "Folder/in.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, f); got != "in" {
		t.Fatalf("content = %q", got)
	}
	for _, o := range objs { // no temporary name is left behind
		if strings.HasPrefix(o.Name, storage.TempPrefix) {
			t.Fatalf("temporary entry left: %s", o.Name)
		}
	}
}

func testConflicts(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustMkdir(t, d, "dir")
	if err := d.Mkdir(ctx, "dir"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Mkdir twice: %v", err)
	}
	mustCreate(t, d, "a", "1")
	mustCreate(t, d, "b", "2")
	if err := d.Rename(ctx, "a", "b"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Rename onto existing: %v", err)
	}
	f, _, _ := d.Open(ctx, "b")
	if got := readAll(t, f); got != "2" {
		t.Fatalf("b was clobbered: %q", got)
	}
}

func testPathEscape(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	bad := []string{
		"..", "../x", "a/../../x", "a/..", "/etc/passwd", "/", "//host/share",
		storage.TempPrefix + "x",
	}
	for _, p := range bad {
		if _, err := d.Stat(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Stat(%q) = %v, want ErrInvalidPath", p, err)
		}
		if _, err := d.Create(ctx, p, strings.NewReader("x"), 1); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Create(%q) = %v, want ErrInvalidPath", p, err)
		}
		if _, _, err := d.Open(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Open(%q) = %v, want ErrInvalidPath", p, err)
		}
		if err := d.Remove(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Remove(%q) = %v, want ErrInvalidPath", p, err)
		}
		if err := d.Mkdir(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Mkdir(%q) = %v, want ErrInvalidPath", p, err)
		}
	}
	mustCreate(t, d, "ok", "1")
	if err := d.Rename(ctx, "ok", "../ok"); !errors.Is(err, storage.ErrInvalidPath) {
		t.Errorf("Rename to escaping path = %v", err)
	}
	if err := d.Rename(ctx, "../ok", "ok2"); !errors.Is(err, storage.ErrInvalidPath) {
		t.Errorf("Rename from escaping path = %v", err)
	}
	if err := d.Walk(ctx, "..", func(storage.Object) error { return nil }); !errors.Is(err, storage.ErrInvalidPath) {
		t.Errorf("Walk(..) = %v", err)
	}
	if _, _, err := d.List(ctx, "..", ""); !errors.Is(err, storage.ErrInvalidPath) {
		t.Errorf("List(..) = %v", err)
	}
	if _, err := d.OpenRange(ctx, "../x", 0, -1); !errors.Is(err, storage.ErrInvalidPath) {
		t.Errorf("OpenRange(../x) = %v", err)
	}
}

// testAtomicWrite checks that readers never see a partial file: while a write
// is in flight neither the target nor any temporary file is visible, and a
// failed write leaves nothing behind.
func testAtomicWrite(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	mustMkdir(t, d, "w")

	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := d.Create(ctx, "w/big.bin", pr, -1)
		done <- err
	}()
	if _, err := pw.Write(bytes.Repeat([]byte("a"), 1<<16)); err != nil {
		t.Fatal(err)
	}
	// The writer is blocked mid-stream: nothing may be visible yet.
	if _, err := d.Stat(ctx, "w/big.bin"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("partial file visible during write: %v", err)
	}
	if objs, _, _ := d.List(ctx, "w", ""); len(objs) != 0 {
		t.Fatalf("temporary file listed during write: %v", names(objs))
	}
	_, _ = pw.Write([]byte("tail"))
	pw.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	st, err := d.Stat(ctx, "w/big.bin")
	if err != nil || st.Size != 1<<16+4 {
		t.Fatalf("final file: %+v, %v", st, err)
	}

	// Failed write: no target, no leftovers.
	boom := errors.New("boom")
	pr2, pw2 := io.Pipe()
	go func() {
		_, _ = pw2.Write([]byte("partial"))
		pw2.CloseWithError(boom)
	}()
	if _, err := d.Create(ctx, "w/failed.bin", pr2, -1); !errors.Is(err, boom) {
		t.Fatalf("Create with failing reader: %v", err)
	}
	if _, err := d.Stat(ctx, "w/failed.bin"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("failed write left a file: %v", err)
	}
	// Failed replace keeps the previous content.
	mustCreate(t, d, "w/keep.txt", "original")
	pr3, pw3 := io.Pipe()
	go func() {
		_, _ = pw3.Write([]byte("new"))
		pw3.CloseWithError(boom)
	}()
	if _, err := d.Create(ctx, "w/keep.txt", pr3, -1); err == nil {
		t.Fatal("expected failure")
	}
	f, _, _ := d.Open(ctx, "w/keep.txt")
	if got := readAll(t, f); got != "original" {
		t.Fatalf("failed replace corrupted the file: %q", got)
	}
	objs, _, _ := d.List(ctx, "w", "")
	if got, want := names(objs), []string{"w/big.bin", "w/keep.txt"}; !equal(got, want) {
		t.Fatalf("List after failures = %v, want %v", got, want)
	}

	// Canceled context aborts the write.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := d.Create(cctx, "w/c.bin", strings.NewReader("x"), 1); err == nil {
		t.Fatal("Create with canceled context must fail")
	}
	if _, err := d.Stat(ctx, "w/c.bin"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("canceled write left a file: %v", err)
	}
}

func testImportExclusive(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "incoming.bin")
	if err := os.WriteFile(src, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, d, "in")
	o, err := d.Import(ctx, "in/file.bin", src)
	if err != nil || o.Size != 7 {
		t.Fatalf("Import: %+v, %v", o, err)
	}
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source must be consumed: %v", err)
	}
	f, _, _ := d.Open(ctx, "in/file.bin")
	if got := readAll(t, f); got != "payload" {
		t.Fatalf("content = %q", got)
	}
	src2 := filepath.Join(t.TempDir(), "again.bin")
	if err := os.WriteFile(src2, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Import(ctx, "in/file.bin", src2); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Import onto existing: %v", err)
	}
	if _, err := os.Stat(src2); err != nil {
		t.Fatalf("source must be kept on conflict: %v", err)
	}
	f, _, _ = d.Open(ctx, "in/file.bin")
	if got := readAll(t, f); got != "payload" {
		t.Fatalf("existing file was clobbered: %q", got)
	}
	if _, err := d.Import(ctx, "../out.bin", src2); !errors.Is(err, storage.ErrInvalidPath) {
		t.Fatalf("Import to escaping path: %v", err)
	}
	if _, err := d.Import(ctx, "nodir/x.bin", src2); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Import without parent: %v", err)
	}
}

func testCreateSizeMismatch(t *testing.T, d storage.Driver) {
	ctx := context.Background()
	if _, err := d.Create(ctx, "s.bin", strings.NewReader("abc"), 10); err == nil {
		t.Fatal("expected size mismatch error")
	}
	if _, err := d.Stat(ctx, "s.bin"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("size mismatch left a file: %v", err)
	}
}
