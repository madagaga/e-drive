// Package photos builds the timeline of the library: the images and videos of every active space,
// newest first.
//
// Like package search it fans out over the per-space databases and merges in Go. The merged order is
// (capture time descending, space id ascending, node uuid ascending), a total order, so a page is
// identified by the last entry it returned: the opaque cursor holds that position, and every space is
// asked for "what comes after it" with an indexed range query. Paging is therefore stateless, and
// entries that appear or vanish between two requests never cause duplicates or gaps among the others.
package photos

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"e-drive/internal/domain"
)

const (
	// DefaultLimit is the page size when none is requested.
	DefaultLimit = 200
	// MaxLimit is the largest accepted page size.
	MaxLimit = 500
)

// Request asks for a page of the timeline.
type Request struct {
	// Cursor continues after a previous page (NextCursor); it wins over Before.
	Cursor string
	// Before, when set and there is no cursor, starts the page at the newest entry captured strictly before it.
	Before *time.Time
	// Limit is DefaultLimit when <= 0, capped at MaxLimit.
	Limit int
	// Space restricts the timeline to one space (ErrNotFound when it does not exist); required with Folder.
	Space string
	// Folder, when not nil, restricts the timeline to the media directly in that folder of Space.
	Folder *string
	// Archived lists the archived pictures (the Archive view) instead of the timeline.
	Archived bool
	Narrow
}

// Narrow holds the optional filters of the timeline; they combine with AND.
type Narrow struct {
	// Favorite keeps only the favourites.
	Favorite bool
	// Kind keeps only pictures ("image") or videos ("video").
	Kind string
	// Camera keeps only the media of that camera, as listed by Cameras.
	Camera string
	// Text keeps only the media whose name or camera matches every word of this free text (a search).
	Text string
	// From and To bound the capture time (From <= taken_at < To).
	From, To *time.Time
	// Album keeps only the members of that virtual album (ErrNotFound when it does not exist).
	Album string
}

// Filter says which spaces and folder a request covers, and how it is narrowed.
type Filter struct {
	Space  string
	Folder *string
	Narrow
}

// validate rejects a filter that cannot match anything meaningful.
func (n Narrow) validate() error {
	switch n.Kind {
	case "", domain.MediaImage, domain.MediaVideo:
	default:
		return fmt.Errorf("kind must be %q or %q: %w", domain.MediaImage, domain.MediaVideo, domain.ErrInvalid)
	}
	if n.From != nil && n.To != nil && !n.From.Before(*n.To) {
		return fmt.Errorf("the period is empty: %w", domain.ErrInvalid)
	}
	return nil
}

// SpaceExclusion is a folder of a space that the owner left out of Photos; Path is "" for the whole space.
type SpaceExclusion struct {
	SpaceID   string
	SpaceName string
	Path      string
}

// Camera is a camera with the number of media it took.
type Camera struct {
	Name  string
	Count int
}

// Item is a timeline entry with the space it belongs to.
type Item struct {
	SpaceID   string
	SpaceName string
	domain.Photo
}

// Skipped is a space that could not be queried.
type Skipped struct {
	SpaceID   string
	SpaceName string
	// Reason is the status of the space (offline, suspended) or "error".
	Reason string
}

// Page is a page of the timeline.
type Page struct {
	Items []Item
	// NextCursor is "" on the last page.
	NextCursor string
	Skipped    []Skipped
}

// MonthCount is the number of entries of a calendar month (UTC), all spaces together.
type MonthCount struct {
	Year, Month, Count int
}

// Summary is the shape of the whole timeline.
type Summary struct {
	Months       []MonthCount // newest first
	Total        int
	Indexing     int // media whose metadata is not extracted yet (not in the timeline)
	ThumbPending int // media in the timeline whose thumbnail is still being generated
	Skipped      []Skipped
}

// FolderAlbum is a folder that directly contains media, in some space.
type FolderAlbum struct {
	SpaceID   string
	SpaceName string
	domain.MediaFolder
}

// Service is the timeline contract used by the HTTP layer.
type Service interface {
	List(ctx context.Context, req Request) (Page, error)
	// Summary counts the entries per calendar month of the time zone that is tzOffsetMinutes east of UTC.
	Summary(ctx context.Context, tzOffsetMinutes int, f Filter) (Summary, error)
	// Folders lists the folders that directly contain media (hidden folders excluded) in every active space,
	// the most recently updated first; the second result lists the spaces that could not be queried.
	Folders(ctx context.Context) ([]FolderAlbum, []Skipped, error)
	// Cameras lists the cameras of the listed media, most used first.
	Cameras(ctx context.Context) ([]Camera, []Skipped, error)
	// Exclusions lists what the owner left out of Photos.
	Exclusions(ctx context.Context) ([]SpaceExclusion, []Skipped, error)
	// SetExcluded leaves a folder of a space (path "" for the whole space) out of Photos, or puts it back.
	SetExcluded(ctx context.Context, spaceID, path string, excluded bool) error
	// Similar finds the pictures of every active space whose perceptual hash is within maxDistance bits of the
	// one of the given picture (itself excluded), nearest first, at most limit.
	Similar(ctx context.Context, spaceID, nodeUUID string, maxDistance, limit int) (SimilarResult, error)
}

// SimilarItem is a picture close to the one asked about.
type SimilarItem struct {
	Item
	Distance int
}

// SimilarResult answers Similar.
type SimilarResult struct {
	Items   []SimilarItem
	Skipped []Skipped
	// Pending is true when the picture has no perceptual hash yet (still being processed, or it could not be made).
	Pending bool
}

// FanOut implements Service over every active space database.
type FanOut struct {
	Spaces domain.SpaceStore
	Nodes  domain.NodeStores
	Log    *slog.Logger
	// Albums resolves the album filter; without it the filter is refused.
	Albums domain.AlbumStore
}

var _ Service = (*FanOut)(nil)

type cursor struct {
	T int64  `json:"t"` // capture time, unix nanoseconds
	S string `json:"s"` // space id
	U string `json:"u"` // node uuid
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
	if err != nil || c.S == "" || c.U == "" {
		return cursor{}, fmt.Errorf("invalid cursor: %w", domain.ErrInvalid)
	}
	return c, nil
}

// before reports whether a sorts before b in the merged order.
func before(a, b Item) bool {
	ta, tb := a.Info.TakenAt.UnixNano(), b.Info.TakenAt.UnixNano()
	if ta != tb {
		return ta > tb
	}
	if a.SpaceID != b.SpaceID {
		return a.SpaceID < b.SpaceID
	}
	return a.Node.UUID < b.Node.UUID
}

// List implements Service. Spaces that are not active are skipped and reported.
func (f *FanOut) List(ctx context.Context, req Request) (Page, error) {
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
	// posFor is where the listing of a space starts.
	posFor := func(spaceID string) *domain.PhotoPos {
		switch {
		case cur == nil && req.Before == nil:
			return nil
		case cur == nil:
			return &domain.PhotoPos{TakenAt: *req.Before, Tie: domain.PhotoTieExclude}
		}
		t := time.Unix(0, cur.T).UTC()
		switch {
		case spaceID == cur.S:
			return &domain.PhotoPos{TakenAt: t, UUID: cur.U, Tie: domain.PhotoTieAfterUUID}
		case spaceID > cur.S: // sorts after the cursor entry among equal times
			return &domain.PhotoPos{TakenAt: t, Tie: domain.PhotoTieInclude}
		default:
			return &domain.PhotoPos{TakenAt: t, Tie: domain.PhotoTieExclude}
		}
	}

	spaces, err := f.scope(ctx, req.Space, req.Folder)
	if err != nil {
		return Page{}, err
	}
	filterFor, err := f.filters(ctx, req.Narrow)
	if err != nil {
		return Page{}, err
	}
	// One more than the page size from every space tells whether anything is left.
	outs := make([][]domain.Photo, len(spaces))
	errs := make([]error, len(spaces))
	f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		pf := filterFor(spaces[i].ID)
		pf.Folder, pf.Archived = req.Folder, req.Archived
		if pf.OnlyUUIDs != nil && len(pf.OnlyUUIDs) == 0 {
			return nil // no member of the album in this space
		}
		var err error
		outs[i], err = ns.ListPhotos(ctx, posFor(spaces[i].ID), limit+1, pf)
		return err
	}, errs)
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if err := folderError(req.Folder, errs); err != nil {
		return Page{}, err
	}
	var page Page
	var all []Item
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			page.Skipped = append(page.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		for _, p := range outs[i] {
			all = append(all, Item{SpaceID: sp.ID, SpaceName: sp.Name, Photo: p})
		}
	}
	sort.Slice(all, func(i, j int) bool { return before(all[i], all[j]) })
	if len(all) > limit {
		all = all[:limit]
		last := all[limit-1]
		page.NextCursor = encodeCursor(cursor{T: last.Info.TakenAt.UnixNano(), S: last.SpaceID, U: last.Node.UUID})
	}
	page.Items = all
	return page, nil
}

// Summary implements Service: the months are those of the time zone tzOffsetMinutes east of UTC.
func (f *FanOut) Summary(ctx context.Context, tzOffsetMinutes int, flt Filter) (Summary, error) {
	spaces, err := f.scope(ctx, flt.Space, flt.Folder)
	if err != nil {
		return Summary{}, err
	}
	filterFor, err := f.filters(ctx, flt.Narrow)
	if err != nil {
		return Summary{}, err
	}
	outs := make([]domain.PhotoSummary, len(spaces))
	errs := make([]error, len(spaces))
	f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		pf := filterFor(spaces[i].ID)
		pf.Folder = flt.Folder
		var err error
		outs[i], err = ns.PhotoSummary(ctx, tzOffsetMinutes, pf)
		return err
	}, errs)
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	if err := folderError(flt.Folder, errs); err != nil {
		return Summary{}, err
	}
	var res Summary
	counts := map[int]int{} // year*12 + month-1
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			res.Skipped = append(res.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		res.Indexing += outs[i].Indexing
		res.ThumbPending += outs[i].ThumbPending
		for _, m := range outs[i].Months {
			counts[m.Year*12+m.Month-1] += m.Count
			res.Total += m.Count
		}
	}
	for k, n := range counts {
		res.Months = append(res.Months, MonthCount{Year: k / 12, Month: k%12 + 1, Count: n})
	}
	sort.Slice(res.Months, func(i, j int) bool {
		a, b := res.Months[i], res.Months[j]
		if a.Year != b.Year {
			return a.Year > b.Year
		}
		return a.Month > b.Month
	})
	return res, nil
}

// filters checks the narrowing filters and returns, for each space, the store filter that applies to it. The
// members of an album are read once and split by space.
func (f *FanOut) filters(ctx context.Context, n Narrow) (func(spaceID string) domain.PhotoFilter, error) {
	if err := n.validate(); err != nil {
		return nil, err
	}
	base := domain.PhotoFilter{Favorite: n.Favorite, Kind: n.Kind, Camera: n.Camera, Text: n.Text, From: n.From, To: n.To}
	var members map[string][]string
	if n.Album != "" {
		if f.Albums == nil {
			return nil, fmt.Errorf("albums are not available: %w", domain.ErrInvalid)
		}
		if _, err := f.Albums.GetAlbum(ctx, n.Album); err != nil {
			return nil, err
		}
		items, err := f.Albums.AlbumItems(ctx, n.Album)
		if err != nil {
			return nil, fmt.Errorf("read album: %w", err)
		}
		members = map[string][]string{}
		for _, it := range items {
			members[it.SpaceID] = append(members[it.SpaceID], it.NodeUUID)
		}
	}
	return func(spaceID string) domain.PhotoFilter {
		pf := base
		if members != nil {
			pf.OnlyUUIDs = members[spaceID]
			if pf.OnlyUUIDs == nil {
				pf.OnlyUUIDs = []string{}
			}
		}
		return pf
	}, nil
}

// scope returns the spaces a request covers: all of them, or the one that is named.
func (f *FanOut) scope(ctx context.Context, spaceID string, folder *string) ([]domain.Space, error) {
	if folder != nil && spaceID == "" {
		return nil, fmt.Errorf("folder needs a space: %w", domain.ErrInvalid)
	}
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

// folderError reports a folder filter that names a folder that does not exist (the request is for one space,
// so that is the caller's mistake, not a space to skip).
func folderError(folder *string, errs []error) error {
	if folder == nil {
		return nil
	}
	for _, err := range errs {
		if errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	return nil
}

// Folders implements Service.
func (f *FanOut) Folders(ctx context.Context) ([]FolderAlbum, []Skipped, error) {
	spaces, err := f.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list spaces: %w", err)
	}
	outs := make([][]domain.MediaFolder, len(spaces))
	errs := make([]error, len(spaces))
	f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		var err error
		outs[i], err = ns.MediaFolders(ctx)
		return err
	}, errs)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var all []FolderAlbum
	var skipped []Skipped
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			skipped = append(skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		for _, mf := range outs[i] {
			all = append(all, FolderAlbum{SpaceID: sp.ID, SpaceName: sp.Name, MediaFolder: mf})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if !all[i].Last.Equal(all[j].Last) {
			return all[i].Last.After(all[j].Last)
		}
		if all[i].SpaceID != all[j].SpaceID {
			return all[i].SpaceID < all[j].SpaceID
		}
		return all[i].Path < all[j].Path
	})
	return all, skipped, nil
}

// Cameras implements Service.
func (f *FanOut) Cameras(ctx context.Context) ([]Camera, []Skipped, error) {
	spaces, err := f.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list spaces: %w", err)
	}
	outs := make([][]domain.CameraCount, len(spaces))
	errs := make([]error, len(spaces))
	f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		var err error
		outs[i], err = ns.PhotoCameras(ctx)
		return err
	}, errs)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var skipped []Skipped
	counts := map[string]int{}
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			skipped = append(skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		for _, c := range outs[i] {
			counts[c.Name] += c.Count
		}
	}
	all := make([]Camera, 0, len(counts))
	for name, n := range counts {
		all = append(all, Camera{Name: name, Count: n})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Count != all[j].Count {
			return all[i].Count > all[j].Count
		}
		return all[i].Name < all[j].Name
	})
	return all, skipped, nil
}

// Exclusions implements Service.
func (f *FanOut) Exclusions(ctx context.Context) ([]SpaceExclusion, []Skipped, error) {
	spaces, err := f.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list spaces: %w", err)
	}
	outs := make([][]domain.PhotoExclusion, len(spaces))
	errs := make([]error, len(spaces))
	f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		var err error
		outs[i], err = ns.PhotoExclusions(ctx)
		return err
	}, errs)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	var all []SpaceExclusion
	var skipped []Skipped
	for i, sp := range spaces {
		if reason, skip := f.skipReason(ctx, sp, errs[i]); skip {
			skipped = append(skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: reason})
			continue
		}
		for _, e := range outs[i] {
			all = append(all, SpaceExclusion{SpaceID: sp.ID, SpaceName: sp.Name, Path: e.Path})
		}
	}
	return all, skipped, nil
}

// SetExcluded implements Service.
func (f *FanOut) SetExcluded(ctx context.Context, spaceID, path string, excluded bool) error {
	sp, err := f.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return err
	}
	if sp.Status != domain.SpaceActive {
		return fmt.Errorf("space %q is %s: %w", sp.ID, sp.Status, domain.ErrNotFound)
	}
	ns, err := f.Nodes.For(ctx, sp)
	if err != nil {
		return err
	}
	return ns.SetPhotoExcluded(ctx, path, excluded)
}

// fan runs query on every active space concurrently; errs[i] receives its outcome.
func (f *FanOut) fan(ctx context.Context, spaces []domain.Space, query func(i int, ns domain.NodeStore) error, errs []error) {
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
}

func (f *FanOut) skipReason(ctx context.Context, sp domain.Space, err error) (string, bool) {
	switch {
	case sp.Status != domain.SpaceActive:
		return sp.Status, true
	case err != nil:
		if f.Log != nil && ctx.Err() == nil {
			f.Log.Warn("photos query failed; skipping the space", "space_id", sp.ID, "err", err)
		}
		return "error", true
	}
	return "", false
}

// Similar implements Service.
func (f *FanOut) Similar(ctx context.Context, spaceID, nodeUUID string, maxDistance, limit int) (SimilarResult, error) {
	if maxDistance < 0 || maxDistance > domain.MaxSimilarDistance {
		return SimilarResult{}, fmt.Errorf("max_distance must be between 0 and %d: %w", domain.MaxSimilarDistance, domain.ErrInvalid)
	}
	sp, err := f.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return SimilarResult{}, err
	}
	if sp.Status != domain.SpaceActive {
		return SimilarResult{}, fmt.Errorf("space %q is %s: %w", sp.ID, sp.Status, domain.ErrNotFound)
	}
	ns, err := f.Nodes.For(ctx, sp)
	if err != nil {
		return SimilarResult{}, err
	}
	m, err := ns.GetMedia(ctx, nodeUUID)
	if err != nil {
		return SimilarResult{}, err
	}
	if m.Kind != domain.MediaImage {
		return SimilarResult{}, fmt.Errorf("node %q is not a picture: %w", nodeUUID, domain.ErrNotFound)
	}
	if m.PHash == nil {
		return SimilarResult{Pending: true}, nil
	}
	if limit <= 0 {
		limit = 30
	}
	spaces, err := f.scope(ctx, "", nil)
	if err != nil {
		return SimilarResult{}, err
	}
	outs := make([][]domain.SimilarPhoto, len(spaces))
	errs := make([]error, len(spaces))
	f.fan(ctx, spaces, func(i int, ns domain.NodeStore) error {
		exclude := ""
		if spaces[i].ID == spaceID {
			exclude = nodeUUID
		}
		var err error
		outs[i], err = ns.SimilarPhotos(ctx, *m.PHash, maxDistance, exclude, limit)
		return err
	}, errs)
	if err := ctx.Err(); err != nil {
		return SimilarResult{}, err
	}
	var res SimilarResult
	for i, s := range spaces {
		if reason, skip := f.skipReason(ctx, s, errs[i]); skip {
			res.Skipped = append(res.Skipped, Skipped{SpaceID: s.ID, SpaceName: s.Name, Reason: reason})
			continue
		}
		for _, p := range outs[i] {
			res.Items = append(res.Items, SimilarItem{Item: Item{SpaceID: s.ID, SpaceName: s.Name, Photo: p.Photo}, Distance: p.Distance})
		}
	}
	sort.SliceStable(res.Items, func(i, j int) bool {
		a, b := res.Items[i], res.Items[j]
		if a.Distance != b.Distance {
			return a.Distance < b.Distance
		}
		return before(a.Item, b.Item)
	})
	if len(res.Items) > limit {
		res.Items = res.Items[:limit]
	}
	return res, nil
}
