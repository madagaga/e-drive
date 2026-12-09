package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
)

// roDriver is a local driver whose mount state is switched by the test, to
// simulate a disk remounted read-only or read-write.
type roDriver struct {
	*local.Driver
	ro *atomic.Bool
}

func (d roDriver) ReadOnly(context.Context) (bool, error) { return d.ro.Load(), nil }

func TestReadOnlyMountIsDetectedAndRefusesChanges(t *testing.T) {
	ctx := context.Background()
	ro := new(atomic.Bool)
	e := newEnv(t)
	core := e.openWith(t, WithDrivers(func(s domain.Space) (storage.Driver, error) {
		d, err := local.Factory(s)
		if err != nil {
			return nil, err
		}
		return roDriver{Driver: d.(*local.Driver), ro: ro}, nil
	}))
	sp, _ := seedSpace(t, e, core)
	if sp.IsReadOnly() || sp.ReadOnlyReason() != "" {
		t.Fatalf("a writable disk is reported read-only: %+v", sp)
	}
	mustScan(t, core, sp.ID, domain.ScanRequest{Recursive: true})
	x := mustNode(t, core, sp.ID, "a/x.txt")

	ro.Store(true) // the disk is remounted read-only
	got, err := core.Spaces.Get(ctx, sp.ID)
	if err != nil || !got.IsReadOnly() || got.ReadOnlyReason() != domain.ReadOnlyMount || got.ReadOnly {
		t.Fatalf("Get after remount: %+v, %v", got, err)
	}
	list, _ := core.Spaces.List(ctx)
	if len(list) != 1 || list[0].ReadOnlyReason() != domain.ReadOnlyMount {
		t.Fatalf("List after remount: %+v", list)
	}

	refused := map[string]error{}
	_, refused["mkdir"] = core.Spaces.Mkdir(ctx, sp.ID, "", "new", false)
	_, refused["trash"] = core.Spaces.Trash(ctx, sp.ID, "f1.txt")
	parent := "a"
	_, refused["move"] = core.Spaces.Move(ctx, sp.ID, space.MoveRequest{Path: "f2.txt", ParentPath: &parent})
	refused["upload"] = core.Spaces.ValidateUpload(ctx, sp.ID, "", "up.txt", false)
	_, refused["restore version"] = core.Spaces.RestoreVersion(ctx, sp.ID, x.UUID, 1)
	for op, err := range refused {
		if !errors.Is(err, domain.ErrReadOnly) || !errors.Is(err, domain.ErrConflict) {
			t.Errorf("%s on a read-only disk: %v", op, err)
		}
	}

	// Browsing, scanning, downloading and favourites keep working.
	if _, err := core.Spaces.Browse(ctx, sp.ID, ""); err != nil {
		t.Errorf("browse: %v", err)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		t.Errorf("scan: %v", err)
	}
	fc, err := core.Spaces.OpenFile(ctx, sp.ID, "a/x.txt")
	if err != nil {
		t.Errorf("download: %v", err)
	} else {
		fc.Content.Close()
	}
	if err := core.Spaces.SetFavorite(ctx, sp.ID, x.UUID); err != nil {
		t.Errorf("favourite: %v", err)
	}
	if res, err := core.Spaces.Inbox(ctx); err != nil || len(res.Skipped) != 0 {
		t.Errorf("inbox: %+v, %v", res, err)
	}

	ro.Store(false) // and back to read-write
	if _, err := core.Spaces.Mkdir(ctx, sp.ID, "", "new", false); err != nil {
		t.Fatalf("mkdir after remounting read-write: %v", err)
	}
	if got, _ := core.Spaces.Get(ctx, sp.ID); got.IsReadOnly() {
		t.Fatalf("still read-only: %+v", got)
	}
}

func TestSpaceReadOnlyReasonPrecedence(t *testing.T) {
	cases := []struct {
		s      domain.Space
		ro     bool
		reason string
	}{
		{domain.Space{}, false, ""},
		{domain.Space{ReadOnly: true}, true, domain.ReadOnlyUser},
		{domain.Space{MountReadOnly: true}, true, domain.ReadOnlyMount},
		{domain.Space{ReadOnly: true, MountReadOnly: true}, true, domain.ReadOnlyMount},
	}
	for _, c := range cases {
		if c.s.IsReadOnly() != c.ro || c.s.ReadOnlyReason() != c.reason {
			t.Errorf("%+v: got %v/%q, want %v/%q", c.s, c.s.IsReadOnly(), c.s.ReadOnlyReason(), c.ro, c.reason)
		}
	}
}
