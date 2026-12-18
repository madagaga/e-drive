// Package browse answers the read-only questions of a mobile home screen: how many files there are per kind, which
// folders changed recently, and the files of a kind newest first.
//
// Like packages search and photos it fans out over the per-space databases and merges in Go. Every query is bounded:
// the statistics are one aggregate pass per space that is cached for a short time, the recent files read a fixed
// window of the newest files, and a page of the browse listing reads an index from its cursor.
package browse

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"sort"
	"sync"
	"time"

	"e-drive/internal/domain"
)

const (
	// DefaultLimit is the page size of the browse listing when none is requested; MaxLimit is the largest.
	DefaultLimit = 100
	MaxLimit     = 500

	// DefaultRecentGroups and MaxRecentGroups bound the number of folders of Recent; DefaultPerFolder and MaxPerFolder
	// the files shown for each.
	DefaultRecentGroups = 10
	MaxRecentGroups     = 50
	DefaultPerFolder    = 4
	MaxPerFolder        = 20

	// recentWindow is the number of newest files read in every space to build the recent folders: the groups and their
	// counts only cover them, whatever the size of the library.
	recentWindow = 300

	// StatsTTL is how long the statistics of a space are reused.
	StatsTTL = 2 * time.Minute
)

// Skipped is a space that could not be queried.
type Skipped struct {
	SpaceID   string
	SpaceName string
	// Reason is the status of the space (offline, suspended) or "error".
	Reason string
}

// KindTotal is the number and the total size of the files of one class.
type KindTotal struct {
	Kind  string
	Count int64
	Bytes int64
}

// Stats is the answer of Service.Stats: one entry per class of domain.FileClasses, in that order.
type Stats struct {
	Kinds   []KindTotal
	Skipped []Skipped
}

// Item is a file with the space it belongs to.
type Item struct {
	SpaceID   string
	SpaceName string
	domain.BrowseEntry
}

// RecentGroup is a folder with the files that changed last in it.
type RecentGroup struct {
	SpaceID   string
	SpaceName string
	// FolderPath is the logical path of the folder ("/" for the root of the space); FolderName its name (the name of
	// the space for the root).
	FolderPath string
	FolderName string
	// Count is the number of recent files in the folder (among the newest files of the space); Kinds splits it per class.
	Count int
	Kinds map[string]int
	// UpdatedAt is the modification time of the newest file of the group.
	UpdatedAt time.Time
	// Items are the newest files of the group, newest first.
	Items []Item
}

// Recent is the answer of Service.Recent: the groups, newest first.
type Recent struct {
	Groups  []RecentGroup
	Skipped []Skipped
}

// Request asks for a page of the files of a kind, newest modification first.
type Request struct {
	// Kind is "" (any file), "media" or a class (domain.KindFilter*).
	Kind string
	// Space restricts the listing to one space (ErrNotFound when it does not exist).
	Space string
	// Inbox restricts the listing to the files waiting in the receiving folder.
	Inbox  bool
	Cursor string
	Limit  int
}

// Page is a page of the browse listing.
type Page struct {
	Items []Item
	// NextCursor is "" on the last page.
	NextCursor string
	Skipped    []Skipped
}

// Inbox describes the receiving folder (see package space).
type Inbox struct {
	Enabled           bool
	SpaceID           string
	Path              string
	IncludeSubfolders bool
}

// Service is the contract used by the HTTP layer.
type Service interface {
	// Stats counts the files per class over every active space (or one).
	Stats(ctx context.Context, spaceID string) (Stats, error)
	// Recent lists the folders that received or changed files lately, newest first, with a few files of each.
	Recent(ctx context.Context, spaceID string, groups, perFolder int) (Recent, error)
	// List returns a page of the files of a kind, newest modification first.
	List(ctx context.Context, req Request) (Page, error)
}

// FanOut implements Service over every active space database.
type FanOut struct {
	Spaces domain.SpaceStore
	Nodes  domain.NodeStores
	Log    *slog.Logger
	// Inbox reads the receiving folder setting; without it the inbox source is refused.
	Inbox func(ctx context.Context) (Inbox, error)
	// Now is time.Now unless set (tests).
	Now func() time.Time

	mu    sync.Mutex
	cache map[string]cachedStats
}

var _ Service = (*FanOut)(nil)

type cachedStats struct {
	at    time.Time
	stats []domain.KindStat
}

func (f *FanOut) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// scope returns the spaces a request covers.
func (f *FanOut) scope(ctx context.Context, spaceID string) ([]domain.Space, error) {
	if spaceID != "" {
		sp, err := f.Spaces.GetSpace(ctx, spaceID)
		if err != nil {
			return nil, err
		}
		return []domain.Space{sp}, nil
	}
	spaces, err := f.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list spaces: %w", err)
	}
	return spaces, nil
}

// fan runs query on every active space concurrently; errs[i] is the outcome for spaces[i].
func (f *FanOut) fan(ctx context.Context, spaces []domain.Space, query func(i int, ns domain.NodeStore) error) []error {
	errs := make([]error, len(spaces))
	var wg sync.WaitGroup
	for i, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ns, err := f.Nodes.For(ctx, sp)
			if err == nil {
				err = query(i, ns)
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	return errs
}

func (f *FanOut) skipReason(ctx context.Context, sp domain.Space, err error) (string, bool) {
	switch {
	case sp.Status != domain.SpaceActive:
		return sp.Status, true
	case err != nil:
		if f.Log != nil && ctx.Err() == nil {
			f.Log.Warn("browse query failed; skipping the space", "space_id", sp.ID, "err", err)
		}
		return "error", true
	}
	return "", false
}

// Stats implements Service. The statistics of a space are one aggregate pass over its files, so they are kept for
// StatsTTL (a burst of home screen refreshes costs one pass).
func (f *FanOut) Stats(ctx context.Context, spaceID string) (Stats, error) {
	spaces, err := f.scope(ctx, spaceID)
	if err != nil {
		return Stats{}, err
	}
	outs := make([][]domain.KindStat, len(spaces))
	errs := f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		var err error
		outs[i], err = f.spaceStats(ctx, spaces[i].ID, ns)
		return err
	})
	if err := ctx.Err(); err != nil {
		return Stats{}, err
	}
	totals := map[string]*KindTotal{}
	res := Stats{Kinds: make([]KindTotal, len(domain.FileClasses))}
	for i, c := range domain.FileClasses {
		res.Kinds[i].Kind = c
		totals[c] = &res.Kinds[i]
	}
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			res.Skipped = append(res.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		for _, s := range outs[i] {
			if t := totals[s.Kind]; t != nil {
				t.Count += s.Count
				t.Bytes += s.Bytes
			}
		}
	}
	return res, nil
}

func (f *FanOut) spaceStats(ctx context.Context, spaceID string, ns domain.NodeStore) ([]domain.KindStat, error) {
	now := f.now()
	f.mu.Lock()
	c, ok := f.cache[spaceID]
	f.mu.Unlock()
	if ok && now.Sub(c.at) < StatsTTL && !now.Before(c.at) {
		return c.stats, nil
	}
	stats, err := ns.KindStats(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	if f.cache == nil {
		f.cache = map[string]cachedStats{}
	}
	f.cache[spaceID] = cachedStats{at: now, stats: stats}
	f.mu.Unlock()
	return stats, nil
}

// Recent implements Service.
func (f *FanOut) Recent(ctx context.Context, spaceID string, groups, perFolder int) (Recent, error) {
	if groups <= 0 {
		groups = DefaultRecentGroups
	}
	if perFolder <= 0 {
		perFolder = DefaultPerFolder
	}
	groups, perFolder = min(groups, MaxRecentGroups), min(perFolder, MaxPerFolder)
	spaces, err := f.scope(ctx, spaceID)
	if err != nil {
		return Recent{}, err
	}
	outs := make([][]domain.BrowseEntry, len(spaces))
	errs := f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		var err error
		outs[i], err = ns.ListBrowse(ctx, nil, recentWindow, domain.BrowseFilter{})
		return err
	})
	if err := ctx.Err(); err != nil {
		return Recent{}, err
	}
	var res Recent
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			res.Skipped = append(res.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		// The entries are newest first, so the groups are created newest first and their items stay in order.
		byDir := map[string]*RecentGroup{}
		for _, e := range outs[i] {
			dir := path.Dir("/" + e.Path)
			g := byDir[dir]
			if g == nil {
				name := path.Base(dir)
				if dir == "/" {
					name = sp.Name
				}
				g = &RecentGroup{SpaceID: sp.ID, SpaceName: sp.Name, FolderPath: dir, FolderName: name, Kinds: map[string]int{}, UpdatedAt: e.Node.Mtime}
				byDir[dir] = g
			}
			g.Count++
			g.Kinds[domain.FileKindOf(e.Node.Name)]++
			if len(g.Items) < perFolder {
				g.Items = append(g.Items, Item{SpaceID: sp.ID, SpaceName: sp.Name, BrowseEntry: e})
			}
		}
		for _, g := range byDir {
			res.Groups = append(res.Groups, *g)
		}
	}
	sort.SliceStable(res.Groups, func(i, j int) bool {
		a, b := res.Groups[i], res.Groups[j]
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		if a.SpaceID != b.SpaceID {
			return a.SpaceID < b.SpaceID
		}
		return a.FolderPath < b.FolderPath
	})
	if len(res.Groups) > groups {
		res.Groups = res.Groups[:groups]
	}
	return res, nil
}

type cursor struct {
	T int64  `json:"t"` // modification time, unix nanoseconds
	S string `json:"s"` // space id
	I int64  `json:"i"` // node id in that space
}

func encodeCursor(c cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (cursor, error) {
	var c cursor
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err == nil {
		err = json.Unmarshal(b, &c)
	}
	if err != nil || c.S == "" || c.I <= 0 {
		return cursor{}, fmt.Errorf("invalid cursor: %w", domain.ErrInvalid)
	}
	return c, nil
}

// before reports whether a sorts before b in the merged order: newest first, then space id, then highest node id.
func before(a, b Item) bool {
	ta, tb := a.Node.Mtime.UnixNano(), b.Node.Mtime.UnixNano()
	if ta != tb {
		return ta > tb
	}
	if a.SpaceID != b.SpaceID {
		return a.SpaceID < b.SpaceID
	}
	return a.Node.ID > b.Node.ID
}

// List implements Service. Spaces that are not active are skipped and reported.
func (f *FanOut) List(ctx context.Context, req Request) (Page, error) {
	if !domain.ValidBrowseKind(req.Kind) {
		return Page{}, fmt.Errorf("unknown kind %q: %w", req.Kind, domain.ErrInvalid)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	var cur *cursor
	if req.Cursor != "" {
		c, err := decodeCursor(req.Cursor)
		if err != nil {
			return Page{}, err
		}
		cur = &c
	}
	spaceID := req.Space
	flt := domain.BrowseFilter{Kind: req.Kind}
	if req.Inbox {
		if f.Inbox == nil {
			return Page{}, fmt.Errorf("the inbox is not available: %w", domain.ErrInvalid)
		}
		in, err := f.Inbox(ctx)
		if err != nil {
			return Page{}, err
		}
		if !in.Enabled || (spaceID != "" && spaceID != in.SpaceID) {
			return Page{}, nil
		}
		spaceID = in.SpaceID
		folder := in.Path
		flt.Folder, flt.Recursive, flt.ExcludeDecided = &folder, in.IncludeSubfolders, true
	}
	spaces, err := f.scope(ctx, spaceID)
	if err != nil {
		return Page{}, err
	}
	posFor := func(id string) *domain.BrowsePos {
		switch {
		case cur == nil:
			return nil
		case id == cur.S:
			return &domain.BrowsePos{Mtime: cur.T, ID: cur.I}
		case id > cur.S: // sorts after the cursor entry among equal times
			return &domain.BrowsePos{Mtime: cur.T, Inclusive: true}
		default:
			return &domain.BrowsePos{Mtime: cur.T} // ID 0: only strictly older entries
		}
	}
	// One more than the page size from every space tells whether anything is left.
	outs := make([][]domain.BrowseEntry, len(spaces))
	errs := f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		var err error
		outs[i], err = ns.ListBrowse(ctx, posFor(spaces[i].ID), limit+1, flt)
		return err
	})
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if flt.Folder != nil {
		// The receiving folder that does not exist (yet) means nothing waits; any other error is a skipped space.
		for i, e := range errs {
			if errors.Is(e, domain.ErrNotFound) {
				errs[i] = nil
				outs[i] = nil
			}
		}
	}
	var page Page
	var all []Item
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			page.Skipped = append(page.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		for _, e := range outs[i] {
			all = append(all, Item{SpaceID: sp.ID, SpaceName: sp.Name, BrowseEntry: e})
		}
	}
	sort.Slice(all, func(i, j int) bool { return before(all[i], all[j]) })
	if len(all) > limit {
		all = all[:limit]
		last := all[limit-1]
		page.NextCursor = encodeCursor(cursor{T: last.Node.Mtime.UnixNano(), S: last.SpaceID, I: last.Node.ID})
	}
	page.Items = all
	return page, nil
}
