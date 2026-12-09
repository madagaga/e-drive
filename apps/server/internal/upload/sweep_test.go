package upload

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	"github.com/tus/tusd/v2/pkg/handler"
)

// makeUpload creates a tus upload with `received` of `size` bytes in dir.
func makeUpload(t *testing.T, dir, id string, size, received int64) {
	t.Helper()
	ctx := context.Background()
	store := filestore.New(dir)
	up, err := store.NewUpload(ctx, handler.FileInfo{ID: id, Size: size})
	if err != nil {
		t.Fatal(err)
	}
	if received > 0 {
		if _, err := up.WriteChunk(ctx, 0, strings.NewReader(strings.Repeat("x", int(received)))); err != nil {
			t.Fatal(err)
		}
	}
}

func age(t *testing.T, dir, id string, d time.Duration) {
	t.Helper()
	old := time.Now().Add(-d)
	for _, name := range []string{id, id + ".info"} {
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func has(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func TestSweepRemovesOrphanedUploads(t *testing.T) {
	dir := t.TempDir()
	makeUpload(t, dir, "done", 10, 10) // completed, never ingested
	makeUpload(t, dir, "fresh", 10, 4) // in progress, recent
	makeUpload(t, dir, "old", 10, 4)   // abandoned
	age(t, dir, "old", 48*time.Hour)
	makeUpload(t, dir, "oldempty", 10, 0) // created long ago, no data
	age(t, dir, "oldempty", 48*time.Hour)
	if err := os.WriteFile(filepath.Join(dir, "stray"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	age(t, dir, "stray", 48*time.Hour)
	if err := os.WriteFile(filepath.Join(dir, "newstray"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := Sweep(context.Background(), dir, StaleAfter, time.Now(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if res.Completed != 1 || res.Stale != 3 {
		t.Fatalf("result: %+v", res)
	}
	for _, name := range []string{"done", "done.info", "old", "old.info", "oldempty", "oldempty.info", "stray"} {
		if has(dir, name) {
			t.Errorf("%s survived", name)
		}
	}
	for _, name := range []string{"fresh", "fresh.info", "newstray"} {
		if !has(dir, name) {
			t.Errorf("%s was removed", name)
		}
	}
}

func TestSweepOfAMissingDirIsHarmless(t *testing.T) {
	res := Sweep(context.Background(), filepath.Join(t.TempDir(), "nope"), StaleAfter, time.Now(), nil)
	if res != (SweepResult{}) {
		t.Fatalf("%+v", res)
	}
}
