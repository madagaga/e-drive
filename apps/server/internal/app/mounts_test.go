package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"e-drive/internal/domain"
)

// linkDir creates a link at link pointing to target: a junction on Windows (no privilege
// needed), a symlink elsewhere.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("cannot create junction: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
}

func TestMountsAndCreateByName(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	for _, d := range []string{"alpha", "beta"} {
		if err := os.MkdirAll(filepath.Join(e.data, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, e.data, "loose.txt", "x")

	sp, err := core.Spaces.Create(ctx, "Alpha", "alpha") // relative: mount name
	if err != nil {
		t.Fatalf("create by name: %v", err)
	}
	mounts, err := core.Spaces.Mounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(mounts) != 2 || mounts[0].Name != "alpha" || mounts[1].Name != "beta" {
		t.Fatalf("mounts = %+v", mounts)
	}
	if mounts[0].SpaceID != sp.ID || mounts[1].SpaceID != "" {
		t.Fatalf("space ids = %q %q", mounts[0].SpaceID, mounts[1].SpaceID)
	}
	if _, err := core.Spaces.Create(ctx, "Up", ".."); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create '..' = %v, want invalid", err)
	}
}

func TestCreateSpaceThroughLink(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	defer core.Close()
	elsewhere := t.TempDir()
	writeFile(t, elsewhere, "photo.jpg", "jpg")
	linkDir(t, elsewhere, filepath.Join(e.data, "photos"))

	mounts, err := core.Spaces.Mounts(ctx)
	if err != nil || len(mounts) != 1 || mounts[0].Name != "photos" {
		t.Fatalf("mounts = %+v, %v", mounts, err)
	}
	sp, err := core.Spaces.Create(ctx, "Photos", "photos")
	if err != nil {
		t.Fatalf("create through link: %v", err)
	}
	if _, err := core.Spaces.ScanPath(ctx, sp.ID, domain.ScanRequest{Path: "", Recursive: true}); err != nil {
		t.Fatalf("scan: %v", err)
	}
	l, err := core.Spaces.Browse(ctx, sp.ID, "")
	if err != nil || len(l.Nodes) != 1 {
		t.Fatalf("browse = %+v, %v", l, err)
	}

	// A link to a folder that contains the data directory itself is refused.
	linkDir(t, filepath.Dir(e.data), filepath.Join(e.data, "loop"))
	if sp, err := core.Spaces.Create(ctx, "Loop", "loop"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create loop = %v (root %q, data %q), want invalid", err, sp.Root, e.data)
	}
}
