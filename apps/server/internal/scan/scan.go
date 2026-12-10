// Package scan rebuilds and refreshes the index of a native-layout space from
// the disk, which is the source of truth. A scan covers the whole
// space or a sub-path (recursive or not), detects external renames and moves,
// skips files that are still being written and refuses to touch the index when
// the storage looks absent.
package scan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"strings"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// DefaultMaxRemovedRatio is the share of known nodes whose disappearance
// suspends the space instead of purging the index.
const DefaultMaxRemovedRatio = 0.20

// MinGuardNodes is the smallest scanned subtree the removal guard applies to:
// in a smaller one (a handful of files) a deletion is cheap to undo by a rescan
// and a percentage is meaningless, so it would only suspend spaces for nothing.
// A vanished or emptied root is caught by the mount check instead.
const MinGuardNodes = 10

// VaultDir is the name of the (future) vault directory; it is never indexed.
const VaultDir = ".vault"

// Options tunes a scan.
type Options struct {
	// Force confirms a mass disappearance, accepts a changed filesystem
	// identity, tolerates an empty root and clears a suspended status.
	Force bool
	// MaxRemovedRatio overrides DefaultMaxRemovedRatio when > 0. The ratio is
	// relative to the scanned subtree.
	MaxRemovedRatio float64
	// Path is the logical folder to scan; "" is the root of the space.
	Path string
	// Shallow restricts the scan to the direct children of Path.
	Shallow bool
	// StableAfter skips files whose mtime is younger than this (they are
	// probably still being written); 0 disables the check.
	StableAfter time.Duration
	// Now is the clock (time.Now when nil).
	Now func() time.Time
}

// Scanner runs scans and records their outcome.
type Scanner struct {
	Spaces domain.SpaceStore
	Log    *slog.Logger
	// Notify, when set, is told when a space goes offline or comes back online.
	Notify domain.Notifier
}

func (s *Scanner) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func skipped(name string) bool {
	return name == VaultDir || strings.HasPrefix(name, storage.TempPrefix)
}

func parentOf(p string) string {
	d := path.Dir(p)
	if d == "." || d == "/" {
		return ""
	}
	return d
}

// Lookup returns the index node at logical path p ("" is the root). Every
// intermediate element must be an indexed folder.
func Lookup(ctx context.Context, nodes domain.NodeStore, p string) (domain.Node, error) {
	cur, err := nodes.Root(ctx)
	if err != nil || p == "" {
		return cur, err
	}
	for _, seg := range strings.Split(p, "/") {
		if cur.Kind != domain.KindFolder {
			return domain.Node{}, fmt.Errorf("%q is not a folder: %w", p, domain.ErrInvalid)
		}
		if cur, err = nodes.GetChild(ctx, cur.ID, seg); err != nil {
			return domain.Node{}, fmt.Errorf("path %q: %w", p, err)
		}
		if cur.MissingSince != nil { // tombstoned: hidden from every listing
			return domain.Node{}, fmt.Errorf("path %q: %w", p, domain.ErrNotFound)
		}
	}
	return cur, nil
}

// EnsureDir returns the node of the folder at logical path p, creating the
// missing index entries from the disk.
func EnsureDir(ctx context.Context, nodes domain.NodeStore, drv storage.Driver, p string) (domain.Node, error) {
	cur, err := nodes.Root(ctx)
	if err != nil || p == "" {
		return cur, err
	}
	acc := ""
	for _, seg := range strings.Split(p, "/") {
		acc = path.Join(acc, seg)
		child, err := nodes.GetChild(ctx, cur.ID, seg)
		if err == nil && child.MissingSince == nil {
			if child.Kind != domain.KindFolder {
				return domain.Node{}, fmt.Errorf("%q is not a folder: %w", acc, domain.ErrInvalid)
			}
			cur = child
			continue
		}
		if err != nil && !storage.IsNotFound(err) {
			return domain.Node{}, err
		}
		obj, err := drv.Stat(ctx, acc) // absent from the index or tombstoned: the disk says it is here
		if err != nil {
			return domain.Node{}, err
		}
		if !obj.IsDir {
			return domain.Node{}, fmt.Errorf("%q is not a folder: %w", acc, domain.ErrInvalid)
		}
		cur, _, err = nodes.Upsert(ctx, domain.Node{
			ParentID: &cur.ID, Kind: domain.KindFolder, Name: seg, Mtime: obj.ModTime, FileID: obj.FileID,
		})
		if err != nil {
			return domain.Node{}, err
		}
	}
	return cur, nil
}

// MarkOffline flags the space offline (the index is left untouched) and
// returns a domain.ErrOffline carrying the reason.
func (s *Scanner) MarkOffline(ctx context.Context, sp domain.Space, why string) error {
	if sp.Status != domain.SpaceOffline {
		if err := s.Spaces.SetSpaceStatus(ctx, sp.ID, domain.SpaceOffline); err != nil {
			return fmt.Errorf("mark space offline: %w", err)
		}
		s.log().Warn("space offline", "space_id", sp.ID, "reason", why)
		s.notifySpace(ctx, sp, false, why)
	}
	return fmt.Errorf("%s: %w", why, domain.ErrOffline)
}

// CheckMount verifies that the storage of the space is the expected one: the
// root is reachable, its filesystem identity is the one recorded at creation
// and it is not empty while the index is not. On failure the space becomes
// offline and domain.ErrOffline is returned; nothing is purged. When the
// check succeeds an offline space is set back to active. Nothing is ever
// written in the space. With force, a changed identity is accepted as the new
// baseline and an empty root is tolerated.
func (s *Scanner) CheckMount(ctx context.Context, sp domain.Space, drv storage.Driver, nodes domain.NodeStore, force bool) error {
	if _, err := drv.Stat(ctx, ""); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.MarkOffline(ctx, sp, fmt.Sprintf("root of space %s is unreachable (%v)", sp.ID, err))
	}
	id, err := drv.FSID(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.MarkOffline(ctx, sp, fmt.Sprintf("filesystem of space %s is unreachable (%v)", sp.ID, err))
	}
	if id != "" {
		switch {
		case sp.FsID == "":
			if err := s.Spaces.SetSpaceFsID(ctx, sp.ID, id); err != nil {
				return fmt.Errorf("record filesystem id: %w", err)
			}
		case sp.FsID != id:
			if !force {
				return s.MarkOffline(ctx, sp, fmt.Sprintf("filesystem of space %s changed (%s, expected %s)", sp.ID, id, sp.FsID))
			}
			if err := s.Spaces.SetSpaceFsID(ctx, sp.ID, id); err != nil {
				return fmt.Errorf("record filesystem id: %w", err)
			}
		}
	}
	if !force {
		known, err := nodes.CountNodes(ctx)
		if err != nil {
			return fmt.Errorf("count nodes: %w", err)
		}
		if known > 0 {
			objs, _, err := drv.List(ctx, "", "")
			if err != nil {
				return s.MarkOffline(ctx, sp, fmt.Sprintf("root of space %s cannot be listed (%v)", sp.ID, err))
			}
			visible := 0
			for _, o := range objs {
				if !skipped(o.Name) {
					visible++
				}
			}
			if visible == 0 {
				return s.MarkOffline(ctx, sp, fmt.Sprintf("root of space %s is empty while its index is not", sp.ID))
			}
		}
	}
	if sp.Status == domain.SpaceOffline {
		if err := s.Spaces.SetSpaceStatus(ctx, sp.ID, domain.SpaceActive); err != nil {
			return fmt.Errorf("reactivate space: %w", err)
		}
		s.log().Info("space back online", "space_id", sp.ID)
		s.notifySpace(ctx, sp, true, "")
	}
	return nil
}

type appeared struct {
	obj storage.Object
}

type run struct {
	s         *Scanner
	ctx       context.Context
	drv       storage.Driver
	nodes     domain.NodeStore // reads
	w         domain.NodeBatch // writes
	now       time.Time
	opts      Options
	stableIDs bool

	stats    domain.ScanStats
	seen     map[int64]struct{}
	dirs     map[string]int64 // logical dir path -> node id (resolved folders only)
	reused   map[int64]bool   // folders re-attached by a move: their old children may still match
	deferred []appeared       // entries without an index node, resolved after the walk
	hashes   map[string]string
}

func (r *run) young(o storage.Object) bool {
	return !o.IsDir && r.opts.StableAfter > 0 && r.now.Sub(o.ModTime) < r.opts.StableAfter
}

// idOf returns the file identity of an entry: the one the listing carried, or
// else (drivers where it is not free, such as Windows) the one the driver
// resolves on demand. Callers ask only for new or changed entries.
func (r *run) idOf(o storage.Object) string {
	if o.FileID != "" || !r.stableIDs {
		return o.FileID
	}
	id, err := r.drv.FileID(r.ctx, o.Path)
	if err != nil {
		r.s.log().Debug("file id failed", "path", o.Path, "err", err)
		return ""
	}
	return id
}

// quickHash returns the (memoized) quick hash of a file, "" if unreadable.
func (r *run) quickHash(o storage.Object) string {
	if h, ok := r.hashes[o.Path]; ok {
		return h
	}
	h, err := QuickHash(r.ctx, r.drv, o.Path, o.Size)
	if err != nil {
		r.s.log().Debug("quick hash failed", "path", o.Path, "err", err)
		h = ""
	}
	r.hashes[o.Path] = h
	return h
}

// refresh brings the existing node of entry o up to date (and revives it if it
// was tombstoned: the entry is back where it was).
func (r *run) refresh(parentID int64, o storage.Object, existing domain.Node) error {
	r.seen[existing.ID] = struct{}{}
	if o.IsDir {
		r.dirs[o.Path] = existing.ID
	}
	kind, size := domain.KindFile, o.Size
	if o.IsDir {
		kind, size = domain.KindFolder, 0
	}
	unchanged := existing.Size == size && existing.Mtime.UnixNano() == o.ModTime.UnixNano()
	if !o.IsDir && !unchanged && r.young(o) {
		r.stats.Pending++ // still being written: keep the previous state until it is stable
		return nil
	}
	if unchanged && existing.MissingSince == nil {
		// Nothing to write unless the identity is new: carried by the listing and
		// different, or never recorded (then it is resolved once, on demand).
		idChanged := o.FileID != "" && o.FileID != existing.FileID
		idMissing := existing.FileID == "" && r.stableIDs && o.FileID == ""
		if !idChanged && !idMissing {
			r.stats.Unchanged++
			return nil
		}
	}
	fid := r.idOf(o)
	n := domain.Node{ParentID: &parentID, Kind: kind, Name: o.Name, Size: size, Mtime: o.ModTime, FileID: fid}
	if !o.IsDir && !unchanged && fid == "" {
		n.QuickHash = r.quickHash(o)
	}
	saved, change, err := r.w.Upsert(r.ctx, n)
	if err != nil {
		return fmt.Errorf("upsert %q: %w", o.Path, err)
	}
	if saved.ID != existing.ID { // kind change: the node was replaced
		r.seen[saved.ID] = struct{}{}
		if o.IsDir {
			r.dirs[o.Path] = saved.ID
		}
	}
	switch {
	case change == domain.Created:
		r.stats.Added++
	case change == domain.Updated && !o.IsDir: // directory mtimes change whenever children do
		r.stats.Updated++
	default:
		r.stats.Unchanged++
	}
	return nil
}

func (r *run) visit(o storage.Object) error {
	parentID, ok := r.dirs[parentOf(o.Path)]
	if !ok { // the parent has no node yet: it is itself waiting in r.deferred
		r.deferred = append(r.deferred, appeared{o})
		return nil
	}
	existing, err := r.nodes.GetChild(r.ctx, parentID, o.Name)
	switch {
	case err == nil:
		return r.refresh(parentID, o, existing)
	case !errors.Is(err, domain.ErrNotFound):
		return fmt.Errorf("lookup %q: %w", o.Path, err)
	}
	if r.young(o) {
		r.stats.Pending++
		return nil
	}
	r.deferred = append(r.deferred, appeared{o})
	return nil
}

type shape struct {
	size  int64
	mtime int64
}

// resolve handles the entries that had no index node. Each is a move of a
// vanished node (same file id, or same size + mtime + quick hash) or a new node.
// The candidates are the nodes of the scanned subtree that were not seen and
// every tombstone of the space: an entry moved out of a folder scanned earlier
// (and tombstoned there) is recognized wherever it shows up.
func (r *run) resolve(unseen []int64) error {
	byID := map[string][]*domain.Node{}
	byShape := map[shape][]*domain.Node{}
	cands, err := r.nodes.GetNodes(r.ctx, unseen)
	if err != nil {
		return fmt.Errorf("load vanished nodes: %w", err)
	}
	missing, err := r.nodes.ListMissing(r.ctx)
	if err != nil {
		return fmt.Errorf("load tombstones: %w", err)
	}
	have := make(map[int64]struct{}, len(cands))
	for _, c := range cands {
		have[c.ID] = struct{}{}
	}
	for _, m := range missing {
		if _, dup := have[m.ID]; !dup {
			cands = append(cands, m)
		}
	}
	for i := range cands {
		c := &cands[i]
		if c.FileID != "" {
			byID[c.FileID] = append(byID[c.FileID], c)
		}
		if c.Kind == domain.KindFile && c.QuickHash != "" {
			k := shape{c.Size, c.Mtime.UnixNano()}
			byShape[k] = append(byShape[k], c)
		}
	}
	free := func(c *domain.Node) bool { _, used := r.seen[c.ID]; return !used }

	for _, a := range r.deferred {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		if err := r.w.Yield(r.ctx); err != nil {
			return err
		}
		o := a.obj
		parentID, ok := r.dirs[parentOf(o.Path)]
		if !ok {
			continue
		}
		if r.reused[parentID] { // children of a moved folder are usually still in place
			if existing, err := r.nodes.GetChild(r.ctx, parentID, o.Name); err == nil {
				if err := r.refresh(parentID, o, existing); err != nil {
					return err
				}
				if o.IsDir && existing.Kind == domain.KindFolder {
					r.reused[existing.ID] = true // its own children are still in place too
				}
				continue
			}
		}
		kind, size := domain.KindFile, o.Size
		if o.IsDir {
			kind, size = domain.KindFolder, 0
		}
		fid := ""
		if len(cands) > 0 { // nothing to match against otherwise: skip the identity lookup
			fid = r.idOf(o)
		}
		var match *domain.Node
		if fid != "" {
			for _, c := range byID[fid] {
				// A file keeps its size and mtime when renamed; requiring both guards
				// against the reuse of an inode by an unrelated new file.
				if free(c) && c.Kind == kind && (o.IsDir || (c.Size == o.Size && c.Mtime.UnixNano() == o.ModTime.UnixNano())) {
					match = c
					break
				}
			}
		}
		if match == nil && !o.IsDir {
			if cs := byShape[shape{o.Size, o.ModTime.UnixNano()}]; len(cs) > 0 {
				h := r.quickHash(o) // only computed for entries that have candidates
				for _, c := range cs {
					if free(c) && h != "" && c.QuickHash == h && (c.FileID == "" || fid == "") {
						match = c
						break
					}
				}
			}
		}
		if fid == "" {
			fid = r.idOf(o) // new node: record its identity
		}
		if match != nil {
			var hash string
			if !o.IsDir && fid == "" {
				hash = r.quickHash(o)
			}
			if err := r.w.Move(r.ctx, match.ID, parentID, o.Name, size, o.ModTime, fid, hash); err != nil {
				return fmt.Errorf("move %q: %w", o.Path, err)
			}
			r.seen[match.ID] = struct{}{}
			r.stats.Moved++
			if o.IsDir {
				r.dirs[o.Path] = match.ID
				r.reused[match.ID] = true
			}
			continue
		}
		n := domain.Node{ParentID: &parentID, Kind: kind, Name: o.Name, Size: size, Mtime: o.ModTime, FileID: fid}
		if !o.IsDir && fid == "" {
			n.QuickHash = r.quickHash(o)
		}
		saved, _, err := r.w.Upsert(r.ctx, n)
		if err != nil {
			return fmt.Errorf("upsert %q: %w", o.Path, err)
		}
		r.seen[saved.ID] = struct{}{}
		if o.IsDir {
			r.dirs[o.Path] = saved.ID
		}
		r.stats.Added++
	}
	return nil
}

func (r *run) unseen(known []int64) []int64 {
	var gone []int64
	for _, id := range known {
		if _, ok := r.seen[id]; !ok {
			gone = append(gone, id)
		}
	}
	return gone
}

// tombstone marks as missing the vanished nodes that are not already, keeping
// the children of a vanished folder attached to it: only the top-most nodes
// are marked, so reviving the folder brings its content back.
func (r *run) tombstone(gone []int64) error {
	if len(gone) == 0 {
		return nil
	}
	nodes, err := r.nodes.GetNodes(r.ctx, gone)
	if err != nil {
		return fmt.Errorf("load vanished nodes: %w", err)
	}
	set := make(map[int64]struct{}, len(nodes))
	for _, n := range nodes {
		set[n.ID] = struct{}{}
	}
	var top []int64
	for _, n := range nodes {
		if n.MissingSince != nil {
			continue
		}
		if n.ParentID != nil {
			if _, parentGone := set[*n.ParentID]; parentGone {
				continue
			}
		}
		top = append(top, n.ID)
	}
	if err := r.w.MarkMissing(r.ctx, top, r.now); err != nil {
		return fmt.Errorf("tombstone vanished nodes: %w", err)
	}
	r.stats.Missing = len(top)
	return nil
}

// locate finds the folder to scan: the requested one, or, when it vanished
// from the disk, its nearest existing ancestor (scanned shallowly so that the
// vanished folder is reconciled by its parent).
func locate(ctx context.Context, drv storage.Driver, nodes domain.NodeStore, p string, shallow bool) (string, bool, error) {
	first := true
	for {
		obj, err := drv.Stat(ctx, p)
		switch {
		case err == nil && obj.IsDir:
			return p, shallow, nil
		case err == nil:
			return "", false, fmt.Errorf("%q is not a folder: %w", p, domain.ErrInvalid)
		case !storage.IsNotFound(err):
			return "", false, err
		}
		if first {
			if _, err := Lookup(ctx, nodes, p); err != nil {
				return "", false, fmt.Errorf("path %q: %w", p, domain.ErrNotFound)
			}
			first = false
		}
		p, shallow = parentOf(p), true
	}
}

// Run scans the space (or opts.Path inside it): every entry the driver
// reports is reconciled with the index by (parent, name); an entry without a
// node is a move when it matches a vanished node (same file identity, or same
// size, mtime and quick hash), wherever that node was: nodes no scan found any
// more are tombstoned, not deleted, so that a move between two folders keeps
// the node (and its uuid) even when the source folder is scanned first.
//
// Additions, updates, moves and tombstones are applied as they are found
// (harmless and idempotent), in batched transactions. Tombstones are purged
// only by a full recursive scan, at the end, and only if the walk completed
// and the removal guard allows it: if more than the allowed ratio of the
// known nodes would be purged (moves and revivals do not count; at least
// MinGuardNodes nodes known) and opts.Force is not set, the space is marked
// suspended, nothing is deleted and domain.ErrSuspended is returned (stats
// still describe what was applied). Tombstoning needs no guard: it hides
// nodes without losing them.
//
// Before anything else the mount is checked (see CheckMount): an absent or
// foreign storage yields domain.ErrOffline and never a purge.
func (s *Scanner) Run(ctx context.Context, sp domain.Space, drv storage.Driver, nodes domain.NodeStore, opts Options) (domain.ScanStats, error) {
	start := time.Now()
	log := s.log()
	var stats domain.ScanStats
	if sp.Status == domain.SpaceSuspended && !opts.Force {
		return stats, fmt.Errorf("space %s is suspended, a forced scan is required: %w", sp.ID, domain.ErrSuspended)
	}
	if err := s.CheckMount(ctx, sp, drv, nodes, opts.Force); err != nil {
		return stats, err
	}
	if sp.Status == domain.SpaceOffline {
		sp.Status = domain.SpaceActive
	}
	ratio := opts.MaxRemovedRatio
	if ratio <= 0 {
		ratio = DefaultMaxRemovedRatio
	}
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	scopePath, shallow, err := locate(ctx, drv, nodes, opts.Path, opts.Shallow)
	if err != nil {
		return stats, err
	}
	scope, err := EnsureDir(ctx, nodes, drv, scopePath)
	if err != nil {
		return stats, fmt.Errorf("load scanned folder: %w", err)
	}
	var knownIDs []int64
	if shallow {
		kids, err := nodes.ListChildren(ctx, scope.ID)
		if err != nil {
			return stats, fmt.Errorf("list known nodes: %w", err)
		}
		knownIDs = make([]int64, len(kids))
		for i, k := range kids {
			knownIDs[i] = k.ID
		}
	} else if knownIDs, err = nodes.ListSubtreeIDs(ctx, scope.ID); err != nil {
		return stats, fmt.Errorf("list known nodes: %w", err)
	}

	w := nodes.Batch()
	// Commit what was written even when the scan fails or is canceled.
	defer func() {
		if err := w.Flush(context.WithoutCancel(ctx)); err != nil {
			log.Error("flush scan writes", "space_id", sp.ID, "err", err)
		}
	}()
	r := &run{
		s: s, ctx: ctx, drv: drv, nodes: nodes, w: w, now: now(), opts: opts,
		stableIDs: drv.Capabilities().StableIDs,
		seen:      make(map[int64]struct{}, len(knownIDs)),
		dirs:      map[string]int64{scopePath: scope.ID},
		reused:    map[int64]bool{},
		hashes:    map[string]string{},
	}
	walkErr := drv.Walk(ctx, scopePath, func(o storage.Object) error {
		if skipped(o.Name) {
			if o.IsDir {
				return storage.SkipDir
			}
			return nil
		}
		if err := r.visit(o); err != nil {
			return err
		}
		if err := w.Yield(ctx); err != nil { // do not hold the write lock across disk reads
			return err
		}
		if shallow && o.IsDir {
			return storage.SkipDir
		}
		return nil
	})
	if walkErr == nil {
		walkErr = w.Flush(ctx) // the resolution reads what the walk wrote
	}
	if walkErr == nil && len(r.deferred) > 0 {
		if walkErr = r.resolve(r.unseen(knownIDs)); walkErr == nil {
			walkErr = w.Flush(ctx)
		}
	}
	stats = r.stats
	if walkErr != nil {
		stats.Duration = time.Since(start)
		return stats, fmt.Errorf("scan walk: %w", walkErr)
	}

	gone := r.unseen(knownIDs)
	full := scopePath == "" && !shallow
	if full {
		if len(knownIDs) >= MinGuardNodes && float64(len(gone))/float64(len(knownIDs)) > ratio && !opts.Force {
			if err := s.Spaces.SetSpaceStatus(ctx, sp.ID, domain.SpaceSuspended); err != nil {
				return stats, fmt.Errorf("suspend space: %w", err)
			}
			stats.Duration = time.Since(start)
			log.Warn("space suspended: mass disappearance", "space_id", sp.ID,
				"known", len(knownIDs), "missing", len(gone), "max_ratio", ratio)
			return stats, fmt.Errorf("%d of %d known nodes disappeared (more than %.0f%%), confirmation required: %w",
				len(gone), len(knownIDs), ratio*100, domain.ErrSuspended)
		}
		if err := w.DeleteMany(ctx, gone); err != nil {
			return stats, fmt.Errorf("remove vanished nodes: %w", err)
		}
		stats.Removed = len(gone)
	} else {
		if err := r.tombstone(gone); err != nil {
			return stats, err
		}
		stats.Missing = r.stats.Missing
	}
	if err := w.Flush(ctx); err != nil {
		return stats, err
	}

	if full {
		if sp.Status != domain.SpaceActive {
			if err := s.Spaces.SetSpaceStatus(ctx, sp.ID, domain.SpaceActive); err != nil {
				return stats, fmt.Errorf("reactivate space: %w", err)
			}
		}
		if err := s.Spaces.SetSpaceLastScan(ctx, sp.ID, now()); err != nil {
			return stats, fmt.Errorf("record scan time: %w", err)
		}
	}
	stats.Duration = time.Since(start)
	log.Info("scan complete", "space_id", sp.ID, "path", scopePath, "shallow", shallow,
		"added", stats.Added, "updated", stats.Updated, "removed", stats.Removed, "missing", stats.Missing,
		"moved", stats.Moved, "pending", stats.Pending, "unchanged", stats.Unchanged, "duration", stats.Duration)
	return stats, nil
}

// notifySpace tells the notification center that a space went offline or came back. The offline notification and
// the back-online one share a key per space, so a flapping mount leaves one notification, not a pile.
func (s *Scanner) notifySpace(ctx context.Context, sp domain.Space, online bool, why string) {
	if s.Notify == nil {
		return
	}
	n := domain.Notification{
		Link:     "/s/" + url.PathEscape(sp.ID),
		DedupKey: "space.status." + sp.ID,
	}
	if online {
		n.Kind, n.Severity, n.Title = "space.online", domain.SeverityInfo, fmt.Sprintf("Space %q is back online", sp.Name)
		n.Code, n.Params = n.Kind, map[string]any{"space": sp.Name}
	} else {
		n.Kind, n.Severity, n.Title = "space.offline", domain.SeverityWarning, fmt.Sprintf("Space %q went offline", sp.Name)
		n.Body = why
		n.Code, n.Params = n.Kind, map[string]any{"space": sp.Name, "reason": why}
	}
	s.Notify(ctx, n)
}
