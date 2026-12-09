package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// LargeSize is the length in pixels of the long side of the large (lightbox) derivatives.
const LargeSize = 1920

// ThumbHeight is the height in pixels of the grid thumbnails. The grid is
// "justified" (rows of equal height, widths following the aspect ratios), so
// the thumbnails keep their aspect ratio and are sized by height; a picture
// smaller than that is not enlarged.
const ThumbHeight = 400

// Limits of the external tools.
const (
	imageTimeout = 30 * time.Second
	videoTimeout = 60 * time.Second
	// MaxPixels refuses pictures larger than this (a decompression bomb guard).
	MaxPixels = 200_000_000
	// maxToolOutput is how much of a tool's stderr is kept for an error message.
	maxToolOutput = 512
)

// ErrNoTool is wrapped by the errors of a Thumbnailer that lacks a tool or does
// not handle a format: the media row is then marked unsupported, not failed.
var ErrNoTool = errors.New("no tool for this media")

// ThumbRequest asks for a derivative of one file: the grid thumbnail, or the large one.
type ThumbRequest struct {
	Kind string // domain.MediaImage or domain.MediaVideo
	Mime string
	// Src is the OS path of the file; Dst the OS path of the WebP file to write.
	Src, Dst string
	// Width and Height are the displayed size when known (0 otherwise), the rotation included.
	Width, Height int
	DurationMs    int64
	// Large asks for the lightbox derivative (LargeSize on the long side, never enlarged) instead of the
	// grid thumbnail (ThumbHeight high).
	Large bool
	// Rotation is the user rotation in degrees clockwise (0, 90, 180, 270), on top of the EXIF orientation.
	Rotation int
}

// Thumbnailer produces grid thumbnails. Implementations must not touch Dst
// unless they succeed, must honour ctx (kill what they started) and must
// wrap ErrNoTool when they cannot handle the request.
type Thumbnailer interface {
	// Supports reports whether the kind of media can be handled at all (the
	// tools are installed).
	Supports(kind string) bool
	Thumbnail(ctx context.Context, req ThumbRequest) error
}

// Tools is the Thumbnailer that runs vipsthumbnail (libvips) and ffmpeg.
type Tools struct {
	vips, ffmpeg string // executable paths, "" when missing
	vipsCLI      string // the vips command (libvips-tools), used to rotate; "" when missing
	nice         string // path of nice(1) when usable
	log          *slog.Logger
}

var _ Thumbnailer = (*Tools)(nil)

// DetectTools looks for vipsthumbnail and ffmpeg in the PATH and logs what it
// finds (INFO with the versions, WARN for a missing tool). The application keeps
// working without them: thumbnails are then unsupported.
func DetectTools(ctx context.Context, log *slog.Logger) *Tools {
	t := &Tools{log: log}
	if p, err := exec.LookPath("vipsthumbnail"); err == nil {
		t.vips = p
		log.Info("thumbnails: vipsthumbnail found", "path", p, "version", toolVersion(ctx, p, "--vips-version"))
	} else {
		log.Warn("thumbnails: vipsthumbnail not found, image thumbnails are disabled (install libvips tools: apk add vips-tools / apt install libvips-tools)")
	}
	if p, err := exec.LookPath("vips"); err == nil {
		t.vipsCLI = p
	} else {
		log.Warn("thumbnails: vips not found, rotated pictures cannot be regenerated (install libvips tools)")
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		t.ffmpeg = p
		log.Info("thumbnails: ffmpeg found", "path", p, "version", toolVersion(ctx, p, "-version"))
	} else {
		log.Warn("thumbnails: ffmpeg not found, video posters are disabled (install ffmpeg: apk add ffmpeg / apt install ffmpeg)")
	}
	if runtime.GOOS == "linux" {
		if p, err := exec.LookPath("nice"); err == nil {
			t.nice = p
		}
	}
	return t
}

var versionRe = regexp.MustCompile(`\d+(\.\d+)+\S*`)

func toolVersion(ctx context.Context, path string, flag string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, flag).Output()
	if err != nil {
		return "unknown"
	}
	line, _, _ := bytes.Cut(out, []byte("\n"))
	if v := versionRe.Find(line); v != nil {
		return string(v)
	}
	return strings.TrimSpace(string(line))
}

// Supports implements Thumbnailer.
func (t *Tools) Supports(kind string) bool {
	switch kind {
	case domain.MediaImage:
		return t.vips != ""
	case domain.MediaVideo:
		return t.vips != "" && t.ffmpeg != ""
	}
	return false
}

// Thumbnail implements Thumbnailer.
func (t *Tools) Thumbnail(ctx context.Context, req ThumbRequest) error {
	if !t.Supports(req.Kind) {
		return fmt.Errorf("tool: %s tools are not installed: %w", req.Kind, ErrNoTool)
	}
	if req.Width > 0 && req.Height > 0 && int64(req.Width)*int64(req.Height) > MaxPixels {
		return fmt.Errorf("image is too large (%dx%d)", req.Width, req.Height)
	}
	src := req.Src
	timeout := imageTimeout
	if req.Kind == domain.MediaVideo {
		timeout = videoTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if req.Kind == domain.MediaVideo {
		poster := req.Dst + ".poster.jpg"
		defer os.Remove(poster)
		if err := t.poster(ctx, req, poster); err != nil {
			return err
		}
		src = poster
		req.Height = jpegHeight(poster) // the displayed size of the video is not always known; the frame's is
	}
	return t.vipsThumb(ctx, src, req)
}

// vipsThumb runs vipsthumbnail: sized (never enlarging), orientation applied, converted to sRGB, metadata
// stripped, WebP out. A user rotation takes a second step: the picture is scaled to a temporary lossless file,
// which `vips rot` turns while encoding the WebP (so that the lossy encoding happens once).
func (t *Tools) vipsThumb(ctx context.Context, src string, req ThumbRequest) error {
	turned := req.Rotation == 90 || req.Rotation == 270
	var size string
	if req.Large {
		size = strconv.Itoa(LargeSize) + "x" + strconv.Itoa(LargeSize) + ">" // ">" = only shrink
	} else {
		// ">" = only shrink: a picture smaller than the target (or of unknown size) is never enlarged.
		h := strconv.Itoa(ThumbHeight)
		if turned { // the picture is scaled before it is turned: its width becomes the final height
			size = h + "x>"
		} else {
			size = "x" + h + ">"
		}
	}
	if req.Rotation == 0 {
		return t.run(ctx, t.vips, src, "--size", size, "--rotate", "--export-profile", "srgb", "-o", req.Dst+"[Q=78,strip]")
	}
	if t.vipsCLI == "" {
		return fmt.Errorf("tool: the vips command is not installed: %w", ErrNoTool)
	}
	mid := req.Dst + ".rot.png"
	defer os.Remove(mid)
	if err := t.run(ctx, t.vips, src, "--size", size, "--rotate", "--export-profile", "srgb", "-o", mid+"[compression=1,strip]"); err != nil {
		return err
	}
	return t.run(ctx, t.vipsCLI, "rot", mid, req.Dst+"[Q=78,strip]", "d"+strconv.Itoa(req.Rotation))
}

// poster extracts one frame of the video: at one second, or at the start of a
// clip shorter than two seconds.
func (t *Tools) poster(ctx context.Context, req ThumbRequest, out string) error {
	at := "1"
	if req.DurationMs > 0 && req.DurationMs < 2000 {
		at = "0"
	} else if req.DurationMs >= 20_000 { // long video: 10 % in, past intros and black frames
		at = strconv.FormatFloat(float64(req.DurationMs)/10000, 'f', 1, 64)
	}
	return t.run(ctx, t.ffmpeg, "-nostdin", "-v", "error", "-y", "-ss", at, "-i", req.Src, "-frames:v", "1",
		"-vf", `scale=-2:min(ih\,`+strconv.Itoa(2*ThumbHeight)+`)`, "-q:v", "3", out)
}

// jpegHeight returns the pixel height of a JPEG file, 0 when it cannot be read.
func jpegHeight(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	cfg, err := jpeg.DecodeConfig(f)
	if err != nil {
		return 0
	}
	return cfg.Height
}

// run executes a tool with a timeout (the context), low priority when nice is
// available, and a single libvips thread (parallelism comes from the worker pool).
func (t *Tools) run(ctx context.Context, exe string, args ...string) error {
	if t.nice != "" {
		args = append([]string{"-n", "10", exe}, args...)
		exe = t.nice
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = append(os.Environ(), "VIPS_CONCURRENCY=1")
	cmd.WaitDelay = 2 * time.Second // do not wait for a child that holds the pipes after the kill
	var stderr bytes.Buffer
	cmd.Stderr = &limitedBuffer{buf: &stderr, max: maxToolOutput}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", filepath.Base(exe), ctx.Err())
		}
		return fmt.Errorf("%s: %w: %s", filepath.Base(exe), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
