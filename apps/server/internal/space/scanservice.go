package space

import (
	"context"
	"errors"
	"fmt"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
)

// scanState is the in-memory scan state of one space. Its running flag is the
// per-space lock shared by every scan entry point (API, CLI, scheduler,
// mini-scan) and by the mutations (rename, move, trash, restore, versions,
// replacing uploads; op names them, "" for a scan), so that they never
// interleave on one space.
//
// The mini-scan never waits: it gives up when the space is busy
// (domain.ErrScanRunning). An explicit scan (API, CLI, scheduler) is refused
// while another scan runs or is queued, but queues behind mutations for at
// most mutationWait (otherwise a steady stream of mutations would starve it).
// A mutation waits, in FIFO order, for a short-lived holder (another mutation
// or a shallow scan) for at most mutationWait, and is refused at once when a
// recursive scan holds or awaits the lock (HTTP 409 scan_running): a click must
// not hang for the length of a scan. Ingesting a completed upload is the
// exception (lockPatient): the data is already received, so it waits behind a
// scan too, up to ingestWait.
type scanState struct {
	running   bool
	op        string // "" = scan, otherwise the mutation holding the lock
	path      string
	recursive bool
	startedAt time.Time
	waiters   []*lockWaiter // FIFO, only filled while running
	last      *domain.ScanResult
	lastErr   string
}

// lockMode says how acquireOp reacts to a busy space.
type lockMode int

const (
	lockTry     lockMode = iota // never wait (mini-scans)
	lockScan                    // explicit scan: queue behind mutations only
	lockWait                    // wait for a short holder, fail fast behind a recursive scan
	lockPatient                 // wait for any holder, scans included
)

// Variables so that tests can shorten them.
var (
	// mutationWait is how long a mutation waits for another one to finish.
	mutationWait = 5 * time.Second
	// ingestWait is the ceiling for a completed upload waiting for a scan.
	ingestWait = 10 * time.Minute
)

type lockWaiter struct {
	op        string
	scan      bool // an explicit scan (op == "")
	path      string
	recursive bool
	granted   bool          // under Service.mu
	ch        chan struct{} // closed when the lock is handed over
}

// acquireOp takes the per-space lock (see scanState). waited reports whether
// the caller had to queue, in which case what it checked before may be stale.
func (s *Service) acquireOp(ctx context.Context, id, op, path string, recursive bool, mode lockMode) (release func(), waited bool, err error) {
	s.mu.Lock()
	st := s.states[id]
	if st == nil {
		st = &scanState{}
		s.states[id] = st
	}
	release = func() { s.handOver(st) }
	if !st.running {
		st.running, st.op, st.path, st.recursive, st.startedAt = true, op, path, recursive, s.cfg.Now()
		s.mu.Unlock()
		return release, false, nil
	}
	busy := func() error {
		if st.op != "" {
			return fmt.Errorf("space %s is busy (%s in progress): %w", id, st.op, domain.ErrScanRunning)
		}
		return fmt.Errorf("a scan of space %s is already running (%s): %w", id, displayPath(st.path), domain.ErrScanRunning)
	}
	scanQueued := false // a recursive scan is waiting
	anyScanQueued := false
	for _, x := range st.waiters {
		anyScanQueued = anyScanQueued || x.scan
		scanQueued = scanQueued || (x.scan && x.recursive)
	}
	limit := ingestWait
	switch {
	case mode == lockTry,
		mode == lockScan && (st.op == "" || anyScanQueued),
		mode == lockWait && (st.op == "" && st.recursive || scanQueued):
		err = busy()
		s.mu.Unlock()
		return nil, false, err
	case mode == lockWait, mode == lockScan:
		limit = mutationWait
	}
	w := &lockWaiter{op: op, scan: mode == lockScan, path: path, recursive: recursive, ch: make(chan struct{})}
	st.waiters = append(st.waiters, w)
	timer := time.NewTimer(limit)
	defer timer.Stop()
	s.mu.Unlock()

	var cause error
	select {
	case <-w.ch:
		return release, true, nil
	case <-ctx.Done():
		cause = ctx.Err()
	case <-timer.C:
	}
	s.mu.Lock()
	if w.granted { // lost the race with the hand-over: pass the lock on
		s.mu.Unlock()
		s.handOver(st)
		if cause == nil {
			cause = fmt.Errorf("space %s: timed out waiting for the lock: %w", id, domain.ErrScanRunning)
		}
		return nil, true, cause
	}
	for i, x := range st.waiters {
		if x == w {
			st.waiters = append(st.waiters[:i], st.waiters[i+1:]...)
			break
		}
	}
	if cause == nil {
		cause = fmt.Errorf("space %s still busy after %s (%s): %w", id, limit, holder(st), domain.ErrScanRunning)
	}
	s.mu.Unlock()
	return nil, true, cause
}

// Mutating reports whether a change (move, trash, restore, replace...) is running in a space, scans excluded. The
// background work that reads the disks gives way to it.
func (s *Service) Mutating() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.states {
		if st.running && st.op != "" {
			return true
		}
	}
	return false
}

func holder(st *scanState) string {
	if st.op != "" {
		return st.op + " in progress"
	}
	return "scan of " + displayPath(st.path)
}

// handOver releases the lock: the first waiter, if any, receives it at once.
func (s *Service) handOver(st *scanState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(st.waiters) == 0 {
		st.running = false
		return
	}
	w := st.waiters[0]
	st.waiters = st.waiters[1:]
	st.op, st.path, st.recursive, st.startedAt = w.op, w.path, w.recursive, s.cfg.Now()
	w.granted = true
	close(w.ch)
}
func displayPath(p string) string { return "/" + p }

func (s *Service) record(id, path string, recursive bool, stats domain.ScanStats, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.states[id]
	if err != nil {
		st.lastErr = err.Error()
		return
	}
	st.lastErr = ""
	st.last = &domain.ScanResult{Path: displayPath(path), Recursive: recursive, FinishedAt: s.cfg.Now(), Stats: stats}
}

// ScanStatus returns the in-memory scan state of a space.
func (s *Service) ScanStatus(ctx context.Context, id string) (domain.ScanStatus, error) {
	if _, err := s.cfg.Spaces.GetSpace(ctx, id); err != nil {
		return domain.ScanStatus{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.states[id]
	if st == nil {
		return domain.ScanStatus{}, nil
	}
	scanning := st.running && st.op == ""
	out := domain.ScanStatus{Running: scanning, LastError: st.lastErr}
	if scanning {
		started := st.startedAt
		out.Path, out.Recursive, out.StartedAt = displayPath(st.path), st.recursive, &started
	}
	if st.last != nil {
		last := *st.last
		out.Last = &last
	}
	return out, nil
}

// exec runs one scan of the space under the per-space lock. track records the
// outcome in the scan status (mini-scans are not recorded).
func (s *Service) exec(ctx context.Context, id, logical string, recursive, force, track bool) (domain.ScanStats, error) {
	mode := lockScan
	if !track { // the mini-scan of a browsed folder: never in the way of anyone
		mode = lockTry
	}
	release, _, err := s.acquireOp(ctx, id, "", logical, recursive, mode)
	if err != nil {
		return domain.ScanStats{}, err
	}
	defer release()
	stats, err := s.execLocked(ctx, id, logical, recursive, force)
	if track {
		s.record(id, logical, recursive, stats, err)
	}
	return stats, err
}

func (s *Service) execLocked(ctx context.Context, id, logical string, recursive, force bool) (domain.ScanStats, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return domain.ScanStats{}, err
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) { // the root is gone: unmounted disk
			return domain.ScanStats{}, s.scanner.MarkOffline(ctx, sp, fmt.Sprintf("root of space %s is missing", id))
		}
		return domain.ScanStats{}, fmt.Errorf("open storage of space %s: %w", id, err)
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return domain.ScanStats{}, err
	}
	stats, err := s.scanner.Run(ctx, sp, drv, ns, scan.Options{
		Force: force, Path: logical, Shallow: !recursive, StableAfter: s.stableAfter(), Now: s.cfg.Now,
	})
	if err == nil && (logical == "" && recursive || stats.Added+stats.Updated+stats.Moved > 0) {
		// The first full scan of a space is a backfill (adopting a library), later ones are recent arrivals.
		origin := domain.MediaOriginScan
		if sp.LastScanAt == nil {
			origin = domain.MediaOriginBackfill
		}
		s.syncMedia(ctx, sp.ID, ns, origin)
	}
	return stats, err
}

// Scan runs a full (recursive) scan of the space.
func (s *Service) Scan(ctx context.Context, id string, force bool) (domain.ScanStats, error) {
	return s.ScanPath(ctx, id, domain.ScanRequest{Recursive: true, Force: force})
}

// ScanPath scans the folder req.Path of the space ("" = everything), with or
// without its sub-folders. Only one scan per space runs at a time; a second
// request fails at once with domain.ErrScanRunning.
func (s *Service) ScanPath(ctx context.Context, id string, req domain.ScanRequest) (domain.ScanStats, error) {
	logical, err := NormalizePath(req.Path)
	if err != nil {
		return domain.ScanStats{}, err
	}
	if _, err := s.cfg.Spaces.GetSpace(ctx, id); err != nil {
		return domain.ScanStats{}, err
	}
	return s.exec(ctx, id, logical, req.Recursive, req.Force, true)
}

// Browse lists the folder at p after reconciling its direct entries with the
// disk (the mini-scan), when enabled. It never blocks on an unavailable
// space: if the space is offline or suspended, or the space is busy (a scan or
// a mutation holds the lock: the mini-scan is skipped, never queued, so that it
// cannot delay a mutation), the index is returned as it is and Listing says so.
func (s *Service) Browse(ctx context.Context, id, p string) (domain.Listing, error) {
	return s.BrowseWith(ctx, id, p, domain.BrowseOptions{})
}

// BrowseWith is Browse with options: the hidden nodes (flagged, or dotfiles) are left out unless asked for.
func (s *Service) BrowseWith(ctx context.Context, id, p string, opts domain.BrowseOptions) (domain.Listing, error) {
	logical, err := NormalizePath(p)
	if err != nil {
		return domain.Listing{}, err
	}
	if reserved(logical) {
		return domain.Listing{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return domain.Listing{}, err
	}
	out := domain.Listing{SpaceStatus: sp.Status}
	if s.miniScan() && sp.Status == domain.SpaceActive {
		_, err := s.exec(ctx, id, logical, false, false, false)
		switch {
		case err == nil:
			out.Refreshed = true
		case errors.Is(err, domain.ErrScanRunning):
			// a scan is already refreshing the index
		case errors.Is(err, domain.ErrOffline):
			out.SpaceStatus = domain.SpaceOffline
		case errors.Is(err, domain.ErrSuspended):
			out.SpaceStatus = domain.SpaceSuspended
		case errors.Is(err, domain.ErrNotFound):
			// unknown folder: the listing below reports it
		case ctx.Err() != nil:
			return domain.Listing{}, ctx.Err()
		default:
			s.cfg.Log.Warn("mini-scan failed; serving the index as it is", "space_id", id, "path", logical, "err", err)
		}
	}
	var ns domain.NodeStore
	var cur domain.Node
	if out.Nodes, out.Hidden, ns, cur, err = s.listNodes(ctx, id, p, opts.IncludeHidden, opts.IncludeHidden); err != nil {
		return domain.Listing{}, err
	}
	if out.Favorites, err = ns.FavoritesIn(ctx, cur.ID); err != nil {
		return domain.Listing{}, fmt.Errorf("list favorites: %w", err)
	}
	if out.Media, err = ns.MediaIn(ctx, cur.ID); err != nil {
		return domain.Listing{}, fmt.Errorf("list media: %w", err)
	}
	return out, nil
}

// SetScanInterval changes the period of the scheduled scan of a space (0 disables it).
func (s *Service) SetScanInterval(ctx context.Context, id string, d time.Duration) (domain.Space, error) {
	if d < 0 {
		return domain.Space{}, fmt.Errorf("scan interval must not be negative: %w", domain.ErrInvalid)
	}
	if err := s.cfg.Spaces.SetSpaceScanInterval(ctx, id, d); err != nil {
		return domain.Space{}, err
	}
	return s.Get(ctx, id)
}

// RunScheduler runs the periodic jobs until ctx is canceled. Each space with
// a scan interval > 0 is fully scanned (not forced) when its last scan, or
// last attempt, is older than the interval. Due spaces are scanned one after
// the other. A scan in progress is interrupted by the cancellation. Expired
// trash items are purged hourly.
func (s *Service) RunScheduler(ctx context.Context) {
	tick := s.cfg.SchedulerTick
	if tick <= 0 {
		tick = time.Minute
	}
	tries := map[string]time.Time{}
	var lastPurge time.Time
	s.scheduleDue(ctx, tries) // catch up right after a start
	s.purgeIfDue(ctx, &lastPurge)
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.scheduleDue(ctx, tries)
			s.purgeIfDue(ctx, &lastPurge)
		}
	}
}

// trashPurgeEvery is how often the scheduler looks for expired trash items.
const trashPurgeEvery = time.Hour

func (s *Service) purgeIfDue(ctx context.Context, last *time.Time) {
	now := s.cfg.Now()
	if !last.IsZero() && now.Sub(*last) < trashPurgeEvery {
		return
	}
	*last = now
	if _, err := s.PurgeExpiredTrash(ctx); err != nil && ctx.Err() == nil {
		s.cfg.Log.Error("scheduler: purge expired trash", "err", err)
	}
	if _, err := s.PurgeExpiredVersions(ctx); err != nil && ctx.Err() == nil {
		s.cfg.Log.Error("scheduler: purge expired versions", "err", err)
	}
}

func (s *Service) scheduleDue(ctx context.Context, tries map[string]time.Time) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.cfg.Log.Error("scheduler: list spaces", "err", err)
		}
		return
	}
	for _, sp := range spaces {
		if ctx.Err() != nil {
			return
		}
		if sp.ScanInterval <= 0 {
			continue
		}
		now := s.cfg.Now()
		ref := tries[sp.ID]
		if sp.LastScanAt != nil && sp.LastScanAt.After(ref) {
			ref = *sp.LastScanAt
		}
		if !ref.IsZero() && now.Sub(ref) < sp.ScanInterval {
			continue
		}
		tries[sp.ID] = now
		_, err := s.exec(ctx, sp.ID, "", true, false, true)
		switch {
		case err == nil, errors.Is(err, domain.ErrScanRunning), ctx.Err() != nil:
		case errors.Is(err, domain.ErrOffline), errors.Is(err, domain.ErrSuspended):
			s.cfg.Log.Warn("scheduled scan refused", "space_id", sp.ID, "err", err)
		default:
			s.cfg.Log.Error("scheduled scan failed", "space_id", sp.ID, "err", err)
		}
	}
}
