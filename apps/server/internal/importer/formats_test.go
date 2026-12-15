package importer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

// bz2Fixture is `tar -cjf` of a.txt ("hello bzip2") and dir/b.txt ("second file"): the standard library has no bzip2
// writer.
const bz2Fixture = "QlpoOTFBWSZTWcFVeB0AAGlbkNIAQAH/hACIf2XeUAQAEQggAJIJUQJtBNGBoRmptTzUCqmqYRiD1AMgNAFbFCp+WwX1gouxVikMqSwmgoamp35YYXWrkJLEEkOCEr76VSc5UInk0o3KzpQoGl4wpJBZMMNVnhVopGm1rfydP6oR6cQrY5cJnC2REPJEQxIaCjsXckU4UJDBVXgd"

type tarEntry struct {
	name string
	data string
	typ  byte // 0 = regular file
	link string
}

func tarBytes(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: 0o644, Linkname: e.link}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(e.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := io.WriteString(tw, e.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// walkFormat returns the files of the archive at p as "path=content", sorted, and what was skipped.
func walkFormat(t *testing.T, p string, lim Limits) (files, skipped []string, err error) {
	t.Helper()
	ar, err := OpenArchive(p, lim)
	if err != nil {
		return nil, nil, err
	}
	defer ar.Close()
	err = ar.Walk(context.Background(), func(e Entry, r io.Reader) error {
		b, err := io.ReadAll(r)
		files = append(files, e.Path+"="+string(b))
		return err
	}, func(s Skipped) { skipped = append(skipped, s.Path) })
	sort.Strings(files)
	return files, skipped, err
}

func writeBytes(t *testing.T, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenArchiveReadsEveryFormatByContent(t *testing.T) {
	plain := tarBytes(t, tarEntry{name: "a.txt", data: "hello bzip2"}, tarEntry{name: "dir/", typ: tar.TypeDir}, tarEntry{name: "dir/b.txt", data: "second file"})
	bz, err := base64.StdEncoding.DecodeString(bz2Fixture)
	if err != nil {
		t.Fatal(err)
	}
	zp := filepath.Join(t.TempDir(), "x.zip")
	writeZip(t, zp, zentry{name: "a.txt", data: "hello bzip2"}, zentry{name: "dir/b.txt", data: "second file"})
	zb, _ := os.ReadFile(zp)
	want := []string{"a.txt=hello bzip2", "dir/b.txt=second file"}
	// The name says nothing: the format is recognized by its first bytes.
	for name, data := range map[string][]byte{"zip": zb, "tar": plain, "tar.gz": gzipBytes(t, plain), "tar.bz2": bz} {
		t.Run(name, func(t *testing.T) {
			files, _, err := walkFormat(t, writeBytes(t, "archive", data), DefaultLimits)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(files, "|") != strings.Join(want, "|") {
				t.Errorf("files = %v, want %v", files, want)
			}
		})
	}
}

func TestOpenArchiveRefusesUnsupportedFormats(t *testing.T) {
	for name, b := range map[string][]byte{
		"xz":   append([]byte{0xfd, '7', 'z', 'X', 'Z', 0}, make([]byte, 64)...),
		"zstd": append([]byte{0x28, 0xb5, 0x2f, 0xfd}, make([]byte, 64)...),
		"text": []byte("just some text, not an archive"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := OpenArchive(writeBytes(t, "a", b), DefaultLimits); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want invalid", err)
			}
		})
	}
}

func TestTarRefusesUnsafeEntries(t *testing.T) {
	b := tarBytes(t,
		tarEntry{name: "ok.txt", data: "fine"},
		tarEntry{name: "../evil.txt", data: "evil"},
		tarEntry{name: "/abs.txt", data: "evil"},
		tarEntry{name: "a/../../evil2.txt", data: "evil"},
		tarEntry{name: "link", typ: tar.TypeSymlink, link: "/etc/passwd"},
		tarEntry{name: "hard", typ: tar.TypeLink, link: "ok.txt"},
		tarEntry{name: "dev", typ: tar.TypeChar},
	)
	for name, data := range map[string][]byte{"tar": b, "tar.gz": gzipBytes(t, b)} {
		t.Run(name, func(t *testing.T) {
			files, skipped, err := walkFormat(t, writeBytes(t, "archive", data), DefaultLimits)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 || files[0] != "ok.txt=fine" {
				t.Errorf("files = %v: only ok.txt is a safe file", files)
			}
			if len(skipped) != 6 {
				t.Errorf("skipped = %v, want the 6 unsafe entries", skipped)
			}
		})
	}
}

func TestTarCaps(t *testing.T) {
	big := strings.Repeat("a", 4096)
	b := tarBytes(t, tarEntry{name: "a", data: big}, tarEntry{name: "b", data: big})
	cases := map[string]Limits{
		"entry size":  {MaxEntries: 10, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1000, MaxRatio: 1000, RatioFloor: 1 << 20},
		"total size":  {MaxEntries: 10, MaxTotalBytes: 5000, MaxEntryBytes: 1 << 30, MaxRatio: 1000, RatioFloor: 1 << 20},
		"entry count": {MaxEntries: 1, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1 << 30, MaxRatio: 1000, RatioFloor: 1 << 20},
	}
	for name, lim := range cases {
		for fmtName, data := range map[string][]byte{"tar": b, "tar.gz": gzipBytes(t, b)} {
			t.Run(name+"/"+fmtName, func(t *testing.T) {
				if _, _, err := walkFormat(t, writeBytes(t, "archive", data), lim); !errors.Is(err, ErrUnsafe) {
					t.Fatalf("err = %v, want ErrUnsafe", err)
				}
			})
		}
	}
	// A compressed tar that expands far beyond its size is a bomb.
	zeros := tarBytes(t, tarEntry{name: "z", data: strings.Repeat("\x00", 8<<20)})
	lim := Limits{MaxEntries: 10, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1 << 30, MaxRatio: 50, RatioFloor: 1 << 20}
	if _, _, err := walkFormat(t, writeBytes(t, "archive", gzipBytes(t, zeros)), lim); !errors.Is(err, ErrUnsafe) {
		t.Errorf("gzip bomb: err = %v, want ErrUnsafe", err)
	}
}

func TestIsArchiveNameCoversTheFormats(t *testing.T) {
	for _, n := range []string{"a.zip", "a.TAR", "a.tgz", "a.tar.gz", "a.tbz2", "a.tar.bz2"} {
		if !IsArchiveName(n) {
			t.Errorf("%s should be an archive", n)
		}
	}
	for _, n := range []string{"a.txt", "a.tar.xz", "a.tar.zst", "a.zip.part", "a.bz2"} {
		if IsArchiveName(n) {
			t.Errorf("%s should not be an archive", n)
		}
	}
}
