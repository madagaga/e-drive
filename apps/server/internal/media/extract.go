// Package media extracts the metadata of images and videos in pure Go and
// produces their grid thumbnails with external tools (libvips, ffmpeg), through
// a small priority queue. It depends on the domain and storage contracts only.
package media

import (
	"fmt"
	"image"
	_ "image/gif" // register the decoders used by image.DecodeConfig
	_ "image/jpeg"
	_ "image/png"
	"io"
	"time"

	"github.com/evanoberholster/imagemeta"
)

// Metadata is what could be read from a media file; zero values mean "unknown".
type Metadata struct {
	TakenAt time.Time
	// Width and Height are the displayed dimensions (orientation applied).
	Width, Height int
	Orientation   int // EXIF orientation 1-8
	CameraMake    string
	CameraModel   string
	GPSLat        *float64
	GPSLon        *float64
	DurationMs    int64
	// Codec is the video codec as a four-character code (avc1, hvc1, av01...), "" when unknown.
	Codec string
}

// ExtractImage reads the EXIF (and the other container metadata the imagemeta
// library understands: JPEG, TIFF and raw TIFF, HEIC/AVIF, CR3, PNG) and the
// pixel size of an image. A file without metadata is not an error: the result is
// then simply sparse. It never panics on malformed input.
func ExtractImage(r io.ReadSeeker) (md Metadata, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("metadata parser panic: %v", p)
		}
	}()
	var rawW, rawH int
	ex, exErr := imagemeta.Decode(r)
	if exErr == nil || ex.ImageType != 0 {
		md.TakenAt = ex.OriginalDate()
		if md.TakenAt.IsZero() {
			md.TakenAt = ex.DigitizedDate()
		}
		md.CameraMake, md.CameraModel = ex.IFD0.Make, ex.IFD0.Model
		md.Orientation = int(ex.IFD0.Orientation)
		if lat, lon := ex.GPS.Latitude(), ex.GPS.Longitude(); lat != 0 || lon != 0 {
			if lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180 {
				md.GPSLat, md.GPSLon = &lat, &lon
			}
		}
		rawW, rawH = int(ex.ExifIFD.PixelXDimension), int(ex.ExifIFD.PixelYDimension)
		if rawW == 0 || rawH == 0 {
			rawW, rawH = int(ex.IFD0.ImageWidth), int(ex.IFD0.ImageHeight)
		}
	}
	// The decoder of the standard library knows the exact size of JPEG, PNG and GIF.
	if _, serr := r.Seek(0, io.SeekStart); serr == nil {
		if cfg, _, cerr := image.DecodeConfig(r); cerr == nil && cfg.Width > 0 && cfg.Height > 0 {
			rawW, rawH = cfg.Width, cfg.Height
		}
	}
	if rawW == 0 || rawH == 0 {
		if _, serr := r.Seek(0, io.SeekStart); serr == nil {
			if w, h, ok := webpSize(r); ok {
				rawW, rawH = w, h
			}
		}
	}
	if md.Orientation < 1 || md.Orientation > 8 {
		md.Orientation = 0
	}
	md.Width, md.Height = rawW, rawH
	if md.Orientation >= 5 { // the image is displayed rotated by 90 degrees
		md.Width, md.Height = rawH, rawW
	}
	if rawW == 0 && rawH == 0 && md.TakenAt.IsZero() && md.CameraMake == "" && exErr != nil {
		return md, fmt.Errorf("no metadata: %w", exErr)
	}
	return md, nil
}

// ExtractVideo reads the creation time, duration and displayed size of an MP4
// or QuickTime file (r with the given size); other containers yield an error
// and the caller falls back to the file time.
func ExtractVideo(r io.ReaderAt, size int64) (Metadata, error) {
	info, err := parseMP4(r, size)
	md := Metadata{TakenAt: info.Created, Width: info.Width, Height: info.Height, DurationMs: info.DurationMs, Codec: info.Codec}
	return md, err
}
