package space

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
)

// Values of IngestRequest.OnConflict.
const (
	OnConflictRename  = "rename"  // default: a taken name gets a " (n)" suffix
	OnConflictReplace = "replace" // an existing file is replaced and its content kept as a version
)

// ParseOnConflict validates an on_conflict value ("" means rename).
func ParseOnConflict(v string) (string, error) {
	switch v {
	case "", OnConflictRename:
		return OnConflictRename, nil
	case OnConflictReplace:
		return OnConflictReplace, nil
	}
	return "", fmt.Errorf("on_conflict must be %q or %q, got %q: %w", OnConflictRename, OnConflictReplace, v, domain.ErrInvalid)
}

// The versions of a space live in the instance state directory, never in the
// space (a scan can never take them for content):
//
//	<state>/spaces-data/<space-id>/versions/<node-uuid>/<version-no>/<name>
//
// and are described by the "file_versions" table of the space database. They
// belong to the uuid of the node, so they survive renames, moves and trashing.
// Only changes made through e-drive create versions: a file modified on disk
// by something else is just updated by the next scan (its old content is gone).

func (s *Service) spaceDataDir(spaceID string) string {
	return filepath.Join(s.cfg.StateDir, "spaces-data", spaceID)
}

func (s *Service) versionBlob(spaceID string, v domain.FileVersion) string {
	return filepath.Join(s.spaceDataDir(spaceID), filepath.FromSlash(v.StoragePath))
}

// removeVersion deletes the blob of a version, then its record.
func (s *Service) removeVersion(ctx context.Context, spaceID string, ns domain.NodeStore, v domain.FileVersion) error {
	blob := s.versionBlob(spaceID, v)
	if err := os.RemoveAll(filepath.Dir(blob)); err != nil { // <uuid>/<no>/ holds only the blob
		return fmt.Errorf("remove version data: %w", err)
	}
	// Drop the <uuid> folder when it became empty (fails harmlessly otherwise).
	_ = os.Remove(filepath.Dir(filepath.Dir(blob)))
	if err := ns.DeleteVersion(ctx, v.NodeUUID, v.VersionNo); err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return nil
}

// archive moves the file at logical path p (indexed as node) into the versions
// folder and records it as the next version of the node. On failure the file
// is left (or put back) where it was.
func (s *Service) archive(ctx context.Context, sp domain.Space, ns domain.NodeStore, node domain.Node, p string, obj storage.Object) (domain.FileVersion, error) {
	existing, err := ns.ListVersions(ctx, node.UUID)
	if err != nil {
		return domain.FileVersion{}, err
	}
	next := 1
	if len(existing) > 0 {
		next = existing[0].VersionNo + 1
	}
	_, name := splitPath(p)
	rel := path.Join("versions", node.UUID, strconv.Itoa(next), name)
	blob := filepath.Join(s.spaceDataDir(sp.ID), filepath.FromSlash(rel))
	src := filepath.Join(sp.Root, filepath.FromSlash(p))
	if err := s.moveToTrash(ctx, src, filepath.Dir(blob), name); err != nil {
		_ = os.RemoveAll(filepath.Dir(blob))
		return domain.FileVersion{}, fmt.Errorf("archive %q: %w", p, err)
	}
	v, err := ns.AddVersion(ctx, domain.FileVersion{
		NodeUUID: node.UUID, Size: obj.Size, Mtime: obj.ModTime, ContentHash: node.ContentHash,
		CreatedAt: s.cfg.Now().UTC(), StoragePath: rel,
	})
	if err != nil || v.VersionNo != next {
		if err == nil {
			err = fmt.Errorf("version number mismatch (%d, expected %d)", v.VersionNo, next)
		}
		if berr := s.moveBack(ctx, sp, blob, src); berr != nil {
			s.cfg.Log.Error("cannot put the file back after a failed archive", "space_id", sp.ID, "path", p, "err", berr)
		}
		return domain.FileVersion{}, fmt.Errorf("record version: %w", err)
	}
	return v, nil
}

// moveBack puts an archived blob back at src (a free path of the space) and
// removes its folder.
func (s *Service) moveBack(ctx context.Context, sp domain.Space, blob, src string) error {
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(sp.Root, src)
	if err != nil {
		return err
	}
	if _, err := drv.Import(ctx, filepath.ToSlash(rel), blob); err != nil {
		return err
	}
	_ = os.RemoveAll(filepath.Dir(blob))
	return nil
}

// enforceRetention drops the oldest versions of a node beyond MaxVersionsPerFile.
func (s *Service) enforceRetention(ctx context.Context, spaceID string, ns domain.NodeStore, nodeUUID string) {
	vs, err := ns.ListVersions(ctx, nodeUUID) // newest first
	if err != nil {
		s.cfg.Log.Warn("cannot list versions for retention", "space_id", spaceID, "node", nodeUUID, "err", err)
		return
	}
	for i := domain.MaxVersionsPerFile; i < len(vs); i++ {
		if err := s.removeVersion(ctx, spaceID, ns, vs[i]); err != nil {
			s.cfg.Log.Warn("cannot drop an old version", "space_id", spaceID, "node", nodeUUID, "version", vs[i].VersionNo, "err", err)
		}
	}
}

// indexFile returns the node of the file at p, indexing it first when the
// index does not know it yet.
func (s *Service) indexFile(ctx context.Context, drv storage.Driver, ns domain.NodeStore, p string, obj storage.Object) (domain.Node, error) {
	if n, err := scan.Lookup(ctx, ns, p); err == nil {
		return n, nil
	} else if !storage.IsNotFound(err) {
		return domain.Node{}, err
	}
	parent, name := splitPath(p)
	pn, err := scan.EnsureDir(ctx, ns, drv, parent)
	if err != nil {
		return domain.Node{}, err
	}
	n, _, err := ns.Upsert(ctx, domain.Node{
		ParentID: &pn.ID, Kind: domain.KindFile, Name: name, Size: obj.Size, Mtime: obj.ModTime, FileID: obj.FileID,
	})
	return n, err
}

// replace puts the upload at parent/name, keeping the content of an existing
// file as a new version. The node keeps its uuid (so favourites and versions
// stay attached). A name that is free is imported as is.
func (s *Service) replace(ctx context.Context, req IngestRequest, parent string) (IngestResult, error) {
	sp, drv, ns, release, err := s.beginMutationMode(ctx, req.SpaceID, "replace", lockPatient)
	if err != nil {
		return IngestResult{}, err
	}
	defer release()
	if pobj, err := drv.Stat(ctx, parent); err != nil {
		return IngestResult{}, fmt.Errorf("parent folder %q: %w", parent, err)
	} else if !pobj.IsDir {
		return IngestResult{}, fmt.Errorf("parent %q is not a folder: %w", parent, domain.ErrInvalid)
	}
	if !req.AllowCaseCollision {
		if err := checkCaseCollision(ctx, drv, parent, req.Filename); err != nil {
			return IngestResult{}, err
		}
	}
	target := path.Join(parent, req.Filename)
	old, err := drv.Stat(ctx, target)
	switch {
	case storage.IsNotFound(err):
		obj, err := drv.Import(ctx, target, req.SrcPath)
		if err != nil {
			return IngestResult{}, fmt.Errorf("store upload: %w", err)
		}
		return s.indexIngested(ctx, sp, drv, ns, parent, obj, req.ContentHash), nil
	case err != nil:
		return IngestResult{}, err
	case old.IsDir:
		return IngestResult{}, fmt.Errorf("%q is a folder and cannot be replaced: %w", target, domain.ErrConflict)
	}

	node, err := s.indexFile(ctx, drv, ns, target, old)
	if err != nil {
		return IngestResult{}, fmt.Errorf("index %q: %w", target, err)
	}
	ver, err := s.archive(ctx, sp, ns, node, target, old)
	if err != nil {
		return IngestResult{}, err
	}
	obj, err := drv.Import(ctx, target, req.SrcPath)
	if err != nil {
		// Put the previous content back: the replacement did not happen.
		if berr := s.moveBack(ctx, sp, s.versionBlob(sp.ID, ver), filepath.Join(sp.Root, filepath.FromSlash(target))); berr != nil {
			s.cfg.Log.Error("cannot restore the file after a failed replace", "space_id", sp.ID, "path", target, "err", berr)
		} else if derr := ns.DeleteVersion(context.WithoutCancel(ctx), ver.NodeUUID, ver.VersionNo); derr != nil {
			s.cfg.Log.Error("cannot drop the version record after a failed replace", "space_id", sp.ID, "path", target, "err", derr)
		}
		return IngestResult{}, fmt.Errorf("store upload: %w", err)
	}
	res := s.indexIngested(ctx, sp, drv, ns, parent, obj, req.ContentHash)
	s.enforceRetention(ctx, sp.ID, ns, node.UUID)
	s.cfg.Log.Info("file replaced", "space_id", sp.ID, "path", obj.Path, "version", ver.VersionNo)
	return res, nil
}

// indexIngested upserts the node of a freshly stored file. The file is safely
// on disk and the index is only a cache, so a failure is logged, not returned.
func (s *Service) indexIngested(ctx context.Context, sp domain.Space, drv storage.Driver, ns domain.NodeStore, parent string, obj storage.Object, hash []byte) IngestResult {
	res := IngestResult{Path: obj.Path}
	parentNode, err := scan.EnsureDir(ctx, ns, drv, parent)
	if err == nil {
		n := domain.Node{
			ParentID: &parentNode.ID, Kind: domain.KindFile, Name: obj.Name, Size: obj.Size, Mtime: obj.ModTime,
			FileID: obj.FileID,
		}
		if n.FileID == "" {
			n.QuickHash, _ = scan.QuickHash(ctx, drv, obj.Path, obj.Size)
		}
		var change domain.Change
		res.Node, change, err = ns.Upsert(ctx, n)
		if err == nil && len(hash) == 32 {
			c := domain.FileCandidate{ID: res.Node.ID, UUID: res.Node.UUID, Size: res.Node.Size, Mtime: res.Node.Mtime}
			if _, herr := ns.SetFileHash(ctx, c, hash); herr != nil {
				s.cfg.Log.Warn("cannot record the content hash of an upload", "space_id", sp.ID, "path", obj.Path, "err", herr)
			}
		}
		if err == nil && change != domain.Unchanged {
			s.syncMedia(ctx, sp.ID, ns, domain.MediaOriginUpload)
		}
	}
	if err != nil {
		s.cfg.Log.Warn("indexing uploaded file failed; a scan will fix it", "space_id", sp.ID, "path", obj.Path, "err", err)
	}
	return res
}

// versionNode resolves the file node of a version request.
func (s *Service) versionNode(ctx context.Context, ns domain.NodeStore, nodeID string) (domain.Node, string, error) {
	n, p, err := ns.NodeByUUID(ctx, nodeID)
	if err != nil {
		return n, "", err
	}
	if n.Kind != domain.KindFile {
		return n, "", fmt.Errorf("%q is not a file: %w", p, domain.ErrInvalid)
	}
	return n, p, nil
}

// ListVersions returns the previous versions of a file, newest first. It works
// whatever the state of the space. ErrNotFound if the node is unknown.
func (s *Service) ListVersions(ctx context.Context, id, nodeID string) ([]domain.FileVersion, error) {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, _, err := s.versionNode(ctx, ns, nodeID); err != nil {
		return nil, err
	}
	return ns.ListVersions(ctx, nodeID)
}

// OpenVersion opens the content of a version for download.
func (s *Service) OpenVersion(ctx context.Context, id, nodeID string, no int) (domain.FileContent, error) {
	sp, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return domain.FileContent{}, err
	}
	if _, _, err := s.versionNode(ctx, ns, nodeID); err != nil {
		return domain.FileContent{}, err
	}
	v, err := ns.GetVersion(ctx, nodeID, no)
	if err != nil {
		return domain.FileContent{}, err
	}
	f, err := os.Open(s.versionBlob(sp.ID, v))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return domain.FileContent{}, fmt.Errorf("data of version %d is missing: %w", no, domain.ErrNotFound)
		}
		return domain.FileContent{}, err
	}
	return domain.FileContent{Name: path.Base(v.StoragePath), Size: v.Size, ModTime: v.Mtime, Content: f}, nil
}

// DeleteVersion permanently deletes one version.
func (s *Service) DeleteVersion(ctx context.Context, id, nodeID string, no int) error {
	sp, ns, release, err := s.versionMutation(ctx, id, "delete version")
	if err != nil {
		return err
	}
	defer release()
	if _, _, err := s.versionNode(ctx, ns, nodeID); err != nil {
		return err
	}
	v, err := ns.GetVersion(ctx, nodeID, no)
	if err != nil {
		return err
	}
	return s.removeVersion(ctx, sp.ID, ns, v)
}

// versionMutation takes the per-space lock for a change of versions that does
// not touch the space folder (so a read-only space is fine, an offline one is not needed either).
func (s *Service) versionMutation(ctx context.Context, id, op string) (domain.Space, domain.NodeStore, func(), error) {
	sp, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return sp, nil, nil, err
	}
	release, _, err := s.acquireOp(ctx, id, op, "", false, lockWait)
	if err != nil {
		return sp, nil, nil, err
	}
	return sp, ns, release, nil
}

// RestoreVersion makes version no the current content of the file: the
// current content becomes a new version and the restored one leaves the list.
// The node keeps its uuid.
func (s *Service) RestoreVersion(ctx context.Context, id, nodeID string, no int) (MoveResult, error) {
	sp, drv, ns, release, err := s.beginMutation(ctx, id, "restore version")
	if err != nil {
		return MoveResult{}, err
	}
	defer release()
	node, p, err := s.versionNode(ctx, ns, nodeID)
	if err != nil {
		return MoveResult{}, err
	}
	v, err := ns.GetVersion(ctx, nodeID, no)
	if err != nil {
		return MoveResult{}, err
	}
	blob := s.versionBlob(sp.ID, v)
	if _, err := os.Stat(blob); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return MoveResult{}, fmt.Errorf("data of version %d is missing: %w", no, domain.ErrNotFound)
		}
		return MoveResult{}, err
	}
	cur, err := drv.Stat(ctx, p)
	if err != nil {
		return MoveResult{}, err
	}
	if cur.IsDir {
		return MoveResult{}, fmt.Errorf("%q is a folder: %w", p, domain.ErrInvalid)
	}
	newVer, err := s.archive(ctx, sp, ns, node, p, cur)
	if err != nil {
		return MoveResult{}, err
	}
	obj, err := drv.Import(ctx, p, blob)
	if err != nil {
		if berr := s.moveBack(ctx, sp, s.versionBlob(sp.ID, newVer), filepath.Join(sp.Root, filepath.FromSlash(p))); berr != nil {
			s.cfg.Log.Error("cannot put the file back after a failed version restore", "space_id", sp.ID, "path", p, "err", berr)
		} else if derr := ns.DeleteVersion(context.WithoutCancel(ctx), newVer.NodeUUID, newVer.VersionNo); derr != nil {
			s.cfg.Log.Error("cannot drop the version record after a failed restore", "space_id", sp.ID, "path", p, "err", derr)
		}
		return MoveResult{}, fmt.Errorf("restore version %d: %w", no, err)
	}
	// Keep the modification time of the restored content (best effort).
	abs := filepath.Join(sp.Root, filepath.FromSlash(p))
	if err := os.Chtimes(abs, time.Time{}, v.Mtime); err == nil {
		if o, err := drv.Stat(ctx, p); err == nil {
			obj = o
		}
	}
	if err := s.removeVersion(ctx, sp.ID, ns, v); err != nil {
		s.cfg.Log.Warn("cannot drop the restored version", "space_id", sp.ID, "path", p, "version", no, "err", err)
	}
	res := MoveResult{Path: p, Node: node}
	parentPath, name := splitPath(p)
	pn, err := scan.EnsureDir(ctx, ns, drv, parentPath)
	if err == nil {
		quick := ""
		if obj.FileID == "" {
			quick, _ = scan.QuickHash(ctx, drv, p, obj.Size)
		}
		if err = ns.MoveReplacing(ctx, node.ID, pn.ID, name, obj.Size, obj.ModTime, obj.FileID, quick); err == nil {
			res.Node, err = ns.GetChild(ctx, pn.ID, name)
		}
	}
	if err != nil {
		s.cfg.Log.Warn("indexing restored version failed; a scan will fix it", "space_id", sp.ID, "path", p, "err", err)
	}
	s.enforceRetention(ctx, sp.ID, ns, node.UUID)
	s.cfg.Log.Info("version restored", "space_id", sp.ID, "path", p, "version", no)
	return res, nil
}

// purgeVersionsOf deletes every version of a node (its trash item was purged).
func (s *Service) purgeVersionsOf(ctx context.Context, spaceID string, ns domain.NodeStore, nodeUUID string) error {
	vs, err := ns.ListVersions(ctx, nodeUUID)
	if err != nil {
		return err
	}
	var errs []error
	for _, v := range vs {
		if err := s.removeVersion(ctx, spaceID, ns, v); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// sweepOrphanVersions deletes the versions whose node is neither indexed nor
// in the trash (descendants of a purged folder, files removed by a full scan).
func (s *Service) sweepOrphanVersions(ctx context.Context, spaceID string, ns domain.NodeStore) (int, error) {
	vs, err := ns.ListOrphanVersions(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, v := range vs {
		if err := s.removeVersion(ctx, spaceID, ns, v); err != nil {
			errs = append(errs, err)
			continue
		}
		n++
	}
	return n, errors.Join(errs...)
}

// PurgeExpiredVersions deletes, in every space, the versions older than
// domain.VersionRetention and the orphaned ones, and returns how many were
// deleted. It runs with the trash purge.
func (s *Service) PurgeExpiredVersions(ctx context.Context) (int, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return 0, fmt.Errorf("list spaces: %w", err)
	}
	s.trashMu.Lock() // an orphan check must not race with a trash restore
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
		old, err := ns.ListOldVersions(ctx, s.cfg.Now().Add(-domain.VersionRetention))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, v := range old {
			if err := s.removeVersion(ctx, sp.ID, ns, v); err != nil {
				errs = append(errs, fmt.Errorf("space %s version %s/%d: %w", sp.ID, v.NodeUUID, v.VersionNo, err))
				continue
			}
			n++
		}
		k, err := s.sweepOrphanVersions(ctx, sp.ID, ns)
		n += k
		if err != nil {
			errs = append(errs, err)
		}
	}
	return n, errors.Join(errs...)
}
