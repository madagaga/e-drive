package dedup

import (
	"context"
	"errors"
	"fmt"

	"e-drive/internal/domain"
)

// Trashed is a file that was moved to the trash by a decision.
type Trashed struct {
	SpaceID   string
	SpaceName string
	TrashID   string
	Path      string // logical path it had, without leading slash
	Size      int64
}

// Failure is a file that was not trashed, and why.
type Failure struct {
	SpaceID string
	NodeID  string
	Path    string
	Err     error
}

// KeepResult is the outcome of Keep.
type KeepResult struct {
	Trashed []Trashed
	Failed  []Failure
	// FreedBytes is the size of the trashed files: the space is actually freed when the trash is emptied.
	FreedBytes int64
}

type resolved struct {
	m    Member
	rt   *spaceRT
	node domain.Node
	path string
}

func errChanged(path string) error {
	return fmt.Errorf("%q changed since it was analysed; nothing was removed: %w", path, domain.ErrConflict)
}

// verify checks, just before a decision is applied, that the file still is what the group says: for an exact group
// its full content hash (re-read from the disk) equals the one of the group; for a similar group its size and
// perceptual hash are still those of the analysis.
func (s *Service) verify(ctx context.Context, g *Group, r resolved) error {
	if r.node.Size != r.m.Size {
		return errChanged(r.path)
	}
	if g.Kind == domain.DupSimilar {
		info, err := r.rt.ns.GetMedia(ctx, r.m.UUID)
		if err != nil || info.PHash == nil || *info.PHash != r.m.PHash || info.FileSize != r.node.Size {
			return errChanged(r.path)
		}
		return nil
	}
	if r.rt.drv == nil {
		return fmt.Errorf("storage of space %q is not available: %w", r.rt.sp.ID, domain.ErrOffline)
	}
	s.verifyMu.Lock()
	defer s.verifyMu.Unlock()
	h, err := ContentHash(ctx, r.rt.drv, r.path, r.node.Size)
	switch {
	case errors.Is(err, ErrChanged):
		return errChanged(r.path)
	case err != nil:
		return fmt.Errorf("verify %q: %w", r.path, err)
	case h != g.Hash:
		return errChanged(r.path)
	}
	return nil
}

func (s *Service) resolve(ctx context.Context, o *opener, ms []Member) []resolved {
	var out []resolved
	for _, m := range ms {
		rt, err := o.get(ctx, m.Space)
		if err != nil {
			continue
		}
		n, p, err := rt.ns.NodeByUUID(ctx, m.UUID)
		if err != nil {
			continue
		}
		out = append(out, resolved{m: m, rt: rt, node: n, path: p})
	}
	return out
}

// Keep keeps the given members of a group and moves all the others to the trash. It never removes a file that was
// not verified (see verify) and never removes the last copy: at least one kept member must still be there and
// verified, otherwise nothing is touched. Files in read-only, offline or suspended spaces are refused by the trash
// itself and reported as failures. It returns an error only when nothing could be trashed.
func (s *Service) Keep(ctx context.Context, groupID string, keep []domain.NodeRef) (KeepResult, error) {
	g, ok := s.snapshot().byID[groupID]
	if !ok {
		return KeepResult{}, fmt.Errorf("group %q: %w", groupID, domain.ErrNotFound)
	}
	return s.keep(ctx, newOpener(s), g, keep)
}

func (s *Service) keep(ctx context.Context, o *opener, g *Group, keep []domain.NodeRef) (KeepResult, error) {
	var res KeepResult
	if len(keep) == 0 {
		return res, fmt.Errorf("at least one file must be kept: %w", domain.ErrInvalid)
	}
	keepSet := map[domain.NodeRef]bool{}
	for _, k := range keep {
		keepSet[k] = true
	}
	var keepers, doomed []Member
	for _, m := range g.Members {
		if keepSet[m.Ref()] {
			keepers = append(keepers, m)
			delete(keepSet, m.Ref())
		} else {
			doomed = append(doomed, m)
		}
	}
	if len(keepSet) > 0 {
		return res, fmt.Errorf("a file to keep is not in the group: %w", domain.ErrInvalid)
	}
	if len(doomed) == 0 {
		return res, fmt.Errorf("every file is kept, nothing to remove (use dismiss to stop the reminders): %w", domain.ErrInvalid)
	}
	// One kept file must still be there and be what it was: otherwise the "other copies" could be the last ones.
	verified := false
	var verr error
	for _, r := range s.resolve(ctx, o, keepers) {
		if verr = s.verify(ctx, g, r); verr == nil {
			verified = true
			break
		}
	}
	if !verified {
		if verr == nil {
			verr = fmt.Errorf("none of the files to keep is available any more: %w", domain.ErrConflict)
		}
		return res, verr
	}
	return s.trashDoomed(ctx, o, g, doomed)
}

// TrashAll moves every member of a group to the trash, keeping none: the explicit counterpart of Keep, which refuses
// to remove the last copy. Each copy is verified (still present and unchanged since the scan) before it is trashed.
func (s *Service) TrashAll(ctx context.Context, groupID string) (KeepResult, error) {
	g, ok := s.snapshot().byID[groupID]
	if !ok {
		return KeepResult{}, fmt.Errorf("group %q: %w", groupID, domain.ErrNotFound)
	}
	return s.trashDoomed(ctx, newOpener(s), g, g.Members)
}

func (s *Service) trashDoomed(ctx context.Context, o *opener, g *Group, doomed []Member) (KeepResult, error) {
	var res KeepResult
	var firstErr error
	gone := map[domain.NodeRef]bool{}
	for _, r := range s.resolve(ctx, o, doomed) {
		fail := func(err error) {
			res.Failed = append(res.Failed, Failure{SpaceID: r.m.Space, NodeID: r.m.UUID, Path: r.path, Err: err})
			if firstErr == nil {
				firstErr = err
			}
		}
		if err := s.verify(ctx, g, r); err != nil {
			fail(err)
			continue
		}
		it, err := s.cfg.Trash.Trash(ctx, r.m.Space, r.path)
		if err != nil {
			fail(err)
			continue
		}
		s.cfg.Log.Info("duplicate moved to the trash", "audit", true, "group", g.ID, "kind", g.Kind,
			"space_id", r.m.Space, "path", r.path, "trash_id", it.ID)
		res.Trashed = append(res.Trashed, Trashed{SpaceID: r.m.Space, SpaceName: r.rt.sp.Name, TrashID: it.ID, Path: r.path, Size: r.node.Size})
		res.FreedBytes += r.node.Size
		gone[r.m.Ref()] = true
	}
	if len(gone) > 0 {
		s.removeMembers(gone)
		s.Kick("")
	}
	if len(res.Trashed) == 0 && firstErr != nil {
		return res, firstErr
	}
	return res, nil
}

// Dismiss remembers the group as wanted ("keep all, don't remind me"): it is hidden until a file that was not in
// it joins it.
func (s *Service) Dismiss(ctx context.Context, groupID string) error {
	g, ok := s.snapshot().byID[groupID]
	if !ok {
		return fmt.Errorf("group %q: %w", groupID, domain.ErrNotFound)
	}
	if s.cfg.Reviews == nil {
		return fmt.Errorf("reviews are not available: %w", domain.ErrInvalid)
	}
	if err := s.cfg.Reviews.AddDuplicateReview(ctx, g.Kind, g.Refs(), s.cfg.Now()); err != nil {
		return err
	}
	s.removeMembers(nil, g.ID)
	return nil
}

// BatchRequest asks to apply the suggested choice to the exact groups that match the filters.
type BatchRequest struct {
	Type  string // as ListRequest.Type
	Space string
	// DryRun only counts what would be done.
	DryRun bool
	// Limit bounds the groups handled by one call (default 100, at most 500); Remaining tells whether to call again.
	Limit int
	// Unlimited lifts the Limit: every matching group is handled by the one call (a background job).
	Unlimited bool
	// OnTotal, when set, is told once the number of matching groups and their reclaimable bytes.
	OnTotal func(groups int, bytes int64)
	// OnGroup, when set, is called after each group with the files it trashed (possibly none), the reclaimable
	// bytes of the group (to advance a progress bar) and the number of files that failed.
	OnGroup func(trashed []Trashed, bytes int64, failed int)
}

// BatchResult is the outcome (or, for a dry run, the preview) of ApplySuggestions.
type BatchResult struct {
	Groups int   // groups handled (dry run: matching)
	Files  int   // files moved to the trash (dry run: that would be)
	Bytes  int64 // their size
	Failed int   // files that were refused or changed
	// Remaining is the number of matching groups left after this call.
	Remaining int
	Trashed   []Trashed
}

// ApplySuggestions keeps the suggested original of each exact group and trashes the other copies, each one verified
// like in Keep. The preview (DryRun) is computed from the groups alone.
func (s *Service) ApplySuggestions(ctx context.Context, req BatchRequest) (BatchResult, error) {
	var res BatchResult
	lr := ListRequest{Kind: domain.DupExact, Type: req.Type, Space: req.Space}
	var matching []*Group
	for _, g := range s.snapshot().exact {
		if s.matches(g, lr) {
			matching = append(matching, g)
		}
	}
	if req.DryRun {
		for _, g := range matching {
			res.Groups++
			res.Files += len(g.Members) - 1
			res.Bytes += g.Reclaimable
		}
		return res, nil
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, 500)
	if req.Unlimited {
		limit = len(matching)
	}
	if req.OnTotal != nil {
		var bytes int64
		for _, g := range matching[:min(limit, len(matching))] {
			bytes += g.Reclaimable
		}
		req.OnTotal(min(limit, len(matching)), bytes)
	}
	o := newOpener(s)
	for i, g := range matching {
		if i >= limit {
			res.Remaining = len(matching) - i
			break
		}
		if err := ctx.Err(); err != nil {
			return res, err
		}
		v, ok, err := s.view(ctx, o, g)
		if err != nil {
			return res, err
		}
		if !ok {
			if req.OnGroup != nil {
				req.OnGroup(nil, g.Reclaimable, 0)
			}
			continue
		}
		res.Groups++
		r, err := s.keep(ctx, o, g, []domain.NodeRef{v.Members[v.SuggestedIndex].Ref()})
		res.Trashed = append(res.Trashed, r.Trashed...)
		res.Files += len(r.Trashed)
		res.Bytes += r.FreedBytes
		res.Failed += len(r.Failed)
		failed := len(r.Failed)
		if err != nil && len(r.Trashed) == 0 && len(r.Failed) == 0 {
			res.Failed++ // the suggested original itself could not be verified
			failed++
		}
		if req.OnGroup != nil {
			req.OnGroup(r.Trashed, g.Reclaimable, failed)
		}
	}
	return res, nil
}
