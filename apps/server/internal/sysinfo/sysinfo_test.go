package sysinfo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiskUsageOfTempDir(t *testing.T) {
	d, err := DiskUsage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if d.Total == 0 || d.Free > d.Total || d.Used > d.Total {
		t.Fatalf("implausible usage: %+v", d)
	}
	if pct := d.UsedPercent(); pct < 0 || pct > 100 {
		t.Errorf("UsedPercent = %v", pct)
	}
	if _, err := DiskUsage(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a missing directory must be an error")
	}
}

func TestUsedPercent(t *testing.T) {
	if got := (Disk{Total: 200, Free: 20}).UsedPercent(); got != 90 {
		t.Errorf("got %v, want 90", got)
	}
	if got := (Disk{}).UsedPercent(); got != 0 {
		t.Errorf("unknown size: %v", got)
	}
}

func TestClassify(t *testing.T) {
	for rel, want := range map[string]string{
		"system.db":                         "databases",
		"system.db-wal":                     "databases",
		"spaces/abc.db":                     "databases",
		"cache/thumbs/ab/abcd-g.webp":       "thumbnails",
		"spaces-data/s1/trash/t1/file.bin":  "trash",
		"spaces-data/s1/versions/n/1/f.txt": "versions",
		"tmp/uploads/x":                     "other",
	} {
		if got := classify(rel); got != want {
			t.Errorf("classify(%q) = %s, want %s", rel, got, want)
		}
	}
}

func put(t *testing.T, base, rel string, n int) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeasureStateAndCache(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "system.db", 100)
	put(t, dir, "spaces/a.db", 50)
	put(t, dir, "cache/thumbs/ab/x-g.webp", 10)
	put(t, dir, "spaces-data/s/trash/t/f", 7)
	put(t, dir, "spaces-data/s/versions/n/1/f", 5)
	put(t, dir, "tmp/z", 3)
	u := MeasureState(context.Background(), dir)
	if u.Databases != 150 || u.Thumbnails != 10 || u.Trash != 7 || u.Versions != 5 || u.Other != 3 || u.Total != 175 || u.Truncated {
		t.Fatalf("usage = %+v", u)
	}

	now := time.Unix(1000, 0)
	m := NewStateMeter(dir, func() time.Time { return now })
	first := m.Usage(context.Background())
	put(t, dir, "cache/thumbs/ab/y-g.webp", 1000)
	if got := m.Usage(context.Background()); got.Thumbnails != first.Thumbnails {
		t.Errorf("the measurement must be cached for a minute: %d -> %d", first.Thumbnails, got.Thumbnails)
	}
	now = now.Add(StateCacheTTL + time.Second)
	if got := m.Usage(context.Background()); got.Thumbnails != 1010 {
		t.Errorf("after the TTL: %d, want 1010", got.Thumbnails)
	}
	put(t, dir, "cache/thumbs/ab/z-g.webp", 1)
	m.Invalidate()
	if got := m.Usage(context.Background()); got.Thumbnails != 1011 {
		t.Errorf("after Invalidate: %d, want 1011", got.Thumbnails)
	}
}

func TestToolDetector(t *testing.T) {
	calls := 0
	d := &ToolDetector{
		Lookup: func(name string) (string, error) {
			if name == "ffmpeg" {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + name, nil
		},
		Version: func(_ context.Context, path string, _ []string, _ bool) string { calls++; return "1.2.3" },
	}
	tools := d.Tools(context.Background())
	if len(tools) != 3 {
		t.Fatalf("%d tools", len(tools))
	}
	for _, tl := range tools {
		switch tl.Name {
		case "ffmpeg":
			if tl.Found || tl.Path != "" {
				t.Errorf("ffmpeg: %+v", tl)
			}
		default:
			if !tl.Found || tl.Version != "1.2.3" || tl.Path == "" || tl.Enables == "" {
				t.Errorf("%s: %+v", tl.Name, tl)
			}
		}
	}
	d.Tools(context.Background())
	if calls != 2 {
		t.Errorf("version run %d times, want 2 (cached second call)", calls)
	}
}
