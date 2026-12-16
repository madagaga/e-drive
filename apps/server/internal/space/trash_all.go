package space

import (
	"context"
	"encoding/base64"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"e-drive/internal/domain"
)

// The unified trash: the trash of every space seen as one list, most recently trashed first. Every space keeps its
// own trash (per-space database); a page is a bounded merge of one keyset page per space, so memory stays
// O(spaces x page size) whatever the number of trashed items.

const (
	// DefaultTrashPage and MaxTrashPage bound the page size of ListAllTrash.
	DefaultTrashPage = 200
	MaxTrashPage     = 1000
	// MaxTrashBatch is the maximum number of items of a bulk restore or purge.
	MaxTrashBatch = 5000
)

// TrashEntry is a trash item with the space it belongs to.
type TrashEntry struct {
	SpaceID   string
	SpaceName string
	Item      domain.TrashItem
}

// SkippedSpace is a space whose trash could not be read (not active, or its database failed).
type SkippedSpace struct {
	SpaceID   string
	SpaceName string
	// Reason is the status of the space (offline, suspended) or "error".
	Reason string
}

// TrashPage is one page of the unified trash.
type TrashPage struct {
	Items []TrashEntry
	// Next is the cursor of the following page, empty on the last one.
	Next    string
	Skipped []SkippedSpace
}

// TrashRef designates one trash item.
type TrashRef struct {
	SpaceID string
	TrashID string
}

// TrashFailure is an item a bulk operation could not process.
type TrashFailure struct {
	TrashRef
	Err error
}

// EmptyAllResult is the outcome of EmptyAllTrash.
type EmptyAllResult struct {
	Purged  int
	Skipped []SkippedSpace
	Failed  []TrashFailure // one per space whose emptying stopped on an error (TrashID empty)
}

func encodeTrashCursor(c domain.TrashCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.TrashedAt.UnixNano(), 10) + "." + c.ID))
}

func decodeTrashCursor(s string) (*domain.TrashCursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid trash cursor: %w", domain.ErrInvalid)
	}
	ts, id, ok := strings.Cut(string(raw), ".")
	n, perr := strconv.ParseInt(ts, 10, 64)
	if !ok || perr != nil || id == "" {
		return nil, fmt.Errorf("invalid trash cursor: %w", domain.ErrInvalid)
	}
	return &domain.TrashCursor{TrashedAt: time.Unix(0, n).UTC(), ID: id}, nil
}

// trashSpaces returns the spaces to read (all, or the one named), split into the active ones and the skipped ones.
func (s *Service) trashSpaces(ctx context.Context, spaceID string) (active []domain.Space, skipped []SkippedSpace, err error) {
	if spaceID != "" {
		sp, err := s.cfg.Spaces.GetSpace(ctx, spaceID)
		if err != nil {
			return nil, nil, err
		}
		all := []domain.Space{sp}
		return splitActive(all)
	}
	all, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list spaces: %w", err)
	}
	return splitActive(all)
}

func splitActive(all []domain.Space) (active []domain.Space, skipped []SkippedSpace, err error) {
	for _, sp := range all {
		if sp.Status != domain.SpaceActive {
			skipped = append(skipped, SkippedSpace{SpaceID: sp.ID, SpaceName: sp.Name, Reason: sp.Status})
			continue
		}
		active = append(active, sp)
	}
	return active, skipped, nil
}

// ListAllTrash returns one page of the trash of every active space (or of spaceID only), most recently trashed
// first. A non-empty text keeps only the items whose name contains every word of it. limit <= 0 means DefaultTrashPage; it is capped to MaxTrashPage. Spaces that are not active or whose
// database fails are reported in Skipped instead of failing the call.
func (s *Service) ListAllTrash(ctx context.Context, spaceID, cursor string, limit int, text string) (TrashPage, error) {
	after, err := decodeTrashCursor(cursor)
	if err != nil {
		return TrashPage{}, err
	}
	if limit <= 0 {
		limit = DefaultTrashPage
	}
	limit = min(limit, MaxTrashPage)
	active, skipped, err := s.trashSpaces(ctx, spaceID)
	if err != nil {
		return TrashPage{}, err
	}

	type out struct {
		items []domain.TrashItem
		err   error
	}
	outs := make([]out, len(active))
	var wg sync.WaitGroup
	for i, sp := range active {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ns, err := s.cfg.Nodes.For(ctx, sp)
			if err == nil {
				// One extra item tells whether another page follows.
				outs[i].items, err = ns.ListTrashPage(ctx, after, limit+1, text)
			}
			outs[i].err = err
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return TrashPage{}, err
	}

	var merged []TrashEntry
	for i, sp := range active {
		if outs[i].err != nil {
			s.cfg.Log.Warn("cannot read the trash of a space; skipping it", "space_id", sp.ID, "err", outs[i].err)
			skipped = append(skipped, SkippedSpace{SpaceID: sp.ID, SpaceName: sp.Name, Reason: "error"})
			continue
		}
		for _, it := range outs[i].items {
			merged = append(merged, TrashEntry{SpaceID: sp.ID, SpaceName: sp.Name, Item: it})
		}
	}
	sort.Slice(merged, func(a, b int) bool {
		x, y := merged[a].Item, merged[b].Item
		if !x.TrashedAt.Equal(y.TrashedAt) {
			return x.TrashedAt.After(y.TrashedAt)
		}
		return x.ID < y.ID
	})
	page := TrashPage{Skipped: skipped}
	if len(merged) > limit {
		merged = merged[:limit]
		last := merged[limit-1].Item
		page.Next = encodeTrashCursor(domain.TrashCursor{TrashedAt: last.TrashedAt, ID: last.ID})
	}
	page.Items = merged
	return page, nil
}

// checkBatch validates the size of a bulk request.
func checkBatch(refs []TrashRef) error {
	if len(refs) == 0 {
		return fmt.Errorf("no item given: %w", domain.ErrInvalid)
	}
	if len(refs) > MaxTrashBatch {
		return fmt.Errorf("at most %d items per request: %w", MaxTrashBatch, domain.ErrInvalid)
	}
	return nil
}

// RestoreTrashItems restores the items one after the other and returns the ones that failed; the others are
// restored (a failure never stops the batch).
func (s *Service) RestoreTrashItems(ctx context.Context, refs []TrashRef) ([]TrashFailure, error) {
	return s.eachTrashItem(ctx, refs, func(r TrashRef) error {
		_, err := s.Restore(ctx, r.SpaceID, r.TrashID)
		return err
	})
}

// PurgeTrashItems permanently deletes the items one after the other and returns the ones that failed.
func (s *Service) PurgeTrashItems(ctx context.Context, refs []TrashRef) ([]TrashFailure, error) {
	return s.eachTrashItem(ctx, refs, func(r TrashRef) error {
		return s.PurgeTrashItem(ctx, r.SpaceID, r.TrashID)
	})
}

func (s *Service) eachTrashItem(ctx context.Context, refs []TrashRef, f func(TrashRef) error) ([]TrashFailure, error) {
	if err := checkBatch(refs); err != nil {
		return nil, err
	}
	var failed []TrashFailure
	for _, r := range refs {
		if err := ctx.Err(); err != nil {
			return failed, err
		}
		if err := f(r); err != nil {
			failed = append(failed, TrashFailure{TrashRef: r, Err: err})
		}
	}
	return failed, nil
}

// EmptyAllTrash permanently deletes the whole trash of every active space, or of spaceID only. Spaces that are
// not active are reported as skipped, like in ListAllTrash.
func (s *Service) EmptyAllTrash(ctx context.Context, spaceID string) (EmptyAllResult, error) {
	return s.EmptyAllTrashProgress(ctx, spaceID, BulkProgress{})
}

// BulkProgress observes a long bulk operation of the trash; both callbacks are optional.
type BulkProgress struct {
	// Total is called, once per space, with the items and bytes about to be processed.
	Total func(items int, bytes int64)
	// Item is called after each item with its size.
	Item func(size int64)
}

// EmptyAllTrashProgress is EmptyAllTrash that reports its progress.
func (s *Service) EmptyAllTrashProgress(ctx context.Context, spaceID string, p BulkProgress) (EmptyAllResult, error) {
	active, skipped, err := s.trashSpaces(ctx, spaceID)
	if err != nil {
		return EmptyAllResult{}, err
	}
	res := EmptyAllResult{Skipped: skipped}
	for _, sp := range active {
		n, err := s.emptyTrash(ctx, sp.ID, p)
		res.Purged += n
		if err != nil {
			if cerr := ctx.Err(); cerr != nil {
				return res, cerr
			}
			res.Failed = append(res.Failed, TrashFailure{TrashRef: TrashRef{SpaceID: sp.ID}, Err: err})
		}
	}
	return res, nil
}
