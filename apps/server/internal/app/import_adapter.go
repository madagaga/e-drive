package app

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/domain"
	"e-drive/internal/federation"
	"e-drive/internal/importer"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/sysinfo"
)

// importSpaces gives the importer the spaces. Files and folders enter through the space service, the write path
// that keeps the index consistent; the importer never writes into a space behind its back.
type importSpaces struct {
	spaces  *space.Service
	store   domain.SpaceStore
	nodes   domain.NodeStores
	drivers storage.Factory
}

var _ importer.Spaces = importSpaces{}

// maxExisting bounds the files of the same size that are compared with an incoming one.
const maxExisting = 64

func (a importSpaces) Check(ctx context.Context, spaceID string, write bool) (string, error) {
	sp, err := a.spaces.Get(ctx, spaceID)
	if err != nil {
		return "", err
	}
	if sp.Status != domain.SpaceActive {
		return sp.Name, fmt.Errorf("space %q is not available: %w", sp.Name, domain.ErrConflict)
	}
	if write && sp.IsReadOnly() {
		return sp.Name, fmt.Errorf("space %q is read-only: %w", sp.Name, domain.ErrReadOnly)
	}
	return sp.Name, nil
}

func (a importSpaces) FreeBytes(ctx context.Context, spaceID string) (int64, error) {
	sp, err := a.store.GetSpace(ctx, spaceID)
	if err != nil {
		return -1, err
	}
	d, err := sysinfo.DiskUsage(sp.Root)
	if err != nil {
		return -1, err
	}
	return int64(d.Free), nil
}

func (a importSpaces) EnsureDir(ctx context.Context, spaceID, rel string) error {
	parent := ""
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" {
			continue
		}
		if _, err := a.spaces.Mkdir(ctx, spaceID, parent, seg, false); err != nil {
			if errors.Is(err, domain.ErrCaseCollision) || !errors.Is(err, domain.ErrConflict) {
				return err
			}
			// It exists already.
		}
		parent = path.Join(parent, seg)
	}
	return nil
}

func (a importSpaces) Ingest(ctx context.Context, spaceID, folder, name, src string, mod time.Time) (importer.Stored, error) {
	res, err := a.spaces.Ingest(ctx, space.IngestRequest{SpaceID: spaceID, ParentPath: folder, Filename: name, SrcPath: src, ModTime: mod})
	if err != nil {
		return importer.Stored{}, err
	}
	return importer.Stored{NodeUUID: res.Node.UUID, Path: res.Path}, nil
}

func (a importSpaces) FilesOfSize(ctx context.Context, spaceID string, size int64) ([]importer.Existing, error) {
	sp, err := a.store.GetSpace(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	ns, err := a.nodes.For(ctx, sp)
	if err != nil {
		return nil, err
	}
	cands, err := ns.FilesOfSize(ctx, size, maxExisting)
	if err != nil {
		return nil, err
	}
	out := make([]importer.Existing, 0, len(cands))
	for _, c := range cands {
		if _, p, err := ns.NodeByUUID(ctx, c.UUID); err == nil { // not below a tombstoned folder
			out = append(out, importer.Existing{NodeUUID: c.UUID, Path: p})
		}
	}
	return out, nil
}

func (a importSpaces) HashFile(ctx context.Context, spaceID, p string, size int64) (string, error) {
	sp, err := a.store.GetSpace(ctx, spaceID)
	if err != nil {
		return "", err
	}
	drv, err := a.drivers(sp)
	if err != nil {
		return "", err
	}
	return dedup.ContentHash(ctx, drv, p, size)
}

func (a importSpaces) SetSidecar(ctx context.Context, spaceID string, sc domain.Sidecar) error {
	sp, err := a.store.GetSpace(ctx, spaceID)
	if err != nil {
		return err
	}
	ns, err := a.nodes.For(ctx, sp)
	if err != nil {
		return err
	}
	return ns.SetSidecar(ctx, sc)
}

// fedDest gives the federation service the spaces it copies shares into (it shares the import write path).
type fedDest struct{ importSpaces }

var _ federation.Dest = fedDest{}

func (f fedDest) Check(ctx context.Context, spaceID string, write bool) error {
	_, err := f.importSpaces.Check(ctx, spaceID, write)
	return err
}

func (f fedDest) Ingest(ctx context.Context, spaceID, folder, name, src string, mod time.Time) error {
	_, err := f.importSpaces.Ingest(ctx, spaceID, folder, name, src, mod)
	return err
}

func (f fedDest) FilesOfSize(ctx context.Context, spaceID string, size int64) ([]string, error) {
	ex, err := f.importSpaces.FilesOfSize(ctx, spaceID, size)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ex))
	for _, e := range ex {
		out = append(out, e.Path)
	}
	return out, nil
}
