package sqlite

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/photos"
)

type benchSpaces struct {
	domain.SpaceStore
	spaces []domain.Space
}

func (b *benchSpaces) ListSpaces(context.Context) ([]domain.Space, error) { return b.spaces, nil }

func (b *benchSpaces) GetSpace(_ context.Context, id string) (domain.Space, error) {
	for _, s := range b.spaces {
		if s.ID == id {
			return s, nil
		}
	}
	return domain.Space{}, domain.ErrNotFound
}

// seedPhotos inserts n processed media files straight into the tables (fast path for benchmarks), spread
// over 5 years in 100 folders, 1 in 50 below a hidden folder.
func seedPhotos(b *testing.B, db *SpaceDB, n int, seed int64) {
	b.Helper()
	ctx := context.Background()
	root, err := db.Root(ctx)
	if err != nil {
		b.Fatal(err)
	}
	rnd := rand.New(rand.NewSource(seed))
	tx, err := db.writer.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	var dirs []int64
	for i := 0; i < 101; i++ {
		name := fmt.Sprintf("dir%03d", i)
		if i == 100 {
			name = ".hidden"
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, created_at, updated_at) VALUES (?, ?, 'folder', ?, 'x', 'x')`,
			fmt.Sprintf("dir-%d-%d", seed, i), root.ID, name)
		if err != nil {
			b.Fatal(err)
		}
		id, _ := res.LastInsertId()
		dirs = append(dirs, id)
	}
	start := time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano()
	span := int64(5 * 365 * 24 * time.Hour)
	now := time.Now().UnixNano()
	for i := 0; i < n; i++ {
		uuid := fmt.Sprintf("%016x-%d", rnd.Uint64(), i)
		dir := dirs[rnd.Intn(100)]
		if i%50 == 0 {
			dir = dirs[100]
		}
		taken := start + rnd.Int63n(span)
		taken -= taken % int64(time.Second) // whole seconds: equal timestamps do happen
		if _, err := tx.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, size, mtime, created_at, updated_at) VALUES (?, ?, 'file', ?, 1000, ?, 'x', 'x')`,
			uuid, dir, fmt.Sprintf("IMG_%06d.jpg", i), now); err != nil {
			b.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO media (node_uuid, kind, mime, file_size, file_mtime, meta_done, taken_at, taken_source, width, height,
			thumb_status, content_key, origin, added_at, updated_at, phash) VALUES (?, 'image', 'image/jpeg', 1000, ?, 1, ?, 'exif', 4000, 3000, 'done', ?, 'scan', ?, ?, ?)`,
			uuid, now, taken, uuid, now, now, int64(rnd.Uint64())); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
}

// BenchmarkPhotos measures the timeline over 20,000 media files in 2 spaces (about 1 in 50 hidden).
//
//	go test -run xxx -bench Photos -benchtime 20x ./internal/store/sqlite
func BenchmarkPhotos(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir() // removed after the databases are closed (cleanups run last-in first-out)
	dbs := NewSpaceDBs()
	b.Cleanup(func() { _ = dbs.Close() })
	sp := &benchSpaces{}
	for i, id := range []string{"space-a", "space-b"} {
		s := domain.Space{ID: id, Name: id, Status: domain.SpaceActive, DBPath: filepath.Join(dir, id+".db")}
		ns, err := dbs.For(ctx, s)
		if err != nil {
			b.Fatal(err)
		}
		seedPhotos(b, ns.(*SpaceDB), 10000, int64(i+1))
		sp.spaces = append(sp.spaces, s)
	}
	svc := &photos.FanOut{Spaces: sp, Nodes: dbs}

	// A cursor in the middle of the timeline, found by paging.
	cur, n := "", 0
	for n < 9000 {
		pg, err := svc.List(ctx, photos.Request{Cursor: cur, Limit: 500})
		if err != nil {
			b.Fatal(err)
		}
		n += len(pg.Items)
		cur = pg.NextCursor
	}
	b.Run("first-page-200", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := svc.List(ctx, photos.Request{Limit: 200}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("deep-page-200", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := svc.List(ctx, photos.Request{Cursor: cur, Limit: 200}); err != nil {
				b.Fatal(err)
			}
		}
	})
	before := time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC)
	b.Run("before-jump-200", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := svc.List(ctx, photos.Request{Before: &before, Limit: 200}); err != nil {
				b.Fatal(err)
			}
		}
	})
	// Similar photos: a hash from the middle of the data set, at the default and at the widest distance.
	for _, md := range []int{6, domain.MaxSimilarDistance} {
		b.Run(fmt.Sprintf("similar-d%d", md), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := svc.Similar(ctx, "space-a", firstUUID(b, dbs, sp.spaces[0]), md, 30); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("summary", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := svc.Summary(ctx, 0, photos.Filter{}); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// firstUUID returns the uuid of some picture of the space (and gives it a known hash).
func firstUUID(b *testing.B, dbs *SpaceDBs, s domain.Space) string {
	b.Helper()
	ns, err := dbs.For(context.Background(), s)
	if err != nil {
		b.Fatal(err)
	}
	ps, err := ns.ListPhotos(context.Background(), nil, 1, domain.PhotoFilter{})
	if err != nil || len(ps) == 0 {
		b.Fatal(err)
	}
	return ps[0].Node.UUID
}
