package app

import (
	"context"
	"os"
	"reflect"
	"testing"
)

// TestRebuildAfterSpaceDBDeletion: the index is a cache of the disk. Deleting
// spaces/<id>.db and scanning again (as `edrive scan` does offline) must give
// back the same node set.
func TestRebuildAfterSpaceDBDeletion(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	core := e.open(t)
	sp, _ := seedSpace(t, e, core)
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, core, sp.ID)
	if len(before) != 12 {
		t.Fatalf("unexpected index: %v", before)
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}

	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(sp.DBPath + suffix); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(sp.DBPath); !os.IsNotExist(err) {
		t.Fatalf("space db still exists: %v", err)
	}

	core2 := e.open(t)
	defer core2.Close()
	got, err := core2.Spaces.Resolve(ctx, "hd1") // by name, as the CLI does
	if err != nil || got.ID != sp.ID {
		t.Fatalf("Resolve: %+v, %v", got, err)
	}
	if n := len(snapshot(t, core2, sp.ID)); n != 0 {
		t.Fatalf("a fresh db must only contain the root, got %d nodes", n)
	}
	st, err := core2.Spaces.Scan(ctx, sp.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Added != 12 || st.Removed != 0 {
		t.Fatalf("rebuild stats: %+v", st)
	}
	if after := snapshot(t, core2, sp.ID); !reflect.DeepEqual(before, after) {
		t.Fatalf("node set differs after rebuild:\nbefore %v\nafter  %v", before, after)
	}
}
