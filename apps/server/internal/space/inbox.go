package space

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/inbox"
	"e-drive/internal/scan"
)

// The inbox ("À ranger") lists the files that landed in the root of a space and
// have not been sorted yet: uploads whose target is the root, and files a scan
// finds there (except during the first full scan of a space). It lives in the
// per-space database (table inbox_items) and never writes anything in the space.
// Moves made through e-drive are journaled (table move_events) and feed the
// suggestions, see package inbox.

// maxSuffixTries bounds the " (n)" suffixes tried when a move meets a taken name.
const maxSuffixTries = 1000

// rootSnapshot is the state of the root of a space before a scan.
type rootSnapshot struct {
	ids   map[int64]struct{}
	start time.Time
}

// snapshotRoot remembers the visible children of the root (nil on failure: the
// scan then simply feeds nothing to the inbox).
func (s *Service) snapshotRoot(ctx context.Context, ns domain.NodeStore) *rootSnapshot {
	root, err := ns.Root(ctx)
	if err != nil {
		return nil
	}
	kids, err := ns.ListChildren(ctx, root.ID)
	if err != nil {
		return nil
	}
	snap := &rootSnapshot{ids: make(map[int64]struct{}, len(kids)), start: time.Now()}
	for _, k := range kids {
		snap.ids[k.ID] = struct{}{}
	}
	return snap
}

// inboxScanFound adds to the inbox the files a scan created directly in the
// root. A node that existed before (revived, or moved in from elsewhere) keeps
// its older creation time and is not new.
func (s *Service) inboxScanFound(ctx context.Context, spaceID string, ns domain.NodeStore, snap *rootSnapshot) {
	root, err := ns.Root(ctx)
	if err == nil {
		var kids []domain.Node
		if kids, err = ns.ListChildren(ctx, root.ID); err == nil {
			for _, k := range kids {
				if _, known := snap.ids[k.ID]; known || k.Kind != domain.KindFile || k.CreatedAt.Before(snap.start) {
					continue
				}
				if err = ns.AddInboxItem(ctx, k.UUID, domain.InboxSourceScan, s.cfg.Now().UTC()); err != nil {
					break
				}
			}
		}
	}
	if err != nil {
		s.cfg.Log.Warn("cannot feed the inbox from a scan", "space_id", spaceID, "err", err)
	}
}

// journalMove records a move of a file to another folder in the move journal.
// Best effort: the move itself is done.
func (s *Service) journalMove(ctx context.Context, ns domain.NodeStore, src, dst domain.Node, origin, batchID string) {
	if origin != domain.MoveOriginInbox && origin != domain.MoveOriginAlbum {
		origin = domain.MoveOriginManual
	}
	err := errors.New("moved node has no parent")
	if src.ParentID != nil && dst.ParentID != nil {
		var parents []domain.Node
		if parents, err = ns.GetNodes(ctx, []int64{*src.ParentID, *dst.ParentID}); err == nil {
			uuids := make(map[int64]string, 2)
			for _, p := range parents {
				uuids[p.ID] = p.UUID
			}
			from, to := uuids[*src.ParentID], uuids[*dst.ParentID]
			if from == "" || to == "" {
				err = errors.New("parent folder not found")
			} else {
				err = ns.AddMoveEvent(ctx, domain.MoveEvent{
					NodeUUID: dst.UUID, FromParent: from, ToParent: to, Name: dst.Name, Ext: inbox.Ext(dst.Name),
					Origin: origin, CreatedAt: s.cfg.Now().UTC(), BatchID: batchID, FromName: src.Name,
				})
			}
		}
	}
	if err != nil {
		s.cfg.Log.Warn("cannot journal a move", "node", dst.UUID, "err", err)
	}
}

// suggester computes suggestions for the files of one space, loading the
// folders once and the journal once per extension.
type suggester struct {
	ns      domain.NodeStore
	folders []domain.FolderRef
	loaded  bool
	events  map[string][]domain.MoveEvent
}

func (g *suggester) suggest(ctx context.Context, name, uuid string) (*inbox.Suggestion, error) {
	if !g.loaded {
		var err error
		if g.folders, err = g.ns.ListFolders(ctx); err != nil {
			return nil, err
		}
		g.loaded, g.events = true, map[string][]domain.MoveEvent{}
	}
	if len(g.folders) == 0 {
		return nil, nil
	}
	ext := inbox.Ext(name)
	evs, ok := g.events[ext]
	if !ok && ext != "" {
		var err error
		if evs, err = g.ns.ListMoveEventsByExt(ctx, ext); err != nil {
			return nil, err
		}
		g.events[ext] = evs
	}
	return inbox.Suggest(name, uuid, evs, g.folders), nil
}

// InboxItem is a pending inbox entry of a space with its suggestion (nil when none).
type InboxItem struct {
	SpaceID   string
	SpaceName string
	// ReadOnlyReason is why the space refuses changes ("" when writable): such an
	// item can be listed but not sorted.
	ReadOnlyReason string
	Entry          domain.InboxEntry
	Suggestion     *inbox.Suggestion
}

// InboxSkipped is a space whose inbox could not be read.
type InboxSkipped struct {
	SpaceID   string
	SpaceName string
	// Reason is the status of the space (offline, suspended) or "error".
	Reason string
}

// InboxResult is the inbox over all the spaces.
type InboxResult struct {
	Items   []InboxItem // newest first
	Skipped []InboxSkipped
}

// Inbox lists the files waiting to be sorted in every active space, newest
// first, each with the destination suggested for it. The other spaces are
// reported as skipped. Suggestions are computed here, at listing time.
func (s *Service) Inbox(ctx context.Context) (InboxResult, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return InboxResult{}, fmt.Errorf("list spaces: %w", err)
	}
	var res InboxResult
	for _, sp := range spaces {
		if err := ctx.Err(); err != nil {
			return InboxResult{}, err
		}
		if sp.Status != domain.SpaceActive {
			res.Skipped = append(res.Skipped, InboxSkipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: sp.Status})
			continue
		}
		items, err := s.spaceInbox(ctx, s.withMount(ctx, sp))
		if err != nil {
			s.cfg.Log.Warn("cannot read the inbox of a space; skipping it", "space_id", sp.ID, "err", err)
			res.Skipped = append(res.Skipped, InboxSkipped{SpaceID: sp.ID, SpaceName: sp.Name, Reason: "error"})
			continue
		}
		res.Items = append(res.Items, items...)
	}
	sort.SliceStable(res.Items, func(i, j int) bool {
		a, b := res.Items[i].Entry, res.Items[j].Entry
		if !a.Item.AddedAt.Equal(b.Item.AddedAt) {
			return a.Item.AddedAt.After(b.Item.AddedAt)
		}
		return strings.ToLower(a.Node.Name) < strings.ToLower(b.Node.Name)
	})
	return res, nil
}

func (s *Service) spaceInbox(ctx context.Context, sp domain.Space) ([]InboxItem, error) {
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return nil, err
	}
	entries, err := ns.ListPendingInbox(ctx)
	if err != nil {
		return nil, err
	}
	g := &suggester{ns: ns}
	out := make([]InboxItem, 0, len(entries))
	for _, e := range entries {
		sug, err := g.suggest(ctx, e.Node.Name, e.Node.UUID)
		if err != nil {
			return nil, err
		}
		out = append(out, InboxItem{SpaceID: sp.ID, SpaceName: sp.Name, ReadOnlyReason: sp.ReadOnlyReason(), Entry: e, Suggestion: sug})
	}
	return out, nil
}

// InboxCount returns the number of files waiting to be sorted in the active
// spaces (a space that cannot be read counts for nothing).
func (s *Service) InboxCount(ctx context.Context) (int, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return 0, fmt.Errorf("list spaces: %w", err)
	}
	total := 0
	for _, sp := range spaces {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if sp.Status != domain.SpaceActive {
			continue
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err == nil {
			var n int
			if n, err = ns.CountPendingInbox(ctx); err == nil {
				total += n
				continue
			}
		}
		s.cfg.Log.Warn("cannot count the inbox of a space; ignoring it", "space_id", sp.ID, "err", err)
	}
	return total, nil
}

// inboxFile resolves a pending-or-decided item and its node, which must still
// be a file of the root.
func (s *Service) inboxFile(ctx context.Context, ns domain.NodeStore, nodeUUID string) (domain.InboxItem, domain.Node, string, error) {
	it, err := ns.GetInboxItem(ctx, nodeUUID)
	if err != nil {
		return it, domain.Node{}, "", err
	}
	node, p, err := ns.NodeByUUID(ctx, nodeUUID)
	if err != nil {
		return it, node, "", err
	}
	if node.Kind != domain.KindFile {
		return it, node, "", fmt.Errorf("%q is not a file: %w", p, domain.ErrInvalid)
	}
	return it, node, p, nil
}

// MoveFree moves the file at req.Path like Move, but a taken name gets a " (n)" suffix instead of failing
// (see moveFree).
func (s *Service) MoveFree(ctx context.Context, id string, req MoveRequest) (MoveResult, error) {
	return s.moveFree(ctx, id, req)
}

// MoveBack is MoveFree for the undo of a journaled move: nothing is recorded.
func (s *Service) MoveBack(ctx context.Context, id, path, destFolder string, name *string) (MoveResult, error) {
	return s.moveFree(ctx, id, MoveRequest{Path: path, Name: name, ParentPath: &destFolder, noJournal: true})
}

// moveFree moves the file at req.Path like Move, but a taken name (or a name
// that differs from an existing one by case only) gets a " (n)" suffix instead of
// failing: nothing is ever overwritten.
func (s *Service) moveFree(ctx context.Context, id string, req MoveRequest) (MoveResult, error) {
	_, name := splitPath(req.Path)
	if req.Name != nil {
		name = *req.Name
	}
	for i := 0; i <= maxSuffixTries; i++ {
		r := req
		if i > 0 {
			n := suffixed(name, i)
			r.Name = &n
		}
		res, err := s.Move(ctx, id, r)
		if err == nil || !(errors.Is(err, errNameTaken) || errors.Is(err, domain.ErrCaseCollision)) {
			return res, err
		}
	}
	return MoveResult{}, fmt.Errorf("no free name for %q: %w", name, domain.ErrConflict)
}

// AcceptInbox moves a pending file to destPath (a folder of the space) or, when
// destPath is nil or empty, to the suggested folder (domain.ErrInvalid if there
// is none). The move goes through Move (scan lock, never overwrites: a taken
// name gets a suffix), is journaled with the origin "inbox", and the item becomes
// accepted with the folder it came from, so that UndoInbox can move it back.
func (s *Service) AcceptInbox(ctx context.Context, id, nodeUUID string, destPath *string) (MoveResult, error) {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return MoveResult{}, err
	}
	it, node, p, err := s.inboxFile(ctx, ns, nodeUUID)
	if err != nil {
		return MoveResult{}, err
	}
	if it.Status != domain.InboxPending {
		return MoveResult{}, fmt.Errorf("inbox item is already %s: %w", it.Status, domain.ErrConflict)
	}
	if p != node.Name { // not directly in the root any more
		return MoveResult{}, fmt.Errorf("%q is no longer in the root of the space: %w", p, domain.ErrNotFound)
	}
	root, err := ns.Root(ctx)
	if err != nil {
		return MoveResult{}, err
	}
	var dest, parentUUID, reason string
	if destPath != nil && strings.Trim(*destPath, "/") != "" {
		if dest, err = NormalizePath(*destPath); err != nil {
			return MoveResult{}, err
		}
		folder, err := scan.Lookup(ctx, ns, dest)
		if err != nil {
			return MoveResult{}, fmt.Errorf("destination folder %q: %w", dest, err)
		}
		if !folder.IsFolder() {
			return MoveResult{}, fmt.Errorf("destination %q is not a folder: %w", dest, domain.ErrInvalid)
		}
		parentUUID = folder.UUID
	} else {
		sug, err := (&suggester{ns: ns}).suggest(ctx, node.Name, node.UUID)
		if err != nil {
			return MoveResult{}, err
		}
		if sug == nil {
			return MoveResult{}, fmt.Errorf("no destination given and no suggestion for %q: %w", node.Name, domain.ErrInvalid)
		}
		dest, parentUUID, reason = sug.Path, sug.ParentUUID, sug.Reason
	}
	res, err := s.moveFree(ctx, id, MoveRequest{Path: p, ParentPath: &dest, Origin: domain.MoveOriginInbox})
	if err != nil {
		return MoveResult{}, err
	}
	now := s.cfg.Now().UTC()
	it.Status, it.FromParent, it.SuggestedParent, it.Reason, it.DecidedAt = domain.InboxAccepted, root.UUID, parentUUID, reason, &now
	if err := ns.UpdateInboxItem(ctx, it); err != nil {
		// The file is moved; only the undo is lost.
		s.cfg.Log.Warn("cannot record the acceptance of an inbox item", "space_id", id, "node", nodeUUID, "err", err)
	}
	return res, nil
}

// DismissInbox marks a pending item as dismissed: the file stays where it is
// and leaves the inbox. Dismissing a dismissed item is a no-op.
func (s *Service) DismissInbox(ctx context.Context, id, nodeUUID string) error {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return err
	}
	it, err := ns.GetInboxItem(ctx, nodeUUID)
	if err != nil {
		return err
	}
	switch it.Status {
	case domain.InboxDismissed:
		return nil
	case domain.InboxAccepted:
		return fmt.Errorf("inbox item is already accepted: %w", domain.ErrConflict)
	}
	now := s.cfg.Now().UTC()
	it.Status, it.DecidedAt = domain.InboxDismissed, &now
	return ns.UpdateInboxItem(ctx, it)
}

// UndoInbox reverts a decision: an accepted file is moved back to the folder it
// came from (a taken name gets a suffix) and a dismissed one returns to the
// inbox; both become pending again. domain.ErrConflict for a pending item.
func (s *Service) UndoInbox(ctx context.Context, id, nodeUUID string) (MoveResult, error) {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return MoveResult{}, err
	}
	it, node, p, err := s.inboxFile(ctx, ns, nodeUUID)
	if err != nil {
		return MoveResult{}, err
	}
	res := MoveResult{Node: node, Path: p}
	switch it.Status {
	case domain.InboxDismissed:
	case domain.InboxAccepted:
		root, err := ns.Root(ctx)
		if err != nil {
			return MoveResult{}, err
		}
		dest, ok := "", it.FromParent == root.UUID
		if !ok {
			folders, err := ns.ListFolders(ctx)
			if err != nil {
				return MoveResult{}, err
			}
			for _, f := range folders {
				if f.UUID == it.FromParent {
					dest, ok = f.Path, true
					break
				}
			}
		}
		if !ok {
			return MoveResult{}, fmt.Errorf("the folder the file came from no longer exists: %w", domain.ErrNotFound)
		}
		if res, err = s.moveFree(ctx, id, MoveRequest{Path: p, ParentPath: &dest, noJournal: true}); err != nil {
			return MoveResult{}, err
		}
		// The undone acceptance must not teach the suggestions.
		if err := ns.DeleteLastMoveEvent(ctx, nodeUUID, domain.MoveOriginInbox); err != nil {
			s.cfg.Log.Warn("cannot drop the journal entry of an undone move", "space_id", id, "node", nodeUUID, "err", err)
		}
	default:
		return MoveResult{}, fmt.Errorf("inbox item is still pending, nothing to undo: %w", domain.ErrConflict)
	}
	it.Status, it.DecidedAt, it.FromParent, it.SuggestedParent, it.Reason = domain.InboxPending, nil, "", "", ""
	if err := ns.UpdateInboxItem(ctx, it); err != nil {
		return MoveResult{}, err
	}
	return res, nil
}
