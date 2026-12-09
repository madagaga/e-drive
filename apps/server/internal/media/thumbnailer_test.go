package media

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/media/mediatest"
)

func TestToolsMissing(t *testing.T) {
	tl := &Tools{log: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	if tl.Supports(domain.MediaImage) || tl.Supports(domain.MediaVideo) || tl.Supports("audio") {
		t.Error("a Tools value without executables supports nothing")
	}
	err := tl.Thumbnail(context.Background(), ThumbRequest{Kind: domain.MediaImage, Src: "x.jpg", Dst: "y.webp"})
	if !errors.Is(err, ErrNoTool) {
		t.Errorf("err = %v, want ErrNoTool", err)
	}
	// ffmpeg alone is not enough for a poster: libvips makes the final thumbnail.
	tl.ffmpeg = "ffmpeg"
	if tl.Supports(domain.MediaVideo) {
		t.Error("video needs both tools")
	}
}

func TestToolsPixelGuard(t *testing.T) {
	tl := &Tools{vips: "vipsthumbnail"}
	err := tl.Thumbnail(context.Background(), ThumbRequest{Kind: domain.MediaImage, Src: "x", Dst: "y", Width: 30000, Height: 30000})
	if err == nil || errors.Is(err, ErrNoTool) {
		t.Errorf("a 900 MP image must fail before running any tool, got %v", err)
	}
}

func TestToolsTimeoutKillsTheProcess(t *testing.T) {
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep(1) available")
	}
	tl := &Tools{}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = tl.run(ctx, sleep, "30")
	if err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("run = %v after %v, want a quick failure", err, time.Since(start))
	}
}

// TestToolsIntegration runs the real vipsthumbnail (and ffmpeg) when installed.
func TestToolsIntegration(t *testing.T) {
	tl := DetectTools(context.Background(), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if !tl.Supports(domain.MediaImage) {
		t.Skip("vipsthumbnail is not installed")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "in.jpg")
	if err := os.WriteFile(src, mediatest.JPEG(64, 32, 1, &mediatest.EXIF{Orientation: 6}), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out.tmp.webp")
	if err := tl.Thumbnail(context.Background(), ThumbRequest{Kind: domain.MediaImage, Src: src, Dst: dst, Width: 32, Height: 64}); err != nil {
		t.Fatalf("Thumbnail: %v", err)
	}
	assertWebP(t, dst)
	// A picture smaller than the target is not enlarged.
	if w, h, ok := webpFileSize(t, dst); !ok || w != 32 || h != 64 {
		t.Errorf("size = %dx%d (ok=%v), want 32x64 (rotated, not enlarged)", w, h, ok)
	}

	// A corrupt picture fails cleanly and leaves nothing behind.
	bad := filepath.Join(dir, "bad.jpg")
	if err := os.WriteFile(bad, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "bad.tmp.webp")
	if err := tl.Thumbnail(context.Background(), ThumbRequest{Kind: domain.MediaImage, Src: bad, Dst: out}); err == nil {
		t.Error("a corrupt image must fail")
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed thumbnail must not leave an output file")
	}

	if !tl.Supports(domain.MediaVideo) {
		t.Log("ffmpeg is not installed: video poster not tested")
		return
	}
	clip := filepath.Join(dir, "clip.mp4")
	if err := exec.Command(tl.ffmpeg, "-nostdin", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=10", "-t", "3",
		"-pix_fmt", "yuv420p", clip).Run(); err != nil {
		t.Skipf("cannot create a test video: %v", err)
	}
	poster := filepath.Join(dir, "poster.tmp.webp")
	if err := tl.Thumbnail(context.Background(), ThumbRequest{Kind: domain.MediaVideo, Src: clip, Dst: poster, DurationMs: 3000}); err != nil {
		t.Fatalf("video poster: %v", err)
	}
	assertWebP(t, poster)
	if w, h, ok := webpFileSize(t, poster); !ok || w != 320 || h != 240 {
		t.Errorf("poster size = %dx%d, want 320x240 (not enlarged)", w, h)
	}
	if _, err := os.Stat(poster + ".poster.jpg"); err == nil {
		t.Error("the intermediate poster frame must be removed")
	}
}

func assertWebP(t *testing.T, p string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil || len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		t.Fatalf("%s is not a WebP file: %v (%d bytes)", p, err, len(b))
	}
}

func webpFileSize(t *testing.T, p string) (w, h int, ok bool) {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return webpSize(f)
}
