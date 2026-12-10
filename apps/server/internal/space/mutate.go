package space

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
)

// beginMutation opens a space for a change (rename, move, trash, restore):
// it must be writable and its storage must still be the expected one (a
// changed filesystem id marks the space offline), then the per-space mutation
// lock is taken (see scanState; it waits a few seconds for a short holder). The
// caller must call release.
func (s *Service) beginMutation(ctx context.Context, id, op string) (sp domain.Space, drv storage.Driver, ns domain.NodeStore, release func(), err error) {
	return s.beginMutationMode(ctx, id, op, lockWait)
}

func (s *Service) beginMutationMode(ctx context.Context, id, op string, mode lockMode) (sp domain.Space, drv storage.Driver, ns domain.NodeStore, release func(), err error) {
	sp, drv, ns, err = s.openWritable(ctx, id)
	if err != nil {
		return sp, nil, nil, nil, err
	}
	if err := s.checkMount(ctx, sp, drv); err != nil {
		return sp, nil, nil, nil, err
	}
	release, waited, err := s.acquireOp(ctx, id, op, "", false, mode)
	if err != nil {
		return sp, nil, nil, nil, err
	}
	if waited { // the space may have changed while queued: check again under the lock
		if sp, drv, ns, err = s.openWritable(ctx, id); err == nil {
			err = s.checkMount(ctx, sp, drv)
		}
		if err != nil {
			release()
			return sp, nil, nil, nil, err
		}
	}
	return sp, drv, ns, release, nil
}

// checkMount is the cheap mount check done before a change: the root must be
// reachable and still on the filesystem the space was created on.
func (s *Service) checkMount(ctx context.Context, sp domain.Space, drv storage.Driver) error {
	if _, err := drv.Stat(ctx, ""); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.scanner.MarkOffline(ctx, sp, fmt.Sprintf("root of space %s is unreachable (%v)", sp.ID, err))
	}
	fsid, err := drv.FSID(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return s.scanner.MarkOffline(ctx, sp, fmt.Sprintf("filesystem of space %s is unreachable (%v)", sp.ID, err))
	}
	if sp.FsID != "" && fsid != "" && fsid != sp.FsID {
		return s.scanner.MarkOffline(ctx, sp, fmt.Sprintf("filesystem of space %s changed (%s, expected %s)", sp.ID, fsid, sp.FsID))
	}
	return nil
}

// reserved reports whether a logical path goes through the internal vault folder.
func reserved(p string) bool {
	for _, el := range strings.Split(p, "/") {
		if el == scan.VaultDir {
			return true
		}
	}
	return false
}

func splitPath(p string) (parent, name string) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return "", p
	}
	return p[:i], p[i+1:]
}

// MoveRequest describes a rename and/or a move inside a space.
type MoveRequest struct {
	Path string // current logical path of the item
	// Name is the new name (nil keeps the current one). It is stored in NFC.
	Name *string
	// ParentPath is the destination folder (nil keeps the current parent).
	ParentPath *string
	// DestSpaceID is the destination space ("" = the same one). Moving to
	// another space is not supported yet (domain.ErrCrossSpace).
	DestSpaceID string
	// AllowCaseCollision accepts a new name that differs from an existing
	// sibling only by case.
	AllowCaseCollision bool
	// Origin is recorded in the move journal: domain.MoveOriginManual (default),
	// domain.MoveOriginInbox or domain.MoveOriginAlbum.
	Origin string
	// BatchID is recorded with the journal entry (the moves of one "apply album" run).
	BatchID string
	// noJournal skips the move journal (the undo of an inbox acceptance).
	noJournal bool
}

// errNameTaken marks the conflicts caused by an existing entry of the target
// name (as opposed to a busy or read-only space).
var errNameTaken = errors.New("name taken")

// MoveResult is the outcome of Move.
type MoveResult struct {
	Node domain.Node
	Path string // new logical path
}

// Move renames and/or moves a file or folder inside its space. The target
// must not exist (domain.ErrConflict: nothing is replaced and no suffix is
// added); a folder cannot be moved into itself or a descendant
// (domain.ErrInvalid). The disk is changed through the driver (Rename never
// replaces), then the node keeps its uuid in the index: the node row is
// re-parented/renamed and, since the tree is stored as parent links, the
// descendants of a folder follow with their own uuids and paths unchanged.
//
// TODO(cross-space): moving to another space needs copy + delete (or a native
// move when both are on the same volume); refused with domain.ErrCrossSpace.
func (s *Service) Move(ctx context.Context, id string, req MoveRequest) (MoveResult, error) {
	if req.DestSpaceID != "" && req.DestSpaceID != id {
		return MoveResult{}, domain.ErrCrossSpace
	}
	from, err := NormalizePath(req.Path)
	if err != nil {
		return MoveResult{}, err
	}
	if from == "" {
		return MoveResult{}, fmt.Errorf("the root of a space cannot be renamed or moved: %w", domain.ErrInvalid)
	}
	if req.Name == nil && req.ParentPath == nil {
		return MoveResult{}, fmt.Errorf("name or parent_path is required: %w", domain.ErrInvalid)
	}
	srcParent, srcName := splitPath(from)
	destParent, newName := srcParent, srcName
	if req.ParentPath != nil {
		if destParent, err = NormalizePath(*req.ParentPath); err != nil {
			return MoveResult{}, err
		}
	}
	if req.Name != nil {
		newName = NormalizeName(*req.Name)
		if err := ValidateFilename(newName); err != nil {
			return MoveResult{}, err
		}
	}
	if reserved(from) || reserved(destParent) {
		return MoveResult{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
	}
	if fd, ff := foldName(destParent), foldName(from); fd == ff || strings.HasPrefix(fd, ff+"/") {
		return MoveResult{}, fmt.Errorf("cannot move %q into itself: %w", from, domain.ErrInvalid)
	}
	to := path.Join(destParent, newName)

	sp, drv, ns, release, err := s.beginMutation(ctx, id, "move")
	if err != nil {
		return MoveResult{}, err
	}
	defer release()

	obj, err := drv.Stat(ctx, from)
	if err != nil {
		return MoveResult{}, err
	}
	dp, err := drv.Stat(ctx, destParent)
	if err != nil {
		return MoveResult{}, fmt.Errorf("destination folder %q: %w", destParent, err)
	}
	if !dp.IsDir {
		return MoveResult{}, fmt.Errorf("destination %q is not a folder: %w", destParent, domain.ErrInvalid)
	}
	srcNode, lookupErr := scan.Lookup(ctx, ns, from)
	if to == from {
		if lookupErr != nil {
			return MoveResult{Path: from}, nil
		}
		return MoveResult{Node: srcNode, Path: from}, nil
	}

	sameParent := destParent == srcParent
	caseOnly := sameParent && foldName(newName) == foldName(srcName)
	if !caseOnly { // otherwise the existing entry is the source itself; the driver tells
		if _, err := drv.Stat(ctx, to); err == nil {
			return MoveResult{}, fmt.Errorf("%q already exists: %w: %w", to, domain.ErrConflict, errNameTaken)
		} else if !storage.IsNotFound(err) {
			return MoveResult{}, err
		}
	}
	if !req.AllowCaseCollision {
		except := ""
		if sameParent {
			except = srcName
		}
		if err := checkCaseCollisionExcept(ctx, drv, destParent, newName, except); err != nil {
			return MoveResult{}, err
		}
	}
	if err := drv.Rename(ctx, from, to); err != nil {
		return MoveResult{}, fmt.Errorf("move %q to %q: %w", from, to, err)
	}

	res := MoveResult{Path: to}
	res.Node, err = s.reindexMoved(ctx, drv, ns, srcNode, lookupErr == nil, destParent, to)
	if err != nil {
		// The disk is already changed and the index is only a cache: a scan repairs it.
		s.cfg.Log.Warn("indexing moved item failed; a scan will fix it", "space_id", sp.ID, "from", from, "to", to, "err", err)
		res.Node = domain.Node{Name: newName, Kind: kindOf(obj)}
	} else if !sameParent && !obj.IsDir && lookupErr == nil && !req.noJournal {
		s.journalMove(ctx, ns, srcNode, res.Node, req.Origin, req.BatchID)
	}
	s.cfg.Log.Info("item moved", "space_id", sp.ID, "from", from, "to", to)
	return res, nil
}

func kindOf(o storage.Object) string {
	if o.IsDir {
		return domain.KindFolder
	}
	return domain.KindFile
}

// reindexMoved records in the index that the entry now lives at to. An
// indexed node keeps its id and uuid (its descendants follow, being linked to
// it); an entry the index did not know yet is added.
func (s *Service) reindexMoved(ctx context.Context, drv storage.Driver, ns domain.NodeStore, src domain.Node, indexed bool, destParent, to string) (domain.Node, error) {
	obj, err := drv.Stat(ctx, to)
	if err != nil {
		return domain.Node{}, err
	}
	parent, err := scan.EnsureDir(ctx, ns, drv, destParent)
	if err != nil {
		return domain.Node{}, err
	}
	size := obj.Size
	if obj.IsDir {
		size = 0
	}
	if !indexed {
		n, _, err := ns.Upsert(ctx, domain.Node{
			ParentID: &parent.ID, Kind: kindOf(obj), Name: obj.Name, Size: size, Mtime: obj.ModTime, FileID: obj.FileID,
		})
		return n, err
	}
	fid := obj.FileID
	if fid == "" {
		fid = src.FileID
	}
	_, name := splitPath(to)
	if err := ns.MoveReplacing(ctx, src.ID, parent.ID, name, size, obj.ModTime, fid, src.QuickHash); err != nil {
		return domain.Node{}, err
	}
	return ns.GetChild(ctx, parent.ID, name)
}
