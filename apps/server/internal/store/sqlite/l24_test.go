package sqlite

import (
	"context"
	"math/bits"
	"math/rand"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

type liveEnv struct {
	t    *testing.T
	db   *SpaceDB
	root domain.Node
}

func newLiveEnv(t *testing.T) *liveEnv {
	t.Helper()
	db, err := OpenSpaceDB(context.Background(), filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	root, err := db.Root(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return &liveEnv{t: t, db: db, root: root}
}

// add creates a processed media file in the given parent (the root when nil) captured at taken (source exif).
func (e *liveEnv) add(parent *int64, name string, taken time.Time, durMs int64, source string) domain.Node {
	e.t.Helper()
	ctx := context.Background()
	if parent == nil {
		parent = &e.root.ID
	}
	n, _, err := e.db.Upsert(ctx, domain.Node{ParentID: parent, Kind: domain.KindFile, Name: name, Size: 10, Mtime: time.Unix(1700000000, 0)})
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.db.SyncMedia(ctx, domain.MediaOriginScan, time.Now()); err != nil {
		e.t.Fatal(err)
	}
	m, err := e.db.GetMedia(ctx, n.UUID)
	if err != nil {
		e.t.Fatal(err)
	}
	tk := taken.UTC()
	m.MetaDone, m.TakenAt, m.TakenSource, m.DurationMs = true, &tk, source, durMs
	m.ThumbStatus, m.ContentKey = domain.ThumbDone, n.UUID
	if ok, err := e.db.UpdateMedia(ctx, m); err != nil || !ok {
		e.t.Fatalf("update %s = %v, %v", name, ok, err)
	}
	return n
}

func (e *liveEnv) pair(n domain.Node) {
	e.t.Helper()
	if err := e.db.PairLive(context.Background(), n.UUID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *liveEnv) with(n domain.Node) string {
	m, err := e.db.GetMedia(context.Background(), n.UUID)
	if err != nil {
		e.t.Fatal(err)
	}
	return m.LiveWith
}

func TestPairLive(t *testing.T) {
	ctx := context.Background()
	e := newLiveEnv(t)
	t0 := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)

	// The still is processed first: nothing to pair with yet. The video then completes the pair.
	img := e.add(nil, "IMG_0001.HEIC", t0, 0, domain.TakenExif)
	e.pair(img)
	if e.with(img) != "" {
		t.Error("paired with nothing")
	}
	vid := e.add(nil, "IMG_0001.MOV", t0.Add(1500*time.Millisecond), 2800, domain.TakenExif)
	e.pair(vid)
	if e.with(img) != vid.UUID || e.with(vid) != img.UUID {
		t.Fatalf("pair = %q / %q, want each other", e.with(img), e.with(vid))
	}

	// The video of a pair is not in the timeline, the still is; the summary counts one.
	ps, err := e.db.ListPhotos(ctx, nil, 10, domain.PhotoFilter{})
	if err != nil || len(ps) != 1 || ps[0].Node.UUID != img.UUID || ps[0].Info.LiveWith != vid.UUID {
		t.Fatalf("timeline = %+v, %v; want the still alone, carrying its video", ps, err)
	}
	if s, _ := e.db.PhotoSummary(ctx, 0, domain.PhotoFilter{}); len(s.Months) != 1 || s.Months[0].Count != 1 {
		t.Errorf("summary = %+v, want one entry", s)
	}

	// Different capture instants (exif both): no pairing. A whole-quarter-hour offset (time zone) is fine.
	far := e.add(nil, "IMG_0002.JPG", t0, 0, domain.TakenExif)
	farV := e.add(nil, "IMG_0002.MP4", t0.Add(30*time.Second), 2000, domain.TakenExif)
	e.pair(far)
	e.pair(farV)
	if e.with(far) != "" || e.with(farV) != "" {
		t.Error("paired two files captured 30 s apart")
	}
	tz := e.add(nil, "IMG_0003.HEIC", t0, 0, domain.TakenExif)
	tzV := e.add(nil, "IMG_0003.MOV", t0.Add(-2*time.Hour-time.Second), 2000, domain.TakenExif) // UTC video, local still
	e.pair(tz)
	if e.with(tz) != tzV.UUID {
		t.Error("the time zone difference must not prevent the pairing")
	}

	// File times are no evidence: names alone pair them.
	fileA := e.add(nil, "a.jpg", t0, 0, domain.TakenFile)
	fileB := e.add(nil, "a.mov", t0.Add(time.Hour), 2000, domain.TakenFile)
	e.pair(fileB)
	if e.with(fileA) != fileB.UUID {
		t.Error("files whose time is the file time pair by name")
	}

	// Ambiguity: two stills with the base of one video pair with nothing; neither does a long clip.
	a1 := e.add(nil, "dup.HEIC", t0, 0, domain.TakenExif)
	a2 := e.add(nil, "dup.JPG", t0, 0, domain.TakenExif)
	av := e.add(nil, "dup.MOV", t0, 2000, domain.TakenExif)
	for _, n := range []domain.Node{a1, a2, av} {
		e.pair(n)
	}
	if e.with(a1) != "" || e.with(a2) != "" || e.with(av) != "" {
		t.Error("an ambiguous name must not pair")
	}
	long := e.add(nil, "long.jpg", t0, 0, domain.TakenExif)
	longV := e.add(nil, "long.mp4", t0, 60_000, domain.TakenExif)
	e.pair(long)
	e.pair(longV)
	if e.with(long) != "" {
		t.Error("a one-minute video is not a Live Photo companion")
	}
	// Other extensions or folders do not pair.
	sub, _, err := e.db.Upsert(ctx, domain.Node{ParentID: &e.root.ID, Kind: domain.KindFolder, Name: "sub"})
	if err != nil {
		t.Fatal(err)
	}
	e.add(&sub.ID, "IMG_0009.MOV", t0, 2000, domain.TakenExif)
	other := e.add(nil, "IMG_0009.JPG", t0, 0, domain.TakenExif)
	e.pair(other)
	if e.with(other) != "" {
		t.Error("a video in another folder is not a companion")
	}
	e.add(nil, "IMG_0010.webm", t0, 2000, domain.TakenExif)
	other2 := e.add(nil, "IMG_0010.jpg", t0, 0, domain.TakenExif)
	e.pair(other2)
	if e.with(other2) != "" {
		t.Error("a webm is not a companion")
	}

	// The still is deleted: the video is unpaired by the next sync and comes back to the timeline.
	if err := e.db.MarkMissing(ctx, []int64{img.ID}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.SyncMedia(ctx, domain.MediaOriginScan, time.Now()); err != nil {
		t.Fatal(err)
	}
	// MarkMissing keeps the row of a tombstone; pairing is re-evaluated when the video is processed again.
	e.pair(vid)
	if e.with(vid) != "" {
		t.Error("the video of a vanished still must be unpaired")
	}
}

func TestSimilarPhotos(t *testing.T) {
	ctx := context.Background()
	e := newLiveEnv(t)
	rnd := rand.New(rand.NewSource(7))
	t0 := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	base := rnd.Uint64()
	flip := func(h uint64, n int) uint64 { // flip n distinct random bits
		for _, b := range rnd.Perm(64)[:n] {
			h ^= 1 << uint(b)
		}
		return h
	}
	set := func(n domain.Node, h uint64) {
		t.Helper()
		m, _ := e.db.GetMedia(ctx, n.UUID)
		m.PHash = &h
		if ok, err := e.db.UpdateMedia(ctx, m); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	want := map[string]int{}
	self := e.add(nil, "self.jpg", t0, 0, domain.TakenExif)
	set(self, base)
	for d := 0; d <= domain.MaxSimilarDistance+3; d++ {
		for k := 0; k < 3; k++ {
			n := e.add(nil, "n"+string(rune('a'+d))+string(rune('0'+k))+".jpg", t0.Add(time.Duration(d*3+k)*time.Minute), 0, domain.TakenExif)
			set(n, flip(base, d))
			want[n.UUID] = d
		}
	}
	// 500 unrelated pictures.
	for i := 0; i < 500; i++ {
		n := e.add(nil, "r"+time.Duration(i).String()+".jpg", t0, 0, domain.TakenExif)
		set(n, rnd.Uint64())
		want[n.UUID] = bits.OnesCount64(*mustHash(t, e, n) ^ base)
	}
	for maxD := 0; maxD <= domain.MaxSimilarDistance; maxD++ {
		got, err := e.db.SimilarPhotos(ctx, base, maxD, self.UUID, 1000)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]int{}
		for _, g := range got {
			found[g.Node.UUID] = g.Distance
			if g.Distance > maxD {
				t.Errorf("max %d: returned distance %d", maxD, g.Distance)
			}
		}
		exp := 0
		for u, d := range want {
			if d <= maxD {
				exp++
				if found[u] != d {
					t.Errorf("max %d: node at distance %d missing or wrong (got %d)", maxD, d, found[u])
				}
			}
		}
		if len(got) != exp {
			t.Errorf("max %d: %d results, want %d", maxD, len(got), exp)
		}
		for i := 1; i < len(got); i++ {
			if got[i].Distance < got[i-1].Distance {
				t.Fatalf("max %d: results not ordered by distance", maxD)
			}
		}
	}
	if got, _ := e.db.SimilarPhotos(ctx, base, 6, self.UUID, 4); len(got) != 4 {
		t.Errorf("limit: %d results, want 4", len(got))
	}
	if _, err := e.db.SimilarPhotos(ctx, base, domain.MaxSimilarDistance+1, "", 10); err == nil {
		t.Error("a distance beyond the exact range must be refused")
	}
	// The hash survives a round trip, including the high bit (signed storage).
	h := uint64(1<<63 | 5)
	set(self, h)
	if m, _ := e.db.GetMedia(ctx, self.UUID); m.PHash == nil || *m.PHash != h {
		t.Errorf("hash round trip = %v", m.PHash)
	}
	// The band indexes are used by the query.
	rows, err := e.db.reader.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT 1 FROM media m WHERE m.phash IS NOT NULL AND ((m.phash >> 16) & 65535) IN (1,2)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	used := false
	for rows.Next() {
		var a, b, c int
		var detail string
		_ = rows.Scan(&a, &b, &c, &detail)
		used = used || len(detail) > 0 && contains(detail, "media_ph1")
	}
	if !used {
		t.Error("the band index media_ph1 is not used")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func mustHash(t *testing.T, e *liveEnv, n domain.Node) *uint64 {
	t.Helper()
	m, err := e.db.GetMedia(context.Background(), n.UUID)
	if err != nil || m.PHash == nil {
		t.Fatal("no hash", err)
	}
	return m.PHash
}
