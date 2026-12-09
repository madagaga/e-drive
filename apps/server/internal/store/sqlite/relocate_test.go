package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestRelocateSpaceDBs(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := Open(ctx, filepath.Join(dir, "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sp := domain.Space{ID: "s1", Name: "one", Status: domain.SpaceActive, DBPath: "/app/state/spaces/s1.db", CreatedAt: time.Now()}
	if err := st.CreateSpace(ctx, sp); err != nil {
		t.Fatal(err)
	}
	n, err := st.RelocateSpaceDBs(ctx, dir)
	if err != nil || n != 1 {
		t.Fatalf("relocate: n=%d err=%v", n, err)
	}
	got, err := st.GetSpace(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "spaces", "s1.db"); got.DBPath != want {
		t.Fatalf("db path %q, want %q", got.DBPath, want)
	}
	if n, err := st.RelocateSpaceDBs(ctx, dir); err != nil || n != 0 {
		t.Fatalf("second relocate: n=%d err=%v", n, err)
	}
}
