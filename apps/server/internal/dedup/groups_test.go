package dedup

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func hexHash(seed int) string { return fmt.Sprintf("%016x%048x", seed, 0) }

func fpSource(space string, fps ...domain.FileFingerprint) FingerprintSource {
	return FingerprintSource{Space: space, Each: func(_ context.Context, fn func(domain.FileFingerprint) error) error {
		for _, f := range fps {
			if err := fn(f); err != nil {
				return err
			}
		}
		return nil
	}}
}

func fp(uuid, name string, size int64, seed int) domain.FileFingerprint {
	return domain.FileFingerprint{NodeUUID: uuid, Name: name, Size: size, Mtime: time.Unix(1, 0), ContentHash: hexHash(seed)}
}

func TestComputeExactAcrossSpacesAndIgnoresSmallFiles(t *testing.T) {
	a := fpSource("a", fp("a1", "x.jpg", 5000, 1), fp("a2", "u.txt", 3000, 2), fp("a3", "tiny", 10, 3), fp("a4", "tiny2", 10, 3))
	b := fpSource("b", fp("b1", "copy.jpg", 5000, 1), fp("b2", "other.jpg", 5000, 4), fp("b3", "doc.pdf", 7000, 5), fp("b4", "doc2.pdf", 7000, 5))
	gs, err := ComputeExact(context.Background(), []FingerprintSource{a, b}, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 2 {
		t.Fatalf("got %d groups: %+v", len(gs), gs)
	}
	// Sorted by what they would free: the pdf pair (7000) before the cross-space jpg pair (5000).
	if gs[0].Class != ClassDocuments || gs[0].Reclaimable != 7000 || gs[1].Class != ClassPhotos || gs[1].Reclaimable != 5000 {
		t.Fatalf("groups = %+v / %+v", gs[0], gs[1])
	}
	if got := []string{gs[1].Members[0].Space, gs[1].Members[1].Space}; got[0] != "a" || got[1] != "b" {
		t.Fatalf("members = %v, want one per space", got)
	}
	// Same size, different hash: never grouped. Tiny files: never grouped.
	for _, g := range gs {
		for _, m := range g.Members {
			if m.UUID == "b2" || m.UUID == "a3" || m.UUID == "a4" {
				t.Errorf("%s must not be in a group", m.UUID)
			}
		}
	}
}

func pf(uuid string, hash uint64, w, h int, size int64) domain.PictureHash {
	return domain.PictureHash{NodeUUID: uuid, PHash: hash, Width: w, Height: h, Size: size}
}

func picSource(space string, ps ...domain.PictureHash) PictureSource {
	return PictureSource{Space: space, Each: func(_ context.Context, fn func(domain.PictureHash) error) error {
		for _, p := range ps {
			if err := fn(p); err != nil {
				return err
			}
		}
		return nil
	}}
}

func memberIDs(g *Group) string {
	var ids []string
	for _, m := range g.Members {
		ids = append(ids, m.Space+":"+m.UUID)
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

func TestComputeSimilarClustersWithUnionFind(t *testing.T) {
	const base = uint64(0x0123456789abcdef)
	flip := func(v uint64, bits ...int) uint64 {
		for _, b := range bits {
			v ^= 1 << b
		}
		return v
	}
	a := picSource("a",
		pf("p1", base, 4000, 3000, 6000),
		pf("p2", flip(base, 1, 20, 40), 2000, 1500, 900),           // 3 bits from p1
		pf("p3", flip(base, 1, 20, 40, 5, 22, 41), 1000, 750, 300), // 6 bits from p1, 3 from p2: chained into the cluster
		pf("far", ^base, 4000, 3000, 6000),                         // unrelated
		pf("wide", base, 3000, 1000, 500),                          // same hash, other aspect ratio (3:1 against 4:3): refused
		pf("twinA", flip(base, 33), 4000, 3000, 7777),              // exact twins of each other...
	)
	b := picSource("b", pf("twinB", flip(base, 33), 4000, 3000, 7777)) // ...across spaces
	// Mark the twins as the same file: same size and the same content hash.
	for _, src := range []*PictureSource{&a, &b} {
		orig := src.Each
		src.Each = func(ctx context.Context, fn func(domain.PictureHash) error) error {
			return orig(ctx, func(p domain.PictureHash) error {
				if strings.HasPrefix(p.NodeUUID, "twin") {
					p.ContentHash = hexHash(99)
				}
				return fn(p)
			})
		}
	}
	gs, err := ComputeSimilar(context.Background(), []PictureSource{a, b}, domain.DefaultSimilarDistance)
	if err != nil {
		t.Fatal(err)
	}
	// twinA and twinB are 1 bit from p1 (so similar to it) but not linked to each other; both join p1's cluster.
	if len(gs) != 1 {
		t.Fatalf("got %d groups, want 1: %v", len(gs), func() (s []string) {
			for _, g := range gs {
				s = append(s, memberIDs(g))
			}
			return
		}())
	}
	got := memberIDs(gs[0])
	want := "a:p1,a:p2,a:p3,a:twinA,b:twinB"
	if got != want {
		t.Errorf("members = %s, want %s", got, want)
	}
	if gs[0].Kind != domain.DupSimilar || gs[0].Reclaimable != (6000+900+300+7777+7777)-7777 {
		t.Errorf("group = %+v", gs[0])
	}
}

func TestComputeSimilarExcludesExactPairs(t *testing.T) {
	src := picSource("a", pf("x", 42, 100, 100, 5000), pf("y", 42, 100, 100, 5000))
	// Same size and quick hash: they are copies, which the exact groups report.
	orig := src.Each
	src.Each = func(ctx context.Context, fn func(domain.PictureHash) error) error {
		return orig(ctx, func(p domain.PictureHash) error { p.QuickHash = "abc"; return fn(p) })
	}
	gs, err := ComputeSimilar(context.Background(), []PictureSource{src}, 6)
	if err != nil || len(gs) != 0 {
		t.Fatalf("groups = %v, err = %v; exact copies must not be reported as similar", gs, err)
	}
}

func TestSimilarIDIsStable(t *testing.T) {
	ms := []Member{{Space: "a", UUID: "1"}, {Space: "b", UUID: "2"}}
	if similarID(ms) != similarID(ms) || similarID(ms) == similarID(ms[:1]) {
		t.Fatal("similar group ids must be deterministic and depend on the members")
	}
}

func TestReviewIndexCovers(t *testing.T) {
	r := func(s, u string) domain.NodeRef { return domain.NodeRef{SpaceID: s, NodeUUID: u} }
	idx := domain.ReviewIndex{ByNode: map[domain.NodeRef][]int64{r("a", "1"): {1}, r("a", "2"): {1, 2}, r("b", "3"): {1}}}
	if !idx.Covers([]domain.NodeRef{r("a", "1"), r("a", "2")}) || !idx.Covers([]domain.NodeRef{r("a", "1"), r("a", "2"), r("b", "3")}) {
		t.Error("a subset of a review must be covered")
	}
	if idx.Covers([]domain.NodeRef{r("a", "1"), r("a", "9")}) {
		t.Error("a new member must uncover the group")
	}
	if idx.Covers([]domain.NodeRef{r("a", "2"), r("c", "3")}) {
		t.Error("members of different reviews are not covered")
	}
}
