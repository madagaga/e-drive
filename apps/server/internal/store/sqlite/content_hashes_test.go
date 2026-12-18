package sqlite

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
)

// TestFingerprintsMigrateToContentHashes starts from the last space schema of v0.3.0 (migration 19), with fingerprint
// rows, and applies the rest: the full hashes already computed are kept as content hashes, the fingerprints go away.
func TestFingerprintsMigrateToContentHashes(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sub, err := fs.Sub(spaceMigrationsFS, "space_migrations")
	if err != nil {
		t.Fatal(err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 19); err != nil {
		t.Fatal(err)
	}
	full := strings.Repeat("ab", 32)
	for _, r := range []struct {
		uuid string
		hash any
	}{{"u1", full}, {"u2", nil}, {"u3", "not-hex"}} {
		if _, err := db.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, size, mtime, created_at, updated_at)
			VALUES (?, 1, 'file', ?, 10, 5, 'x', 'x')`, r.uuid, r.uuid); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO fingerprints (node_uuid, size, mtime, quick_hash, content_hash, updated_at)
			VALUES (?, 10, 5, 'q', ?, 1)`, r.uuid, r.hash); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var got string
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM content_hashes`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("content_hashes rows = %d, %v; want only the valid hash", n, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT lower(hex(hash)) FROM content_hashes WHERE node_uuid = 'u1' AND size = 10 AND mtime = 5`).Scan(&got); err != nil || got != full {
		t.Fatalf("carried hash = %q, %v", got, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name IN ('fingerprints', 'fingerprints_quick')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("fingerprints objects left: %d, %v", n, err)
	}
	// The size index of the importers' lookups stays.
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'nodes_file_size'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("nodes_file_size index: %d, %v", n, err)
	}
}
