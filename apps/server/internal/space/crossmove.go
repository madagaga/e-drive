package space

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"lukechampine.com/blake3"

	"e-drive/internal/domain"
	"e-drive/internal/inbox"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
)

// Moving files and folders to another space.
//
// A space is a separate datasource with its own index database, so a move between two spaces cannot be a rename: the
// content is copied, verified, and the source removed. What makes it a *move* rather than a copy plus a delete is that
// the nodes keep their identity. Identity is the node uuid, and everything that hangs on it:
//
//   - in the system database, rows keyed by (space id, node uuid): album membership and covers, public links, peer
//     grants, duplicate reviews, applied albums. They are repointed to the destination space in one transaction
//     (domain.Rehomer).
//   - in the per-space database, rows keyed by the node uuid: favourites, media rows (taken date, rotation, the
//     cached derivatives are keyed by content so they stay valid), sidecar metadata, hidden/archived flags, extracted
//     text, fingerprints, archived versions. They are copied to the destination database (domain.IdentityStore) and
//     deleted from the source.
//   - the node row itself: the destination node is created with the uuid of the source one (NodeStore.SetUUID; uuids
//     are unique per database, not across databases, so there is no clash).
//
// The work is a persisted job (domain.MoveJob) resumed at startup. Each file goes through two phases recorded in
// move_job_files: "copying" (the destination path is reserved) then "copied" (the copy is verified, registered with
// its identity; only the removal of the source is left). Every step is idempotent, so a job interrupted anywhere picks
// up its own work: a file whose source is gone is done, a "copied" file only loses its source, a "copying" file is
// copied again over its own partial destination. The source is removed only after the destination was read back and
// its size and BLAKE3 hash matched, and only if the source still is what was copied.

// Codes of the errors and notes of a move job (see domain.MoveJob.ErrorCode).
const (
	// MoveCodeSomeFailed: some files could not be moved and stay in the source; param count.
	MoveCodeSomeFailed = "move.someFailed"
	// MoveCodeUnavailable: a space went offline, became read-only or full; param error.
	MoveCodeUnavailable = "move.unavailable"
	// MoveCodeInterrupted: the job could not be resumed after a restart; param error.
	MoveCodeInterrupted = "move.interrupted"
)

const (
	someFailedText   = " files could not be moved"
	interruptedText  = "interrupted by a restart and could not be resumed: "
	moveListedJobs   = 100
	moveKeepFor      = 30 * 24 * time.Hour
	moveFlushEvery   = 2 * time.Second
	moveMaxSuffix    = 10000
	moveNotifyKind   = "move"
	moveHashBufBytes = 256 << 10
)

// CrossMoveRequest asks to move entries of one space into a folder of another.
type CrossMoveRequest struct {
	// Paths are the logical paths of the entries to move (files or folders).
	Paths []string
	// DestSpaceID and DestPath name the destination folder.
	DestSpaceID string
	DestPath    string
	// Origin is domain.MoveOriginInbox when the move is the acceptance of an inbox item ("" for a manual move).
	Origin string
}

type liveMove struct {
	cancel   context.CancelFunc
	canceled bool // by the user (as opposed to the server stopping)
}

type moveRegistry struct {
	mu   sync.Mutex
	live map[string]*liveMove
	bg   context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup
	// run lets one job work at a time: a move reads and writes whole trees, two at once would only fight for the disks.
	run sync.Mutex
}

func (r *moveRegistry) background() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bg == nil {
		r.bg, r.stop = context.WithCancel(context.Background())
	}
	return r.bg
}

// CloseMoves stops the running moves (the server is stopping) and waits for them. Their jobs stay running in the
// database and are resumed at the next start.
func (s *Service) CloseMoves() {
	s.moves.mu.Lock()
	stop := s.moves.stop
	s.moves.mu.Unlock()
	if stop != nil {
		stop()
	}
	s.moves.wg.Wait()
}

func (s *Service) moveStore() (domain.MoveJobStore, error) {
	if s.cfg.Moves == nil {
		return nil, fmt.Errorf("moving between spaces is not available: %w", domain.ErrInvalid)
	}
	return s.cfg.Moves, nil
}

// StartMove starts moving entries of space srcID into a folder of another space, in the background, and returns the
// job. Names already taken in the destination folder get a " (n)" suffix. The checks that can be made at once are
// made here: both spaces must be active and writable, the destination folder and the sources must exist.
func (s *Service) StartMove(ctx context.Context, srcID string, req CrossMoveRequest) (domain.MoveJob, error) {
	store, err := s.moveStore()
	if err != nil {
		return domain.MoveJob{}, err
	}
	if req.DestSpaceID == "" || req.DestSpaceID == srcID {
		return domain.MoveJob{}, fmt.Errorf("the destination must be another space: %w", domain.ErrInvalid)
	}
	if len(req.Paths) == 0 {
		return domain.MoveJob{}, fmt.Errorf("nothing to move: %w", domain.ErrInvalid)
	}
	destDir, err := NormalizePath(req.DestPath)
	if err != nil {
		return domain.MoveJob{}, err
	}
	if reserved(destDir) {
		return domain.MoveJob{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
	}
	_, srcDrv, _, err := s.openWritable(ctx, srcID)
	if err != nil {
		return domain.MoveJob{}, err
	}
	_, destDrv, _, err := s.checkWritable(ctx, req.DestSpaceID, destDir)
	if err != nil {
		return domain.MoveJob{}, err
	}
	var items []domain.MoveItem
	taken := map[string]bool{}
	for _, raw := range req.Paths {
		p, err := NormalizePath(raw)
		if err != nil {
			return domain.MoveJob{}, err
		}
		if p == "" || reserved(p) {
			return domain.MoveJob{}, fmt.Errorf("%q cannot be moved: %w", raw, domain.ErrInvalid)
		}
		for _, it := range items {
			if fp, fi := foldName(p), foldName(it.Path); fp == fi || strings.HasPrefix(fp, fi+"/") || strings.HasPrefix(fi, fp+"/") {
				return domain.MoveJob{}, fmt.Errorf("%q and %q overlap: %w", p, it.Path, domain.ErrInvalid)
			}
		}
		if _, err := srcDrv.Stat(ctx, p); err != nil {
			return domain.MoveJob{}, fmt.Errorf("source %q: %w", p, err)
		}
		_, name := splitPath(p)
		dest, err := freeName(ctx, destDrv, destDir, name, taken)
		if err != nil {
			return domain.MoveJob{}, err
		}
		taken[foldName(dest)] = true
		items = append(items, domain.MoveItem{Path: p, DestName: dest})
	}
	id, err := newID()
	if err != nil {
		return domain.MoveJob{}, err
	}
	now := s.cfg.Now().UTC()
	job := domain.MoveJob{
		ID: id, SrcSpaceID: srcID, DestSpaceID: req.DestSpaceID, DestPath: destDir, Items: items, State: domain.MoveQueued,
		Origin: req.Origin, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.CreateMoveJob(ctx, job); err != nil {
		return domain.MoveJob{}, err
	}
	s.launchMove(job)
	return job, nil
}

// freeName returns name, or name with a " (n)" suffix, such that no entry of dir (nor a name in taken) is called the
// same, ignoring case.
func freeName(ctx context.Context, drv storage.Driver, dir, name string, taken map[string]bool) (string, error) {
	for i := 0; i <= moveMaxSuffix; i++ {
		cand := suffixed(name, i)
		if taken[foldName(cand)] {
			continue
		}
		if _, err := drv.Stat(ctx, path.Join(dir, cand)); err == nil {
			continue
		} else if !storage.IsNotFound(err) {
			return "", err
		}
		if err := checkCaseCollision(ctx, drv, dir, cand); err != nil {
			if errors.Is(err, domain.ErrCaseCollision) {
				continue
			}
			return "", err
		}
		return cand, nil
	}
	return "", fmt.Errorf("no free name for %q: %w", name, domain.ErrConflict)
}

// GetMoveJob returns a job.
func (s *Service) GetMoveJob(ctx context.Context, id string) (domain.MoveJob, error) {
	store, err := s.moveStore()
	if err != nil {
		return domain.MoveJob{}, err
	}
	return store.GetMoveJob(ctx, id)
}

// ListMoveJobs returns the newest jobs first.
func (s *Service) ListMoveJobs(ctx context.Context) ([]domain.MoveJob, error) {
	store, err := s.moveStore()
	if err != nil {
		return nil, err
	}
	return store.ListMoveJobs(ctx, moveListedJobs)
}

// PruneMoves drops the finished jobs older than a month.
func (s *Service) PruneMoves(ctx context.Context) error {
	store, err := s.moveStore()
	if err != nil {
		return nil // nothing to prune
	}
	_, err = store.PruneMoveJobs(ctx, s.cfg.Now().Add(-moveKeepFor))
	return err
}

// CancelMove stops a running or queued job. What was already moved stays moved; the rest stays in the source.
func (s *Service) CancelMove(ctx context.Context, id string) (domain.MoveJob, error) {
	store, err := s.moveStore()
	if err != nil {
		return domain.MoveJob{}, err
	}
	j, err := store.GetMoveJob(ctx, id)
	if err != nil {
		return j, err
	}
	if !j.Active() {
		return j, fmt.Errorf("move job is already %s: %w", j.State, domain.ErrConflict)
	}
	s.moves.mu.Lock()
	lm := s.moves.live[id]
	if lm != nil {
		lm.canceled = true
	}
	s.moves.mu.Unlock()
	if lm == nil { // not running in this process
		now := s.cfg.Now().UTC()
		j.State, j.UpdatedAt, j.FinishedAt = domain.MoveCanceled, now, &now
		return j, store.UpdateMoveJob(ctx, j)
	}
	lm.cancel()
	return j, nil
}

// ResumeMoves restarts the jobs a restart interrupted. A job whose spaces are gone is marked failed.
func (s *Service) ResumeMoves(ctx context.Context) error {
	store, err := s.moveStore()
	if err != nil {
		return nil
	}
	jobs, err := store.UnfinishedMoveJobs(ctx)
	if err != nil {
		return err
	}
	for _, j := range jobs {
		s.moves.mu.Lock()
		_, running := s.moves.live[j.ID]
		s.moves.mu.Unlock()
		if running {
			continue
		}
		s.cfg.Log.Info("resuming a move between spaces", "job", j.ID, "src", j.SrcSpaceID, "dest", j.DestSpaceID)
		s.launchMove(j)
	}
	return nil
}

func (s *Service) launchMove(job domain.MoveJob) {
	bg := s.moves.background()
	jctx, cancel := context.WithCancel(bg)
	s.moves.mu.Lock()
	if s.moves.live == nil {
		s.moves.live = map[string]*liveMove{}
	}
	if bg.Err() != nil { // closing: the job stays as it is and is resumed later
		s.moves.mu.Unlock()
		cancel()
		return
	}
	lm := &liveMove{cancel: cancel}
	s.moves.live[job.ID] = lm
	s.moves.wg.Add(1)
	s.moves.mu.Unlock()
	go func() {
		defer s.moves.wg.Done()
		defer func() {
			s.moves.mu.Lock()
			delete(s.moves.live, job.ID)
			s.moves.mu.Unlock()
			cancel()
		}()
		s.moves.run.Lock()
		defer s.moves.run.Unlock()
		s.runMove(jctx, lm, job)
	}()
}

// moveRun is the state of one running job.
type moveRun struct {
	s       *Service
	job     domain.MoveJob
	store   domain.MoveJobStore
	flushed time.Time
	// fatal is the first error that makes going on pointless (a space offline, read-only or full).
	fatal error
}

func (r *moveRun) persist() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.s.moves.background()), 10*time.Second)
	defer cancel()
	r.job.UpdatedAt = r.s.cfg.Now().UTC()
	if err := r.store.UpdateMoveJob(ctx, r.job); err != nil {
		r.s.cfg.Log.Warn("saving a move job failed", "job", r.job.ID, "err", err)
	}
}

func (r *moveRun) tick() {
	if now := r.s.cfg.Now(); now.Sub(r.flushed) >= moveFlushEvery {
		r.flushed = now
		r.persist()
	}
}

func isFatalMove(err error) bool {
	return errors.Is(err, domain.ErrOffline) || errors.Is(err, domain.ErrReadOnly) || errors.Is(err, domain.ErrSuspended) ||
		errors.Is(err, syscall.ENOSPC)
}

func (s *Service) runMove(ctx context.Context, lm *liveMove, job domain.MoveJob) {
	r := &moveRun{s: s, job: job, store: s.cfg.Moves, flushed: s.cfg.Now()}
	r.job.State = domain.MoveRunning
	r.persist()
	for _, it := range job.Items {
		if ctx.Err() != nil || r.fatal != nil {
			break
		}
		if err := r.moveEntry(ctx, it.Path, job.DestPath, it.DestName, true); err != nil && ctx.Err() == nil {
			if isFatalMove(err) {
				r.fatal = err
			} else {
				r.s.cfg.Log.Warn("cannot move an entry to another space", "job", job.ID, "path", it.Path, "err", err)
				r.job.Failed++
			}
		}
	}
	s.finishMove(ctx, lm, r)
}

func (s *Service) finishMove(ctx context.Context, lm *liveMove, r *moveRun) {
	j := &r.job
	s.moves.mu.Lock()
	canceled := lm.canceled
	s.moves.mu.Unlock()
	now := s.cfg.Now().UTC()
	switch {
	case ctx.Err() != nil && !canceled:
		// The server is stopping: the job stays running and is resumed at the next start.
		r.persist()
		return
	case canceled:
		j.State, j.FinishedAt = domain.MoveCanceled, &now
	case r.fatal != nil:
		j.State, j.FinishedAt = domain.MoveFailed, &now
		j.Error, j.ErrorCode, j.ErrorParams = r.fatal.Error(), MoveCodeUnavailable, map[string]any{"error": r.fatal.Error()}
	case j.Failed > 0:
		j.State, j.FinishedAt = domain.MoveDone, &now
		j.Error, j.ErrorCode, j.ErrorParams = strconv.Itoa(j.Failed)+someFailedText, MoveCodeSomeFailed, map[string]any{"count": j.Failed}
	default:
		j.State, j.FinishedAt = domain.MoveDone, &now
	}
	r.persist()
	s.cfg.Log.Info("move between spaces finished", "job", j.ID, "state", j.State, "files", j.Files, "folders", j.Folders, "failed", j.Failed)
	if s.cfg.Notify == nil || j.State == domain.MoveCanceled {
		return
	}
	n := domain.Notification{
		Kind: "move.done", Severity: domain.SeverityInfo, Link: "/",
		Title: "Move finished", Body: fmt.Sprintf("%d files moved to another space.", j.Files),
		Code: "move.done", Params: map[string]any{"files": j.Files, "folders": j.Folders},
	}
	if j.State == domain.MoveFailed || j.Failed > 0 {
		n.Kind, n.Code, n.Severity = "move.failed", "move.failed", domain.SeverityWarning
		n.Title = "Move incomplete"
		n.Body = fmt.Sprintf("%d files moved, %d could not be moved and stay where they were.", j.Files, j.Failed)
		n.Params = map[string]any{"files": j.Files, "failed": j.Failed}
		if j.State == domain.MoveFailed {
			n.Severity = domain.SeverityError
			n.Body = "The move stopped: " + j.Error
			n.Params = map[string]any{"files": j.Files, "error": j.Error}
		}
	}
	s.cfg.Notify(context.WithoutCancel(ctx), n)
}

// moveEntry moves one file or folder (srcPath of the source space) into the destination folder destDir under
// destName. top marks the entries the user chose, as opposed to their content.
func (r *moveRun) moveEntry(ctx context.Context, srcPath, destDir, destName string, top bool) error {
	srcDrv, err := r.s.driver(ctx, r.job.SrcSpaceID)
	if err != nil {
		return err
	}
	obj, err := srcDrv.Stat(ctx, srcPath)
	if storage.IsNotFound(err) {
		return nil // already moved by an earlier run
	}
	if err != nil {
		return err
	}
	if obj.IsDir {
		return r.moveFolder(ctx, srcDrv, srcPath, path.Join(destDir, destName), top)
	}
	return r.moveFile(ctx, srcDrv, obj, srcPath, destDir, destName, top)
}

// driver returns the driver of a space.
func (s *Service) driver(ctx context.Context, id string) (storage.Driver, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.cfg.Drivers(sp)
}

func (r *moveRun) moveFolder(ctx context.Context, srcDrv storage.Driver, srcPath, destPath string, top bool) error {
	// The folder first: it keeps the uuid of the source folder, so that what points at it (shares, applied albums)
	// can follow, and the files below it find their parent.
	srcUUID, err := r.ensureDestFolder(ctx, srcPath, destPath)
	if err != nil {
		return err
	}
	failed := 0
	cursor := ""
	for {
		kids, next, err := srcDrv.List(ctx, srcPath, cursor)
		if err != nil {
			return err
		}
		for _, k := range kids {
			if err := ctx.Err(); err != nil {
				return err
			}
			if r.fatal != nil {
				return r.fatal
			}
			if err := r.moveEntry(ctx, srcPath+"/"+k.Name, destPath, k.Name, false); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if isFatalMove(err) {
					r.fatal = err
					return err
				}
				r.s.cfg.Log.Warn("cannot move a file to another space", "job", r.job.ID, "path", srcPath+"/"+k.Name, "err", err)
				r.job.Failed++
				failed++
			}
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if failed > 0 {
		return nil // the folder stays in the source with what could not move
	}
	return r.finishFolder(ctx, srcDrv, srcPath, srcUUID)
}

// ensureDestFolder creates the destination folder (idempotent) with the uuid of the source folder and returns that
// uuid ("" when the source folder is not indexed).
func (r *moveRun) ensureDestFolder(ctx context.Context, srcPath, destPath string) (string, error) {
	_, srcNS, err := r.s.spaceNodes(ctx, r.job.SrcSpaceID)
	if err != nil {
		return "", err
	}
	srcUUID := ""
	if n, err := scan.Lookup(ctx, srcNS, srcPath); err == nil {
		srcUUID = n.UUID
	}
	_, destDrv, destNS, release, err := r.s.beginMutationMode(ctx, r.job.DestSpaceID, "move", lockPatient)
	if err != nil {
		return "", err
	}
	defer release()
	if err := destDrv.Mkdir(ctx, destPath); err != nil && !errors.Is(err, domain.ErrConflict) {
		return "", fmt.Errorf("create folder %q: %w", destPath, err)
	}
	n, err := scan.EnsureDir(ctx, destNS, destDrv, destPath)
	if err != nil {
		return "", fmt.Errorf("index folder %q: %w", destPath, err)
	}
	if srcUUID != "" && n.UUID != srcUUID {
		if err := destNS.SetUUID(ctx, n.ID, srcUUID); err != nil {
			// The uuid is taken here by another node (should not happen): the folder gets a new identity.
			r.s.cfg.Log.Warn("a folder cannot keep its identity in the other space", "path", destPath, "err", err)
			return "", nil
		}
	}
	return srcUUID, nil
}

// finishFolder removes the emptied source folder and hands over the references to it.
func (r *moveRun) finishFolder(ctx context.Context, srcDrv storage.Driver, srcPath, uuid string) error {
	if uuid != "" && r.s.cfg.Rehome != nil {
		if err := r.s.cfg.Rehome.RehomeNode(ctx, r.job.SrcSpaceID, r.job.DestSpaceID, uuid); err != nil {
			return err
		}
	}
	_, drv, ns, release, err := r.s.beginMutationMode(ctx, r.job.SrcSpaceID, "move", lockPatient)
	if err != nil {
		return err
	}
	defer release()
	if err := drv.Remove(ctx, srcPath); err != nil && !storage.IsNotFound(err) {
		// Something appeared in it since (a file the listing did not show): leave the folder, nothing is lost.
		r.s.cfg.Log.Warn("a moved folder could not be removed from the source", "path", srcPath, "err", err)
		return nil
	}
	if n, err := scan.Lookup(ctx, ns, srcPath); err == nil {
		if err := ns.DeleteMany(ctx, []int64{n.ID}); err != nil {
			return err
		}
		if err := ns.DeleteIdentity(ctx, n.UUID); err != nil {
			return err
		}
	}
	r.job.Folders++
	r.tick()
	return nil
}

// spaceNodes opens the index of a space without any check (reads only).
func (s *Service) spaceNodes(ctx context.Context, id string) (domain.Space, domain.NodeStore, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return sp, nil, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	return sp, ns, err
}

func (r *moveRun) moveFile(ctx context.Context, srcDrv storage.Driver, obj storage.Object, srcPath, destDir, destName string, top bool) error {
	rec, err := r.store.GetMoveFile(ctx, r.job.ID, srcPath)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err != nil { // first time: reserve the destination path
		_, destDrv, err := r.s.spaceDriver(ctx, r.job.DestSpaceID)
		if err != nil {
			return err
		}
		name, err := freeName(ctx, destDrv, destDir, destName, nil)
		if err != nil {
			return err
		}
		rec = domain.MoveFile{JobID: r.job.ID, SrcPath: srcPath, DestPath: path.Join(destDir, name), Phase: domain.MovePhaseCopying}
		if err := r.store.PutMoveFile(ctx, rec); err != nil {
			return err
		}
	}
	if rec.Phase == domain.MovePhaseCopying {
		if rec, err = r.copyFile(ctx, srcDrv, obj, rec, destDir, top); err != nil {
			return err
		}
	}
	return r.removeSource(ctx, srcDrv, rec)
}

func (s *Service) spaceDriver(ctx context.Context, id string) (domain.Space, storage.Driver, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return sp, nil, err
	}
	drv, err := s.cfg.Drivers(sp)
	return sp, drv, err
}

// copyFile streams the source to its reserved destination (replacing a partial copy of an earlier run), reads the
// destination back to verify it, then registers it in the destination index with the identity of the source.
func (r *moveRun) copyFile(ctx context.Context, srcDrv storage.Driver, obj storage.Object, rec domain.MoveFile, destDir string, top bool) (domain.MoveFile, error) {
	// Fail early and clearly when the destination is not writable (offline, read-only).
	if _, _, _, err := r.s.checkWritable(ctx, r.job.DestSpaceID, destDir); err != nil {
		return rec, err
	}
	_, destDrv, err := r.s.spaceDriver(ctx, r.job.DestSpaceID)
	if err != nil {
		return rec, err
	}
	f, _, err := srcDrv.Open(ctx, rec.SrcPath)
	if err != nil {
		return rec, err
	}
	h := blake3.New(32, nil)
	_, err = destDrv.Create(ctx, rec.DestPath, io.TeeReader(f, h), obj.Size)
	f.Close()
	if err != nil {
		return rec, fmt.Errorf("copy %q: %w", rec.SrcPath, err)
	}
	want := hex.EncodeToString(h.Sum(nil))
	// Keep the modification time of the source: it is part of the identity of a photo or a document, and it is how
	// the removal of the source checks that nothing changed.
	if lp, ok := destDrv.(storage.LocalPather); ok {
		if abs, err := lp.LocalPath(rec.DestPath); err == nil {
			_ = os.Chtimes(abs, obj.ModTime, obj.ModTime)
		}
	}
	got, err := hashFile(ctx, destDrv, rec.DestPath, obj.Size)
	if err != nil || got != want {
		_ = destDrv.Remove(ctx, rec.DestPath)
		if err == nil {
			err = errors.New("the copy does not match the source")
		}
		return rec, fmt.Errorf("verify %q: %w", rec.DestPath, err)
	}
	if err := r.register(ctx, destDrv, obj, rec, top); err != nil {
		return rec, err
	}
	rec.Phase, rec.Size, rec.Mtime, rec.Hash = domain.MovePhaseCopied, obj.Size, obj.ModTime.UnixNano(), want
	if err := r.store.PutMoveFile(ctx, rec); err != nil {
		return rec, err
	}
	return rec, nil
}

// register indexes the verified copy in the destination space with the uuid and the rows of the source node, and
// repoints the system database at it.
func (r *moveRun) register(ctx context.Context, destDrv storage.Driver, srcObj storage.Object, rec domain.MoveFile, top bool) error {
	_, srcNS, err := r.s.spaceNodes(ctx, r.job.SrcSpaceID)
	if err != nil {
		return err
	}
	srcNode, lookupErr := scan.Lookup(ctx, srcNS, rec.SrcPath)
	var ident domain.NodeIdentity
	if lookupErr == nil {
		if ident, err = srcNS.ExportIdentity(ctx, srcNode.UUID); err != nil {
			return err
		}
	}
	sp, drv, destNS, release, err := r.s.beginMutationMode(ctx, r.job.DestSpaceID, "move", lockPatient)
	if err != nil {
		return err
	}
	defer release()
	destObj, err := drv.Stat(ctx, rec.DestPath)
	if err != nil {
		return err
	}
	destDir, name := splitPath(rec.DestPath)
	parent, err := scan.EnsureDir(ctx, destNS, drv, destDir)
	if err != nil {
		return err
	}
	n := domain.Node{ParentID: &parent.ID, Kind: domain.KindFile, Name: name, Size: destObj.Size, Mtime: destObj.ModTime, FileID: destObj.FileID}
	if n.FileID == "" {
		n.QuickHash, _ = scan.QuickHash(ctx, drv, rec.DestPath, destObj.Size)
	}
	node, _, err := destNS.Upsert(ctx, n)
	if err != nil {
		return fmt.Errorf("index %q: %w", rec.DestPath, err)
	}
	if lookupErr == nil {
		if node.UUID != srcNode.UUID {
			err = destNS.SetUUID(ctx, node.ID, srcNode.UUID)
		}
		if err == nil {
			ident.UUID = srcNode.UUID
			if err = destNS.ImportIdentity(ctx, ident); err == nil && r.s.cfg.Rehome != nil {
				err = r.s.cfg.Rehome.RehomeNode(ctx, r.job.SrcSpaceID, r.job.DestSpaceID, srcNode.UUID)
			}
			if err == nil {
				node.UUID = srcNode.UUID
			}
		}
		if err != nil {
			return fmt.Errorf("transfer the identity of %q: %w", rec.SrcPath, err)
		}
		if err := r.copyVersions(ctx, ident, sp.ID); err != nil {
			r.s.cfg.Log.Warn("the archived versions of a moved file could not be copied", "path", rec.SrcPath, "err", err)
		}
	}
	if top && lookupErr == nil {
		r.journal(ctx, srcNS, destNS, srcNode, node, parent)
	}
	if r.s.cfg.MediaKick != nil {
		r.s.cfg.MediaKick(sp.ID)
	}
	if r.s.cfg.TextKick != nil {
		r.s.cfg.TextKick(sp.ID)
	}
	return nil
}

// copyVersions copies the blobs of the archived versions of a moved file (their rows travelled with the identity;
// the blobs live outside the spaces, under spaces-data/<space id>/).
func (r *moveRun) copyVersions(ctx context.Context, ident domain.NodeIdentity, destSpaceID string) error {
	for _, row := range ident.Rows["file_versions"] {
		rel, _ := row["storage_path"].(string)
		if rel == "" {
			continue
		}
		from := r.s.versionBlob(r.job.SrcSpaceID, domain.FileVersion{StoragePath: rel})
		to := r.s.versionBlob(destSpaceID, domain.FileVersion{StoragePath: rel})
		if err := copyLocalFile(ctx, from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyLocalFile(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, ctxReader{ctx, in})
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// journal records the move of a file the user chose in the move journal of the destination space, so that it feeds
// the suggestions there. Best effort.
func (r *moveRun) journal(ctx context.Context, srcNS, destNS domain.NodeStore, src, dst, destParent domain.Node) {
	origin := domain.MoveOriginManual
	if r.job.Origin == domain.MoveOriginInbox {
		origin = domain.MoveOriginInbox
	}
	from := ""
	if src.ParentID != nil {
		if ps, err := srcNS.GetNodes(ctx, []int64{*src.ParentID}); err == nil && len(ps) == 1 {
			from = ps[0].UUID
		}
	}
	if from == "" {
		return
	}
	err := destNS.AddMoveEvent(ctx, domain.MoveEvent{
		NodeUUID: dst.UUID, FromParent: from, ToParent: destParent.UUID, Name: dst.Name, Ext: inbox.Ext(dst.Name),
		Origin: origin, CreatedAt: r.s.cfg.Now().UTC(), FromName: src.Name,
	})
	if err != nil {
		r.s.cfg.Log.Warn("cannot journal a move between spaces", "node", dst.UUID, "err", err)
	}
}

// removeSource deletes a file of the source space once its copy is verified and registered, provided that the source
// is still what was copied (same size and modification time): a file modified meanwhile is left alone and counted as
// not moved.
func (r *moveRun) removeSource(ctx context.Context, srcDrv storage.Driver, rec domain.MoveFile) error {
	_, drv, ns, release, err := r.s.beginMutationMode(ctx, r.job.SrcSpaceID, "move", lockPatient)
	if err != nil {
		return err
	}
	defer release()
	cur, err := drv.Stat(ctx, rec.SrcPath)
	if storage.IsNotFound(err) { // removed by an earlier run, before it could note it
		r.job.Files++
		r.job.Bytes += rec.Size
		r.tick()
		return r.dropSourceRows(ctx, ns, rec.SrcPath)
	}
	if err != nil {
		return err
	}
	if cur.Size != rec.Size || cur.ModTime.UnixNano() != rec.Mtime {
		return fmt.Errorf("%q changed while it was being moved, it stays where it is: %w", rec.SrcPath, domain.ErrConflict)
	}
	if err := drv.Remove(ctx, rec.SrcPath); err != nil && !storage.IsNotFound(err) {
		return fmt.Errorf("remove the source %q: %w", rec.SrcPath, err)
	}
	if err := r.dropSourceRows(ctx, ns, rec.SrcPath); err != nil {
		return err
	}
	r.job.Files++
	r.job.Bytes += rec.Size
	r.tick()
	return nil
}

// dropSourceRows removes the node and its rows from the source index (the identity lives in the destination now).
func (r *moveRun) dropSourceRows(ctx context.Context, ns domain.NodeStore, srcPath string) error {
	n, err := scan.Lookup(ctx, ns, srcPath)
	if err != nil {
		return nil // not indexed (or already gone)
	}
	if err := ns.DeleteIdentity(ctx, n.UUID); err != nil {
		return err
	}
	return ns.DeleteMany(ctx, []int64{n.ID})
}

// hashFile returns the hex BLAKE3 of a file, streamed. size is the expected length.
func hashFile(ctx context.Context, drv storage.Driver, p string, size int64) (string, error) {
	rc, err := drv.OpenRange(ctx, p, 0, -1)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	h := blake3.New(32, nil)
	n, err := io.CopyBuffer(h, ctxReader{ctx, rc}, make([]byte, moveHashBufBytes))
	if err != nil {
		return "", fmt.Errorf("read %q: %w", p, err)
	}
	if n != size {
		return "", fmt.Errorf("%q has %d bytes, expected %d", p, n, size)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// MoveErrorCode gives the stable code and parameters of the text a move job carries when the service wrote it
// itself; it returns "" for the free text of an underlying error.
func MoveErrorCode(text string) (code string, params map[string]any) {
	if n, ok := strings.CutSuffix(text, someFailedText); ok {
		if count, err := strconv.Atoi(n); err == nil {
			return MoveCodeSomeFailed, map[string]any{"count": count}
		}
	}
	if why, ok := strings.CutPrefix(text, interruptedText); ok {
		return MoveCodeInterrupted, map[string]any{"error": why}
	}
	return "", nil
}
