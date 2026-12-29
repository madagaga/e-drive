// Package upload exposes resumable uploads (tus protocol) through tusd used as
// a library. Partial data lives in a temporary directory inside the state
// directory; when an upload completes it is moved into its space through the
// storage driver (atomic rename, or copy + fsync + rename across volumes).
package upload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tus/tusd/v2/pkg/filestore"
	"github.com/tus/tusd/v2/pkg/handler"
	"github.com/tus/tusd/v2/pkg/memorylocker"
	xslog "golang.org/x/exp/slog"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

// BasePath is where the tus endpoint is mounted.
const BasePath = "/api/uploads/"

// Required upload metadata keys.
const (
	// MetaSpaceID and MetaParentPath name the destination folder. Both are given, or neither: an upload that names no
	// destination goes to the receiving folder (an error when the user has not enabled it, or its space is offline).
	MetaSpaceID    = "space_id"
	MetaParentPath = "parent_path"
	MetaFilename   = "filename"
	// MetaAllowCaseCollision ("true") accepts a name that differs from an
	// existing sibling only by case or Unicode normalization (optional).
	MetaAllowCaseCollision = "allow_case_collision"
	// MetaOnConflict is what to do when the name is taken by a file: "rename"
	// (default, the new file gets a " (n)" suffix) or "replace" (the existing
	// file keeps its identity and its content becomes a version). Optional.
	MetaOnConflict = "on_conflict"
)

// PathHeader is the response header of the final PATCH carrying the final
// logical path of the file (percent-encoded), which differs from the
// requested name when a collision was resolved.
const PathHeader = "X-Edrive-Path"

var errReplaceForbidden = handler.NewError("ERR_FORBIDDEN_FOR_DEVICE", "this client cannot replace an existing file", nethttp.StatusForbidden)

type keepExistingKey struct{}

// KeepExisting marks a request whose uploads may only add files: on_conflict=replace is refused.
func KeepExisting(ctx context.Context) context.Context {
	return context.WithValue(ctx, keepExistingKey{}, true)
}

// Ingester is the part of the space service the upload endpoint needs.
type Ingester interface {
	ValidateUploadOnConflict(ctx context.Context, spaceID, parentPath, filename string, allowCaseCollision bool, onConflict string) error
	Ingest(ctx context.Context, req space.IngestRequest) (space.IngestResult, error)
	// ReceivingTarget is where an upload that names no destination goes: the receiving folder
	// (domain.ErrReceivingDisabled when the feature is off, domain.ErrReceivingOffline when its space is offline).
	ReceivingTarget(ctx context.Context) (spaceID, parentPath string, err error)
}

// Config configures the upload endpoint.
type Config struct {
	TmpDir  string // partial uploads, e.g. <state>/tmp/uploads
	MaxSize int64  // maximum size of one upload, in bytes
	// MaxSizeFn, when set, supplies the limit at the time an upload is created (it can change while the server
	// runs) and replaces MaxSize.
	MaxSizeFn func() int64
	Ingester  Ingester
	Log       *slog.Logger
	// BasePath is where the handler is mounted (BasePath when empty); tus builds the Location of an upload from it.
	BasePath string
	// NoSweep skips the cleanup of TmpDir at construction (several handlers share a directory: the caller sweeps it once).
	NoSweep bool
}

// New returns the tus handler. Mount it with
// mux.Handle(upload.BasePath, http.StripPrefix(upload.BasePath, h)).
func New(cfg Config) (nethttp.Handler, error) {
	if cfg.Ingester == nil {
		return nil, errors.New("upload: Ingester is required")
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if err := os.MkdirAll(cfg.TmpDir, 0o750); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	if !cfg.NoSweep {
		Sweep(context.Background(), cfg.TmpDir, StaleAfter, time.Now(), cfg.Log)
	}
	if cfg.BasePath == "" {
		cfg.BasePath = BasePath
	}
	hashes := newHashTracker()
	store := filestore.New(cfg.TmpDir)
	composer := handler.NewStoreComposer()
	store.UseIn(composer)
	memorylocker.New().UseIn(composer) // single process: in-memory locks are enough

	// tusd fixes its limit when it is built. With a live limit it gets a ceiling that never gets in the way and the
	// real limit is checked when an upload is created.
	hardMax := cfg.MaxSize
	if cfg.MaxSizeFn != nil {
		hardMax = 1 << 60
	}
	h, err := handler.NewHandler(handler.Config{
		BasePath:        cfg.BasePath,
		StoreComposer:   composer,
		MaxSize:         hardMax,
		DisableDownload: true, // downloads go through the space files endpoint
		Logger:          tusLogger(),
		PreUploadCreateCallback: func(hook handler.HookEvent) (handler.HTTPResponse, handler.FileInfoChanges, error) {
			if cfg.MaxSizeFn != nil {
				if limit := cfg.MaxSizeFn(); limit > 0 && hook.Upload.Size > limit {
					return handler.HTTPResponse{}, handler.FileInfoChanges{}, handler.ErrMaxSizeExceeded
				}
			}
			if hook.Context.Value(keepExistingKey{}) != nil && hook.Upload.MetaData[MetaOnConflict] == space.OnConflictReplace {
				return handler.HTTPResponse{}, handler.FileInfoChanges{}, errReplaceForbidden
			}
			meta, err := resolveTarget(hook.Context, cfg.Ingester, hook.Upload.MetaData)
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{}, toTusError(err)
			}
			err = cfg.Ingester.ValidateUploadOnConflict(hook.Context, meta[MetaSpaceID], meta[MetaParentPath], meta[MetaFilename],
				allowCase(meta), meta[MetaOnConflict])
			if err != nil {
				return handler.HTTPResponse{}, handler.FileInfoChanges{}, toTusError(err)
			}
			// The destination is fixed now: a later change of the setting does not redirect an upload in progress.
			return handler.HTTPResponse{}, handler.FileInfoChanges{MetaData: meta}, nil
		},
		PreFinishResponseCallback: func(hook handler.HookEvent) (handler.HTTPResponse, error) {
			return finish(cfg, hashes, hook)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("tusd handler: %w", err)
	}
	return hashes.wrap(h), nil
}

// tusLogger returns tusd's own logger. tusd v2 still uses golang.org/x/exp/slog
// (not the standard library one), so it cannot receive our *slog.Logger; its
// per-request info lines are already covered by our access log, so only
// warnings and errors are kept.
func tusLogger() *xslog.Logger {
	return xslog.New(xslog.NewJSONHandler(os.Stderr, &xslog.HandlerOptions{Level: xslog.LevelWarn}))
}

func allowCase(m handler.MetaData) bool { return m[MetaAllowCaseCollision] == "true" }

// resolveTarget returns the metadata of an upload with its destination filled in: given as it is, or the receiving
// folder when the upload names none.
func resolveTarget(ctx context.Context, ing Ingester, m handler.MetaData) (handler.MetaData, error) {
	_, hasSpace := m[MetaSpaceID]
	_, hasParent := m[MetaParentPath]
	if hasSpace != hasParent {
		return nil, fmt.Errorf("an upload names both its space and its folder, or neither: %w", domain.ErrInvalid)
	}
	if hasSpace {
		return m, nil
	}
	spaceID, parent, err := ing.ReceivingTarget(ctx)
	if err != nil {
		return nil, err
	}
	out := make(handler.MetaData, len(m)+2)
	for k, v := range m {
		out[k] = v
	}
	out[MetaSpaceID], out[MetaParentPath] = spaceID, parent
	return out, nil
}

func metadata(m handler.MetaData) (spaceID, parent, name string, err error) {
	for _, k := range []string{MetaSpaceID, MetaParentPath, MetaFilename} {
		if _, ok := m[k]; !ok {
			return "", "", "", fmt.Errorf("missing upload metadata %q: %w", k, domain.ErrInvalid)
		}
	}
	return m[MetaSpaceID], m[MetaParentPath], m[MetaFilename], nil
}

// finish moves the completed upload into its space. It runs before the final
// PATCH response is sent, so success means the file is in place and indexed.
func finish(cfg Config, hashes *hashTracker, hook handler.HookEvent) (handler.HTTPResponse, error) {
	spaceID, parent, name, err := metadata(hook.Upload.MetaData)
	if err != nil {
		return handler.HTTPResponse{}, toTusError(err)
	}
	src := hook.Upload.Storage[filestore.StorageKeyPath]
	if src == "" {
		return handler.HTTPResponse{}, toTusError(errors.New("upload has no storage path"))
	}
	res, err := cfg.Ingester.Ingest(hook.Context, space.IngestRequest{
		SpaceID: spaceID, ParentPath: parent, Filename: name, SrcPath: src,
		AllowCaseCollision: allowCase(hook.Upload.MetaData), OnConflict: hook.Upload.MetaData[MetaOnConflict],
		ContentHash: hashes.take(hook.Upload.ID, hook.Upload.Size),
	})
	if err != nil {
		// TODO: completed-but-not-ingested uploads stay in the tmp dir; add a
		// startup sweep that retries or expires them.
		cfg.Log.Error("ingest of completed upload failed", "upload_id", hook.Upload.ID, "err", err)
		return handler.HTTPResponse{}, toTusError(err)
	}
	if info := hook.Upload.Storage[filestore.StorageKeyInfoPath]; info != "" {
		if err := os.Remove(info); err != nil && !errors.Is(err, os.ErrNotExist) {
			cfg.Log.Warn("remove upload info file", "path", info, "err", err)
		}
	}
	cfg.Log.Info("upload ingested", "upload_id", hook.Upload.ID, "space_id", spaceID, "path", res.Path)
	return handler.HTTPResponse{Header: handler.HTTPHeader{PathHeader: escapePath(res.Path)}}, nil
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

func toTusError(err error) error {
	status, code := nethttp.StatusInternalServerError, "ERR_INTERNAL"
	switch {
	case errors.Is(err, domain.ErrCaseCollision):
		status, code = nethttp.StatusConflict, "ERR_CASE_COLLISION"
	case errors.Is(err, domain.ErrReceivingDisabled):
		status, code = nethttp.StatusConflict, "ERR_RECEIVING_DISABLED"
	case errors.Is(err, domain.ErrReceivingOffline):
		status, code = nethttp.StatusConflict, "ERR_RECEIVING_OFFLINE"
	case errors.Is(err, domain.ErrReadOnly):
		status, code = nethttp.StatusConflict, "ERR_READ_ONLY"
	case errors.Is(err, domain.ErrOffline):
		status, code = nethttp.StatusConflict, "ERR_OFFLINE"
	case errors.Is(err, domain.ErrInvalid):
		status, code = nethttp.StatusBadRequest, "ERR_INVALID_UPLOAD"
	case errors.Is(err, domain.ErrNotFound):
		status, code = nethttp.StatusNotFound, "ERR_NOT_FOUND"
	case errors.Is(err, domain.ErrConflict):
		status, code = nethttp.StatusConflict, "ERR_CONFLICT"
	}
	msg := "internal error"
	if status != nethttp.StatusInternalServerError {
		msg = err.Error()
	}
	return handler.NewError(code, msg, status)
}

// StaleAfter is the age after which a partial upload that received no data is
// abandoned (tusd itself never expires anything).
const StaleAfter = 24 * time.Hour

// SweepResult counts what Sweep removed.
type SweepResult struct {
	Completed int // finished but never ingested (the process stopped, or the ingest failed)
	Stale     int // partial uploads (and stray files) untouched for longer than maxAge
}

// Sweep cleans the tus tmp directory at startup, before the endpoint serves
// anything, so nothing in it is in flight: uploads that completed but were not
// ingested are removed whatever their age (the client got an error or lost its
// connection and restarts the upload), and partial ones whose last write is
// older than maxAge are terminated through tusd's own store. Stray data files
// without an info file are removed when older than maxAge. Only the tus tmp
// directory is touched. A summary is logged at WARN when something was removed.
func Sweep(ctx context.Context, dir string, maxAge time.Duration, now time.Time, log *slog.Logger) SweepResult {
	var res SweepResult
	if log == nil {
		log = slog.Default()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Warn("sweep upload dir", "dir", dir, "err", err)
		}
		return res
	}
	store := filestore.New(dir)
	infos := map[string]bool{}
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".info"); ok && !e.IsDir() {
			infos[id] = true
		}
	}
	stale := func(e os.DirEntry) bool {
		fi, err := e.Info()
		return err == nil && now.Sub(fi.ModTime()) > maxAge
	}
	for _, e := range entries {
		if ctx.Err() != nil || e.IsDir() {
			continue
		}
		name := e.Name()
		if id, ok := strings.CutSuffix(name, ".info"); ok {
			up, err := store.GetUpload(ctx, id)
			if err != nil { // data file missing or info unreadable: nothing resumable
				if stale(e) {
					removeFile(log, filepath.Join(dir, name))
					res.Stale++
				}
				continue
			}
			info, err := up.GetInfo(ctx)
			if err != nil {
				continue
			}
			completed := !info.SizeIsDeferred && info.Offset == info.Size
			if !completed && !stale(e) {
				continue
			}
			if err := store.AsTerminatableUpload(up).Terminate(ctx); err != nil {
				log.Warn("terminate upload", "upload_id", id, "err", err)
				continue
			}
			if completed {
				res.Completed++
			} else {
				res.Stale++
			}
		} else if !infos[name] && stale(e) { // stray data file
			removeFile(log, filepath.Join(dir, name))
			res.Stale++
		}
	}
	if res.Completed+res.Stale > 0 {
		log.Warn("removed abandoned uploads from the tmp dir", "dir", dir,
			"completed_not_ingested", res.Completed, "stale_partial", res.Stale)
	}
	return res
}

func removeFile(log *slog.Logger, p string) {
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warn("remove file", "path", p, "err", err)
	}
}
