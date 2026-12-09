package importer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// walkAll reads every file of an archive into a map, and returns what was skipped.
func walkAll(t *testing.T, p string, lim Limits) (map[string]string, []Skipped, error) {
	t.Helper()
	ar, err := OpenArchive(p, lim)
	if err != nil {
		return nil, nil, err
	}
	defer ar.Close()
	files := map[string]string{}
	var skipped []Skipped
	err = ar.Walk(context.Background(), func(e Entry, r io.Reader) error {
		b, err := io.ReadAll(r)
		files[e.Path] = string(b)
		return err
	}, func(s Skipped) { skipped = append(skipped, s) })
	return files, skipped, err
}

func TestZipSlipEntriesAreRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "evil.zip")
	writeZip(t, p,
		zentry{name: "Takeout/Drive/ok.txt", data: "fine"},
		zentry{name: "../evil.txt", data: "x"},
		zentry{name: "Takeout/../../evil2.txt", data: "x"},
		zentry{name: "/abs/evil3.txt", data: "x"},
		zentry{name: `C:\win\evil4.txt`, data: "x"},
		zentry{name: "Takeout/Drive/also-ok.txt", data: "fine too"},
	)
	files, skipped, err := walkAll(t, p, DefaultLimits)
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(files) != 2 || files["Takeout/Drive/ok.txt"] != "fine" || files["Takeout/Drive/also-ok.txt"] != "fine too" {
		t.Errorf("files = %v", files)
	}
	unsafe := 0
	for _, s := range skipped {
		if s.Kind == SkipUnsafe {
			unsafe++
		}
	}
	if unsafe != 4 {
		t.Errorf("%d unsafe entries reported, want 4: %+v", unsafe, skipped)
	}
}

func TestCleanEntryPath(t *testing.T) {
	for _, bad := range []string{"", "../a", "a/../../b", "/a", "a\x00b", `..\a`, "C:/a", "a/..", "bad\xff"} {
		if _, err := CleanEntryPath(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		} else if !errors.Is(err, ErrUnsafe) {
			t.Errorf("%q: error %v does not match ErrUnsafe", bad, err)
		}
	}
	if got, err := CleanEntryPath("a//b/./c.txt"); err != nil || got != "a/b/c.txt" {
		t.Errorf("clean = %q, %v", got, err)
	}
}

func TestSymlinksAndDevicesAreSkipped(t *testing.T) {
	p := filepath.Join(t.TempDir(), "links.zip")
	writeZip(t, p,
		zentry{name: "Takeout/Drive/a.txt", data: "a"},
		zentry{name: "Takeout/Drive/link", data: "/etc/passwd", mode: os.ModeSymlink | 0o777},
		zentry{name: "Takeout/Drive/pipe", data: "", mode: os.ModeNamedPipe | 0o644},
		zentry{name: "Takeout/Drive/dir/", data: ""},
	)
	files, skipped, err := walkAll(t, p, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files["Takeout/Drive/a.txt"] != "a" {
		t.Errorf("files = %v", files)
	}
	kinds := map[SkipKind]int{}
	for _, s := range skipped {
		kinds[s.Kind]++
	}
	if kinds[SkipLink] != 1 || kinds[SkipSpecial] != 1 || kinds[SkipDir] != 1 {
		t.Errorf("skipped kinds = %v", kinds)
	}
}

func TestZipBombLimits(t *testing.T) {
	dir := t.TempDir()
	lim := Limits{MaxEntries: 5, MaxTotalBytes: 1 << 20, MaxEntryBytes: 512 << 10, MaxRatio: 50, RatioFloor: 4 << 10}

	// Too many entries.
	var many []zentry
	for i := 0; i < 10; i++ {
		many = append(many, zentry{name: "f" + string(rune('a'+i)), data: "x"})
	}
	p := filepath.Join(dir, "many.zip")
	writeZip(t, p, many...)
	if _, _, err := walkAll(t, p, lim); !errors.Is(err, ErrUnsafe) {
		t.Errorf("entry count: err = %v", err)
	}

	// An entry that is too big once expanded.
	p = filepath.Join(dir, "big.zip")
	writeZip(t, p, zentry{name: "big", data: strings.Repeat("ab", 400<<10)})
	if _, _, err := walkAll(t, p, lim); !errors.Is(err, ErrUnsafe) {
		t.Errorf("entry size: err = %v", err)
	}

	// A high compression ratio (zeros).
	p = filepath.Join(dir, "zeros.zip")
	writeZip(t, p, zentry{name: "zeros", data: strings.Repeat("\x00", 300<<10)})
	if _, _, err := walkAll(t, p, lim); !errors.Is(err, ErrUnsafe) || !strings.Contains(err.Error(), "compressed") {
		t.Errorf("ratio: err = %v", err)
	}

	// The total of many small, innocent entries.
	var tot []zentry
	for i := 0; i < 4; i++ {
		tot = append(tot, zentry{name: "t" + string(rune('a'+i)), data: string(randomBytes(400 << 10))})
	}
	p = filepath.Join(dir, "total.zip")
	writeZip(t, p, tot...)
	if _, _, err := walkAll(t, p, lim); !errors.Is(err, ErrUnsafe) || !strings.Contains(err.Error(), "expands") {
		t.Errorf("total: err = %v", err)
	}

	// A normal archive passes.
	p = filepath.Join(dir, "ok.zip")
	writeZip(t, p, zentry{name: "a", data: "hello"}, zentry{name: "b", data: string(randomBytes(10 << 10))})
	if files, _, err := walkAll(t, p, lim); err != nil || len(files) != 2 {
		t.Errorf("normal archive: %v %v", len(files), err)
	}
}

func TestEntryLargerThanAnnouncedIsRefused(t *testing.T) {
	r := &exact{r: strings.NewReader("0123456789"), left: 4, name: "x"}
	if _, err := io.ReadAll(r); !errors.Is(err, ErrUnsafe) {
		t.Errorf("err = %v", err)
	}
	r = &exact{r: strings.NewReader("0123"), left: 4, name: "x"}
	if b, err := io.ReadAll(r); err != nil || string(b) != "0123" {
		t.Errorf("exact size: %q %v", b, err)
	}
}

func writeTgz(t *testing.T, p string, entries []tar.Header, data []string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for i, h := range entries {
		h.Size = int64(len(data[i]))
		if h.Typeflag == tar.TypeSymlink {
			h.Size = 0
		}
		if h.ModTime.IsZero() {
			h.ModTime = time.Unix(1600000000, 0)
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write([]byte(data[i])); err != nil {
				t.Fatal(err)
			}
		}
	}
	tw.Close()
	gz.Close()
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTgzArchive(t *testing.T) {
	p := filepath.Join(t.TempDir(), "t.tgz")
	writeTgz(t, p, []tar.Header{
		{Name: "Takeout/Drive/a.txt", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "../evil.txt", Typeflag: tar.TypeReg, Mode: 0o644},
		{Name: "Takeout/Drive/l", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		{Name: "Takeout/Drive/dir/", Typeflag: tar.TypeDir},
		{Name: "Takeout/Drive/b.txt", Typeflag: tar.TypeReg, Mode: 0o644},
	}, []string{"A", "x", "", "", "B"})
	files, skipped, err := walkAll(t, p, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files["Takeout/Drive/a.txt"] != "A" || files["Takeout/Drive/b.txt"] != "B" {
		t.Errorf("files = %v", files)
	}
	kinds := map[SkipKind]int{}
	for _, s := range skipped {
		kinds[s.Kind]++
	}
	if kinds[SkipUnsafe] != 1 || kinds[SkipLink] != 1 || kinds[SkipDir] != 1 {
		t.Errorf("skipped = %v", kinds)
	}

	// The ratio of a whole tgz stands in for the ratio of an entry.
	p = filepath.Join(t.TempDir(), "bomb.tgz")
	writeTgz(t, p, []tar.Header{{Name: "z", Typeflag: tar.TypeReg, Mode: 0o644}, {Name: "z2", Typeflag: tar.TypeReg, Mode: 0o644}},
		[]string{strings.Repeat("\x00", 2<<20), strings.Repeat("\x00", 2<<20)})
	lim := DefaultLimits
	lim.MaxRatio, lim.RatioFloor = 100, 1<<20
	if _, _, err := walkAll(t, p, lim); !errors.Is(err, ErrUnsafe) {
		t.Errorf("tgz bomb: err = %v", err)
	}
}

func TestTreeArchive(t *testing.T) {
	root := t.TempDir()
	mk := func(rel, data string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("Takeout/Drive/a.txt", "A")
	mk("Takeout/Google Photos/Trip/b.jpg", "B")
	files, _, err := walkAll(t, root, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files["Takeout/Drive/a.txt"] != "A" || files["Takeout/Google Photos/Trip/b.jpg"] != "B" {
		t.Errorf("files = %v", files)
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "Takeout", "Drive", "link.txt")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	files, skipped, err := walkAll(t, root, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Errorf("files = %v", files)
	}
	if len(skipped) != 1 || skipped[0].Kind != SkipLink {
		t.Errorf("skipped = %+v (the link must not be followed)", skipped)
	}
}

func TestOpenArchiveRejectsOtherFiles(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(p, []byte("<html>not an archive</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenArchive(p, DefaultLimits); err == nil {
		t.Error("an HTML file was opened as an archive")
	}
}
