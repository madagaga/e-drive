package fsutil

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCopyFileKernelPath(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<16) // 1 MiB
	if err := os.WriteFile(src, data, 0o640); err != nil {
		t.Fatal(err)
	}
	mt := time.Unix(1_600_000_000, 0)
	_ = os.Chtimes(src, mt, mt)
	dst := filepath.Join(dir, "dst.bin")
	var got int64
	if err := CopyFile(context.Background(), src, dst, Options{Sync: true, KeepMtime: true, Progress: func(n int64) { got += n }}); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(dst)
	if !bytes.Equal(out, data) {
		t.Fatal("copy differs from the source")
	}
	if got != int64(len(data)) {
		t.Fatalf("progress reported %d bytes, want %d", got, len(data))
	}
	if fi, _ := os.Stat(dst); !fi.ModTime().Equal(mt) {
		t.Fatalf("mtime %v, want %v", fi.ModTime(), mt)
	}
	// An existing destination is refused unless Overwrite is set.
	if err := CopyFile(context.Background(), src, dst, Options{}); err == nil {
		t.Fatal("copy over an existing file succeeded")
	}
	if err := CopyFile(context.Background(), src, dst, Options{Overwrite: true}); err != nil {
		t.Fatal(err)
	}
}

func TestCopyGenericPathReportsProgress(t *testing.T) {
	data := strings.Repeat("x", 3*bufSize+17)
	var dst bytes.Buffer
	var got int64
	n, err := Copy(context.Background(), &dst, strings.NewReader(data), func(n int64) { got += n })
	if err != nil || n != int64(len(data)) || got != n || dst.String() != data {
		t.Fatalf("n=%d got=%d err=%v", n, got, err)
	}
}

func TestCopyHonoursCancellationBetweenChunks(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, bytes.Repeat([]byte("a"), 1<<20), 0o640); err != nil {
		t.Fatal(err)
	}
	// Canceled before the first chunk: nothing is copied.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := CopyFile(ctx, src, filepath.Join(dir, "d1"), Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	// Canceled from the progress callback of a generic copy: stops at the next read.
	ctx, cancel = context.WithCancel(context.Background())
	var dst bytes.Buffer
	n, err := Copy(ctx, &dst, strings.NewReader(strings.Repeat("y", 4*bufSize)), func(int64) { cancel() })
	if !errors.Is(err, context.Canceled) || n >= 4*bufSize {
		t.Fatalf("n=%d err=%v, want an early context.Canceled", n, err)
	}
}

func TestCopyTree(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(src, "a.txt"), []byte("aaa"), 0o640)
	_ = os.WriteFile(filepath.Join(src, "sub", "b.txt"), []byte("bbbb"), 0o640)
	dst := filepath.Join(dir, "dst")
	var got int64
	if err := CopyTree(context.Background(), src, dst, Options{Sync: true, Progress: func(n int64) { got += n }}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dst, "sub", "b.txt"))
	if err != nil || string(b) != "bbbb" || got != 7 {
		t.Fatalf("b=%q err=%v progress=%d", b, err, got)
	}
}
