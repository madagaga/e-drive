package space

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/storage/local"
	"e-drive/internal/sysinfo"
)

func TestCapacities(t *testing.T) {
	root := t.TempDir()
	active := func(id string) domain.Space {
		return domain.Space{ID: id, Driver: domain.DriverLocal, Layout: domain.LayoutNative, Root: root, Status: domain.SpaceActive}
	}
	disk := func(string) (sysinfo.Disk, error) { return sysinfo.Disk{Total: 1000, Used: 600, Free: 400}, nil }
	s := New(Config{Drivers: local.Factory, Disk: disk})

	offline, suspended, gone, replaced := active("off"), active("susp"), active("gone"), active("replaced")
	offline.Status, suspended.Status = domain.SpaceOffline, domain.SpaceSuspended
	gone.Root = root + "/missing"
	replaced.FsID = "another-filesystem"

	got := s.Capacities(context.Background(), []domain.Space{active("a"), offline, suspended, gone, replaced})
	if len(got) != 1 || got["a"] != (domain.Capacity{TotalBytes: 1000, FreeBytes: 400}) {
		t.Fatalf("capacities = %+v, want only the active and reachable space", got)
	}

	failing := New(Config{Drivers: local.Factory, Disk: func(string) (sysinfo.Disk, error) { return sysinfo.Disk{}, errors.New("unmounted") }})
	if got := failing.Capacities(context.Background(), []domain.Space{active("a")}); len(got) != 0 {
		t.Fatalf("capacities = %+v, want none", got)
	}
}

func TestCapacitiesDoNotWaitForAHungDisk(t *testing.T) {
	hung, fine := t.TempDir(), t.TempDir()
	release := make(chan struct{})
	defer close(release)
	var calls atomic.Int32
	s := New(Config{Drivers: local.Factory, Disk: func(p string) (sysinfo.Disk, error) {
		if p == hung {
			calls.Add(1)
			<-release
		}
		return sysinfo.Disk{Total: 10, Free: 5}, nil
	}})
	spaces := []domain.Space{
		{ID: "hung", Driver: domain.DriverLocal, Layout: domain.LayoutNative, Root: hung, Status: domain.SpaceActive},
		{ID: "fine", Driver: domain.DriverLocal, Layout: domain.LayoutNative, Root: fine, Status: domain.SpaceActive},
	}
	for i := range 3 {
		start := time.Now()
		got := s.Capacities(context.Background(), spaces)
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("call %d took %v", i, d)
		}
		if _, ok := got["hung"]; ok {
			t.Fatalf("call %d reports the hung disk", i)
		}
		if _, ok := got["fine"]; !ok {
			t.Fatalf("call %d misses the healthy disk: %+v", i, got)
		}
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("%d measures of the hung disk, want one in flight", n)
	}
}
