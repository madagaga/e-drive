package sqlite

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenMigratesAndSeedsInstanceOnce(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "system.db")

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	first, err := s.Instance(ctx)
	if err != nil {
		t.Fatalf("Instance: %v", err)
	}
	if len(first.ID) != 36 || first.CreatedAt.IsZero() {
		t.Fatalf("unexpected instance: %+v", first)
	}

	var mode string
	if err := s.reader.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q, err %v", mode, err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopen: migrations are idempotent, same UUID.
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	second, err := s2.Instance(ctx)
	if err != nil {
		t.Fatalf("Instance after reopen: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("instance id changed: %s -> %s", first.ID, second.ID)
	}
	var n int
	if err := s2.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM instance`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("instance rows = %d, err %v", n, err)
	}
}
