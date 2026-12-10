package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestUsageSumsFilesVersionsAndTrash(t *testing.T) {
	ctx := context.Background()
	db, err := OpenSpaceDB(ctx, filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root, err := db.Root(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if u, err := db.Usage(ctx); err != nil || u != (domain.SpaceUsage{}) {
		t.Fatalf("empty space: %+v, %v", u, err)
	}

	mtime := time.Unix(1700000000, 0)
	var gone domain.Node
	for name, size := range map[string]int64{"a": 100, "b": 50, "gone": 1000} {
		n, _, err := db.Upsert(ctx, domain.Node{ParentID: &root.ID, Kind: domain.KindFile, Name: name, Size: size, Mtime: mtime})
		if err != nil {
			t.Fatal(err)
		}
		if name == "gone" {
			gone = n
		}
	}
	if _, _, err := db.Upsert(ctx, domain.Node{ParentID: &root.ID, Kind: domain.KindFolder, Name: "dir"}); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkMissing(ctx, []int64{gone.ID}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddVersion(ctx, domain.FileVersion{NodeUUID: "u1", Size: 7, Mtime: mtime, CreatedAt: mtime, StoragePath: "v/1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddVersion(ctx, domain.FileVersion{NodeUUID: "u1", Size: 3, Mtime: mtime, CreatedAt: mtime, StoragePath: "v/2"}); err != nil {
		t.Fatal(err)
	}
	if err := db.AddTrash(ctx, domain.TrashItem{ID: "t1", NodeUUID: "n1", OriginalPath: "x", Name: "x", Size: 20, TrashedAt: mtime, PurgeAfter: mtime}); err != nil {
		t.Fatal(err)
	}

	u, err := db.Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (domain.SpaceUsage{Files: 150, Versions: 10, Trash: 20}); u != want {
		t.Errorf("usage = %+v, want %+v (tombstones excluded)", u, want)
	}
	if u.Total() != 180 {
		t.Errorf("total = %d", u.Total())
	}
}
