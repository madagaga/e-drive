package media

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"

	"e-drive/internal/media/mediatest"
)

func TestExtractImageEXIF(t *testing.T) {
	taken := time.Date(2021, 7, 4, 13, 45, 10, 0, time.UTC)
	data := mediatest.JPEG(16, 8, 1, &mediatest.EXIF{
		Make: "TestCam", Model: "T-1", Orientation: 6, Taken: taken, Lat: 48.858333, Lon: -2.352222,
	})
	md, err := ExtractImage(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ExtractImage: %v", err)
	}
	if !md.TakenAt.Equal(taken) {
		t.Errorf("TakenAt = %v, want %v", md.TakenAt, taken)
	}
	if !strings.EqualFold(md.CameraMake, "TestCam") || md.CameraModel != "T-1" {
		t.Errorf("camera = %q %q", md.CameraMake, md.CameraModel)
	}
	// 16x8 pixels with orientation 6 (rotate 90): displayed 8x16.
	if md.Orientation != 6 || md.Width != 8 || md.Height != 16 {
		t.Errorf("orientation/size = %d %dx%d, want 6 8x16", md.Orientation, md.Width, md.Height)
	}
	if md.GPSLat == nil || md.GPSLon == nil || math.Abs(*md.GPSLat-48.858333) > 0.001 || math.Abs(*md.GPSLon+2.352222) > 0.001 {
		t.Errorf("GPS = %v %v", md.GPSLat, md.GPSLon)
	}
}

func TestExtractImageWithoutEXIF(t *testing.T) {
	md, err := ExtractImage(bytes.NewReader(mediatest.JPEG(16, 8, 2, nil)))
	if err != nil {
		t.Fatalf("ExtractImage: %v", err)
	}
	if md.Width != 16 || md.Height != 8 || !md.TakenAt.IsZero() || md.GPSLat != nil || md.Orientation != 0 {
		t.Errorf("unexpected metadata: %+v", md)
	}
}

func TestExtractImageGarbage(t *testing.T) {
	if _, err := ExtractImage(bytes.NewReader([]byte("definitely not an image, just text"))); err == nil {
		t.Error("garbage must report an error")
	}
	// A truncated JPEG must not panic.
	data := mediatest.JPEG(16, 8, 3, &mediatest.EXIF{Make: "X", Taken: time.Now()})
	for _, n := range []int{0, 3, 10, 30, len(data) / 2} {
		_, _ = ExtractImage(bytes.NewReader(data[:n]))
	}
}

func TestExtractVideo(t *testing.T) {
	created := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		rotation     int
		wantW, wantH int
	}{{0, 1920, 1080}, {90, 1080, 1920}, {270, 1080, 1920}, {180, 1920, 1080}} {
		data := mediatest.MP4(created, 12*time.Second+500*time.Millisecond, 1920, 1080, tc.rotation)
		md, err := ExtractVideo(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("rotation %d: %v", tc.rotation, err)
		}
		if !md.TakenAt.Equal(created) || md.DurationMs != 12500 || md.Width != tc.wantW || md.Height != tc.wantH {
			t.Errorf("rotation %d: %+v", tc.rotation, md)
		}
	}
	if _, err := ExtractVideo(bytes.NewReader([]byte("not a movie at all")), 18); err == nil {
		t.Error("garbage must report an error")
	}
	// Truncated at every length: no panic, no hang.
	data := mediatest.MP4(created, time.Second, 640, 480, 0)
	for n := 0; n < len(data); n += 7 {
		_, _ = ExtractVideo(bytes.NewReader(data[:n]), int64(n))
	}
}
