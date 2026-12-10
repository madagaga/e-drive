package admin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/doctext"
	"e-drive/internal/domain"
	"e-drive/internal/media"
	"e-drive/internal/sysinfo"
)

type fakeSpaces struct{ spaces []domain.Space }

func (f fakeSpaces) List(context.Context) ([]domain.Space, error) { return f.spaces, nil }
func (f fakeSpaces) ScanStatus(_ context.Context, id string) (domain.ScanStatus, error) {
	if id == "a" {
		return domain.ScanStatus{Running: true, LastError: "boom"}, nil
	}
	return domain.ScanStatus{}, nil
}

type fakeMedia struct{ cleared bool }

func (m *fakeMedia) Status() media.Status {
	return media.Status{Queued: 3, Running: 1, Failed: 2, LastError: "bad"}
}
func (m *fakeMedia) CollectGarbage(context.Context) (media.GCReport, error) {
	return media.GCReport{Files: 2, Bytes: 10}, nil
}

func (m *fakeMedia) ClearCache() (int, int64, error) {
	m.cleared = true
	return 2, 20, nil
}

type fakeText struct{}

func (fakeText) Status() doctext.Status {
	return doctext.Status{Working: true, Failed: 1, LastError: "pdf"}
}

type fakeDedup struct{}

func (fakeDedup) Summary() dedup.Summary { return dedup.Summary{PendingFingerprints: 7, Working: true} }

// nodesNone is a NodeStores that cannot open anything (the counts are then unknown).
type nodesNone struct{}

func (nodesNone) For(context.Context, domain.Space) (domain.NodeStore, error) {
	return nil, errors.New("no store")
}
func (nodesNone) Close() error { return nil }

func tools(found ...string) *sysinfo.ToolDetector {
	set := map[string]bool{}
	for _, f := range found {
		set[f] = true
	}
	return &sysinfo.ToolDetector{
		Lookup: func(n string) (string, error) {
			if set[n] {
				return "/bin/" + n, nil
			}
			return "", errors.New("missing")
		},
		Version: func(context.Context, string, []string, bool) string { return "9.9" },
	}
}

func setup(t *testing.T, disk func(string) (sysinfo.Disk, error), found ...string) (*Service, *fakeMedia, string) {
	t.Helper()
	root := t.TempDir()
	m := &fakeMedia{}
	s := New(Config{
		Spaces: fakeSpaces{spaces: []domain.Space{
			{ID: "a", Name: "Photos", Root: root, Status: domain.SpaceActive, FsID: "dev1"},
			{ID: "b", Name: "Docs", Root: root, Status: domain.SpaceActive, FsID: "dev1"}, // same filesystem
		}},
		Nodes: nodesNone{}, StateDir: t.TempDir(), Media: m, Text: fakeText{}, Dedup: fakeDedup{}, Tools: tools(found...),
		Disk: disk, Started: time.Now().Add(-time.Hour),
	})
	return s, m, root
}

func fixedDisk(total, free uint64) func(string) (sysinfo.Disk, error) {
	return func(string) (sysinfo.Disk, error) {
		return sysinfo.Disk{Total: total, Used: total - free, Free: free}, nil
	}
}

func TestStorageCountsEachFilesystemOnce(t *testing.T) {
	s, _, _ := setup(t, fixedDisk(1000, 400))
	rep, err := s.Storage(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TotalBytes != 1000 || rep.FreeBytes != 400 {
		t.Errorf("total %d free %d, want 1000 and 400 (the shared filesystem counts once)", rep.TotalBytes, rep.FreeBytes)
	}
	if rep.UsedBytes != 0 {
		t.Errorf("used = %d, want 0 (the indexes are unreadable here, the disk fill is not a space figure)", rep.UsedBytes)
	}
	if len(rep.Spaces) != 2 || !rep.Spaces[0].Shared || !rep.Spaces[1].Shared || rep.Spaces[0].UsageKnown {
		t.Errorf("spaces = %+v", rep.Spaces)
	}
}

type fakeUsageStore struct {
	domain.NodeStore
	u     domain.SpaceUsage
	calls *int
}

func (f fakeUsageStore) Usage(context.Context) (domain.SpaceUsage, error) {
	*f.calls++
	return f.u, nil
}

type fakeUsageNodes struct {
	usage map[string]domain.SpaceUsage
	calls int
}

func (f *fakeUsageNodes) For(_ context.Context, sp domain.Space) (domain.NodeStore, error) {
	u, ok := f.usage[sp.ID]
	if !ok {
		return nil, errors.New("no store")
	}
	return fakeUsageStore{u: u, calls: &f.calls}, nil
}
func (f *fakeUsageNodes) Close() error { return nil }

func TestStorageUsageFromIndexes(t *testing.T) {
	now := time.Now()
	nodes := &fakeUsageNodes{usage: map[string]domain.SpaceUsage{
		"a": {Files: 100, Versions: 10, Trash: 5},
		"b": {Files: 40},
		// "c" is offline and its index cannot be opened; "d" is offline but its index is known.
		"d": {Files: 7, Trash: 1},
	}}
	root := t.TempDir()
	s := New(Config{
		Spaces: fakeSpaces{spaces: []domain.Space{
			{ID: "a", Name: "A", Root: root, Status: domain.SpaceActive, FsID: "dev1"},
			{ID: "b", Name: "B", Root: root, Status: domain.SpaceActive, FsID: "dev1"}, // same disk as A
			{ID: "c", Name: "C", Root: "/gone", Status: domain.SpaceOffline, FsID: "dev2"},
			{ID: "d", Name: "D", Root: "/gone2", Status: domain.SpaceOffline, FsID: "dev3"},
		}},
		Nodes: nodes, StateDir: t.TempDir(), Now: func() time.Time { return now },
		Disk: func(p string) (sysinfo.Disk, error) {
			if p == root {
				return sysinfo.Disk{Total: 1000, Used: 900, Free: 100}, nil
			}
			return sysinfo.Disk{}, errors.New("unmounted")
		},
	})
	rep, err := s.Storage(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	// The disk is 90% full of other data, yet the figure only counts what the indexes hold.
	if rep.UsedBytes != 100+10+5+40+7+1 {
		t.Errorf("used = %d, want 163", rep.UsedBytes)
	}
	if rep.FreeBytes != 100 || rep.TotalBytes != 1000 {
		t.Errorf("free %d total %d, want 100 and 1000 (shared disk once, offline spaces unknown)", rep.FreeBytes, rep.TotalBytes)
	}
	a := rep.Spaces[0]
	if !a.UsageKnown || a.Usage.Files != 100 || a.Usage.Versions != 10 || a.Usage.Trash != 5 || a.Err != "" || !a.Shared {
		t.Errorf("space a = %+v", a)
	}
	if c := rep.Spaces[2]; c.UsageKnown || c.Err == "" {
		t.Errorf("space c (offline, no index) = %+v", c)
	}
	if d := rep.Spaces[3]; !d.UsageKnown || d.Usage.Total() != 8 || d.Err == "" {
		t.Errorf("space d (offline, known index, unknown free) = %+v", d)
	}

	// The sums are cached between two calls, then refreshed after the TTL.
	before := nodes.calls
	if _, err := s.Storage(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if nodes.calls != before {
		t.Errorf("index queried again within the TTL (%d -> %d)", before, nodes.calls)
	}
	now = now.Add(usageTTL + time.Second)
	if _, err := s.Storage(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if nodes.calls == before {
		t.Error("index not queried again after the TTL")
	}
}
func TestAlertsToolsDiskAndOfflineSpace(t *testing.T) {
	s, _, root := setup(t, fixedDisk(1000, 50), "vipsthumbnail", "ffmpeg") // pdftotext missing, disk 95% full
	alerts, err := s.Alerts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]Alert{}
	for _, a := range alerts {
		ids[a.ID] = a
	}
	if a, ok := ids["tool.pdftotext"]; !ok || a.Tab != "system" || !strings.Contains(a.Message, "pdftotext") {
		t.Errorf("missing-tool alert: %+v", alerts)
	}
	if a := ids["tool.pdftotext"]; a.Code != "tool.missing" || a.Params["tool"] != "pdftotext" || a.Params["feature"] != "search inside PDF files" {
		t.Errorf("missing-tool code and params: %+v", a)
	}
	if _, ok := ids["tool.ffmpeg"]; ok {
		t.Error("alert for a tool that is installed")
	}
	if a, ok := ids["disk.a"]; !ok || a.Tab != "storage" {
		t.Errorf("disk alert: %+v", alerts)
	}
	if a := ids["disk.a"]; a.Code != "disk.full" || a.Params["percent"] != 95 || a.Params["space"] == nil {
		t.Errorf("disk code and params: %+v", a)
	}
	if _, ok := ids["disk.b"]; ok {
		t.Error("the shared filesystem must be reported once")
	}

	// Not full, every tool present: nothing to report.
	s2, _, _ := setup(t, fixedDisk(1000, 500), "vipsthumbnail", "ffmpeg", "pdftotext")
	if alerts, _ := s2.Alerts(context.Background()); len(alerts) != 0 {
		t.Errorf("unexpected alerts: %+v", alerts)
	}

	// The folder of a space disappears: critical alert, listed first.
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	alerts, _ = s.Alerts(context.Background())
	if len(alerts) == 0 || alerts[0].Severity != SeverityCritical || alerts[0].Tab != "spaces" {
		t.Errorf("alerts = %+v", alerts)
	}
}

func TestSystemReportsWorkersAndTools(t *testing.T) {
	s, _, _ := setup(t, fixedDisk(1000, 500), "ffmpeg")
	rep, err := s.System(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rep.GoVersion == "" || rep.Arch == "" || rep.Uptime < time.Hour || len(rep.Tools) != 3 {
		t.Errorf("report = %+v", rep)
	}
	byID := map[string]Worker{}
	for _, w := range rep.Workers {
		byID[w.ID] = w
	}
	if w := byID["thumbnails"]; w.Queued != 3 || w.Running != 1 || w.Failed != 2 || w.LastError != "bad" {
		t.Errorf("thumbnails: %+v", w)
	}
	if w := byID["documents"]; w.Running != 1 || w.Failed != 1 {
		t.Errorf("documents: %+v", w)
	}
	if w := byID["duplicates"]; w.Queued != 7 || w.Running != 1 {
		t.Errorf("duplicates: %+v", w)
	}
	if w := byID["scans"]; w.Running != 1 || w.Failed != 1 || w.LastError != "boom" {
		t.Errorf("scans: %+v", w)
	}
}

func TestClearThumbnailsInvalidatesTheStateMeasure(t *testing.T) {
	s, m, _ := setup(t, fixedDisk(1000, 500))
	dir := s.cfg.StateDir
	p := filepath.Join(dir, "cache", "thumbs", "ab", "x.webp")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, 40), 0o644); err != nil {
		t.Fatal(err)
	}
	if rep, _ := s.Storage(context.Background(), true); rep.State.Thumbnails != 40 {
		t.Fatalf("thumbnails = %d", rep.State.Thumbnails)
	}
	_ = os.Remove(p) // what the real cache clearing does
	files, bytes, err := s.ClearThumbnails(context.Background())
	if err != nil || !m.cleared || files != 2 || bytes != 20 {
		t.Fatalf("clear = %d %d %v", files, bytes, err)
	}
	if rep, _ := s.Storage(context.Background(), true); rep.State.Thumbnails != 0 {
		t.Errorf("thumbnails = %d after clearing, the cached measure must be dropped", rep.State.Thumbnails)
	}
}
