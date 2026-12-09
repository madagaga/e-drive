package dedup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/bits"
	"sort"
	"strings"

	"e-drive/internal/domain"
)

// Classes of a group, for the photos/documents filter.
const (
	ClassPhotos    = "photos"    // pictures and videos
	ClassDocuments = "documents" // documents (text, PDF, Office...)
	ClassOther     = "other"
)

var documentExt = func() map[string]bool {
	m := map[string]bool{}
	for _, e := range domain.DocumentExtensions() {
		m[e] = true
	}
	return m
}()

func classOf(name string) string {
	if _, _, ok := domain.MediaTypeOf(name); ok {
		return ClassPhotos
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 && documentExt[strings.ToLower(name[i:])] {
		return ClassDocuments
	}
	return ClassOther
}

// Member is one file of a group. The snapshot keeps only what is needed to find the file again; the rest (path,
// dimensions, camera...) is read from the space databases for the groups of the page that is shown.
type Member struct {
	Space string // space id
	UUID  string // node uuid
	Size  int64
	// PHash is the perceptual hash of the picture (similar groups).
	PHash uint64
}

// Ref names the member for the stores keyed by (space, node uuid).
func (m Member) Ref() domain.NodeRef { return domain.NodeRef{SpaceID: m.Space, NodeUUID: m.UUID} }

// Group is a set of files that are copies of one another (exact) or look alike (similar).
type Group struct {
	// ID is stable across recomputations while the group does not change: the content hash for an exact group, a
	// digest of the members for a similar one.
	ID      string
	Kind    string
	Class   string
	Hash    string // full BLAKE3 of the content (exact groups)
	Size    int64  // size of every copy (exact groups)
	Members []Member
	// Reclaimable is what removing all copies but one would free: size * (n-1) for an exact group; for a similar
	// group the total minus the largest file.
	Reclaimable int64
}

// Refs returns the members as node references.
func (g *Group) Refs() []domain.NodeRef {
	out := make([]domain.NodeRef, len(g.Members))
	for i, m := range g.Members {
		out[i] = m.Ref()
	}
	return out
}

func sortMembers(ms []Member) {
	sort.Slice(ms, func(i, j int) bool {
		if ms[i].Space != ms[j].Space {
			return ms[i].Space < ms[j].Space
		}
		return ms[i].UUID < ms[j].UUID
	})
}

func sortGroups(gs []*Group) {
	sort.Slice(gs, func(i, j int) bool {
		if gs[i].Reclaimable != gs[j].Reclaimable {
			return gs[i].Reclaimable > gs[j].Reclaimable
		}
		return gs[i].ID < gs[j].ID
	})
}

type exactKey struct {
	size int64
	hash [16]byte // first 128 bits of the content hash: collisions are irrelevant at this size, and the full hash is re-checked before anything is trashed
}

func keyOf(size int64, contentHash string) (exactKey, bool) {
	k := exactKey{size: size}
	if len(contentHash) < 32 {
		return k, false
	}
	if _, err := hex.Decode(k.hash[:], []byte(contentHash[:32])); err != nil {
		return k, false
	}
	return k, true
}

// FingerprintSource streams the fingerprints of one space.
type FingerprintSource struct {
	Space string
	Each  func(ctx context.Context, fn func(domain.FileFingerprint) error) error
}

// ComputeExact finds the groups of files that have the same size and the same content hash, across the sources
// (spaces). It reads the fingerprints twice (a first pass counts, a second keeps only the members of the groups), so
// the memory is proportional to the number of distinct files in the first pass and to the number of duplicates after.
// Files smaller than minSize never form groups.
func ComputeExact(ctx context.Context, srcs []FingerprintSource, minSize int64) ([]*Group, error) {
	counts := map[exactKey]uint8{}
	for _, src := range srcs {
		err := src.Each(ctx, func(f domain.FileFingerprint) error {
			if f.Size < minSize {
				return nil
			}
			if k, ok := keyOf(f.Size, f.ContentHash); ok && counts[k] < 2 {
				counts[k]++
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	byKey := map[exactKey]*Group{}
	for _, src := range srcs {
		err := src.Each(ctx, func(f domain.FileFingerprint) error {
			k, ok := keyOf(f.Size, f.ContentHash)
			if !ok || f.Size < minSize || counts[k] < 2 {
				return nil
			}
			g := byKey[k]
			if g == nil {
				g = &Group{ID: "e-" + f.ContentHash[:24], Kind: domain.DupExact, Class: classOf(f.Name), Hash: f.ContentHash, Size: f.Size}
				byKey[k] = g
			}
			g.Members = append(g.Members, Member{Space: src.Space, UUID: f.NodeUUID, Size: f.Size})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	out := make([]*Group, 0, len(byKey))
	for _, g := range byKey {
		if len(g.Members) < 2 {
			continue
		}
		sortMembers(g.Members)
		g.Reclaimable = g.Size * int64(len(g.Members)-1)
		out = append(out, g)
	}
	sortGroups(out)
	return out, nil
}

// PictureSource streams the perceptual hashes of one space.
type PictureSource struct {
	Space string
	Each  func(ctx context.Context, fn func(domain.PictureHash) error) error
}

// Parameters of the similar-pictures search.
const (
	// MaxAspectDiff is the largest relative difference of the aspect ratios of two similar pictures.
	MaxAspectDiff = 0.05
	// maxBucket skips the band values shared by more pictures than this (degenerate hashes such as flat images would
	// make the search quadratic); maxCandidates bounds the comparisons made for one picture.
	maxBucket     = 2000
	maxCandidates = 20000
)

type pic struct {
	space          int32
	uuid           string
	hash           uint64
	w, h           int32
	size           int64
	quick, content string
}

// exactTwins tells whether two pictures are already known to be copies of one another: those pairs are not
// "similar", they belong to the exact groups.
func exactTwins(a, b *pic) bool {
	if a.size != b.size {
		return false
	}
	if a.content != "" && a.content == b.content {
		return true
	}
	return a.quick != "" && a.quick == b.quick
}

func aspectClose(a, b *pic) bool {
	if a.w <= 0 || a.h <= 0 || b.w <= 0 || b.h <= 0 {
		return true // unknown size: do not refuse on it
	}
	ra, rb := float64(a.w)/float64(a.h), float64(b.w)/float64(b.h)
	hi := max(ra, rb)
	return (hi-min(ra, rb))/hi <= MaxAspectDiff
}

func flipMasks(r int) []uint16 {
	out := []uint16{0}
	if r >= 1 {
		for i := 0; i < 16; i++ {
			out = append(out, 1<<i)
		}
	}
	if r >= 2 {
		for i := 0; i < 16; i++ {
			for j := i + 1; j < 16; j++ {
				out = append(out, 1<<i|1<<j)
			}
		}
	}
	return out
}

type unionFind struct{ parent []int32 }

func newUnionFind(n int) *unionFind {
	u := &unionFind{parent: make([]int32, n)}
	for i := range u.parent {
		u.parent[i] = int32(i)
	}
	return u
}

func (u *unionFind) find(x int32) int32 {
	for u.parent[x] != x {
		u.parent[x] = u.parent[u.parent[x]]
		x = u.parent[x]
	}
	return x
}

func (u *unionFind) union(a, b int32) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.parent[max(ra, rb)] = min(ra, rb)
	}
}

// ComputeSimilar clusters the pictures whose perceptual hashes are within maxDistance bits and whose aspect ratios
// are within MaxAspectDiff. The hashes are cut into four 16-bit bands (the same idea as the banded index of the
// databases, see ADR 0002): two hashes within maxDistance bits agree to within maxDistance/4 flips in some band, so
// only the pictures that share such a band value are compared; no all-pairs comparison. Pairs that are already exact
// copies are not linked, and clusters are the connected components of the links (union-find).
func ComputeSimilar(ctx context.Context, srcs []PictureSource, maxDistance int) ([]*Group, error) {
	var pics []pic
	var spaces []string
	for si, src := range srcs {
		spaces = append(spaces, src.Space)
		err := src.Each(ctx, func(p domain.PictureHash) error {
			pics = append(pics, pic{space: int32(si), uuid: p.NodeUUID, hash: p.PHash, w: int32(p.Width), h: int32(p.Height),
				size: p.Size, quick: p.QuickHash, content: p.ContentHash})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	n := len(pics)
	if n < 2 {
		return nil, nil
	}
	// Band index in compressed form: for each band, the pictures sorted by band value.
	var start [4][]int32
	var ids [4][]int32
	for b := 0; b < 4; b++ {
		st := make([]int32, 65537)
		for i := range pics {
			st[int(uint16(pics[i].hash>>(16*b)))+1]++
		}
		for v := 1; v <= 65536; v++ {
			st[v] += st[v-1]
		}
		fill := make([]int32, 65536)
		list := make([]int32, n)
		for i := range pics {
			v := uint16(pics[i].hash >> (16 * b))
			list[st[v]+fill[v]] = int32(i)
			fill[v]++
		}
		start[b], ids[b] = st, list
	}
	masks := flipMasks(maxDistance / 4)
	uf := newUnionFind(n)
	for i := range pics {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		a := &pics[i]
		budget := maxCandidates
		for b := 0; b < 4 && budget > 0; b++ {
			base := uint16(a.hash >> (16 * b))
			for _, m := range masks {
				v := base ^ m
				lo, hi := start[b][v], start[b][int(v)+1]
				if hi-lo > maxBucket {
					continue
				}
				for _, j := range ids[b][lo:hi] {
					if int(j) <= i {
						continue
					}
					budget--
					c := &pics[j]
					if bits.OnesCount64(a.hash^c.hash) > maxDistance || !aspectClose(a, c) || exactTwins(a, c) {
						continue
					}
					uf.union(int32(i), j)
				}
			}
		}
	}
	clusters := map[int32][]int32{}
	for i := range pics {
		r := uf.find(int32(i))
		clusters[r] = append(clusters[r], int32(i))
	}
	var out []*Group
	for _, idx := range clusters {
		if len(idx) < 2 {
			continue
		}
		g := &Group{Kind: domain.DupSimilar, Class: ClassPhotos}
		var total, biggest int64
		for _, i := range idx {
			p := &pics[i]
			g.Members = append(g.Members, Member{Space: spaces[p.space], UUID: p.uuid, Size: p.size, PHash: p.hash})
			total += p.size
			biggest = max(biggest, p.size)
		}
		sortMembers(g.Members)
		g.Reclaimable = total - biggest
		g.ID = similarID(g.Members)
		out = append(out, g)
	}
	sortGroups(out)
	return out, nil
}

func similarID(ms []Member) string {
	h := sha256.New()
	for _, m := range ms {
		fmt.Fprintf(h, "%s/%s\n", m.Space, m.UUID)
	}
	return "s-" + hex.EncodeToString(h.Sum(nil))[:24]
}
