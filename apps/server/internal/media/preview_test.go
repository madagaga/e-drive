package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"math/rand"
	"testing"

	"e-drive/internal/media/mediatest"
)

// countingReaderAt records how much is read.
type countingReaderAt struct {
	b     []byte
	bytes int
	calls int
}

func (c *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	c.calls++
	if off < 0 || off >= int64(len(c.b)) {
		return 0, errors.New("EOF")
	}
	n := copy(p, c.b[off:])
	c.bytes += n
	if n < len(p) {
		return n, errors.New("EOF")
	}
	return n, nil
}

func decodes(t *testing.T, b []byte, w, h int) {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("preview is not a valid JPEG: %v", err)
	}
	if img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		t.Errorf("preview is %v, want %dx%d", img.Bounds(), w, h)
	}
}

func TestRawPreviews(t *testing.T) {
	thumb := mediatest.JPEG(40, 30, 1, nil)
	prev := mediatest.JPEG(320, 240, 2, nil)
	raw := mediatest.RAW(6, thumb, prev)
	ps, err := FindPreviews(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].LongSide() != 40 || ps[1].LongSide() != 320 {
		t.Fatalf("previews = %+v, want the 40 px thumbnail then the 320 px preview (the lossless strip is no preview)", ps)
	}
	if p, _ := PickPreview(ps, 30); p.LongSide() != 40 {
		t.Errorf("want 30: picked %d, the smallest that is large enough", p.LongSide())
	}
	if p, _ := PickPreview(ps, 100); p.LongSide() != 320 {
		t.Errorf("want 100: picked %d", p.LongSide())
	}
	if p, _ := PickPreview(ps, 5000); p.LongSide() != 320 {
		t.Errorf("want 5000: picked %d, the largest there is", p.LongSide())
	}
	got, err := ReadPreview(bytes.NewReader(raw), ps[1])
	if err != nil {
		t.Fatal(err)
	}
	decodes(t, got, 320, 240)
	if !bytes.Equal(got, prev) {
		t.Error("the preview bytes differ from the embedded JPEG")
	}
	if _, ok := PickPreview(nil, 10); ok {
		t.Error("no previews, nothing to pick")
	}
}

func TestRawWithoutPreview(t *testing.T) {
	raw := mediatest.RAW(1, nil, nil)
	if _, err := FindPreviews(bytes.NewReader(raw), int64(len(raw))); !errors.Is(err, ErrNoPreview) {
		t.Errorf("err = %v, want ErrNoPreview", err)
	}
	if _, err := FindPreviews(bytes.NewReader([]byte("not a raw file at all")), 21); !errors.Is(err, ErrNoPreview) {
		t.Errorf("err = %v, want ErrNoPreview", err)
	}
	if _, err := FindPreviews(bytes.NewReader(nil), 0); !errors.Is(err, ErrNoPreview) {
		t.Errorf("empty file: err = %v, want ErrNoPreview", err)
	}
}

func TestHeicPreviews(t *testing.T) {
	item := mediatest.JPEG(200, 150, 3, nil)
	exif := mediatest.JPEG(80, 60, 4, nil)
	for name, tc := range map[string]struct {
		heic  []byte
		sides []int
	}{
		"jpeg item and exif thumbnail": {mediatest.HEIC(item, exif), []int{80, 200}},
		"exif thumbnail only":          {mediatest.HEIC(nil, exif), []int{80}},
		"jpeg item only":               {mediatest.HEIC(item, nil), []int{200}},
	} {
		ps, err := FindPreviews(bytes.NewReader(tc.heic), int64(len(tc.heic)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var sides []int
		for _, p := range ps {
			sides = append(sides, p.LongSide())
		}
		if len(sides) != len(tc.sides) {
			t.Errorf("%s: sides = %v, want %v", name, sides, tc.sides)
			continue
		}
		for i := range sides {
			if sides[i] != tc.sides[i] {
				t.Errorf("%s: sides = %v, want %v", name, sides, tc.sides)
			}
		}
		b, err := ReadPreview(bytes.NewReader(tc.heic), ps[len(ps)-1])
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
			t.Errorf("%s: extracted preview is not a JPEG: %v", name, err)
		}
	}
	// Only HEVC-coded items: nothing a pure Go reader can use (the caller falls back to libvips).
	plain := mediatest.HEIC(nil, nil)
	if _, err := FindPreviews(bytes.NewReader(plain), int64(len(plain))); !errors.Is(err, ErrNoPreview) {
		t.Errorf("err = %v, want ErrNoPreview", err)
	}
}

// TestPreviewMalformed truncates and corrupts valid files in every way: no panic, no unbounded read.
func TestPreviewMalformed(t *testing.T) {
	files := map[string][]byte{
		"raw":  mediatest.RAW(6, mediatest.JPEG(40, 30, 1, nil), mediatest.JPEG(320, 240, 2, nil)),
		"heic": mediatest.HEIC(mediatest.JPEG(200, 150, 3, nil), mediatest.JPEG(80, 60, 4, nil)),
	}
	rnd := rand.New(rand.NewSource(1))
	for name, full := range files {
		var cases [][]byte
		for n := 0; n < len(full); n += 7 { // every truncation
			cases = append(cases, full[:n])
		}
		for i := 0; i < 400; i++ { // random byte corruption, biased to the headers
			c := append([]byte(nil), full...)
			for j := 0; j < 1+rnd.Intn(6); j++ {
				pos := rnd.Intn(len(c))
				if rnd.Intn(2) == 0 {
					pos = rnd.Intn(min(len(c), 200))
				}
				c[pos] = byte(rnd.Intn(256))
			}
			cases = append(cases, c)
		}
		for i, c := range cases {
			cr := &countingReaderAt{b: c}
			// the declared size is the real one of the (possibly cut) file; a lying size is tested below
			ps, err := FindPreviews(cr, int64(len(c)))
			if cr.bytes > 1<<20 {
				t.Fatalf("%s case %d: read %d bytes of a %d byte file", name, i, cr.bytes, len(c))
			}
			for _, p := range ps {
				if p.Offset < 0 || p.Length <= 0 || p.Offset+p.Length > int64(len(c)) {
					t.Fatalf("%s case %d: preview %+v outside the file (%d bytes)", name, i, p, len(c))
				}
			}
			_ = err
		}
	}
}

func TestPreviewHostileSizes(t *testing.T) {
	// A TIFF whose preview claims to be 4 GB, and whose IFD loops back on itself.
	var b bytes.Buffer
	b.WriteString("II")
	_ = binary.Write(&b, binary.LittleEndian, uint16(42))
	_ = binary.Write(&b, binary.LittleEndian, uint32(8))
	_ = binary.Write(&b, binary.LittleEndian, uint16(2))
	for _, e := range [][3]uint32{{0x0201, 4, 100}, {0x0202, 4, 0xFFFFFFF0}} {
		_ = binary.Write(&b, binary.LittleEndian, uint16(e[0]))
		_ = binary.Write(&b, binary.LittleEndian, uint16(e[1]))
		_ = binary.Write(&b, binary.LittleEndian, uint32(1))
		_ = binary.Write(&b, binary.LittleEndian, e[2])
	}
	_ = binary.Write(&b, binary.LittleEndian, uint32(8)) // next IFD: itself
	b.Write(make([]byte, 200))
	cr := &countingReaderAt{b: b.Bytes()}
	if _, err := FindPreviews(cr, int64(len(b.Bytes()))); !errors.Is(err, ErrNoPreview) {
		t.Errorf("err = %v, want ErrNoPreview", err)
	}
	if cr.bytes > 4096 {
		t.Errorf("read %d bytes for a 250 byte file", cr.bytes)
	}
	// A declared size larger than what the reader has must not panic.
	raw := mediatest.RAW(1, nil, mediatest.JPEG(64, 64, 1, nil))
	if _, err := FindPreviews(bytes.NewReader(raw), int64(len(raw))*1000); err == nil {
		t.Log("a lying size is tolerated as long as reads fail cleanly")
	}
	if _, err := ReadPreview(bytes.NewReader(raw), Preview{Offset: 0, Length: 1 << 40}); err == nil {
		t.Error("an absurd preview length must be refused")
	}
}

func TestJPEGSize(t *testing.T) {
	j := mediatest.JPEG(33, 17, 1, &mediatest.EXIF{Make: "x", Orientation: 6})
	if w, h, ok := jpegSize(j); !ok || w != 33 || h != 17 {
		t.Errorf("jpegSize = %d, %d, %v", w, h, ok)
	}
	if _, _, ok := jpegSize(mediatest.Lossless()); ok {
		t.Error("a lossless frame is not usable")
	}
	for _, bad := range [][]byte{nil, {0xFF}, {0xFF, 0xD8}, []byte("GIF89a......"), j[:6]} {
		if _, _, ok := jpegSize(bad); ok {
			t.Errorf("jpegSize accepted %v", bad)
		}
	}
}

func TestWithOrientation(t *testing.T) {
	plain := mediatest.JPEG(20, 10, 1, nil)
	out := WithOrientation(plain, 6)
	if o := orientationOf(t, out); o != 6 {
		t.Errorf("orientation = %d, want 6", o)
	}
	if img, err := jpeg.Decode(bytes.NewReader(out)); err != nil || img.Bounds().Dx() != 20 {
		t.Errorf("result no longer decodes: %v", err)
	}
	if got := WithOrientation(plain, 1); !bytes.Equal(got, plain) {
		t.Error("orientation 1 needs no change")
	}
	// An Exif block without orientation is replaced; one with an orientation is left alone.
	noOrient := mediatest.JPEG(20, 10, 1, &mediatest.EXIF{Make: "acme"})
	if o := orientationOf(t, WithOrientation(noOrient, 8)); o != 8 {
		t.Errorf("orientation = %d, want 8", o)
	}
	if n := bytes.Count(WithOrientation(noOrient, 8), []byte("Exif\x00\x00")); n != 1 {
		t.Errorf("%d Exif blocks, want 1", n)
	}
	has := mediatest.JPEG(20, 10, 1, &mediatest.EXIF{Orientation: 3})
	if got := WithOrientation(has, 6); !bytes.Equal(got, has) {
		t.Error("a JPEG that knows its orientation must be left alone")
	}
	if got := WithOrientation([]byte("not a jpeg"), 6); string(got) != "not a jpeg" {
		t.Error("non-JPEG data must be returned as is")
	}
}

func orientationOf(t *testing.T, jpg []byte) int {
	t.Helper()
	i := bytes.Index(jpg, []byte("Exif\x00\x00"))
	if i < 0 {
		return 0
	}
	blk := jpg[i+6:]
	return tiffOrientation(bytes.NewReader(blk), int64(len(blk)))
}
