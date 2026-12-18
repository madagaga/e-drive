package sqlite

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

// seedFiles inserts n files of mixed extensions, with random modification times, in 50 folders.
func seedFiles(tb testing.TB, db *SpaceDB, n int) {
	tb.Helper()
	ctx := context.Background()
	root, err := db.Root(ctx)
	if err != nil {
		tb.Fatal(err)
	}
	tx, err := db.writer.BeginTx(ctx, nil)
	if err != nil {
		tb.Fatal(err)
	}
	defer tx.Rollback()
	var dirs []int64
	for i := 0; i < 50; i++ {
		res, err := tx.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, created_at, updated_at) VALUES (?, ?, 'folder', ?, 'x', 'x')`,
			fmt.Sprintf("dir-%d", i), root.ID, fmt.Sprintf("dir%02d", i))
		if err != nil {
			tb.Fatal(err)
		}
		id, _ := res.LastInsertId()
		dirs = append(dirs, id)
	}
	exts := []string{".jpg", ".jpg", ".jpg", ".mp4", ".pdf", ".docx", ".txt", ".mp3", ".zip", ".bin", ""}
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < n; i++ {
		if _, err := tx.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, size, mtime, created_at, updated_at) VALUES (?, ?, 'file', ?, 1000, ?, '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')`,
			fmt.Sprintf("f-%d", i), dirs[rnd.Intn(len(dirs))], fmt.Sprintf("file%06d%s", i, exts[rnd.Intn(len(exts))]), rnd.Int63n(1<<60)); err != nil {
			tb.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		tb.Fatal(err)
	}
}

func openSeeded(tb testing.TB, n int) *SpaceDB {
	tb.Helper()
	dir := tb.TempDir() // removed after the databases are closed (cleanups run last-in first-out)
	dbs := NewSpaceDBs()
	tb.Cleanup(func() { _ = dbs.Close() })
	ns, err := dbs.For(context.Background(), domain.Space{ID: "s", Name: "s", Status: domain.SpaceActive, DBPath: filepath.Join(dir, "s.db")})
	if err != nil {
		tb.Fatal(err)
	}
	db := ns.(*SpaceDB)
	seedFiles(tb, db, n)
	return db
}

// The browse listing walks nodes_file_mtime in order: no sort of the files, so a page costs the same on any library.
func TestBrowseUsesMtimeIndex(t *testing.T) {
	ctx := context.Background()
	db := openSeeded(t, 2000)
	q := photoHidden + ` SELECT n.id FROM nodes n WHERE n.kind = 'file' AND ` + photoVisible + ` ` + kindConds[domain.KindFilterImages] +
		` ORDER BY n.mtime DESC, n.id DESC LIMIT 100`
	rows, err := db.reader.QueryContext(ctx, `EXPLAIN QUERY PLAN `+q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	all := strings.Join(plan, "\n")
	if !strings.Contains(all, "nodes_file_mtime") || strings.Contains(all, "TEMP B-TREE") {
		t.Fatalf("browse query plan:\n%s", all)
	}
}

func TestKindStatsAndListAgree(t *testing.T) {
	ctx := context.Background()
	db := openSeeded(t, 3000)
	stats, err := db.KindStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, s := range stats {
		total += s.Count
		var listed int
		var pos *domain.BrowsePos
		for {
			es, err := db.ListBrowse(ctx, pos, 500, domain.BrowseFilter{Kind: s.Kind})
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range es {
				if domain.FileKindOf(e.Node.Name) != s.Kind {
					t.Fatalf("%s listed under %s", e.Node.Name, s.Kind)
				}
			}
			listed += len(es)
			if len(es) < 500 {
				break
			}
			last := es[len(es)-1].Node
			pos = &domain.BrowsePos{Mtime: last.Mtime.UnixNano(), ID: last.ID}
		}
		if int64(listed) != s.Count {
			t.Fatalf("%s: stats say %d, listing has %d", s.Kind, s.Count, listed)
		}
	}
	if total != 3000 {
		t.Fatalf("total = %d", total)
	}
}

// BenchmarkBrowse measures the queries of the mobile home screen over 200,000 files.
//
//	go test -run xxx -bench Browse -benchtime 5x ./internal/store/sqlite
func BenchmarkBrowse(b *testing.B) {
	ctx := context.Background()
	db := openSeeded(b, 200000)
	b.Run("kind-stats", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := db.KindStats(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, k := range []string{"", domain.KindFilterImages, domain.KindFilterArchives, domain.KindFilterOther} {
		b.Run("list-"+k, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := db.ListBrowse(ctx, nil, 100, domain.BrowseFilter{Kind: k}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
