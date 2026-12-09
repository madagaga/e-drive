package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
)

// armedGate blocks the next Walk of the driver (a scan, a mini-scan) once
// armed, until released. Unarmed it is transparent.
type armedGate struct {
	mu      sync.Mutex
	armed   bool
	started chan struct{}
	release chan struct{}
}

func (g *armedGate) arm() {
	g.mu.Lock()
	g.armed, g.started, g.release = true, make(chan struct{}), make(chan struct{})
	g.mu.Unlock()
}

func (g *armedGate) take() (started, release chan struct{}, ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.armed {
		return nil, nil, false
	}
	g.armed = false
	return g.started, g.release, true
}

type armedDriver struct {
	*local.Driver
	g *armedGate
}

func (d *armedDriver) Walk(ctx context.Context, root string, fn storage.WalkFunc) error {
	if started, release, ok := d.g.take(); ok {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	return d.Driver.Walk(ctx, root, fn)
}

func gatedCore(t *testing.T) (*Core, *armedGate, domain.Space, string) {
	t.Helper()
	g := &armedGate{}
	e := newEnv(t)
	e.cfg.MiniScan = true
	core := e.openWith(t, WithDrivers(func(s domain.Space) (storage.Driver, error) {
		d, err := local.Factory(s)
		if err != nil {
			return nil, err
		}
		return &armedDriver{Driver: d.(*local.Driver), g: g}, nil
	}))
	s, root := seedSpace(t, e, core)
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	return core, g, s, root
}
func within(t *testing.T, what string, ch <-chan error, d time.Duration) error {
	t.Helper()
	select {
	case err := <-ch:
		return err
	case <-time.After(d):
		t.Fatalf("%s did not finish within %v", what, d)
		return nil
	}
}

func notDone(t *testing.T, what string, ch <-chan error, d time.Duration) {
	t.Helper()
	select {
	case err := <-ch:
		t.Fatalf("%s finished early: %v", what, err)
	case <-time.After(d):
	}
}

// A mutation arriving while a mini-scan (browse) holds the lock waits for it
// instead of being refused, then succeeds.
func TestMutationWaitsBehindAMiniScan(t *testing.T) {
	ctx := context.Background()
	core, g, s, root := gatedCore(t)
	g.arm()
	browsed := make(chan error, 1)
	go func() { _, err := core.Spaces.Browse(ctx, s.ID, ""); browsed <- err }()
	<-g.started

	moved := make(chan error, 1)
	go func() {
		_, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "f1.txt", Name: sp("z.txt")})
		moved <- err
	}()
	notDone(t, "move", moved, 300*time.Millisecond)
	close(g.release)
	if err := within(t, "browse", browsed, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := within(t, "move", moved, 10*time.Second); err != nil {
		t.Fatalf("move after the mini-scan: %v", err)
	}
	if !exists(root, "z.txt") || exists(root, "f1.txt") {
		t.Fatal("the move did not happen")
	}
}

// Behind a full scan a mutation is refused at once (a click must not hang),
// while a replacing upload waits for the scan and is not lost.
func TestReplaceUploadWaitsForAScanButMutationsFailFast(t *testing.T) {
	ctx := context.Background()
	core, g, s, root := gatedCore(t)
	before := mustNode(t, core, s.ID, "f1.txt")
	g.arm()
	scanned := make(chan error, 1)
	go func() { _, err := core.Spaces.Scan(ctx, s.ID, false); scanned <- err }()
	<-g.started

	start := time.Now()
	if _, err := core.Spaces.Trash(ctx, s.ID, "f2.txt"); !errors.Is(err, domain.ErrScanRunning) {
		t.Fatalf("trash during a scan: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("refusal took %v", d)
	}

	src := filepath.Join(t.TempDir(), "upload.tmp")
	if err := os.WriteFile(src, []byte("replaced during a scan"), 0o644); err != nil {
		t.Fatal(err)
	}
	replaced := make(chan error, 1)
	go func() {
		_, err := core.Spaces.Ingest(ctx, space.IngestRequest{
			SpaceID: s.ID, ParentPath: "", Filename: "f1.txt", SrcPath: src, OnConflict: space.OnConflictReplace,
		})
		replaced <- err
	}()
	notDone(t, "replace", replaced, 300*time.Millisecond)
	close(g.release)
	if err := within(t, "scan", scanned, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := within(t, "replace", replaced, 30*time.Second); err != nil {
		t.Fatalf("replace upload lost: %v", err)
	}
	if got := readDisk(t, root, "f1.txt"); got != "replaced during a scan" {
		t.Fatalf("content = %q", got)
	}
	if vs := versionList(t, core, s.ID, before.UUID); len(vs) != 1 {
		t.Fatalf("versions: %+v", vs)
	}
}

// A favourite toggle is a tiny write: it must not sit behind the long
// transactions of a big scan. The bound is loose on purpose.
func TestFavoriteToggleIsQuickDuringABigScan(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	fav := mustNode(t, core, s.ID, "f1.txt")
	const folders, perFolder = 100, 200
	for i := 0; i < folders; i++ {
		for j := 0; j < perFolder; j++ {
			writeFile(t, root, fmt.Sprintf("big/d%03d/f%03d.txt", i, j), "x")
		}
	}
	var done atomic.Bool
	scanDone := make(chan error, 1)
	go func() {
		_, err := core.Spaces.Scan(ctx, s.ID, false)
		done.Store(true)
		scanDone <- err
	}()
	var worst time.Duration
	n := 0
	for !done.Load() {
		start := time.Now()
		var err error
		if n%2 == 0 {
			err = core.Spaces.SetFavorite(ctx, s.ID, fav.UUID)
		} else {
			err = core.Spaces.UnsetFavorite(ctx, s.ID, fav.UUID)
		}
		if err != nil {
			t.Fatal(err)
		}
		worst = max(worst, time.Since(start))
		n++
		time.Sleep(time.Millisecond)
	}
	if err := <-scanDone; err != nil {
		t.Fatal(err)
	}
	t.Logf("%d toggles during the scan, worst %v", n, worst)
	if worst > 2*time.Second {
		t.Fatalf("a favourite toggle took %v during a scan", worst)
	}
}
