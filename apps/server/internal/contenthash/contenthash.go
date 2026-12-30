// Package contenthash keeps the BLAKE3 hash of every live file of every space up to date, in the background.
//
// The work list is the index itself: a file needs a hash when it has no row of the content_hashes table, or a row
// whose size and mtime differ from the node's (it changed). So nothing has to be queued: files added or changed by a
// scan or an upload simply show up in the list, a restart loses nothing, and the first pass over an existing
// installation is the backfill. A single worker hashes one file at a time, pausing after each one, and gives way
// to the scan of the space it is working on, and to what the user does (Config.Busy), even in the middle of a file.
package contenthash

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

const (
	pageSize = 64
	// syncEvery is how often every space is looked at, besides the kicks of the scans and uploads.
	syncEvery = 5 * time.Minute
	// maxPause bounds the pause after one file.
	maxPause = time.Second
	minPause = 2 * time.Millisecond
	// busyPoll is how often the worker looks whether it may go on, while something more urgent runs.
	busyPoll = 200 * time.Millisecond
)

// Config groups the service dependencies.
type Config struct {
	Spaces  domain.SpaceStore
	Nodes   domain.NodeStores
	Drivers storage.Factory
	Log     *slog.Logger
	// Scanning, when set, tells whether a space is being scanned; the worker leaves that space alone meanwhile
	// (the end of the scan kicks it again).
	Scanning func(ctx context.Context, spaceID string) bool
	// Busy, when set, tells whether something the user waits for (a move, a trash, a restore) is running in any space:
	// the worker stops reading until it is over. It is called before every read, so it must be cheap.
	Busy func() bool
	// Pause returns how long to rest after hashing a file that took the given time. Default: half of it, one second
	// at most, so the worker never takes the disk or the CPU for itself.
	Pause func(took time.Duration) time.Duration
	// Done, when set, is called with the id of a space after the worker hashed files of it, and every DoneEvery while
	// a long pass goes on (a first pass can take days: what it found so far must show up).
	Done func(spaceID string)
	// DoneEvery is the period of these calls (5 minutes when 0).
	DoneEvery time.Duration
}

// Service hashes the files of the spaces. It is safe for concurrent use.
type Service struct {
	cfg Config

	mu    sync.Mutex
	dirty map[string]struct{}
	wake  chan struct{}

	hashed  atomic.Int64
	working atomic.Bool

	pendMu   sync.Mutex
	pendAt   time.Time
	pendLast int
	// skipped counts, per space, the files the last complete pass could not hash (unreadable, or changing). They are
	// tried again at every pass, but nobody should wait for them.
	skipped map[string]int
}

// New builds the service; call Run to start it.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Pause == nil {
		cfg.Pause = func(took time.Duration) time.Duration { return min(took/2, maxPause) }
	}
	if cfg.DoneEvery <= 0 {
		cfg.DoneEvery = 5 * time.Minute
	}
	return &Service{cfg: cfg, skipped: map[string]int{}, dirty: map[string]struct{}{}, wake: make(chan struct{}, 1)}
}

// SetScanning installs the check that lets the worker give way to the scan of a space (it needs the space service,
// which is built after this one).
func (s *Service) SetScanning(f func(ctx context.Context, spaceID string) bool) { s.cfg.Scanning = f }

// SetBusy installs the check that lets the worker give way to the operations of the user (same reason as SetScanning).
func (s *Service) SetBusy(f func() bool) { s.cfg.Busy = f }

// giveWay blocks while something more urgent runs. It returns the error of ctx when it is done.
func (s *Service) giveWay(ctx context.Context) error {
	for ctx.Err() == nil && s.cfg.Busy != nil && s.cfg.Busy() {
		select {
		case <-ctx.Done():
		case <-time.After(busyPoll):
		}
	}
	return ctx.Err()
}

// Kick tells the service that a space has new or changed files.
func (s *Service) Kick(spaceID string) {
	s.mu.Lock()
	s.dirty[spaceID] = struct{}{}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// pendingTTL is how long a count of the files waiting for their hash is reused.
const pendingTTL = 5 * time.Second

// Pending is the number of live files, in the active spaces, that have no fresh hash yet, without those that the last
// pass could not read. The count is cached for a few seconds (the duplicates page polls it).
func (s *Service) Pending() int {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	if !s.pendAt.IsZero() && time.Since(s.pendAt) < pendingTTL {
		return s.pendLast
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	total := 0
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return s.pendLast
	}
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			continue
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			continue
		}
		if n, err := ns.CountUnhashed(ctx); err == nil {
			total += max(0, n-s.skipped[sp.ID])
		}
	}
	s.pendAt, s.pendLast = time.Now(), total
	return total
}

// Hashed is the number of files hashed since the server started.
func (s *Service) Hashed() int64 { return s.hashed.Load() }

// Working reports whether a pass is running.
func (s *Service) Working() bool { return s.working.Load() }

// Run blocks until ctx is canceled, hashing the files in the background.
func (s *Service) Run(ctx context.Context) {
	s.cfg.Log.Info("content hashing started")
	s.HashAll(ctx)
	t := time.NewTicker(syncEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			s.mu.Lock()
			only := s.dirty
			s.dirty = map[string]struct{}{}
			s.mu.Unlock()
			s.pass(ctx, only)
		case <-t.C:
			s.HashAll(ctx)
		}
	}
}

// HashAll hashes every file without a fresh hash, in every active space, and returns when none is left (or ctx ends).
func (s *Service) HashAll(ctx context.Context) { s.pass(ctx, nil) }

func (s *Service) pass(ctx context.Context, only map[string]struct{}) {
	s.working.Store(true)
	defer s.working.Store(false)
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.cfg.Log.Warn("content hashing: list spaces", "err", err)
		}
		return
	}
	for _, sp := range spaces {
		if ctx.Err() != nil {
			return
		}
		if _, ok := only[sp.ID]; only != nil && !ok || sp.Status != domain.SpaceActive {
			continue
		}
		s.space(ctx, sp)
	}
}

func (s *Service) space(ctx context.Context, sp domain.Space) {
	log := s.cfg.Log.With("space_id", sp.ID)
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		log.Warn("content hashing: open space", "err", err)
		return
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		log.Warn("content hashing: open storage", "err", err)
		return
	}
	if err := ns.PruneContentHashes(ctx); err != nil && ctx.Err() == nil {
		log.Warn("content hashing: prune", "err", err)
	}
	var after int64
	var done, skipped int
	started := time.Now()
	announced := started
	fresh := false
	announce := func() {
		if fresh && s.cfg.Done != nil {
			s.cfg.Done(sp.ID)
		}
		fresh, announced = false, time.Now()
	}
	// Also when the pass is cut short by a scan: the files hashed so far count.
	defer announce()
	for ctx.Err() == nil {
		page, err := ns.ListUnhashed(ctx, after, pageSize)
		if err != nil {
			if ctx.Err() == nil {
				log.Warn("content hashing: list files", "err", err)
			}
			return
		}
		if len(page) == 0 {
			break
		}
		for _, c := range page {
			// Before the check of the scan: an operation also makes the space look busy, but nothing kicks after it.
			if s.giveWay(ctx) != nil {
				return
			}
			if s.cfg.Scanning != nil && s.cfg.Scanning(ctx, sp.ID) {
				return // the end of the scan kicks the worker again
			}
			after = c.ID
			took, ok := s.hashOne(ctx, log, sp, ns, drv, c)
			if ok {
				done++
				fresh = true
				s.hashed.Add(1)
			} else {
				skipped++
			}
			if time.Since(announced) >= s.cfg.DoneEvery {
				announce()
			}
			// A rest shorter than a couple of milliseconds is not worth a timer (small files: the per-file cost is
			// the database, and timers have a coarse resolution on some systems).
			if p := s.cfg.Pause(took); p >= minPause {
				select {
				case <-ctx.Done():
					return
				case <-time.After(p):
				}
			}
		}
	}
	if ctx.Err() != nil {
		return
	}
	s.pendMu.Lock()
	s.skipped[sp.ID] = skipped
	s.pendAt = time.Time{}
	s.pendMu.Unlock()
	if done > 0 {
		log.Info("content hashing: space up to date", "files", done, "duration_ms", time.Since(started).Milliseconds())
	}
}

// hashOne hashes one file and stores the result. A file that is gone, changed or unreadable is skipped: the next pass
// sees it again if it still has no fresh hash.
func (s *Service) hashOne(ctx context.Context, log *slog.Logger, sp domain.Space, ns domain.NodeStore, drv storage.Driver, c domain.FileCandidate) (time.Duration, bool) {
	start := time.Now()
	n, p, err := ns.NodeByUUID(ctx, c.UUID)
	if err != nil || n.Size != c.Size || !n.Mtime.Equal(c.Mtime) {
		return 0, false
	}
	sum, err := dedup.ContentSumPaced(ctx, drv, p, c.Size, s.giveWay)
	if err != nil {
		if ctx.Err() == nil {
			log.Debug("content hashing: file skipped", "path", p, "err", err, "changed", errors.Is(err, dedup.ErrChanged))
		}
		return time.Since(start), false
	}
	// The file must not have been touched while it was read (the hash would describe the old and the new content).
	if obj, err := drv.Stat(ctx, p); err != nil || obj.Size != c.Size || obj.ModTime.UnixNano() != c.Mtime.UnixNano() {
		return time.Since(start), false
	}
	ok, err := ns.SetFileHash(ctx, c, sum[:])
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("content hashing: store", "path", p, "err", err)
		}
		return time.Since(start), false
	}
	return time.Since(start), ok
}
