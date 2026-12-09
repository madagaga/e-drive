package media

import (
	"bytes"
	"testing"
	"time"

	"e-drive/internal/media/mediatest"
)

func TestVideoCodec(t *testing.T) {
	created := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	for _, codec := range []string{"avc1", "hvc1", "hev1", "av01", "vp09"} {
		data := mediatest.MP4Codec(created, 3*time.Second, 1280, 720, 0, codec)
		md, err := ExtractVideo(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("%s: %v", codec, err)
		}
		if md.Codec != codec || md.Width != 1280 || md.DurationMs != 3000 {
			t.Errorf("%s: got codec %q, %dx%d, %d ms", codec, md.Codec, md.Width, md.Height, md.DurationMs)
		}
	}
	// A garbage code, a truncated stsd and a cut file give no codec and no panic.
	data := mediatest.MP4Codec(created, time.Second, 64, 48, 0, "avc1")
	bad := bytes.Replace(data, []byte("avc1"), []byte{'a', 0, 0xFF, '1'}, 1)
	if md, _ := ExtractVideo(bytes.NewReader(bad), int64(len(bad))); md.Codec != "" {
		t.Errorf("codec = %q for a garbage code", md.Codec)
	}
	for n := 0; n < len(data); n += 3 {
		_, _ = ExtractVideo(bytes.NewReader(data[:n]), int64(n))
	}
}
