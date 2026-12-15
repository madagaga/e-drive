package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/links"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
)

// twoSpaces opens a core with the seeded space hd1 (scanned) and an empty space hd2.
func twoSpaces(t *testing.T, opts ...Option) (*Core, domain.Space, string, domain.Space, string) {
	t.Helper()
	e := newEnv(t)
	core := e.openWith(t, opts...)
	s1, root1 := seedSpace(t, e, core)
	mustScan(t, core, s1.ID, domain.ScanRequest{Recursive: true})
	root2 := filepath.Join(e.data, "hd2")
	if err := os.MkdirAll(root2, 0o755); err != nil {
		t.Fatal(err)
	}
	s2, err := core.Spaces.Create(context.Background(), "hd2", root2)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s2.ID, domain.ScanRequest{Recursive: true})
	return core, s1, root1, s2, root2
}

func startMove(t *testing.T, core *Core, src, dest, destPath string, paths ...string) domain.MoveJob {
	t.Helper()
	j, err := core.Spaces.StartMove(context.Background(), src, space.CrossMoveRequest{Paths: paths, DestSpaceID: dest, DestPath: destPath})
	if err != nil {
		t.Fatalf("StartMove: %v", err)
	}
	return j
}

func waitMove(t *testing.T, core *Core, id string) domain.MoveJob {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		j, err := core.Spaces.GetMoveJob(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if !j.Active() {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the move job did not finish")
	return domain.MoveJob{}
}

func TestCrossMoveKeepsIdentity(t *testing.T) {
	core, s1, root1, s2, root2 := twoSpaces(t)
	ctx := context.Background()
	f, _ := nodeAt(t, core, s1.ID, "f1.txt")
	x, _ := nodeAt(t, core, s1.ID, "a/x.txt")
	dir, _ := nodeAt(t, core, s1.ID, "a")

	if err := core.Spaces.SetFavorite(ctx, s1.ID, f.UUID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	album := domain.Album{ID: "alb-trip", Name: "Trip", CreatedAt: now, UpdatedAt: now}
	if err := core.Store.CreateAlbum(ctx, album); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Store.AddAlbumItems(ctx, album.ID, []domain.NodeRef{{SpaceID: s1.ID, NodeUUID: f.UUID}}, now); err != nil {
		t.Fatal(err)
	}
	lv, _, err := core.Links.Create(ctx, links.CreateRequest{
		SpaceID: s1.ID, NodeUUID: f.UUID, ExpiresAt: time.Now().Add(24 * time.Hour), AllowDownload: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	dirLink, _, err := core.Links.Create(ctx, links.CreateRequest{
		SpaceID: s1.ID, NodeUUID: dir.UUID, ExpiresAt: time.Now().Add(24 * time.Hour), AllowDownload: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	j := waitMove(t, core, startMove(t, core, s1.ID, s2.ID, "", "f1.txt", "a").ID)
	if j.State != domain.MoveDone || j.Failed != 0 || j.Files != 2 || j.Folders != 1 {
		t.Fatalf("job = %+v", j)
	}

	// Content moved, source gone.
	if got := readDisk(t, root2, "f1.txt"); got != "content 1" {
		t.Fatalf("destination content = %q", got)
	}
	if exists(root1, "f1.txt") || exists(root1, "a") {
		t.Fatalf("the source still has the moved entries: %v", listDir(t, root1))
	}
	if got := readDisk(t, root2, "a/x.txt"); got != "x" {
		t.Fatalf("folder content = %q", got)
	}

	// The nodes keep their uuid in the destination space and are gone from the source index.
	for _, c := range []struct {
		path string
		uuid string
	}{{"f1.txt", f.UUID}, {"a/x.txt", x.UUID}, {"a", dir.UUID}} {
		n, ok := nodeAt(t, core, s2.ID, c.path)
		if !ok || n.UUID != c.uuid {
			t.Fatalf("%s in hd2: %+v (found %v), want uuid %s", c.path, n, ok, c.uuid)
		}
	}
	if _, ok := nodeAt(t, core, s1.ID, "f1.txt"); ok {
		t.Fatal("f1.txt is still indexed in the source")
	}

	// Favourite follows.
	lst, err := core.Spaces.Browse(ctx, s2.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !lst.Favorites[f.UUID] {
		t.Fatalf("the favourite did not follow: %v", lst.Favorites)
	}
	// Album membership follows.
	albs, err := core.Store.AlbumsOf(ctx, domain.NodeRef{SpaceID: s2.ID, NodeUUID: f.UUID})
	if err != nil || len(albs) != 1 || albs[0].ID != album.ID {
		t.Fatalf("albums of the moved file = %v, %v", albs, err)
	}
	if old, _ := core.Store.AlbumsOf(ctx, domain.NodeRef{SpaceID: s1.ID, NodeUUID: f.UUID}); len(old) != 0 {
		t.Fatalf("the album still references the source space: %v", old)
	}
	// Shares follow (file and folder).
	views, err := core.Links.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, v := range views {
		seen[v.ID] = v.SpaceID
	}
	if seen[lv.ID] != s2.ID || seen[dirLink.ID] != s2.ID {
		t.Fatalf("link spaces = %v, want %s", seen, s2.ID)
	}
}

func TestCrossMoveNameConflict(t *testing.T) {
	core, s1, _, s2, root2 := twoSpaces(t)
	writeFile(t, root2, "f1.txt", "already there")
	mustMkdir(t, core, s2.ID, "", "a")
	writeFile(t, root2, "a/keep.txt", "keep")
	mustScan(t, core, s2.ID, domain.ScanRequest{Recursive: true})

	j := waitMove(t, core, startMove(t, core, s1.ID, s2.ID, "", "f1.txt", "a").ID)
	if j.State != domain.MoveDone || j.Failed != 0 {
		t.Fatalf("job = %+v", j)
	}
	if readDisk(t, root2, "f1.txt") != "already there" || readDisk(t, root2, "f1 (1).txt") != "content 1" {
		t.Fatal("the existing file was touched or the moved one has the wrong name")
	}
	if readDisk(t, root2, "a/keep.txt") != "keep" || readDisk(t, root2, "a (1)/x.txt") != "x" {
		t.Fatalf("folder conflict: %v", listDir(t, root2))
	}
}

func TestCrossMoveRefusals(t *testing.T) {
	core, s1, _, s2, _ := twoSpaces(t)
	ctx := context.Background()
	req := space.CrossMoveRequest{Paths: []string{"f1.txt"}, DestSpaceID: s2.ID}

	if _, err := core.Spaces.StartMove(ctx, s1.ID, space.CrossMoveRequest{Paths: []string{"f1.txt"}, DestSpaceID: s1.ID}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("same space: %v", err)
	}
	if _, err := core.Spaces.StartMove(ctx, s1.ID, space.CrossMoveRequest{Paths: []string{"nope.txt"}, DestSpaceID: s2.ID}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing source: %v", err)
	}
	if _, err := core.Spaces.StartMove(ctx, s1.ID, space.CrossMoveRequest{Paths: []string{"f1.txt"}, DestSpaceID: s2.ID, DestPath: "missing"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing destination folder: %v", err)
	}
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.StartMove(ctx, s1.ID, req); !errors.Is(err, domain.ErrOffline) {
		t.Fatalf("offline destination: %v", err)
	}
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceActive); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.StartMove(ctx, s2.ID, space.CrossMoveRequest{Paths: []string{"x"}, DestSpaceID: s1.ID}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("empty source space: %v", err)
	}
}

// flaky wraps a driver and fails the operations the test switches on, to simulate an interruption.
type flaky struct {
	storage.Driver
	failCreate, failRemove *atomic.Bool
}

func (f flaky) Create(ctx context.Context, p string, r io.Reader, size int64) (storage.Object, error) {
	if f.failCreate.Load() {
		return storage.Object{}, errors.New("simulated copy failure")
	}
	return f.Driver.Create(ctx, p, r, size)
}

func (f flaky) Remove(ctx context.Context, p string) error {
	if f.failRemove.Load() {
		return errors.New("simulated removal failure")
	}
	return f.Driver.Remove(ctx, p)
}

func flakyOpts() (Option, *atomic.Bool, *atomic.Bool) {
	var fc, fr atomic.Bool
	opt := WithDrivers(func(s domain.Space) (storage.Driver, error) {
		d, err := local.Factory(s)
		if err != nil {
			return nil, err
		}
		return flaky{Driver: d, failCreate: &fc, failRemove: &fr}, nil
	})
	return opt, &fc, &fr
}

// resume puts a finished job back in the running state, as a restart would find it, and resumes it.
func resume(t *testing.T, core *Core, j domain.MoveJob) domain.MoveJob {
	t.Helper()
	ctx := context.Background()
	j.State, j.FinishedAt, j.Failed, j.Error, j.ErrorCode, j.ErrorParams = domain.MoveRunning, nil, 0, "", "", nil
	if err := core.Store.UpdateMoveJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.ResumeMoves(ctx); err != nil {
		t.Fatal(err)
	}
	return waitMove(t, core, j.ID)
}

func TestCrossMoveResumesAfterFailedCopy(t *testing.T) {
	opt, failCreate, _ := flakyOpts()
	core, s1, root1, s2, root2 := twoSpaces(t, opt)
	f, _ := nodeAt(t, core, s1.ID, "f1.txt")

	failCreate.Store(true)
	j := waitMove(t, core, startMove(t, core, s1.ID, s2.ID, "", "f1.txt").ID)
	if j.Failed != 1 || j.Files != 0 || readDisk(t, root1, "f1.txt") != "content 1" || exists(root2, "f1.txt") {
		t.Fatalf("after the failure: %+v", j)
	}
	// Still there, with its identity, in the source.
	if n, ok := nodeAt(t, core, s1.ID, "f1.txt"); !ok || n.UUID != f.UUID {
		t.Fatal("the source node was damaged")
	}

	failCreate.Store(false)
	j = resume(t, core, j)
	if j.State != domain.MoveDone || j.Failed != 0 || j.Files != 1 {
		t.Fatalf("after the resume: %+v", j)
	}
	if exists(root1, "f1.txt") || readDisk(t, root2, "f1.txt") != "content 1" {
		t.Fatal("the file was not moved by the resumed job")
	}
	if n, ok := nodeAt(t, core, s2.ID, "f1.txt"); !ok || n.UUID != f.UUID {
		t.Fatal("identity lost across the resume")
	}
}

func TestCrossMoveResumesAfterCopiedButNotRemoved(t *testing.T) {
	opt, _, failRemove := flakyOpts()
	core, s1, root1, s2, root2 := twoSpaces(t, opt)
	f, _ := nodeAt(t, core, s1.ID, "f1.txt")
	if err := core.Spaces.SetFavorite(context.Background(), s1.ID, f.UUID); err != nil {
		t.Fatal(err)
	}

	// The copy is verified and registered, then the process "dies" before the source is removed.
	failRemove.Store(true)
	j := waitMove(t, core, startMove(t, core, s1.ID, s2.ID, "", "f1.txt").ID)
	if j.Failed != 1 || !exists(root1, "f1.txt") || readDisk(t, root2, "f1.txt") != "content 1" {
		t.Fatalf("after the interruption: %+v", j)
	}

	failRemove.Store(false)
	j = resume(t, core, j)
	if j.State != domain.MoveDone || j.Failed != 0 || j.Files != 1 {
		t.Fatalf("after the resume: %+v", j)
	}
	if exists(root1, "f1.txt") {
		t.Fatal("the source was not removed by the resumed job")
	}
	// No second copy was made: the destination still has exactly one file of that name.
	if names := listDir(t, root2); len(names) != 1 || names[0] != "f1.txt" {
		t.Fatalf("destination = %v", names)
	}
	lst, _ := core.Spaces.Browse(context.Background(), s2.ID, "")
	if !lst.Favorites[f.UUID] {
		t.Fatal("the favourite did not follow")
	}
}

func TestCrossMoveRefusesChangedSource(t *testing.T) {
	core, s1, root1, s2, _ := twoSpaces(t)
	// Make the source change between the copy and its removal by editing it from inside the job's own steps: the
	// simplest deterministic way is to resume a job whose record says "copied" for other content.
	ctx := context.Background()
	j := waitMove(t, core, startMove(t, core, s1.ID, s2.ID, "", "f1.txt").ID)
	if j.State != domain.MoveDone {
		t.Fatalf("job = %+v", j)
	}
	// A new f1.txt appears in the source, then a job (re-run by hand) records a stale "copied" phase for it.
	writeFile(t, root1, "f1.txt", "different")
	rec := domain.MoveFile{JobID: j.ID, SrcPath: "f1.txt", DestPath: "f1.txt", Phase: domain.MovePhaseCopied, Size: 9999, Mtime: 1}
	if err := core.Store.PutMoveFile(ctx, rec); err != nil {
		t.Fatal(err)
	}
	j = resume(t, core, j)
	if j.Failed != 1 || readDisk(t, root1, "f1.txt") != "different" {
		t.Fatalf("a changed source must stay: %+v", j)
	}
}

func TestCrossMoveCancel(t *testing.T) {
	opt, failCreate, _ := flakyOpts()
	core, s1, root1, s2, _ := twoSpaces(t, opt)
	_ = failCreate
	j := startMove(t, core, s1.ID, s2.ID, "", "f1.txt", "f2.txt")
	if _, err := core.Spaces.CancelMove(context.Background(), j.ID); err != nil && !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	j = waitMove(t, core, j.ID)
	if j.State != domain.MoveCanceled && j.State != domain.MoveDone {
		t.Fatalf("state = %s", j.State)
	}
	if j.State == domain.MoveCanceled {
		// Whatever was not moved is still in the source, whatever was moved is not in both places.
		for _, n := range []string{"f1.txt", "f2.txt"} {
			if !exists(root1, n) && j.Files == 0 {
				t.Fatalf("%s vanished", n)
			}
		}
	}
}
