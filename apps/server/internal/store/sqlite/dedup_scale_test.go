package sqlite

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/domain"
)

// fillDedupRows inserts n file nodes with a fingerprint row (content hash set) and n picture rows with a
// perceptual hash into a fresh space database: rows only, no files. Files i < shared have a twin with the same
// size and content hash in the other space; a tenth of the pictures are near copies of the previous one.
func fillDedupRows(t testing.TB, d *SpaceDB, space, n, shared int) {
	t.Helper()
	ctx := context.Background()
	root, err := d.Root(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := d.writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	node, err := tx.PrepareContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, size, mtime, created_at, updated_at) VALUES (?, ?, 'file', ?, ?, 5, 'x', 'x')`)
	if err != nil {
		t.Fatal(err)
	}
	fpStmt, err := tx.PrepareContext(ctx, `INSERT INTO fingerprints (node_uuid, size, mtime, quick_hash, content_hash, updated_at) VALUES (?, ?, 5, ?, ?, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	media, err := tx.PrepareContext(ctx, `INSERT INTO media (node_uuid, kind, mime, file_size, file_mtime, meta_done, taken_at, width, height, rotation, thumb_status, origin, added_at, updated_at, phash)
	  VALUES (?, 'image', 'image/jpeg', ?, 5, 1, 1, 4000, 3000, 0, 'done', 'scan', 1, 1, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(int64(space)))
	var prev uint64
	for i := 0; i < n; i++ {
		uuid := fmt.Sprintf("s%d-%06d", space, i)
		size := int64(2000 + i)
		seed := i
		if i >= shared { // unique to this space
			seed = i + space*10_000_000
			size = int64(5_000_000 + space*1_000_000 + i)
		}
		hash := fmt.Sprintf("%016x%048x", seed, 0)
		if _, err := node.ExecContext(ctx, uuid, root.ID, fmt.Sprintf("f%06d.jpg", i), size); err != nil {
			t.Fatal(err)
		}
		if _, err := fpStmt.ExecContext(ctx, uuid, size, fmt.Sprintf("%x", seed), hash); err != nil {
			t.Fatal(err)
		}
		ph := rng.Uint64()
		if i%10 == 9 {
			ph = prev ^ 1<<uint(rng.Intn(64)) ^ 1<<uint(rng.Intn(64))
		}
		prev = ph
		if _, err := media.ExecContext(ctx, uuid, size, int64(ph)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// TestDedupScale100kRows measures the computation of the groups over 100,000 files in two spaces (rows only).
func TestDedupScale100kRows(t *testing.T) {
	if testing.Short() {
		t.Skip("scale test")
	}
	ctx := context.Background()
	var dbs []*SpaceDB
	for i := 1; i <= 2; i++ {
		d, err := OpenSpaceDB(ctx, filepath.Join(t.TempDir(), fmt.Sprintf("s%d.db", i)))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		fillDedupRows(t, d, i, 50_000, 15_000)
		dbs = append(dbs, d)
	}
	var fps []dedup.FingerprintSource
	var pics []dedup.PictureSource
	for i, d := range dbs {
		id := fmt.Sprintf("space%d", i+1)
		fps = append(fps, dedup.FingerprintSource{Space: id, Each: func(ctx context.Context, fn func(domain.FileFingerprint) error) error {
			return d.ForEachFingerprint(ctx, fn)
		}})
		pics = append(pics, dedup.PictureSource{Space: id, Each: func(ctx context.Context, fn func(domain.PictureHash) error) error {
			return d.ForEachPictureHash(ctx, fn)
		}})
	}

	// Candidate listing: 50,000 files per space without a fresh quick hash row (they all have one: none expected).
	start := time.Now()
	left := 0
	for _, d := range dbs {
		var after int64
		for {
			page, err := d.ListQuickCandidates(ctx, after, 1024, 500)
			if err != nil {
				t.Fatal(err)
			}
			if len(page) == 0 {
				break
			}
			left += len(page)
			after = page[len(page)-1].ID
		}
	}
	t.Logf("stale-candidate listing over 100k rows: %v (%d stale)", time.Since(start), left)
	if left != 0 {
		t.Fatalf("%d files without a fresh fingerprint", left)
	}

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start = time.Now()
	exact, err := dedup.ComputeExact(ctx, fps, 1024)
	if err != nil {
		t.Fatal(err)
	}
	dExact := time.Since(start)
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("exact groups: %d in %v, heap retained %.1f MiB, total allocated %.1f MiB", len(exact), dExact,
		float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/(1<<20), float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
	if len(exact) != 15_000 {
		t.Fatalf("exact groups = %d, want 15000", len(exact))
	}

	runtime.GC()
	runtime.ReadMemStats(&before)
	start = time.Now()
	similar, err := dedup.ComputeSimilar(ctx, pics, domain.DefaultSimilarDistance)
	if err != nil {
		t.Fatal(err)
	}
	dSim := time.Since(start)
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("similar groups: %d in %v, heap retained %.1f MiB, total allocated %.1f MiB", len(similar), dSim,
		float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/(1<<20), float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
	if len(similar) < 9_000 { // 2 spaces x 5,000 near copies, minus the ones that merged with a neighbour
		t.Fatalf("similar groups = %d", len(similar))
	}
	runtime.KeepAlive(exact)
	runtime.KeepAlive(similar)
	if dExact+dSim > 60*time.Second {
		t.Fatalf("too slow: exact %v, similar %v", dExact, dSim)
	}
}
