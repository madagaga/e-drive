package media

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"
	"testing"

	"e-drive/internal/media/mediatest"
)

// resize scales an image with a plain box filter, standing in for what any thumbnailer does.
func resize(src image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, src.At(sb.Min.X+x*sb.Dx()/w, sb.Min.Y+y*sb.Dy()/h))
		}
	}
	return dst
}

func recompress(t *testing.T, src image.Image, q int) image.Image {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, src, &jpeg.Options{Quality: q}); err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPHashStability(t *testing.T) {
	a := mediatest.Scene(0, 600, 400)
	h := PHash(a)
	for name, v := range map[string]image.Image{
		"resized 300x200":     resize(a, 300, 200),
		"resized 150x100":     resize(a, 150, 100),
		"resized 1200x800":    resize(a, 1200, 800),
		"recompressed q30":    recompress(t, a, 30),
		"resized+recompress":  recompress(t, resize(a, 320, 213), 40),
		"slightly brightened": brighten(a, 12),
	} {
		if d := Hamming(h, PHash(v)); d > 6 {
			t.Errorf("%s: distance %d, want <= 6", name, d)
		}
	}
	for i, other := range []image.Image{mediatest.Scene(1, 600, 400), mediatest.Scene(2, 600, 400)} {
		if d := Hamming(h, PHash(other)); d < 16 {
			t.Errorf("different scene %d: distance %d, want >= 16", i, d)
		}
	}
	if d := Hamming(PHash(mediatest.Scene(1, 600, 400)), PHash(mediatest.Scene(2, 600, 400))); d < 16 {
		t.Errorf("scenes 1 and 2: distance %d, want >= 16", d)
	}
	if h != PHash(a) {
		t.Error("the hash is not deterministic")
	}
}

func brighten(src image.Image, by int) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	for i := 0; i+3 < len(dst.Pix); i += 4 {
		for j := 0; j < 3; j++ {
			dst.Pix[i+j] = uint8(min(255, int(dst.Pix[i+j])+by))
		}
	}
	return dst
}

func TestPHashDegenerate(t *testing.T) {
	// A one-pixel image, a flat one and an empty one must not panic.
	PHash(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	PHash(image.NewRGBA(image.Rect(0, 0, 5, 3)))
	PHash(image.NewRGBA(image.Rect(0, 0, 0, 0)))
	if d := Hamming(PHash(image.NewGray(image.Rect(0, 0, 64, 64))), PHash(image.NewGray(image.Rect(0, 0, 31, 7)))); d != 0 {
		t.Errorf("two flat images differ by %d bits", d)
	}
}

// TestPHashWebP runs the whole path on real lossy WebP files written by libvips (see mediatest.WebP).
func TestPHashWebP(t *testing.T) {
	ha, err := PHashWebP(bytes.NewReader(mediatest.WebP("a")))
	if err != nil {
		t.Fatal(err)
	}
	ha2, err := PHashWebP(bytes.NewReader(mediatest.WebP("a2")))
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := PHashWebP(bytes.NewReader(mediatest.WebP("b")))
	hc, _ := PHashWebP(bytes.NewReader(mediatest.WebP("c")))
	if d := Hamming(ha, ha2); d > 6 {
		t.Errorf("the same scene at two sizes and qualities: distance %d, want <= 6", d)
	}
	if d := Hamming(ha, PHash(mediatest.Scene(0, 600, 400))); d > 6 {
		t.Errorf("WebP versus the source image: distance %d, want <= 6", d)
	}
	if d := Hamming(ha, hb); d < 16 {
		t.Errorf("different scenes a and b: distance %d, want >= 16", d)
	}
	if d := Hamming(ha, hc); d < 16 {
		t.Errorf("different scenes a and c: distance %d, want >= 16", d)
	}
	if _, err := PHashWebP(bytes.NewReader([]byte("RIFF....WEBPVP8 garbage"))); err == nil {
		t.Error("a corrupt WebP must be an error, not a panic")
	}
}

func BenchmarkPHashWebP(b *testing.B) {
	data := mediatest.WebP("a")
	for i := 0; i < b.N; i++ {
		if _, err := PHashWebP(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}
