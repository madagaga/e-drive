package space

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"

	"e-drive/internal/domain"
	"e-drive/internal/inbox"
)

// The inbox ("To sort") is the live content of the receiving folder (see receiving.go): the loose files in it one by
// one and, when the setting asks for it, each subfolder as one unit that can be expanded. Nothing is recorded about an
// entry until the user decides: a row of inbox_items in the per-space database only says that an entry was accepted
// (moved out) or dismissed (left where it is). Files that a scan finds elsewhere, and the roots of the spaces, are not
// part of it. Moves made through e-drive are journaled (table move_events) and feed the suggestions, see package inbox.
// Nothing is ever written in a space by the inbox itself.

// maxSuffixTries bounds the " (n)" suffixes tried when a move meets a taken name.
const maxSuffixTries = 1000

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

// suggester computes suggestions for the entries of the inbox in one space, loading the folders once and the journal
// once per extension.
type suggester struct {
	ns domain.NodeStore
	// skip, when set, drops the folders it says yes to from the candidates (the receiving folder itself and what is
	// in it).
	skip    func(folderPath string) bool
	folders []domain.FolderRef
	loaded  bool
	events  map[string][]domain.MoveEvent
	// exact and folded find the folders (skipped ones included) by path, folded ignoring case.
	exact, folded map[string]domain.FolderRef
}

func (g *suggester) load(ctx context.Context) error {
	if g.loaded {
		return nil
	}
	all, err := g.ns.ListFolders(ctx)
	if err != nil {
		return err
	}
	g.exact, g.folded = make(map[string]domain.FolderRef, len(all)), make(map[string]domain.FolderRef, len(all))
	for _, f := range all {
		g.exact[f.Path], g.folded[foldName(f.Path)] = f, f
		if g.skip == nil || !g.skip(f.Path) {
			g.folders = append(g.folders, f)
		}
	}
	g.loaded, g.events = true, map[string][]domain.MoveEvent{}
	return nil
}

func (g *suggester) suggest(ctx context.Context, name, uuid string) (*inbox.Suggestion, error) {
	if err := g.load(ctx); err != nil {
		return nil, err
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

// InboxSuggestion is a proposed destination: a folder of some space.
type InboxSuggestion struct {
	inbox.Suggestion
	SpaceID   string
	SpaceName string
	// NewFolder is true when the folder does not exist yet (a sorting rule names it): accepting creates it.
	NewFolder bool
}

// InboxItem is an entry of the receiving folder waiting to be sorted, with its suggestion (nil when none).
type InboxItem struct {
	SpaceID   string
	SpaceName string
	// ReadOnlyReason is why the space refuses changes ("" when writable): such an item can be listed but not sorted.
	ReadOnlyReason string
	Node           domain.Node
	Path           string // logical path in the space, without leading slash
	// Children is the number of entries of a folder (a unit); 0 for a file.
	Children int
	// Media is the media row of a picture or a video, nil for the rest.
	Media      *domain.MediaInfo
	Suggestion *InboxSuggestion
}

// InboxResult is the content of the receiving folder (or of one of its subfolders) that waits to be sorted.
type InboxResult struct {
	// Enabled is false when the user has not turned the receiving folder on: there is no inbox then.
	Enabled bool
	SpaceID string
	// Path is the receiving folder, Parent the listed subfolder relative to it ("" for the folder itself).
	Path              string
	Parent            string
	IncludeSubfolders bool
	// Problem is why nothing could be listed (ReceivingProblemOffline), "" when the folder was read.
	Problem string
	Items   []InboxItem // newest first
}

// suggestTarget is a space that can receive sorted files, with its suggester.
type suggestTarget struct {
	sp domain.Space
	g  *suggester
}

// suggestTargets opens the active, writable spaces for suggestions. The receiving folder is excluded from the
// candidates of its own space.
func (s *Service) suggestTargets(ctx context.Context, cfg ReceivingConfig) []suggestTarget {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil
	}
	var out []suggestTarget
	for _, sp := range spaces {
		sp = s.withMount(ctx, sp)
		if sp.Status != domain.SpaceActive || sp.IsReadOnly() {
			continue
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			s.cfg.Log.Warn("cannot open a space for suggestions", "space_id", sp.ID, "err", err)
			continue
		}
		g := &suggester{ns: ns}
		if sp.ID == cfg.SpaceID {
			g.skip = func(p string) bool { _, in := within(cfg.Path, p); return in }
		}
		out = append(out, suggestTarget{sp: sp, g: g})
	}
	// The space of the folder first: it wins a tie.
	sort.SliceStable(out, func(i, j int) bool { return out[i].sp.ID == cfg.SpaceID && out[j].sp.ID != cfg.SpaceID })
	return out
}

// bestSuggestion returns the best destination for an entry among all the targets.
func (s *Service) bestSuggestion(ctx context.Context, targets []suggestTarget, name, uuid string) (*InboxSuggestion, error) {
	var best *InboxSuggestion
	for _, t := range targets {
		sug, err := t.g.suggest(ctx, name, uuid)
		if err != nil {
			return nil, err
		}
		if sug != nil && (best == nil || sug.Score > best.Score) {
			best = &InboxSuggestion{Suggestion: *sug, SpaceID: t.sp.ID, SpaceName: t.sp.Name}
		}
	}
	return best, nil
}

// within reports whether logical path p is the folder base or inside it, and p relative to base.
func within(base, p string) (rel string, ok bool) {
	switch {
	case p == base:
		return "", true
	case base == "":
		return p, true
	case strings.HasPrefix(p, base+"/"):
		return p[len(base)+1:], true
	}
	return "", false
}

// pending lists the entries of a folder of the receiving folder that wait to be sorted: not decided, not hidden, and
// only files unless subfolders are included.
func (s *Service) pending(ctx context.Context, cfg ReceivingConfig, ns domain.NodeStore, nodes []domain.Node) ([]domain.Node, error) {
	decided, err := ns.InboxDecisions(ctx)
	if err != nil {
		return nil, err
	}
	var out []domain.Node
	for _, n := range nodes {
		if _, done := decided[n.UUID]; done || (n.Kind == domain.KindFolder && !cfg.IncludeSubfolders) {
			continue
		}
		out = append(out, n)
	}
	return out, nil
}

// Inbox lists what waits to be sorted in the receiving folder (parent "") or, when subfolders are included, in one of
// its subfolders (parent, relative to the folder), newest first, each entry with the destination suggested for it.
// Suggestions are computed here, at listing time, among the folders of every writable space. When the feature is off
// the result says so and is empty; when the space of the folder is not available the result says why.
func (s *Service) Inbox(ctx context.Context, parent string) (InboxResult, error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return InboxResult{}, err
	}
	res := InboxResult{Enabled: cfg.Enabled, SpaceID: cfg.SpaceID, Path: cfg.Path, IncludeSubfolders: cfg.IncludeSubfolders, Items: []InboxItem{}}
	if !cfg.Enabled {
		return res, nil
	}
	rel, err := NormalizePath(parent)
	if err != nil {
		return InboxResult{}, err
	}
	if rel != "" && (!cfg.IncludeSubfolders || reserved(rel)) {
		return InboxResult{}, fmt.Errorf("subfolder %q is not part of the inbox: %w", rel, domain.ErrInvalid)
	}
	res.Parent = rel
	if res.Items, res.Problem, err = s.waiting(ctx, cfg, rel); err != nil {
		return InboxResult{}, err
	}
	so, err := s.newSorter(ctx, cfg)
	if err != nil {
		return InboxResult{}, err
	}
	for i := range res.Items {
		it := &res.Items[i]
		if it.Suggestion, err = so.suggest(ctx, it.Node, it.Media); err != nil {
			return InboxResult{}, err
		}
	}
	sort.SliceStable(res.Items, func(i, j int) bool {
		a, b := res.Items[i].Node, res.Items[j].Node
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.After(b.CreatedAt)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return res, nil
}

// waiting lists the entries of the receiving folder (or of its subfolder rel) that wait to be sorted, without their
// suggestions. problem says why nothing could be listed.
func (s *Service) waiting(ctx context.Context, cfg ReceivingConfig, rel string) (items []InboxItem, problem string, err error) {
	items = []InboxItem{}
	if !cfg.Enabled {
		return items, "", nil
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, cfg.SpaceID)
	if err != nil || sp.Status != domain.SpaceActive {
		return items, ReceivingProblemOffline, nil
	}
	sp = s.withMount(ctx, sp)
	lst, err := s.Browse(ctx, cfg.SpaceID, path.Join(cfg.Path, rel))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) && rel == "" {
			return items, "", nil // the folder was deleted: nothing waits (an upload creates it again)
		}
		if errors.Is(err, domain.ErrOffline) || errors.Is(err, domain.ErrSuspended) {
			return items, ReceivingProblemOffline, nil
		}
		return nil, "", err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return nil, "", err
	}
	nodes, err := s.pending(ctx, cfg, ns, lst.Nodes)
	if err != nil {
		return nil, "", err
	}
	for _, n := range nodes {
		it := InboxItem{
			SpaceID: sp.ID, SpaceName: sp.Name, ReadOnlyReason: sp.ReadOnlyReason(), Node: n, Path: path.Join(cfg.Path, rel, n.Name),
		}
		if n.Kind == domain.KindFolder {
			kids, err := ns.ListChildren(ctx, n.ID)
			if err != nil {
				return nil, "", err
			}
			it.Children = len(kids)
		}
		if m, ok := lst.Media[n.UUID]; ok {
			it.Media = &m
		}
		items = append(items, it)
	}
	return items, "", nil
}

// InboxCount returns the number of entries waiting at the first level of the receiving folder (0 when the feature
// is off or the space cannot be read). No suggestion is computed.
func (s *Service) InboxCount(ctx context.Context) (int, error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil || !cfg.Enabled {
		return 0, err
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, cfg.SpaceID)
	if err != nil || sp.Status != domain.SpaceActive {
		return 0, nil
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return 0, nil
	}
	root, err := folderNode(ctx, ns, cfg.Path)
	if err != nil {
		return 0, nil // the folder does not exist (yet)
	}
	kids, err := ns.ListChildren(ctx, root.ID)
	if err != nil {
		s.cfg.Log.Warn("cannot count the inbox", "space_id", sp.ID, "err", err)
		return 0, nil
	}
	nodes, err := s.pending(ctx, cfg, ns, kids)
	return len(nodes), err
}

// folderNode returns the index node of the folder at logical path p.
func folderNode(ctx context.Context, ns domain.NodeStore, p string) (domain.Node, error) {
	cur, err := ns.Root(ctx)
	if err != nil || p == "" {
		return cur, err
	}
	for _, seg := range strings.Split(p, "/") {
		if cur, err = ns.GetChild(ctx, cur.ID, seg); err != nil {
			return domain.Node{}, err
		}
		if cur.MissingSince != nil {
			return domain.Node{}, fmt.Errorf("folder %q: %w", p, domain.ErrNotFound)
		}
		if cur.Kind != domain.KindFolder {
			return domain.Node{}, fmt.Errorf("%q is not a folder: %w", p, domain.ErrInvalid)
		}
	}
	return cur, nil
}

// inboxEntry resolves a node of the receiving folder (anywhere in it) for a decision. domain.ErrNotFound when the
// node is not in the folder: only the entries of the inbox can be decided about.
func (s *Service) inboxEntry(ctx context.Context, id, nodeUUID string) (ReceivingConfig, domain.NodeStore, domain.Node, string, error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return cfg, nil, domain.Node{}, "", err
	}
	if !cfg.Enabled {
		return cfg, nil, domain.Node{}, "", domain.ErrReceivingDisabled
	}
	if id != cfg.SpaceID {
		return cfg, nil, domain.Node{}, "", fmt.Errorf("the item is not in the receiving folder: %w", domain.ErrNotFound)
	}
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return cfg, nil, domain.Node{}, "", err
	}
	node, p, err := ns.NodeByUUID(ctx, nodeUUID)
	if err != nil {
		return cfg, nil, node, "", err
	}
	if rel, in := within(cfg.Path, p); !in || rel == "" {
		return cfg, nil, node, p, fmt.Errorf("%q is not in the receiving folder: %w", p, domain.ErrNotFound)
	}
	return cfg, ns, node, p, nil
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

// InboxDestination says where an accepted entry goes. A nil Path means the suggested destination (domain.ErrInvalid
// when there is none); SpaceID "" means the space of the receiving folder.
type InboxDestination struct {
	SpaceID string
	Path    *string
}

// AcceptResult is the outcome of AcceptInbox: the move that was made inside the space, or the job that moves the
// entry to another space in the background.
type AcceptResult struct {
	Move *MoveResult
	Job  *domain.MoveJob
}

// AcceptInbox moves an entry of the receiving folder to its destination. Inside the space the move goes through
// Move (scan lock, never overwrites: a taken name gets a suffix), is journaled with the origin "inbox", and the entry
// is recorded as accepted with the folder it came from, so that UndoInbox can move it back. To another space it is a
// move job (see crossmove.go), which keeps the identity of the node; that cannot be undone.
func (s *Service) AcceptInbox(ctx context.Context, id, nodeUUID string, dest InboxDestination) (AcceptResult, error) {
	e, err := s.undecided(ctx, id, nodeUUID)
	if err != nil {
		return AcceptResult{}, err
	}
	if dest.Path != nil {
		destPath, err := NormalizePath(*dest.Path)
		if err != nil {
			return AcceptResult{}, err
		}
		destSpace := dest.SpaceID
		if destSpace == "" {
			destSpace = id
		}
		return s.acceptTo(ctx, e, destSpace, destPath, "", "")
	}
	so, err := s.newSorter(ctx, e.cfg)
	if err != nil {
		return AcceptResult{}, err
	}
	sug, err := so.suggest(ctx, e.node, mediaOf(ctx, e.ns, e.node))
	if err != nil {
		return AcceptResult{}, err
	}
	if sug == nil {
		return AcceptResult{}, fmt.Errorf("no destination given and no suggestion for %q: %w", e.node.Name, domain.ErrInvalid)
	}
	return s.acceptSuggestion(ctx, e, sug)
}

// waitingEntry is an entry of the receiving folder about which nothing was decided yet.
type waitingEntry struct {
	cfg  ReceivingConfig
	ns   domain.NodeStore
	node domain.Node
	path string
}

// undecided resolves an entry to accept: domain.ErrConflict when it was already accepted or dismissed.
func (s *Service) undecided(ctx context.Context, id, nodeUUID string) (waitingEntry, error) {
	cfg, ns, node, p, err := s.inboxEntry(ctx, id, nodeUUID)
	if err != nil {
		return waitingEntry{}, err
	}
	if it, err := ns.GetInboxItem(ctx, nodeUUID); err == nil && it.Status != domain.InboxPending {
		return waitingEntry{}, fmt.Errorf("inbox item is already %s: %w", it.Status, domain.ErrConflict)
	} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return waitingEntry{}, err
	}
	return waitingEntry{cfg: cfg, ns: ns, node: node, path: p}, nil
}

// acceptSuggestion accepts an entry to the folder suggested for it, creating the folder a rule names.
func (s *Service) acceptSuggestion(ctx context.Context, e waitingEntry, sug *InboxSuggestion) (AcceptResult, error) {
	if sug.NewFolder {
		if err := s.ensureFolder(ctx, sug.SpaceID, sug.Path); err != nil {
			return AcceptResult{}, err
		}
	}
	return s.acceptTo(ctx, e, sug.SpaceID, sug.Path, sug.Reason, sug.ParentUUID)
}

func (s *Service) acceptTo(ctx context.Context, e waitingEntry, destSpace, destPath, reason, parentUUID string) (AcceptResult, error) {
	cfg, ns, node, p := e.cfg, e.ns, e.node, e.path
	id, nodeUUID := cfg.SpaceID, node.UUID
	if _, in := within(cfg.Path, destPath); destSpace == id && in {
		return AcceptResult{}, fmt.Errorf("the destination is inside the receiving folder: %w", domain.ErrInvalid)
	}
	if destSpace != id {
		job, err := s.StartMove(ctx, id, CrossMoveRequest{Paths: []string{p}, DestSpaceID: destSpace, DestPath: destPath, Origin: domain.MoveOriginInbox})
		if err != nil {
			return AcceptResult{}, err
		}
		return AcceptResult{Job: &job}, nil
	}
	if parentUUID == "" && destPath != "" {
		folder, err := folderNode(ctx, ns, destPath)
		if err != nil {
			return AcceptResult{}, fmt.Errorf("destination folder %q: %w", destPath, err)
		}
		parentUUID = folder.UUID
	}
	var from string
	if node.ParentID != nil {
		if ps, err := ns.GetNodes(ctx, []int64{*node.ParentID}); err == nil && len(ps) == 1 {
			from = ps[0].UUID
		}
	}
	res, err := s.moveFree(ctx, id, MoveRequest{Path: p, ParentPath: &destPath, Origin: domain.MoveOriginInbox})
	if err != nil {
		return AcceptResult{}, err
	}
	now := s.cfg.Now().UTC()
	it := domain.InboxItem{NodeUUID: nodeUUID, Status: domain.InboxAccepted, FromParent: from, SuggestedParent: parentUUID, Reason: reason, DecidedAt: &now}
	if err := ns.AddInboxItem(ctx, nodeUUID, domain.InboxSourceUpload, now); err == nil {
		err = ns.UpdateInboxItem(ctx, it)
	} else {
		s.cfg.Log.Warn("cannot record the acceptance of an inbox item", "space_id", id, "node", nodeUUID, "err", err)
	}
	return AcceptResult{Move: &res}, nil
}

// DismissInbox marks an entry as dismissed: it stays where it is and leaves the inbox. Dismissing a dismissed
// entry is a no-op.
func (s *Service) DismissInbox(ctx context.Context, id, nodeUUID string) error {
	_, ns, _, _, err := s.inboxEntry(ctx, id, nodeUUID)
	if err != nil {
		return err
	}
	it, err := ns.GetInboxItem(ctx, nodeUUID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	switch it.Status {
	case domain.InboxDismissed:
		return nil
	case domain.InboxAccepted:
		return fmt.Errorf("inbox item is already accepted: %w", domain.ErrConflict)
	}
	now := s.cfg.Now().UTC()
	if err := ns.AddInboxItem(ctx, nodeUUID, domain.InboxSourceUpload, now); err != nil {
		return err
	}
	return ns.UpdateInboxItem(ctx, domain.InboxItem{NodeUUID: nodeUUID, Status: domain.InboxDismissed, DecidedAt: &now})
}

// TrashInbox moves an entry of the receiving folder to the trash, from where it can be restored. It is Trash for the
// entries of the inbox only: what a paired phone may delete.
func (s *Service) TrashInbox(ctx context.Context, id, nodeUUID string) (domain.TrashItem, error) {
	e, err := s.undecided(ctx, id, nodeUUID)
	if err != nil {
		return domain.TrashItem{}, err
	}
	return s.Trash(ctx, id, e.path)
}

// UndoInbox reverts a decision: an accepted file is moved back to the folder it came from (a taken name gets a
// suffix) and a dismissed one returns to the inbox; both become pending again. domain.ErrConflict for a pending
// entry. An entry accepted to another space cannot be undone (it is no longer in this space).
func (s *Service) UndoInbox(ctx context.Context, id, nodeUUID string) (MoveResult, error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return MoveResult{}, err
	}
	if !cfg.Enabled {
		return MoveResult{}, domain.ErrReceivingDisabled
	}
	if id != cfg.SpaceID {
		return MoveResult{}, fmt.Errorf("the item is not in the receiving folder: %w", domain.ErrNotFound)
	}
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return MoveResult{}, err
	}
	it, err := ns.GetInboxItem(ctx, nodeUUID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return MoveResult{}, fmt.Errorf("inbox item is still pending, nothing to undo: %w", domain.ErrConflict)
		}
		return MoveResult{}, err
	}
	node, p, err := ns.NodeByUUID(ctx, nodeUUID)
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
		dest := ""
		if it.FromParent != root.UUID {
			if _, dest, err = ns.NodeByUUID(ctx, it.FromParent); err != nil {
				return MoveResult{}, fmt.Errorf("the folder the file came from no longer exists: %w", domain.ErrNotFound)
			}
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
