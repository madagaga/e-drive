// Package dedup finds duplicate files and similar pictures and applies the user's decisions.
//
// Fingerprints are progressive: the size is free, a quick hash (xxh3 of the first and last 64 KiB and of the size) is
// computed only for files whose size is shared with another file, and the full BLAKE3 content hash only for files
// whose quick hash is shared. They are stored in the space databases (table fingerprints) and computed by one
// background goroutine, one file at a time, never under a space lock. The groups themselves are derived data: they are
// recomputed from the fingerprints (exact) and from the perceptual hashes of the media rows (similar) after scans and
// periodically, and kept in memory. Only the user's reviews ("keep all, don't remind me") are persisted.
package dedup

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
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
	// Scanning, when set, tells whether a scan is running on a space: its files are not hashed meanwhile (the scan
	// kicks the service when it is done).
	Scanning func(ctx context.Context, spaceID string) bool
	Log      *slog.Logger
	Now      func() time.Time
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

	roundMu  sync.Mutex // one round at a time: at most one full-file hasher per instance
	verifyMu sync.Mutex // one verification read at a time (user actions), apart from the background hasher

	mu   sync.Mutex
	snap *snapshot
	kick chan struct{}
	// recompute asks for a round without the debounce delay (the similarity threshold changed).
	recompute chan struct{}

	pendingQuick, pendingContent atomic.Int64
	working                      atomic.Bool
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

// SetScanning sets Config.Scanning after construction (the space service that answers it is built later).
func (s *Service) SetScanning(f func(ctx context.Context, spaceID string) bool) {
	s.mu.Lock()
	s.cfg.Scanning = f
	s.mu.Unlock()
}

// Kick tells the service that the index of a space changed: a round runs after the debounce delay.
func (s *Service) Kick(string) {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Recompute asks for a round now, without the debounce delay: the groups are rebuilt with the current similarity
// threshold (the fingerprints already stored are not computed again).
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

// Run blocks until ctx is canceled, refreshing the fingerprints and the groups in the background.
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
	sp   domain.Space
	ns   domain.NodeStore
	drv  storage.Driver // nil when the storage cannot be opened
	work bool           // its files may be hashed in this round
}

// alive reports whether the space is still active: hashing stops as soon as it goes offline.
func (s *Service) alive(ctx context.Context, rt *spaceRT) bool {
	sp, err := s.cfg.Spaces.GetSpace(ctx, rt.sp.ID)
	return err == nil && sp.Status == domain.SpaceActive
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
			s.mu.Lock()
			scanning := s.cfg.Scanning
			s.mu.Unlock()
			rt.work = scanning == nil || !scanning(ctx, sp.ID)
		}
		out = append(out, rt)
	}
	return out, nil
}

type quickKey struct {
	size int64
	q    uint64
}

// Refresh brings the fingerprints and the groups up to date and returns when done.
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
	for _, rt := range rts {
		if err := rt.ns.PruneFingerprints(ctx); err != nil {
			return fmt.Errorf("prune fingerprints of %s: %w", rt.sp.ID, err)
		}
	}
	if err := s.fingerprint(ctx, rts); err != nil {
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

// fingerprint runs the two hashing steps. Both only touch files that have a candidate: a size shared with another
// file (any space), then a quick hash shared with another file.
func (s *Service) fingerprint(ctx context.Context, rts []*spaceRT) error {
	// Step 1, free: the sizes that more than one file has.
	sizes := map[int64]uint8{}
	for _, rt := range rts {
		err := rt.ns.ForEachFileSize(ctx, s.cfg.MinSize, func(size int64) error {
			if sizes[size] < 2 {
				sizes[size]++
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	// Step 2: quick hash of the files of a shared size.
	candidates := func(rt *spaceRT, fn func(domain.FileCandidate) error) error {
		var after int64
		for {
			page, err := rt.ns.ListQuickCandidates(ctx, after, s.cfg.MinSize, pageSize)
			if err != nil {
				return err
			}
			if len(page) == 0 {
				return nil
			}
			after = page[len(page)-1].ID
			for _, c := range page {
				if sizes[c.Size] >= 2 {
					if err := fn(c); err != nil {
						return err
					}
				}
			}
		}
	}
	var total int64
	for _, rt := range rts {
		if !rt.work {
			continue
		}
		if err := candidates(rt, func(domain.FileCandidate) error { total++; return nil }); err != nil {
			return err
		}
	}
	s.pendingQuick.Store(total)
	defer s.pendingQuick.Store(0)
	for _, rt := range rts {
		if !rt.work {
			continue
		}
		done := 0
		err := candidates(rt, func(c domain.FileCandidate) error {
			defer s.pendingQuick.Add(-1)
			if done++; done%100 == 0 && !s.alive(ctx, rt) {
				return errSpaceGone
			}
			return s.quickHash(ctx, rt, c)
		})
		if err != nil && !errors.Is(err, errSpaceGone) {
			return err
		}
	}

	// Step 3: full content hash of the files whose quick hash is shared.
	shared := map[quickKey]uint8{}
	for _, rt := range rts {
		err := rt.ns.ForEachQuickKey(ctx, func(size int64, quick string) error {
			q, err := strconv.ParseUint(quick, 16, 64)
			if err != nil {
				return nil
			}
			k := quickKey{size, q}
			if shared[k] < 2 {
				shared[k]++
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	contents := func(rt *spaceRT, fn func(domain.ContentCandidate) error) error {
		var after int64
		for {
			page, err := rt.ns.ListContentCandidates(ctx, after, pageSize)
			if err != nil {
				return err
			}
			if len(page) == 0 {
				return nil
			}
			after = page[len(page)-1].ID
			for _, c := range page {
				q, err := strconv.ParseUint(c.QuickHash, 16, 64)
				if err == nil && shared[quickKey{c.Size, q}] >= 2 {
					if err := fn(c); err != nil {
						return err
					}
				}
			}
		}
	}
	total = 0
	for _, rt := range rts {
		if !rt.work {
			continue
		}
		if err := contents(rt, func(domain.ContentCandidate) error { total++; return nil }); err != nil {
			return err
		}
	}
	s.pendingContent.Store(total)
	defer s.pendingContent.Store(0)
	for _, rt := range rts {
		if !rt.work {
			continue
		}
		done := 0
		err := contents(rt, func(c domain.ContentCandidate) error {
			defer s.pendingContent.Add(-1)
			if done++; done%20 == 0 && !s.alive(ctx, rt) {
				return errSpaceGone
			}
			return s.contentHash(ctx, rt, c.FileCandidate)
		})
		if err != nil && !errors.Is(err, errSpaceGone) {
			return err
		}
	}
	return nil
}

var errSpaceGone = errors.New("space is not active")

// skippable reports whether an error on one file must not stop the round: the file is gone or changed, or cannot
// be read right now. A canceled context does stop it.
func skippable(ctx context.Context, err error) bool {
	return ctx.Err() == nil && err != nil
}

func (s *Service) quickHash(ctx context.Context, rt *spaceRT, c domain.FileCandidate) error {
	n, p, err := rt.ns.NodeByUUID(ctx, c.UUID)
	if err != nil || n.Size != c.Size || rt.drv == nil {
		return nil // gone or changed since it was listed: the next round sees it again
	}
	q, err := scan.QuickHash(ctx, rt.drv, p, c.Size)
	if err != nil {
		if skippable(ctx, err) {
			s.cfg.Log.Debug("duplicates: quick hash skipped", "space_id", rt.sp.ID, "path", p, "err", err)
			return nil
		}
		return err
	}
	if _, err := rt.ns.SetQuickHash(ctx, c, q); err != nil {
		return err
	}
	return nil
}

func (s *Service) contentHash(ctx context.Context, rt *spaceRT, c domain.FileCandidate) error {
	n, p, err := rt.ns.NodeByUUID(ctx, c.UUID)
	if err != nil || n.Size != c.Size || rt.drv == nil {
		return nil
	}
	// The content hash of every file is kept by the content hash worker (and by uploads): use it when it is there.
	if sum, err := rt.ns.FileHash(ctx, c.UUID); err == nil && len(sum) == 32 {
		_, err := rt.ns.SetContentHash(ctx, c, hex.EncodeToString(sum))
		return err
	}
	sum, err := ContentSum(ctx, rt.drv, p, c.Size)
	if err != nil {
		if skippable(ctx, err) {
			s.cfg.Log.Debug("duplicates: content hash skipped", "space_id", rt.sp.ID, "path", p, "err", err)
			return nil
		}
		return err
	}
	if _, err := rt.ns.SetContentHash(ctx, c, hex.EncodeToString(sum[:])); err != nil {
		return err
	}
	if _, err := rt.ns.SetFileHash(ctx, c, sum[:]); err != nil { // spares the hash worker the same read
		s.cfg.Log.Debug("duplicates: cannot share a content hash", "space_id", rt.sp.ID, "err", err)
	}
	return nil
}

// rebuild recomputes the groups from the stored fingerprints and perceptual hashes and swaps the snapshot.
func (s *Service) rebuild(ctx context.Context, rts []*spaceRT) error {
	var fps []FingerprintSource
	var pics []PictureSource
	for _, rt := range rts {
		fps = append(fps, FingerprintSource{Space: rt.sp.ID, Each: func(ctx context.Context, fn func(domain.FileFingerprint) error) error {
			return rt.ns.ForEachFingerprint(ctx, fn)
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
	old := s.snap
	s.snap = snap
	s.mu.Unlock()
	s.announce(ctx, old, snap)
	return nil
}

// announce tells the notification center about the groups of snap that old did not have. The very first round of a
// run is only the baseline: the groups that already existed before the server started are not news.
func (s *Service) announce(ctx context.Context, old, snap *snapshot) {
	if s.cfg.Notify == nil || old.at.IsZero() {
		return
	}
	fresh := 0
	for id := range snap.byID {
		if _, ok := old.byID[id]; !ok {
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
	// PendingFingerprints is the number of files still to be hashed in the current round.
	PendingFingerprints int
	Working             bool
	UpdatedAt           *time.Time
}

// Summary implements the badge and the header of the page.
func (s *Service) Summary() Summary {
	snap := s.snapshot()
	sum := Summary{
		ExactGroups: len(snap.exact), SimilarGroups: len(snap.similar),
		PendingFingerprints: int(max(s.pendingQuick.Load(), 0) + max(s.pendingContent.Load(), 0)),
		Working:             s.working.Load(),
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
