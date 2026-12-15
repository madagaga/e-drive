package importer

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

func extractTo(t *testing.T, entries []zentry, lim Limits, free func(string) (int64, error)) (string, ExtractStats, error) {
	t.Helper()
	dir := t.TempDir()
	zp := filepath.Join(dir, "a.zip")
	writeZip(t, zp, entries...)
	dest := filepath.Join(dir, "out")
	st, err := ExtractZip(context.Background(), zp, dest, lim, free, 0)
	return dest, st, err
}

func TestExtractZipWritesTheTree(t *testing.T) {
	dest, st, err := extractTo(t, []zentry{
		{name: "Takeout/Google Photos/Trip/a.jpg", data: "AAA"},
		{name: "Takeout/Google Photos/Trip/", data: ""},
		{name: "readme.txt", data: "hello"},
	}, DefaultLimits, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files != 2 || st.Bytes != 8 {
		t.Errorf("stats = %+v", st)
	}
	b, err := os.ReadFile(filepath.Join(dest, "Takeout", "Google Photos", "Trip", "a.jpg"))
	if err != nil || string(b) != "AAA" {
		t.Errorf("a.jpg = %q, %v", b, err)
	}
}

func TestExtractZipRefusesUnsafePaths(t *testing.T) {
	for name, entry := range map[string]string{
		"parent":          "../evil.txt",
		"nested parent":   "a/../../evil.txt",
		"absolute":        "/etc/evil.txt",
		"drive letter":    "C:/evil.txt",
		"backslash":       `..\evil.txt`,
		"backslash inner": `a\..\..\evil.txt`,
	} {
		t.Run(name, func(t *testing.T) {
			dest, _, err := extractTo(t, []zentry{{name: "ok.txt", data: "x"}, {name: entry, data: "evil"}}, DefaultLimits, nil)
			if !errors.Is(err, ErrUnsafe) || !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want ErrUnsafe", err)
			}
			// The archive is refused before anything is written, inside or outside the folder.
			if _, serr := os.Stat(filepath.Join(dest, "ok.txt")); serr == nil {
				t.Error("a file was written although the archive is unsafe")
			}
			if _, serr := os.Stat(filepath.Join(filepath.Dir(dest), "evil.txt")); serr == nil {
				t.Error("a file escaped the extraction folder")
			}
		})
	}
}

func TestExtractZipRefusesLinksAndDevices(t *testing.T) {
	for name, mode := range map[string]fs.FileMode{"symlink": fs.ModeSymlink | 0o777, "device": fs.ModeDevice | 0o600} {
		t.Run(name, func(t *testing.T) {
			_, _, err := extractTo(t, []zentry{{name: "l", data: "/etc/passwd", mode: mode}}, DefaultLimits, nil)
			if !errors.Is(err, ErrUnsafe) {
				t.Fatalf("err = %v, want ErrUnsafe", err)
			}
		})
	}
}

func TestExtractZipBombLimits(t *testing.T) {
	zeros := strings.Repeat("\x00", 4<<20) // compresses to a few KiB
	cases := map[string]struct {
		entries []zentry
		lim     Limits
	}{
		"ratio":       {[]zentry{{name: "z.bin", data: zeros}}, Limits{MaxEntries: 10, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1 << 30, MaxRatio: 50, RatioFloor: 1 << 20}},
		"entry size":  {[]zentry{{name: "z.bin", data: zeros}}, Limits{MaxEntries: 10, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1 << 20, MaxRatio: 1 << 20, RatioFloor: 1 << 20}},
		"total size":  {[]zentry{{name: "a", data: zeros}, {name: "b", data: zeros}}, Limits{MaxEntries: 10, MaxTotalBytes: 6 << 20, MaxEntryBytes: 1 << 30, MaxRatio: 1 << 20, RatioFloor: 1 << 20}},
		"entry count": {[]zentry{{name: "a", data: "1"}, {name: "b", data: "2"}, {name: "c", data: "3"}}, Limits{MaxEntries: 2, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1 << 30, MaxRatio: 1000, RatioFloor: 1 << 20}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dest, _, err := extractTo(t, c.entries, c.lim, nil)
			if !errors.Is(err, ErrUnsafe) {
				t.Fatalf("err = %v, want ErrUnsafe", err)
			}
			if entries, _ := os.ReadDir(dest); len(entries) != 0 {
				t.Errorf("%d entries were written before the bomb was refused", len(entries))
			}
		})
	}
}

func TestExtractZipChecksFreeSpace(t *testing.T) {
	entries := []zentry{{name: "a", data: strings.Repeat("x", 1000)}}
	_, _, err := extractTo(t, entries, DefaultLimits, func(string) (int64, error) { return 999, nil })
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err = %v, want a conflict", err)
	}
	if f := failureOf(err); f == nil || f.Code != CodeExtractNoRoom || f.Params["needed"] != int64(1000) {
		t.Errorf("failure = %+v", f)
	}
	if _, _, err := extractTo(t, entries, DefaultLimits, func(string) (int64, error) { return 1000, nil }); err != nil {
		t.Errorf("exactly enough room: %v", err)
	}
	if _, _, err := extractTo(t, entries, DefaultLimits, func(string) (int64, error) { return -1, errors.New("unknown") }); err != nil {
		t.Errorf("unknown free space must not block: %v", err)
	}
}

func TestExtractZipStopsWhenCanceled(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "a.zip")
	writeZip(t, zp, zentry{name: "a", data: "1"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ExtractZip(ctx, zp, filepath.Join(dir, "out"), DefaultLimits, nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestExtractZipRefusesNonZip(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(zp, bytes.Repeat([]byte("nope"), 100), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractZip(context.Background(), zp, filepath.Join(dir, "out"), DefaultLimits, nil, 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}
