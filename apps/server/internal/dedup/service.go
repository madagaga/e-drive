// Package dedup finds duplicate files and similar pictures and applies the user's decisions.
//
// The exact groups are the files that share a BLAKE3 content hash. The hashes are kept for every file in the space
// databases (table content_hashes) by the contenthash service, which hashes one file at a time in the background; this
// package only reads them. The groups themselves are derived data: they are
// recomputed from the content hashes (exact) and from the perceptual hashes of the media rows (similar) after scans and
// periodically, and kept in memory. Only the user's reviews ("keep all, don't remind me") are persisted.
package dedup

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

const (
	// DefaultMinSize is the size under which files never form groups: empty files and tiny ones (configuration
	// stubs, empty placeholders) are everywhere and would only bury the groups that matter.
	DefaultMinSize = 1024
	// pageSize is the number of candidates read from a space database at once.
	pageSize = 500
)

// Trasher moves a file to the trash of its space (implemented by the space service, which refuses read-only,
// offline and suspended spaces).
type Trasher interface {
	Trash(ctx context.Context, spaceID, path string) (domain.TrashItem, error)
}

// AlbumLookup tells which albums contain a file.
type AlbumLookup interface {
	AlbumsOf(ctx context.Context, ref domain.NodeRef) ([]domain.Album, error)
}

// Config groups the service dependencies.
type Config struct {
	Spaces  domain.SpaceStore
	Nodes   domain.NodeStores
	Drivers storage.Factory
	Reviews domain.DuplicateReviews
	Albums  AlbumLookup
	Trash   Trasher
	Log     *slog.Logger
	Now     func() time.Time
	// Pending, when set, returns the number of files whose content hash is not known yet (the files that are not in
	// the exact groups yet for that reason).
	Pending func() int
	// Notify, when set, is told once per round that found groups that were not there before.
	Notify domain.Notifier

	// MinSize is the size under which files never form groups (DefaultMinSize when 0).
	MinSize int64
	// SimilarDistance is the largest Hamming distance of two similar pictures (domain.DefaultSimilarDistance when 0).
	SimilarDistance int
	// SimilarDistanceFn, when set, supplies the distance at the time of each round (it follows the setting) and
	// wins over SimilarDistance.
	SimilarDistanceFn func() int
	// Debounce is how long the service waits after a kick before it works, so that a burst of scans costs one
	// round (30 s when 0). Every is the period of the unconditional round (1 hour when 0).
	Debounce time.Duration
	Every    time.Duration
}

type snapshot struct {
	exact, similar []*Group
	byID           map[string]*Group
	at             time.Time
}

// Service computes and serves the duplicate groups. It is safe for concurrent use.
type Service struct {
	cfg Config

	roundMu  sync.Mutex // one round at a time
	verifyMu sync.Mutex // one verification read at a time (user actions)

	// known holds the groups that are not news any more, announcedAt when it was last updated (guarded by roundMu).
	known       map[string]*Group
	announcedAt time.Time

	mu   sync.Mutex
	snap *snapshot
	kick chan struct{}
	// recompute asks for a round without the debounce delay (the similarity threshold changed).
	recompute chan struct{}

	working atomic.Bool
}

// New builds the service; call Run to start it.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.MinSize <= 0 {
		cfg.MinSize = DefaultMinSize
	}
	if cfg.SimilarDistance <= 0 {
		cfg.SimilarDistance = domain.DefaultSimilarDistance
	}
	if cfg.Debounce <= 0 {
		cfg.Debounce = 30 * time.Second
	}
	if cfg.Every <= 0 {
		cfg.Every = time.Hour
	}
	return &Service{cfg: cfg, kick: make(chan struct{}, 1), recompute: make(chan struct{}, 1), snap: &snapshot{byID: map[string]*Group{}}}
}

// Kick tells the service that the index of a space changed: a round runs after the debounce delay.
func (s *Service) Kick(string) {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Recompute asks for a round now, without the debounce delay: the groups are rebuilt with the current similarity
// threshold (the stored hashes are kept).
func (s *Service) Recompute() {
	select {
	case s.recompute <- struct{}{}:
	default:
	}
}

// similarDistance is the distance to group by in this round.
func (s *Service) similarDistance() int {
	if s.cfg.SimilarDistanceFn != nil {
		if d := s.cfg.SimilarDistanceFn(); d > 0 {
			return min(d, domain.MaxSimilarDistance)
		}
	}
	return s.cfg.SimilarDistance
}

// Run blocks until ctx is canceled, refreshing the groups in the background.
func (s *Service) Run(ctx context.Context) {
	s.cfg.Log.Info("duplicate detection started")
	timer := time.NewTimer(s.cfg.Debounce)
	defer timer.Stop()
	tick := time.NewTicker(s.cfg.Every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(s.cfg.Debounce)
		case <-s.recompute:
			s.round(ctx)
		case <-timer.C:
			s.round(ctx)
		case <-tick.C:
			s.round(ctx)
		}
	}
}

func (s *Service) round(ctx context.Context) {
	if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
		s.cfg.Log.Warn("duplicate detection round failed", "err", err)
	}
}

type spaceRT struct {
	sp  domain.Space
	ns  domain.NodeStore
	drv storage.Driver // nil when the storage cannot be opened
}

func (s *Service) runtimes(ctx context.Context) ([]*spaceRT, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list spaces: %w", err)
	}
	var out []*spaceRT
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive || sp.LastScanAt == nil {
			continue // offline spaces drop out of the groups; a space never scanned has nothing indexed
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			s.cfg.Log.Warn("duplicates: open space", "space_id", sp.ID, "err", err)
			continue
		}
		rt := &spaceRT{sp: sp, ns: ns}
		if drv, err := s.cfg.Drivers(sp); err == nil {
			rt.drv = drv
		}
		out = append(out, rt)
	}
	return out, nil
}

// Refresh recomputes the groups from the stored content hashes and perceptual hashes and returns when done.
func (s *Service) Refresh(ctx context.Context) error {
	s.roundMu.Lock()
	defer s.roundMu.Unlock()
	s.working.Store(true)
	defer s.working.Store(false)
	started := time.Now()

	rts, err := s.runtimes(ctx)
	if err != nil {
		return err
	}
	if err := s.rebuild(ctx, rts); err != nil {
		return err
	}
	snap := s.snapshot()
	s.cfg.Log.Info("duplicates refreshed", "exact_groups", len(snap.exact), "similar_groups", len(snap.similar),
		"duration_ms", time.Since(started).Milliseconds())
	return nil
}

// rebuild recomputes the groups from the stored content hashes and perceptual hashes and swaps the snapshot.
func (s *Service) rebuild(ctx context.Context, rts []*spaceRT) error {
	var fps []HashSource
	var pics []PictureSource
	for _, rt := range rts {
		fps = append(fps, HashSource{Space: rt.sp.ID, Each: func(ctx context.Context, fn func(domain.FileHash) error) error {
			return rt.ns.ForEachFileHash(ctx, fn)
		}})
		pics = append(pics, PictureSource{Space: rt.sp.ID, Each: func(ctx context.Context, fn func(domain.PictureHash) error) error {
			return rt.ns.ForEachPictureHash(ctx, fn)
		}})
	}
	exact, err := ComputeExact(ctx, fps, s.cfg.MinSize)
	if err != nil {
		return fmt.Errorf("exact groups: %w", err)
	}
	similar, err := ComputeSimilar(ctx, pics, s.similarDistance())
	if err != nil {
		return fmt.Errorf("similar groups: %w", err)
	}
	if exact, err = s.withoutReviewed(ctx, domain.DupExact, exact); err != nil {
		return err
	}
	if similar, err = s.withoutReviewed(ctx, domain.DupSimilar, similar); err != nil {
		return err
	}
	snap := &snapshot{exact: exact, similar: similar, byID: make(map[string]*Group, len(exact)+len(similar)), at: s.cfg.Now()}
	for _, g := range exact {
		snap.byID[g.ID] = g
	}
	for _, g := range similar {
		snap.byID[g.ID] = g
	}
	s.mu.Lock()
	s.snap = snap
	s.mu.Unlock()
	s.announce(ctx, snap)
	return nil
}

// announce tells the notification center about the groups that appeared since it was last told. The very first
// round of a run is only the baseline: the groups that already existed before the server started are not news. While
// files are still being hashed the groups change every few minutes: the user hears about it once per Every at most.
func (s *Service) announce(ctx context.Context, snap *snapshot) {
	if s.cfg.Notify == nil {
		return
	}
	first := s.known == nil
	if !first && s.cfg.Pending != nil && snap.at.Sub(s.announcedAt) < s.cfg.Every && s.cfg.Pending() > 0 {
		return
	}
	known := s.known
	s.known, s.announcedAt = snap.byID, snap.at
	if first {
		return
	}
	fresh := 0
	for id := range snap.byID {
		if _, ok := known[id]; !ok {
			fresh++
		}
	}
	if fresh == 0 {
		return
	}
	s.cfg.Notify(ctx, domain.Notification{
		Kind: "duplicates.found", Code: "duplicates.found", Params: map[string]any{"count": fresh}, Severity: domain.SeverityInfo, Title: "New duplicates found",
		Body: fmt.Sprintf("%d new groups of duplicate or similar files are waiting for review.", fresh),
		Link: "/duplicates", DedupKey: "duplicates.found",
	})
}

// withoutReviewed drops the groups that the user chose to keep as they are, unless a file that was not part of the
// review has joined them.
func (s *Service) withoutReviewed(ctx context.Context, kind string, groups []*Group) ([]*Group, error) {
	if s.cfg.Reviews == nil || len(groups) == 0 {
		return groups, nil
	}
	idx, err := s.cfg.Reviews.ReviewedSets(ctx, kind)
	if err != nil {
		return nil, fmt.Errorf("load reviews: %w", err)
	}
	if len(idx.ByNode) == 0 {
		return groups, nil
	}
	out := groups[:0]
	for _, g := range groups {
		if !idx.Covers(g.Refs()) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (s *Service) snapshot() *snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

// removeMembers drops the given files from the snapshot, and the groups that are left with fewer than two members
// (a user action is visible at once; the next round recomputes everything).
func (s *Service) removeMembers(gone map[domain.NodeRef]bool, dropGroups ...string) {
	drop := map[string]bool{}
	for _, id := range dropGroups {
		drop[id] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.snap
	next := &snapshot{byID: map[string]*Group{}, at: old.at}
	keep := func(in []*Group) []*Group {
		var out []*Group
		for _, g := range in {
			if drop[g.ID] {
				continue
			}
			touched := false
			for _, m := range g.Members {
				if gone[m.Ref()] {
					touched = true
					break
				}
			}
			if touched {
				ng := *g
				ng.Members = nil
				for _, m := range g.Members {
					if !gone[m.Ref()] {
						ng.Members = append(ng.Members, m)
					}
				}
				if len(ng.Members) < 2 {
					continue
				}
				if ng.Kind == domain.DupExact {
					ng.Reclaimable = ng.Size * int64(len(ng.Members)-1)
				}
				g = &ng
			}
			out = append(out, g)
			next.byID[g.ID] = g
		}
		return out
	}
	next.exact, next.similar = keep(old.exact), keep(old.similar)
	s.snap = next
}

// Forget removes files from the current groups (they were hidden or trashed).
func (s *Service) Forget(refs []domain.NodeRef) {
	gone := make(map[domain.NodeRef]bool, len(refs))
	for _, r := range refs {
		gone[r] = true
	}
	s.removeMembers(gone)
	s.Kick("")
}

// Summary describes the groups that are waiting for a decision.
type Summary struct {
	ExactGroups   int
	SimilarGroups int
	// ReclaimableBytes is what the exact groups would free if only one copy of each were kept (the space is freed
	// when the trash is emptied). SimilarBytes is the same estimate for the similar groups (all but the largest).
	ReclaimableBytes int64
	SimilarBytes     int64
	// HashingPending is the number of files whose content hash is not known yet: until it is 0 the exact groups may
	// be incomplete.
	HashingPending int
	Working        bool
	UpdatedAt      *time.Time
}

// Summary implements the badge and the header of the page.
func (s *Service) Summary() Summary {
	snap := s.snapshot()
	sum := Summary{
		ExactGroups: len(snap.exact), SimilarGroups: len(snap.similar),
		Working: s.working.Load(),
	}
	if s.cfg.Pending != nil {
		sum.HashingPending = s.cfg.Pending()
	}
	for _, g := range snap.exact {
		sum.ReclaimableBytes += g.Reclaimable
	}
	for _, g := range snap.similar {
		sum.SimilarBytes += g.Reclaimable
	}
	if !snap.at.IsZero() {
		t := snap.at
		sum.UpdatedAt = &t
	}
	return sum
}
