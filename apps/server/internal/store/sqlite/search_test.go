package sqlite

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestFTSQuery(t *testing.T) {
	for in, want := range map[string]string{
		"rep":               `"rep"*`,
		"  Report.pdf ":     `"Report"* "pdf"*`,
		`a"b`:               `"a"* "b"*`,
		"NEAR(x y)":         `"NEAR"* "x"* "y"*`,
		"-*()^:{}":          ``,
		"résumé":            `"résumé"*`,
		"a b c d e f g h i": `"a"* "b"* "c"* "d"* "e"* "f"* "g"* "h"*`,
		"":                  ``,
	} {
		if got := ftsQuery(in); got != want {
			t.Errorf("ftsQuery(%q) = %s; want %s", in, got, want)
		}
	}
}

// TestSearchMigrationBackfills applies the migrations up to the tombstone one, adds rows,
// then applies the search migration: existing rows must be searchable.
func TestSearchMigrationBackfills(t *testing.T) {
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
	if _, err := p.UpTo(ctx, 4); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Report.pdf", "résumé.txt"} {
		if _, err := db.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, created_at, updated_at)
			VALUES (?, 1, 'file', ?, 'x', 'x')`, "u"+string(rune('0'+i)), name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes_fts WHERE nodes_fts MATCH '"rep"* OR "resume"*'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("backfilled rows found: %d, %v", n, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes_tri WHERE nodes_tri MATCH '"epo" OR "sum"'`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("backfilled rows found inside words: %d, %v", n, err)
	}
	// The index still agrees with the names after every kind of change (the triggers give it the old names).
	for _, stmt := range []string{
		`UPDATE nodes SET name = 'Invoice.pdf' WHERE name = 'Report.pdf'`,
		`DELETE FROM nodes WHERE name LIKE '%.txt'`,
		`INSERT INTO nodes (uuid, parent_id, kind, name, created_at, updated_at) VALUES ('z', 1, 'file', 'new.txt', 'x', 'x')`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	for q, want := range map[string]int{"epo": 0, "sum": 0, "voi": 1, "new": 1} {
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes_tri WHERE nodes_tri MATCH ?`, `"`+q+`"`).Scan(&n); err != nil || n != want {
			t.Fatalf("%q: %d rows, %v; want %d", q, n, err, want)
		}
	}
}
