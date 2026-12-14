package albums

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/space"
)

// "Apply" turns a virtual album into a real folder: the files of the album are MOVED (never copied) into a
// destination folder of one space. A move through the space service keeps the identity (uuid) of a file, so
// favourites, the other albums and the shared links stay valid. Collisions get a " (n)" suffix, nothing is
// overwritten. Every move is journaled in the move journal of the space with a batch id, which makes the
// run undoable.
//
// Decisions:
//   - the virtual album is kept as it is; the run is remembered (album_applies) so that the album can show
//     "Applied to <folder>" with a link, and so that the run can be undone;
//   - a file moves only inside its own space: moving between spaces is not supported (domain.ErrCrossSpace),
//     so the items of the album that live in another space than the destination are skipped and reported;
//   - the run is a background job (one at a time) with a progress that is polled.

// Files is what Apply needs from the space service.
type Files interface {
	Mkdir(ctx context.Context, id, parentPath, name string, allowCaseCollision bool) (domain.Node, error)
	MoveFree(ctx context.Context, id string, req space.MoveRequest) (space.MoveResult, error)
	MoveBack(ctx context.Context, id, path, destFolder string, name *string) (space.MoveResult, error)
	// TrashEmptyFolder trashes a folder only when nothing is in it (domain.ErrConflict otherwise).
	TrashEmptyFolder(ctx context.Context, id, p string) (domain.TrashItem, error)
}

// maxJobErrors bounds the failures listed in the report of a job.
const maxJobErrors = 100

// SourceFolder is a folder the files of an album would leave.
type SourceFolder struct {
	Path  string // "" for the root of the space
	Count int
}

// Preview is what applying an album to a folder would do.
type Preview struct {
	SpaceID string
	// Path is the normalized destination folder ("" for the root of the space).
	Path string
	// DestExists is false when the folder would be created.
	DestExists bool
	// Movable is the number of files that would be moved.
	Movable int
	// Sources lists the folders they leave, the largest first.
	Sources []SourceFolder
	// AlreadyThere files are already directly in the destination folder; OtherSpace files live in another
	// space (not moved); Missing files cannot be read any more.
	AlreadyThere, OtherSpace, Missing int
}

type planned struct{ uuid string }

type plan struct {
	preview Preview
	sp      domain.Space
	ns      domain.NodeStore
	items   []planned
}

func (s *Service) makePlan(ctx context.Context, albumID, spaceID, destPath string) (*plan, error) {
	if s.cfg.Files == nil {
		return nil, fmt.Errorf("applying an album is not available: %w", domain.ErrInvalid)
	}
	if _, err := s.cfg.Store.GetAlbum(ctx, albumID); err != nil {
		return nil, err
	}
	dest, err := space.NormalizePath(destPath)
	if err != nil {
		return nil, err
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	if sp.Status != domain.SpaceActive {
		return nil, fmt.Errorf("space %q is %s: %w", sp.Name, sp.Status, domain.ErrConflict)
	}
	if sp.IsReadOnly() {
		return nil, fmt.Errorf("space %q is read-only: %w", sp.Name, domain.ErrReadOnly)
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return nil, err
	}
	p := &plan{sp: sp, ns: ns, preview: Preview{SpaceID: spaceID, Path: dest, DestExists: true}}
	if dest != "" {
		f, err := scan.Lookup(ctx, ns, dest)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			p.preview.DestExists = false
		case err != nil:
			return nil, err
		case !f.IsFolder():
			return nil, fmt.Errorf("destination %q is not a folder: %w", dest, domain.ErrInvalid)
		}
	}
	refs, err := s.cfg.Store.AlbumItems(ctx, albumID)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, ref := range refs {
		if ref.SpaceID != spaceID {
			p.preview.OtherSpace++
			continue
		}
		node, np, err := ns.NodeByUUID(ctx, ref.NodeUUID)
		if err != nil || node.Kind != domain.KindFile {
			p.preview.Missing++
			continue
		}
		dir := path.Dir(np)
		if dir == "." {
			dir = ""
		}
		if strings.EqualFold(dir, dest) {
			p.preview.AlreadyThere++
			continue
		}
		counts[dir]++
		p.items = append(p.items, planned{uuid: ref.NodeUUID})
	}
	p.preview.Movable = len(p.items)
	for dir, n := range counts {
		p.preview.Sources = append(p.preview.Sources, SourceFolder{Path: dir, Count: n})
	}
	sort.Slice(p.preview.Sources, func(i, j int) bool {
		a, b := p.preview.Sources[i], p.preview.Sources[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return strings.ToLower(a.Path) < strings.ToLower(b.Path)
	})
	return p, nil
}

// PreviewApply says what applying the album to the folder destPath of a space would do. It changes nothing.
func (s *Service) PreviewApply(ctx context.Context, albumID, spaceID, destPath string) (Preview, error) {
	p, err := s.makePlan(ctx, albumID, spaceID, destPath)
	if err != nil {
		return Preview{}, err
	}
	return p.preview, nil
}

// JobError is a file that could not be moved.
type JobError struct {
	Name    string
	Message string
	// Err is the cause behind Message (nil for a job read back from the database): the API derives the error code from it.
	Err error
}

// Job statuses.
const (
	JobRunning = "running"
	JobDone    = "done"
)

// Job is the progress, then the report, of an apply run.
type Job struct {
	ID       string
	AlbumID  string
	SpaceID  string
	DestPath string
	Status   string
	// Total is the number of files to move; Done the number handled so far.
	Total, Done int
	Moved       int
	// Skipped covers the files that were not moved on purpose: already in the folder, in another space, gone.
	Skipped    int
	Failed     int
	Errors     []JobError
	StartedAt  time.Time
	FinishedAt *time.Time
}

type jobs struct {
	mu   sync.Mutex
	last map[string]*Job // by album id: the running job, else the last finished one
	busy bool
}

func (j *jobs) snapshot(id string) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	cur := j.last[id]
	if cur == nil {
		return nil
	}
	c := *cur
	c.Errors = append([]JobError(nil), cur.Errors...)
	return &c
}

func (j *jobs) update(id string, fn func(*Job)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn(j.last[id])
}

// Apply starts moving the files of the album into the folder destPath of a space (created when missing) and
// returns the job at once; read its progress with Status. Only one run is active at a time
// (domain.ErrConflict).
func (s *Service) Apply(ctx context.Context, albumID, spaceID, destPath string) (Job, error) {
	p, err := s.makePlan(ctx, albumID, spaceID, destPath)
	if err != nil {
		return Job{}, err
	}
	s.jobs.mu.Lock()
	if s.jobs.busy {
		s.jobs.mu.Unlock()
		return Job{}, fmt.Errorf("another album is being applied: %w", domain.ErrConflict)
	}
	s.jobs.busy = true
	s.jobs.mu.Unlock()
	release := func() { s.jobs.mu.Lock(); s.jobs.busy = false; s.jobs.mu.Unlock() }

	destUUID, created, err := s.ensureFolder(ctx, p)
	if err != nil {
		release()
		return Job{}, err
	}
	now := s.cfg.Now().UTC()
	job := &Job{
		ID: newID(), AlbumID: albumID, SpaceID: spaceID, DestPath: p.preview.Path, Status: JobRunning, Total: p.preview.Movable,
		Skipped: p.preview.AlreadyThere + p.preview.OtherSpace + p.preview.Missing, StartedAt: now,
	}
	s.jobs.mu.Lock()
	s.jobs.last[albumID] = job
	s.jobs.mu.Unlock()
	// The job outlives the request: keep its values, drop its cancellation.
	go s.runApply(context.WithoutCancel(ctx), p, job.ID, albumID, destUUID, created, release)
	return *s.jobs.snapshot(albumID), nil
}

// ensureFolder creates the destination folder (and its parents) when missing and returns its uuid, and the
// topmost folder it had to create ("" when everything already existed).
func (s *Service) ensureFolder(ctx context.Context, p *plan) (uuid, created string, err error) {
	if p.preview.Path == "" {
		root, err := p.ns.Root(ctx)
		return root.UUID, "", err
	}
	parent := ""
	for _, seg := range strings.Split(p.preview.Path, "/") {
		_, err := s.cfg.Files.Mkdir(ctx, p.sp.ID, parent, seg, false)
		switch {
		case err == nil:
			if created == "" {
				created = path.Join(parent, seg)
			}
		case errors.Is(err, domain.ErrCaseCollision) || !errors.Is(err, domain.ErrConflict):
			return "", "", fmt.Errorf("create folder %q: %w", path.Join(parent, seg), err)
		}
		parent = path.Join(parent, seg)
	}
	f, err := scan.Lookup(ctx, p.ns, p.preview.Path)
	if err != nil {
		return "", "", err
	}
	return f.UUID, created, nil
}

// removeCreatedFolders trashes, from the destination upwards, the folders that the run created, while they are
// empty. A folder that existed before the run, or that holds anything, is never touched.
func (s *Service) removeCreatedFolders(ctx context.Context, spaceID, dest, created string) {
	for dest != "" && created != "" && (dest == created || strings.HasPrefix(dest, created+"/")) {
		if _, err := s.cfg.Files.TrashEmptyFolder(ctx, spaceID, dest); err != nil {
			if !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrNotFound) {
				s.cfg.Log.Warn("cannot remove a folder created by an album application", "space_id", spaceID, "path", dest, "err", err)
			}
			return
		}
		dest = parentDir(dest)
	}
}

func (s *Service) runApply(ctx context.Context, p *plan, batch, albumID, destUUID, created string, release func()) {
	defer release()
	dest := p.preview.Path
	for _, it := range p.items {
		var failure *JobError
		moved, skipped := false, false
		node, cur, err := p.ns.NodeByUUID(ctx, it.uuid)
		switch {
		case err != nil || node.Kind != domain.KindFile:
			skipped = true
		case strings.EqualFold(parentDir(cur), dest):
			skipped = true
		default:
			_, err = s.cfg.Files.MoveFree(ctx, p.sp.ID, space.MoveRequest{
				Path: cur, ParentPath: &dest, Origin: domain.MoveOriginAlbum, BatchID: batch,
			})
			if err != nil {
				s.cfg.Log.Warn("cannot move a file of an album", "album", albumID, "path", cur, "err", err)
				failure = &JobError{Name: path.Base(cur), Message: err.Error(), Err: err}
			} else {
				moved = true
			}
		}
		s.jobs.update(albumID, func(j *Job) {
			j.Done++
			switch {
			case moved:
				j.Moved++
			case skipped:
				j.Skipped++
			case failure != nil:
				j.Failed++
				if len(j.Errors) < maxJobErrors {
					j.Errors = append(j.Errors, *failure)
				}
			}
		})
	}
	final := s.jobs.snapshot(albumID)
	now := s.cfg.Now().UTC()
	if final.Moved > 0 {
		err := s.cfg.Store.AddAlbumApply(ctx, domain.AlbumApply{
			ID: batch, AlbumID: albumID, SpaceID: p.sp.ID, DestUUID: destUUID, DestPath: dest, CreatedPath: created, AppliedAt: now,
			Moved: final.Moved, Skipped: final.Skipped, Failed: final.Failed,
		})
		if err != nil {
			s.cfg.Log.Error("cannot record the application of an album", "album", albumID, "err", err)
		}
	} else {
		// Nothing moved: do not leave the empty folder that this run created.
		s.removeCreatedFolders(ctx, p.sp.ID, dest, created)
	}
	s.jobs.update(albumID, func(j *Job) { j.Status, j.FinishedAt = JobDone, &now })
}

func parentDir(p string) string {
	d := path.Dir(p)
	if d == "." {
		return ""
	}
	return d
}

// Applied describes the last run for an album.
type Applied struct {
	domain.AlbumApply
	// FolderPath is the current path of the destination folder (the one recorded when it is gone).
	FolderPath   string
	FolderExists bool
	// CanUndo is true while the run can still be undone.
	CanUndo bool
}

// Status returns the running (or last finished) job of the album in this process, and its last recorded run.
// Either can be nil.
func (s *Service) Status(ctx context.Context, albumID string) (*Job, *Applied, error) {
	if _, err := s.cfg.Store.GetAlbum(ctx, albumID); err != nil {
		return nil, nil, err
	}
	job := s.jobs.snapshot(albumID)
	rec, err := s.cfg.Store.LatestAlbumApply(ctx, albumID)
	if errors.Is(err, domain.ErrNotFound) {
		return job, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	ap := &Applied{AlbumApply: rec, FolderPath: rec.DestPath}
	if sp, err := s.cfg.Spaces.GetSpace(ctx, rec.SpaceID); err == nil && sp.Status == domain.SpaceActive {
		if ns, err := s.cfg.Nodes.For(ctx, sp); err == nil {
			if n, p, err := ns.NodeByUUID(ctx, rec.DestUUID); err == nil && n.Kind == domain.KindFolder {
				ap.FolderPath, ap.FolderExists = p, true
			} else if rec.DestPath == "" {
				ap.FolderExists = true // the root of the space
			}
			if rec.UndoneAt == nil {
				evs, err := ns.ListMoveEventsByBatch(ctx, rec.ID)
				ap.CanUndo = err == nil && len(evs) > 0
			}
		}
	}
	return job, ap, nil
}

// UndoConflict is a file that could not be moved back.
type UndoConflict struct {
	Name   string
	Reason string
}

// UndoResult is the outcome of Undo.
type UndoResult struct {
	Restored  int
	Conflicts []UndoConflict
}

// Undo moves the files of the last run of the album back to the folders they came from, when they are still
// where the run put them (anything else is reported as a conflict and left alone). domain.ErrConflict when
// there is nothing to undo or a run is active.
func (s *Service) Undo(ctx context.Context, albumID string) (UndoResult, error) {
	if s.cfg.Files == nil {
		return UndoResult{}, fmt.Errorf("applying an album is not available: %w", domain.ErrInvalid)
	}
	if j := s.jobs.snapshot(albumID); j != nil && j.Status == JobRunning {
		return UndoResult{}, fmt.Errorf("the album is being applied: %w", domain.ErrConflict)
	}
	rec, err := s.cfg.Store.LatestAlbumApply(ctx, albumID)
	if err != nil {
		return UndoResult{}, fmt.Errorf("nothing to undo: %w", domain.ErrConflict)
	}
	if rec.UndoneAt != nil {
		return UndoResult{}, fmt.Errorf("the last application was already undone: %w", domain.ErrConflict)
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, rec.SpaceID)
	if err != nil {
		return UndoResult{}, err
	}
	if sp.Status != domain.SpaceActive {
		return UndoResult{}, fmt.Errorf("space %q is %s: %w", sp.Name, sp.Status, domain.ErrConflict)
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return UndoResult{}, err
	}
	evs, err := ns.ListMoveEventsByBatch(ctx, rec.ID)
	if err != nil {
		return UndoResult{}, err
	}
	root, err := ns.Root(ctx)
	if err != nil {
		return UndoResult{}, err
	}
	folders, err := ns.ListFolders(ctx)
	if err != nil {
		return UndoResult{}, err
	}
	folderPath := map[string]string{root.UUID: ""}
	for _, f := range folders {
		folderPath[f.UUID] = f.Path
	}
	var res UndoResult
	// Last move first, so that a file that was renamed by a suffix gives its name back in order.
	for i := len(evs) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		ev := evs[i]
		conflict := func(reason string) {
			res.Conflicts = append(res.Conflicts, UndoConflict{Name: ev.Name, Reason: reason})
		}
		node, cur, err := ns.NodeByUUID(ctx, ev.NodeUUID)
		if err != nil || node.Kind != domain.KindFile {
			conflict("gone")
			continue
		}
		if node.ParentID == nil {
			conflict("moved")
			continue
		}
		parents, err := ns.GetNodes(ctx, []int64{*node.ParentID})
		if err != nil || len(parents) != 1 || parents[0].UUID != ev.ToParent {
			conflict("moved")
			continue
		}
		back, ok := folderPath[ev.FromParent]
		if !ok {
			conflict("folder_gone")
			continue
		}
		var origName *string
		if ev.FromName != "" && ev.FromName != path.Base(cur) {
			origName = &ev.FromName
		}
		if _, err := s.cfg.Files.MoveBack(ctx, sp.ID, cur, back, origName); err != nil {
			s.cfg.Log.Warn("cannot move a file back", "album", albumID, "path", cur, "err", err)
			conflict("failed")
			continue
		}
		res.Restored++
	}
	if err := ns.DeleteMoveEventsByBatch(ctx, rec.ID); err != nil {
		s.cfg.Log.Warn("cannot drop the journal of an undone application", "album", albumID, "err", err)
	}
	if err := s.cfg.Store.MarkAlbumApplyUndone(ctx, rec.ID, s.cfg.Now().UTC()); err != nil {
		return res, err
	}
	// The folder(s) that the run created go away too, when empty and still where the run put them.
	if rec.CreatedPath != "" {
		if n, cur, err := ns.NodeByUUID(ctx, rec.DestUUID); err == nil && n.Kind == domain.KindFolder && cur == rec.DestPath {
			s.removeCreatedFolders(ctx, sp.ID, rec.DestPath, rec.CreatedPath)
		}
	}
	return res, nil
}
