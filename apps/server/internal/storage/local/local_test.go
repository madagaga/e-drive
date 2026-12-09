package local

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
	"e-drive/internal/storage/storagetest"
)

func TestConformance(t *testing.T) {
	storagetest.Run(t, func(t *testing.T) storage.Driver {
		d, err := New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return d
	})
}

func TestNewRequiresDirectory(t *testing.T) {
	if _, err := New(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing root: %v", err)
	}
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(f); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("file root: %v", err)
	}
}

func TestAbsoluteOSPathRejected(t *testing.T) {
	root := t.TempDir()
	d, _ := New(root)
	if _, err := d.Stat(context.Background(), root); !errors.Is(err, storage.ErrInvalidPath) {
		t.Fatalf("absolute OS path: %v", err)
	}
}

func TestSymlinkEscapeRejected(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inside.txt"), []byte("in"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "dirlink")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "filelink")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "inside.txt"), filepath.Join(root, "okfilelink")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	d, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, p := range []string{"dirlink", "dirlink/secret.txt", "filelink"} {
		if _, err := d.Stat(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Stat(%q) = %v, want ErrInvalidPath", p, err)
		}
		if _, _, err := d.Open(ctx, p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Open(%q) = %v, want ErrInvalidPath", p, err)
		}
	}
	if _, err := d.Create(ctx, "dirlink/new.txt", strings.NewReader("x"), 1); !errors.Is(err, storage.ErrInvalidPath) {
		t.Errorf("Create through escaping symlink = %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); err == nil {
		t.Error("a file was written outside the root")
	}
	var seen []string
	if err := d.Walk(ctx, "", func(o storage.Object) error { seen = append(seen, o.Path); return nil }); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(seen, ",")
	if got != "inside.txt,okfilelink" {
		t.Fatalf("Walk = %q; escaping links must be hidden, in-root file links kept", got)
	}
	if _, _, err := d.Open(ctx, "okfilelink"); err != nil {
		t.Errorf("in-root file symlink must be readable: %v", err)
	}
}

func TestImportCopyFallbackWhenRenameFails(t *testing.T) {
	root := t.TempDir()
	d, _ := New(root)
	calls := 0
	d.rename = func(oldpath, newpath string) error {
		calls++
		if calls == 1 { // simulate a cross-device rename of the source file
			return errors.New("invalid cross-device link")
		}
		return os.Rename(oldpath, newpath)
	}
	src := filepath.Join(t.TempDir(), "up.bin")
	if err := os.WriteFile(src, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := d.Import(context.Background(), "up.bin", src)
	if err != nil || o.Size != 4 {
		t.Fatalf("Import: %+v, %v", o, err)
	}
	if calls != 2 {
		t.Fatalf("rename calls = %d, want 2 (failed direct rename, then temp file rename)", calls)
	}
	if _, err := os.Stat(src); err == nil {
		t.Fatal("source must be removed after the copy")
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 || entries[0].Name() != "up.bin" {
		t.Fatalf("unexpected root content: %v", entries)
	}
}

func TestFileIDIsStableAcrossRename(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	d, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Capabilities().StableIDs {
		t.Fatal("the local driver provides stable ids")
	}
	if err := d.Mkdir(ctx, "dir"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "dir/b.txt"} {
		if _, err := d.Create(ctx, name, bytes.NewReader([]byte("x")), 1); err != nil {
			t.Fatal(err)
		}
	}
	ids := func() map[string]string {
		out := map[string]string{}
		if err := d.Walk(ctx, "", func(o storage.Object) error {
			id := o.FileID
			if id == "" { // listings carry it only when free (Unix)
				if id, err = d.FileID(ctx, o.Path); err != nil {
					return err
				}
			}
			out[o.Path] = id
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := ids()
	seen := map[string]bool{}
	for p, id := range before {
		if id == "" || seen[id] {
			t.Fatalf("missing or duplicate id for %q: %v", p, before)
		}
		seen[id] = true
	}
	if o, err := d.Stat(ctx, "a.txt"); err != nil || o.FileID != before["a.txt"] {
		t.Fatalf("Stat id = %q, %v; Walk id = %q", o.FileID, err, before["a.txt"])
	}
	if err := d.Rename(ctx, "a.txt", "dir/moved.txt"); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename(ctx, "dir", "dir2"); err != nil {
		t.Fatal(err)
	}
	after := ids()
	if after["dir2/moved.txt"] != before["a.txt"] || after["dir2/b.txt"] != before["dir/b.txt"] || after["dir2"] != before["dir"] {
		t.Fatalf("ids changed by renames:\nbefore %v\nafter  %v", before, after)
	}
}

func TestFSID(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	root := filepath.Join(base, "r")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	id, err := d.FSID(ctx)
	if err != nil || id == "" {
		t.Fatalf("FSID = %q, %v", id, err)
	}
	if again, _ := d.FSID(ctx); again != id {
		t.Fatalf("FSID is not stable: %q then %q", id, again)
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if _, err := d.FSID(ctx); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("FSID of a missing root: %v", err)
	}
}
