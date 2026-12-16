// Package search answers the queries that span several spaces (name search,
// favourites).
//
// Cross-space queries use the "fan-out + merge in Go" approach: every space has
// its own database, so each active space is queried on its own and the results
// are merged here by relevance. The other options listed in the plan (ATTACH
// the space databases, or a global search index) are not used. Callers depend
// on the Searcher interface only, so the approach can be swapped without
// touching the HTTP layer.
package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"e-drive/internal/domain"
)

const (
	// DefaultLimit is the number of results returned when none is requested.
	DefaultLimit = 50
	// MaxLimit is the largest accepted limit.
	MaxLimit = 200
	// MaxQueryLen is the longest accepted query, in bytes.
	MaxQueryLen = 256
)

// Request is a search over the names of the nodes.
type Request struct {
	Query   string
	SpaceID string // restrict to one space; "" = all
	// Folder, when not nil, restricts the search to that folder of SpaceID (logical path) and its subfolders;
	// it needs SpaceID.
	Folder *string
	Limit  int // DefaultLimit when <= 0, capped at MaxLimit
	// Kind restricts the type of the results (domain.KindFilter*), "" = any.
	Kind string
	// NoContent restricts the search to names (by default the extracted text of documents is searched too).
	NoContent bool
}

// Hit is a result with the space it belongs to.
type Hit struct {
	SpaceID   string
	SpaceName string
	domain.Hit
}

// Skipped is a space that could not be queried.
type Skipped struct {
	SpaceID   string
	SpaceName string
	// Reason is the status of the space (offline, suspended) or "error".
	Reason string
}

// Result is the outcome of a cross-space query.
type Result struct {
	Hits    []Hit
	Skipped []Skipped
}

// Searcher is the cross-space query contract used by the HTTP layer.
type Searcher interface {
	Search(ctx context.Context, req Request) (Result, error)
	Favorites(ctx context.Context) (Result, error)
}

// FanOut implements Searcher by querying every active space database.
type FanOut struct {
	Spaces domain.SpaceStore
	Nodes  domain.NodeStores
	Log    *slog.Logger
}

var _ Searcher = (*FanOut)(nil)

// Search implements Searcher. An empty query is domain.ErrInvalid; an unknown
// space is domain.ErrNotFound. Spaces that are not active are skipped and reported.
func (f *FanOut) Search(ctx context.Context, req Request) (Result, error) {
	q := strings.TrimSpace(req.Query)
	if q == "" {
		return Result{}, fmt.Errorf("query is required: %w", domain.ErrInvalid)
	}
	if len(q) > MaxQueryLen {
		return Result{}, fmt.Errorf("query is too long (max %d bytes): %w", MaxQueryLen, domain.ErrInvalid)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	if req.Folder != nil && req.SpaceID == "" {
		return Result{}, fmt.Errorf("path needs a space: %w", domain.ErrInvalid)
	}
	spaces, err := f.targets(ctx, req.SpaceID)
	if err != nil {
		return Result{}, err
	}
	if !domain.ValidSearchKind(req.Kind) {
		return Result{}, fmt.Errorf("unknown kind %q: %w", req.Kind, domain.ErrInvalid)
	}
	sq := domain.SearchQuery{Text: q, Kind: req.Kind, Folder: req.Folder, Limit: limit, Content: !req.NoContent}
	// A scope folder that does not exist is the caller's mistake, not a space failure to skip over.
	var missing atomic.Pointer[error]
	res := f.fan(ctx, spaces, func(ns domain.NodeStore) ([]domain.Hit, error) {
		hits, err := ns.Search(ctx, sq)
		if req.Folder != nil && errors.Is(err, domain.ErrNotFound) {
			missing.Store(&err)
		}
		return hits, err
	})
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if e := missing.Load(); e != nil {
		return Result{}, *e
	}
	sort.SliceStable(res.Hits, func(i, j int) bool {
		a, b := res.Hits[i], res.Hits[j]
		// Name matches come before content matches; ranks (bm25) only compare within a group.
		if (a.Match == domain.MatchContent) != (b.Match == domain.MatchContent) {
			return a.Match != domain.MatchContent
		}
		if a.Rank != b.Rank {
			return a.Rank < b.Rank
		}
		if an, bn := strings.ToLower(a.Node.Name), strings.ToLower(b.Node.Name); an != bn {
			return an < bn
		}
		if a.SpaceName != b.SpaceName {
			return a.SpaceName < b.SpaceName
		}
		return a.Path < b.Path
	})
	if len(res.Hits) > limit {
		res.Hits = res.Hits[:limit]
	}
	return res, nil
}

// Favorites implements Searcher: the favourites of every active space, most
// recently added first.
func (f *FanOut) Favorites(ctx context.Context) (Result, error) {
	spaces, err := f.targets(ctx, "")
	if err != nil {
		return Result{}, err
	}
	res := f.fan(ctx, spaces, func(ns domain.NodeStore) ([]domain.Hit, error) { return ns.ListFavorites(ctx) })
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	sort.SliceStable(res.Hits, func(i, j int) bool {
		a, b := res.Hits[i], res.Hits[j]
		if !a.FavoritedAt.Equal(b.FavoritedAt) {
			return a.FavoritedAt.After(b.FavoritedAt)
		}
		return strings.ToLower(a.Node.Name) < strings.ToLower(b.Node.Name)
	})
	return res, nil
}

func (f *FanOut) targets(ctx context.Context, spaceID string) ([]domain.Space, error) {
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

// fan runs query on every active space concurrently; the others are reported as skipped.
func (f *FanOut) fan(ctx context.Context, spaces []domain.Space, query func(domain.NodeStore) ([]domain.Hit, error)) Result {
	type out struct {
		hits []domain.Hit
		err  error
	}
	outs := make([]out, len(spaces))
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
				outs[i].hits, err = query(ns)
			}
			outs[i].err = err
		}()
	}
	wg.Wait()
	var res Result
	for i, sp := range spaces {
		switch {
		case sp.Status != domain.SpaceActive:
			res.Skipped = append(res.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: sp.Status})
		case outs[i].err != nil:
			if f.Log != nil && ctx.Err() == nil {
				f.Log.Warn("space query failed; skipping the space", "space_id", sp.ID, "err", outs[i].err)
			}
			res.Skipped = append(res.Skipped, Skipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: "error"})
		default:
			for _, h := range outs[i].hits {
				res.Hits = append(res.Hits, Hit{SpaceID: sp.ID, SpaceName: sp.Name, Hit: h})
			}
		}
	}
	return res
}
