package federation

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"e-drive/internal/domain"
	"e-drive/internal/space"
	"e-drive/internal/upload"
)

// uploadsDir is where the tus handlers of the grants keep the partial uploads.
func (s *Service) uploadsDir() string { return filepath.Join(s.cfg.StateDir, "tmp", "fed-uploads") }

// SweepUploads cleans the partial uploads left by a previous run (once, at start).
func (s *Service) SweepUploads(ctx context.Context) {
	upload.Sweep(ctx, s.uploadsDir(), upload.StaleAfter, s.now(), s.cfg.Log)
}

// grantIngester adapts the upload endpoint to a share: the "space" of the upload metadata is the grant id and the
// parent path is relative to the shared folder. Everything is checked again when the upload is created and when
// it completes, so a grant revoked meanwhile stops the transfer.
type grantIngester struct {
	s       *Service
	grantID string
}

func (gi grantIngester) resolve(ctx context.Context, grantID, parentRel string) (domain.PeerGrant, resolved, error) {
	if grantID != gi.grantID {
		return domain.PeerGrant{}, resolved{}, domain.ErrGrantEnded
	}
	g, err := gi.s.cfg.Store.GetGrant(ctx, grantID)
	if err != nil {
		return g, resolved{}, domain.ErrGrantEnded
	}
	if !g.Live(gi.s.now()) {
		return g, resolved{}, domain.ErrGrantEnded
	}
	sc, err := gi.s.scopeOf(ctx, g)
	if err != nil {
		return g, resolved{}, err
	}
	if err := sc.writable(); err != nil {
		return g, resolved{}, err
	}
	parent, err := sc.resolve(ctx, parentRel)
	if err != nil {
		return g, resolved{}, err
	}
	if parent.node.Kind != domain.KindFolder {
		return g, resolved{}, fmt.Errorf("parent is not a folder: %w", domain.ErrInvalid)
	}
	return g, parent, nil
}

func (gi grantIngester) ValidateUploadOnConflict(ctx context.Context, grantID, parentRel, filename string, allowCase bool, _ string) error {
	g, parent, err := gi.resolve(ctx, grantID, parentRel)
	if err != nil {
		return err
	}
	return gi.s.cfg.Files.ValidateUploadOnConflict(ctx, g.SpaceID, parent.path, filename, allowCase, space.OnConflictRename)
}

// ReceivingTarget refuses: a peer always uploads into its share, it never reaches the receiving folder.
func (gi grantIngester) ReceivingTarget(context.Context) (string, string, error) {
	return "", "", fmt.Errorf("an upload to a share names its destination: %w", domain.ErrInvalid)
}

func (gi grantIngester) Ingest(ctx context.Context, req space.IngestRequest) (space.IngestResult, error) {
	g, parent, err := gi.resolve(ctx, req.SpaceID, req.ParentPath)
	if err != nil {
		return space.IngestResult{}, err
	}
	// A peer never replaces a file by upload: a taken name gets a suffix, nothing is overwritten.
	req.SpaceID, req.ParentPath, req.OnConflict = g.SpaceID, parent.path, space.OnConflictRename
	res, err := gi.s.cfg.Files.Ingest(ctx, req)
	if err != nil {
		return res, err
	}
	gi.s.audit(ctx, gi.s.peerEvent(g, "fed.upload", "/"+res.Path, map[string]any{"size": res.Node.Size}))
	// The path of the result is relative to the share for the peer.
	res.Path = relIn(parent, res.Path)
	return res, nil
}

// relIn turns a logical path below the resolved parent into a path inside the share.
func relIn(parent resolved, logical string) string {
	base := path.Base(logical)
	return path.Join(parent.rel, base)
}

// UploadHandler returns the tus handler of a grant, mounted at /fed/v1/grants/<id>/uploads/ (the caller strips that
// prefix). Handlers are built once per grant.
func (s *Service) UploadHandler(grantID string, maxSize func() int64) (http.Handler, error) {
	s.upMu.Lock()
	defer s.upMu.Unlock()
	if h, ok := s.uploads[grantID]; ok {
		return h, nil
	}
	if err := os.MkdirAll(s.uploadsDir(), 0o750); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	h, err := upload.New(upload.Config{
		TmpDir: s.uploadsDir(), MaxSizeFn: maxSize, Ingester: grantIngester{s: s, grantID: grantID}, Log: s.cfg.Log,
		BasePath: "/fed/v1/grants/" + grantID + "/uploads/", NoSweep: true,
	})
	if err != nil {
		return nil, err
	}
	s.uploads[grantID] = h
	return h, nil
}
