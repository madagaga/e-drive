package space

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
)

// The trash of a space lives in the instance state directory, never in the
// space (the space folder stays untouched, and a scan can never take the trash
// for content):
//
//	<state>/spaces-data/<space-id>/trash/<trash-item-uuid>/<original-name>
//
// and is described by the "trash" table of the space database. Trashing is a
// rename when the state directory is on the same volume as the space, else a
// streamed copy + fsync followed by the removal of the original.

func (s *Service) trashRoot(spaceID string) string {
	return filepath.Join(s.cfg.StateDir, "spaces-data", spaceID, "trash")
}

func (s *Service) trashItemDir(spaceID, itemID string) string {
	return filepath.Join(s.trashRoot(spaceID), itemID)
}

// Trash moves the file or folder at p to the trash of the space. Its node rows
// are deleted from the index; only the uuid of the root node is kept in the
// trash record (the descendants of a folder get new uuids when it is restored).
func (s *Service) Trash(ctx context.Context, id, p string) (domain.TrashItem, error) {
	logical, err := NormalizePath(p)
	if err != nil {
		return domain.TrashItem{}, err
	}
	if logical == "" {
		return domain.TrashItem{}, fmt.Errorf("the root of a space cannot be deleted: %w", domain.ErrInvalid)
	}
	if reserved(logical) {
		return domain.TrashItem{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
	}
	sp, drv, ns, release, err := s.beginMutation(ctx, id, "trash")
	if err != nil {
		return domain.TrashItem{}, err
	}
	defer release()

	obj, err := drv.Stat(ctx, logical) // also rejects paths escaping the root through symlinks
	if err != nil {
		return domain.TrashItem{}, err
	}
	node, lookupErr := scan.Lookup(ctx, ns, logical)
	now := s.cfg.Now()
	itemID, err := newID()
	if err != nil {
		return domain.TrashItem{}, err
	}
	_, name := splitPath(logical)
	it := domain.TrashItem{
		ID: itemID, OriginalPath: logical, Name: name, IsDir: obj.IsDir, Size: obj.Size,
		TrashedAt: now.UTC(), PurgeAfter: now.Add(domain.TrashRetention).UTC(),
	}
	if lookupErr == nil {
		it.NodeUUID = node.UUID
		if obj.IsDir {
			it.Size = s.subtreeSize(ctx, ns, node.ID)
		}
	} else if it.NodeUUID, err = newID(); err != nil { // not indexed yet: nothing to remember
		return domain.TrashItem{}, err
	}
	if obj.IsDir && lookupErr != nil {
		it.Size = 0
	}

	// Record first, move second: a crash in between leaves a record without data
	// (restore reports it, purge clears it), never data nobody knows about.
	if err := ns.AddTrash(ctx, it); err != nil {
		return domain.TrashItem{}, err
	}
	itemDir := s.trashItemDir(sp.ID, it.ID)
	src := filepath.Join(sp.Root, filepath.FromSlash(logical))
	if err := s.moveToTrash(ctx, src, itemDir, name); err != nil {
		_ = os.RemoveAll(itemDir)
		if derr := ns.DeleteTrash(context.WithoutCancel(ctx), it.ID); derr != nil {
			s.cfg.Log.Error("cannot drop the trash record after a failed move", "space_id", sp.ID, "trash_id", it.ID, "err", derr)
		}
		return domain.TrashItem{}, fmt.Errorf("move %q to the trash: %w", logical, err)
	}
	if lookupErr == nil {
		if err := ns.DeleteMany(ctx, []int64{node.ID}); err != nil {
			// The data is in the trash and the index is a cache: the next scan drops the node.
			s.cfg.Log.Warn("removing trashed node from the index failed; a scan will fix it", "space_id", sp.ID, "path", logical, "err", err)
		}
	}
	s.cfg.Log.Info("item trashed", "space_id", sp.ID, "path", logical, "trash_id", it.ID)
	return it, nil
}

// TrashEmptyFolder moves the folder at p to the trash only when nothing is in it (checked on the storage itself,
// not on the index): domain.ErrConflict otherwise. It is how a folder that was created for an operation that has
// been undone goes away without ever taking files with it.
func (s *Service) TrashEmptyFolder(ctx context.Context, id, p string) (domain.TrashItem, error) {
	logical, err := NormalizePath(p)
	if err != nil {
		return domain.TrashItem{}, err
	}
	if logical == "" {
		return domain.TrashItem{}, fmt.Errorf("the root of a space cannot be deleted: %w", domain.ErrInvalid)
	}
	_, drv, _, release, err := s.beginMutation(ctx, id, "trash")
	if err != nil {
		return domain.TrashItem{}, err
	}
	obj, err := drv.Stat(ctx, logical)
	if err == nil && !obj.IsDir {
		err = fmt.Errorf("%q is not a folder: %w", logical, domain.ErrInvalid)
	}
	if err == nil {
		var objs []storage.Object
		if objs, _, err = drv.List(ctx, logical, ""); err == nil && len(objs) > 0 {
			err = fmt.Errorf("folder %q is not empty: %w", logical, domain.ErrConflict)
		}
	}
	release()
	if err != nil {
		return domain.TrashItem{}, err
	}
	return s.Trash(ctx, id, logical)
}

func (s *Service) subtreeSize(ctx context.Context, ns domain.NodeStore, id int64) int64 {
	ids, err := ns.ListSubtreeIDs(ctx, id)
	if err != nil {
		return 0
	}
	nodes, err := ns.GetNodes(ctx, ids)
	if err != nil {
		return 0
	}
	var total int64
	for _, n := range nodes {
		if n.Kind == domain.KindFile && n.MissingSince == nil {
			total += n.Size
		}
	}
	return total
}

// moveToTrash moves src to <itemDir>/<name>: a rename, or, when src and the
// state directory are on different volumes, a streamed copy that is fsynced
// before the original is removed. A failed copy leaves the original intact.
func (s *Service) moveToTrash(ctx context.Context, src, itemDir, name string) error {
	if err := os.MkdirAll(itemDir, 0o750); err != nil {
		return fmt.Errorf("create trash folder: %w", err)
	}
	dst := filepath.Join(itemDir, name)
	err := s.cfg.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrCrossDevice) {
		return err
	}
	if err := copyTree(ctx, src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("copy to the trash: %w", err)
	}
	if err := os.RemoveAll(src); err != nil {
		// The trash holds a complete copy: keep it and report the leftovers.
		s.cfg.Log.Warn("original not fully removed after copying to the trash; a scan will re-index what is left", "path", src, "err", err)
	}
	return nil
}

// copyTree copies a file or a folder recursively, streaming and fsyncing every
// file. Entries that are neither regular files nor folders (after following
// symlinks to files) are skipped.
func copyTree(ctx context.Context, src, dst string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		if err := os.Mkdir(dst, 0o750); err != nil {
			return err
		}
		des, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range des {
			if err := copyTree(ctx, filepath.Join(src, de.Name()), filepath.Join(dst, de.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !fi.Mode().IsRegular() {
		return nil
	}
	return copyFile(ctx, src, dst, fi)
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func copyFile(ctx context.Context, src, dst string, fi fs.FileInfo) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
	}()
	if _, err = io.Copy(out, ctxReader{ctx, in}); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime()) // best effort: keep the modification time
	return nil
}

// ListTrash returns the trash of a space, most recently trashed first. It
// works whatever the state of the space (the data is not in it).
func (s *Service) ListTrash(ctx context.Context, id string) ([]domain.TrashItem, error) {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return nil, err
	}
	return ns.ListTrash(ctx)
}

func (s *Service) trashStore(ctx context.Context, id string) (domain.Space, domain.NodeStore, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return sp, nil, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	return sp, ns, err
}

func suffixedDir(name string, n int) string {
	if n == 0 {
		return name
	}
	return fmt.Sprintf("%s (%d)", name, n)
}

// RestoreResult is the outcome of Restore.
type RestoreResult struct {
	Node domain.Node
	Path string // final logical path (may carry a " (n)" suffix)
}

// Restore puts a trashed item back at its original path. A name that is taken
// now gets the " (n)" suffix; a parent folder that no longer exists is
// recreated. The restored root node gets back its original uuid; for a folder
// the subtree is re-indexed by a scan of the restored path (new uuids for the
// descendants). Files are put back through the driver (atomic, never
// replacing); a folder is rebuilt file by file, so folder mtimes are not kept
// and an interrupted restore leaves the rest of the folder in the trash.
func (s *Service) Restore(ctx context.Context, id, trashID string) (RestoreResult, error) {
	sp, drv, ns, release, err := s.beginMutation(ctx, id, "restore")
	if err != nil {
		return RestoreResult{}, err
	}
	defer release()
	s.trashMu.Lock()
	defer s.trashMu.Unlock()

	it, err := ns.GetTrash(ctx, trashID)
	if err != nil {
		return RestoreResult{}, err
	}
	itemDir := s.trashItemDir(sp.ID, it.ID)
	src := filepath.Join(itemDir, it.Name)
	if _, err := os.Lstat(src); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return RestoreResult{}, fmt.Errorf("trashed data of %q is missing (purge the item): %w", it.OriginalPath, domain.ErrNotFound)
		}
		return RestoreResult{}, err
	}
	parent, _ := splitPath(it.OriginalPath)
	if err := ensureFolders(ctx, drv, parent); err != nil {
		return RestoreResult{}, err
	}
	dest, err := s.placeRestored(ctx, drv, src, parent, it)
	if err != nil {
		return RestoreResult{}, err
	}
	if err := os.RemoveAll(itemDir); err != nil {
		s.cfg.Log.Warn("cannot clean the trash folder after restore", "path", itemDir, "err", err)
	}
	if err := ns.DeleteTrash(ctx, it.ID); err != nil {
		s.cfg.Log.Error("cannot drop the trash record after restore", "space_id", sp.ID, "trash_id", it.ID, "err", err)
	}

	res := RestoreResult{Path: dest}
	obj, err := drv.Stat(ctx, dest)
	if err == nil {
		res.Node, err = s.reindexRestored(ctx, sp, drv, ns, obj, parent, it)
	}
	if err != nil {
		s.cfg.Log.Warn("indexing restored item failed; a scan will fix it", "space_id", sp.ID, "path", dest, "err", err)
		_, name := splitPath(dest)
		res.Node = domain.Node{Name: name, Kind: kindOf(obj)}
	}
	s.cfg.Log.Info("item restored", "space_id", sp.ID, "path", dest, "trash_id", it.ID)
	return res, nil
}

// ensureFolders creates the missing folders of a logical path.
func ensureFolders(ctx context.Context, drv storage.Driver, p string) error {
	if p == "" {
		return nil
	}
	acc := ""
	for _, seg := range strings.Split(p, "/") {
		acc = path.Join(acc, seg)
		obj, err := drv.Stat(ctx, acc)
		switch {
		case err == nil && obj.IsDir:
			continue
		case err == nil:
			return fmt.Errorf("%q is a file, the original folder cannot be recreated: %w", acc, domain.ErrConflict)
		case !storage.IsNotFound(err):
			return err
		}
		if err := drv.Mkdir(ctx, acc); err != nil && !isConflict(err) {
			return fmt.Errorf("recreate folder %q: %w", acc, err)
		}
	}
	return nil
}

// placeRestored moves the trashed data into parent under the first free name.
func (s *Service) placeRestored(ctx context.Context, drv storage.Driver, src, parent string, it domain.TrashItem) (string, error) {
	for i := 0; ; i++ {
		if i > 10000 {
			return "", fmt.Errorf("no free name for %q: %w", it.Name, domain.ErrConflict)
		}
		var dest string
		var err error
		if it.IsDir {
			dest = path.Join(parent, suffixedDir(it.Name, i))
			if err = drv.Mkdir(ctx, dest); err == nil {
				if err = s.restoreTree(ctx, drv, src, dest); err != nil {
					return "", fmt.Errorf("restore folder: %w", err)
				}
			}
		} else {
			dest = path.Join(parent, suffixed(it.Name, i))
			_, err = drv.Import(ctx, dest, src)
		}
		switch {
		case err == nil:
			return dest, nil
		case isConflict(err):
			continue // taken: try the next suffix
		default:
			return "", err
		}
	}
}

// restoreTree moves the content of the trashed folder src into the (freshly
// created) folder dest, file by file.
func (s *Service) restoreTree(ctx context.Context, drv storage.Driver, src, dest string) error {
	des, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, de := range des {
		if err := ctx.Err(); err != nil {
			return err
		}
		child := path.Join(dest, de.Name())
		from := filepath.Join(src, de.Name())
		switch fi, err := os.Stat(from); {
		case err != nil:
			return err
		case fi.IsDir():
			if err := drv.Mkdir(ctx, child); err != nil {
				return err
			}
			if err := s.restoreTree(ctx, drv, from, child); err != nil {
				return err
			}
		case fi.Mode().IsRegular():
			if _, err := drv.Import(ctx, child, from); err != nil {
				return err
			}
		default:
			s.cfg.Log.Warn("skipping special file while restoring", "path", from)
		}
	}
	return nil
}

func (s *Service) reindexRestored(ctx context.Context, sp domain.Space, drv storage.Driver, ns domain.NodeStore, obj storage.Object, parent string, it domain.TrashItem) (domain.Node, error) {
	pn, err := scan.EnsureDir(ctx, ns, drv, parent)
	if err != nil {
		return domain.Node{}, err
	}
	size := obj.Size
	if obj.IsDir {
		size = 0
	}
	n, _, err := ns.Upsert(ctx, domain.Node{
		ParentID: &pn.ID, Kind: kindOf(obj), Name: obj.Name, Size: size, Mtime: obj.ModTime, FileID: obj.FileID,
	})
	if err != nil {
		return domain.Node{}, err
	}
	if n.UUID != it.NodeUUID {
		if err := ns.SetUUID(ctx, n.ID, it.NodeUUID); err != nil {
			s.cfg.Log.Warn("cannot give the original uuid back to the restored node", "space_id", sp.ID, "path", obj.Path, "err", err)
		} else {
			n.UUID = it.NodeUUID
		}
	}
	if obj.IsDir { // index the descendants; the lock is already held
		if _, err := s.execLocked(ctx, sp.ID, obj.Path, true, false); err != nil {
			s.cfg.Log.Warn("scan of the restored folder failed; a later scan will index it", "space_id", sp.ID, "path", obj.Path, "err", err)
		}
	}
	return n, nil
}

// purge deletes the data of a trash item for good, then its record.
func (s *Service) purge(ctx context.Context, spaceID string, ns domain.NodeStore, it domain.TrashItem) error {
	if err := os.RemoveAll(s.trashItemDir(spaceID, it.ID)); err != nil {
		return fmt.Errorf("remove trashed data: %w", err)
	}
	if err := ns.DeleteTrash(ctx, it.ID); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	// The versions of a file go with it. Those of the files of a purged folder
	// are keyed by uuids nobody holds any more: sweep them.
	if it.IsDir {
		if _, err := s.sweepOrphanVersions(ctx, spaceID, ns); err != nil {
			s.cfg.Log.Warn("cannot sweep versions of a purged folder", "space_id", spaceID, "trash_id", it.ID, "err", err)
		}
		return nil
	}
	if err := s.purgeVersionsOf(ctx, spaceID, ns, it.NodeUUID); err != nil {
		s.cfg.Log.Warn("cannot delete versions of a purged file", "space_id", spaceID, "trash_id", it.ID, "err", err)
	}
	return nil
}

// PurgeTrashItem permanently deletes one trash item. It does not need the
// space to be online.
func (s *Service) PurgeTrashItem(ctx context.Context, id, trashID string) error {
	sp, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return err
	}
	s.trashMu.Lock()
	defer s.trashMu.Unlock()
	it, err := ns.GetTrash(ctx, trashID)
	if err != nil {
		return err
	}
	return s.purge(ctx, sp.ID, ns, it)
}

// EmptyTrash permanently deletes every item of the trash of a space and
// returns how many were purged.
func (s *Service) EmptyTrash(ctx context.Context, id string) (int, error) {
	sp, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return 0, err
	}
	s.trashMu.Lock()
	defer s.trashMu.Unlock()
	items, err := ns.ListTrash(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		if err := s.purge(ctx, sp.ID, ns, it); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// PurgeExpiredTrash permanently deletes the items of every space whose
// retention (domain.TrashRetention) is over, and returns how many were purged.
// The scheduler runs it hourly. A failure on one item does not stop the others.
func (s *Service) PurgeExpiredTrash(ctx context.Context) (int, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return 0, fmt.Errorf("list spaces: %w", err)
	}
	s.trashMu.Lock()
	defer s.trashMu.Unlock()
	var errs []error
	n := 0
	for _, sp := range spaces {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		items, err := ns.ListExpiredTrash(ctx, s.cfg.Now())
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, it := range items {
			if err := s.purge(ctx, sp.ID, ns, it); err != nil {
				errs = append(errs, fmt.Errorf("space %s item %s: %w", sp.ID, it.ID, err))
				continue
			}
			n++
			s.cfg.Log.Info("expired trash item purged", "space_id", sp.ID, "trash_id", it.ID, "path", it.OriginalPath)
		}
	}
	return n, errors.Join(errs...)
}
