package media

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/media/mediatest"
)

// TestToolsPreviewsIntegration runs the real libvips on what the preview readers produce, when installed:
// a picture of unknown size is not enlarged, an embedded raw preview comes out turned the way the raw file says,
// and a real HEIC (written by libvips when it can) is thumbnailed.
func TestToolsPreviewsIntegration(t *testing.T) {
	tl := DetectTools(context.Background(), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if !tl.Supports(domain.MediaImage) {
		t.Skip("vipsthumbnail is not installed")
	}
	dir := t.TempDir()
	thumb := func(src string, req ThumbRequest) (w, h int) {
		t.Helper()
		req.Kind, req.Src, req.Dst = domain.MediaImage, src, filepath.Join(dir, "out.tmp.webp")
		if err := tl.Thumbnail(context.Background(), req); err != nil {
			t.Fatalf("Thumbnail(%s): %v", filepath.Base(src), err)
		}
		w, h, ok := webpFileSize(t, req.Dst)
		if !ok {
			t.Fatal("not a WebP")
		}
		_ = os.Remove(req.Dst)
		return w, h
	}

	// Unknown dimensions (Width and Height 0): 64x32 stays 64x32, in the grid and in the large size.
	small := filepath.Join(dir, "small.jpg")
	if err := os.WriteFile(small, mediatest.JPEG(64, 32, 1, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	if w, h := thumb(small, ThumbRequest{}); w != 64 || h != 32 {
		t.Errorf("grid of a 64x32 picture of unknown size = %dx%d, want 64x32 (never enlarged)", w, h)
	}
	if w, h := thumb(small, ThumbRequest{Large: true}); w != 64 || h != 32 {
		t.Errorf("large = %dx%d, want 64x32", w, h)
	}
	if w, h := thumb(small, ThumbRequest{Rotation: 90}); w != 32 || h != 64 {
		t.Errorf("rotated 90 = %dx%d, want 32x64", w, h)
	}
	big := filepath.Join(dir, "big.jpg")
	if err := os.WriteFile(big, mediatest.JPEG(1200, 800, 1, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, h := thumb(big, ThumbRequest{}); h != ThumbHeight {
		t.Errorf("grid height of a large picture = %d, want %d", h, ThumbHeight)
	}

	// A raw preview: 200x100 in the file, orientation 6 (rotate 90): displayed 100x200.
	raw := mediatest.RAW(6, nil, mediatest.JPEG(200, 100, 2, nil))
	ps, err := FindPreviews(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	jpg, err := ReadPreview(bytes.NewReader(raw), ps[0])
	if err != nil {
		t.Fatal(err)
	}
	pv := filepath.Join(dir, "preview.jpg")
	if err := os.WriteFile(pv, WithOrientation(jpg, 6), 0o644); err != nil {
		t.Fatal(err)
	}
	if w, h := thumb(pv, ThumbRequest{}); w != 100 || h != 200 {
		t.Errorf("raw preview thumbnail = %dx%d, want 100x200 (turned by the orientation of the raw file)", w, h)
	}

	// A real HEIC, when this libvips can write one.
	if tl.vipsCLI == "" {
		return
	}
	heic := filepath.Join(dir, "real.heic")
	if out, err := exec.Command(tl.vipsCLI, "heifsave", big, heic).CombinedOutput(); err != nil {
		t.Logf("libvips cannot write HEIC here (%v: %s): HEIC decoding not tested", err, bytes.TrimSpace(out))
		return
	}
	if w, h := thumb(heic, ThumbRequest{}); h != ThumbHeight || w != 600 {
		t.Errorf("HEIC thumbnail = %dx%d, want 600x400", w, h)
	}
	if ps, err := FindPreviews(readerOf(t, heic), fileSize(t, heic)); err == nil {
		t.Logf("libheif-written HEIC carries %d JPEG previews", len(ps))
	}
}

func readerOf(t *testing.T, p string) *os.File {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func fileSize(t *testing.T, p string) int64 {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}
