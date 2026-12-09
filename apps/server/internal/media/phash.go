package media

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"math/bits"
	"os"
	"sort"

	"golang.org/x/image/webp"
)

// Perceptual hash. pHash reduces a picture to 32x32 grey levels, takes the 2-D discrete cosine transform,
// keeps the 8x8 lowest frequencies (the coarse structure of the picture) and sets one bit per coefficient: 1
// when it is above the median of the AC coefficients. The Hamming distance of two hashes is small for
// versions of the same picture (resized, recompressed, slightly colour-graded) and about 32 for unrelated ones.
//
// The input is the grid thumbnail the media service has just produced (a WebP of at most ThumbHeight pixels
// high), decoded in pure Go: the cheapest input that is still the picture as displayed, and no extra tool run.

const (
	hashSide   = 32 // the picture is reduced to hashSide x hashSide
	hashKeep   = 8  // the hashKeep x hashKeep lowest frequencies make the hash
	maxWebPLen = 16 << 20
)

var dctCos = func() (t [hashKeep][hashSide]float64) {
	for u := 0; u < hashKeep; u++ {
		for x := 0; x < hashSide; x++ {
			t[u][x] = math.Cos(float64(2*x+1) * float64(u) * math.Pi / (2 * hashSide))
		}
	}
	return t
}()

// PHash returns the 64-bit perceptual hash of an image.
func PHash(img image.Image) uint64 {
	g := reduceGrey(img)
	// Rows, then columns, of the transform; only the hashKeep lowest frequencies are computed.
	var rows [hashSide][hashKeep]float64
	for y := 0; y < hashSide; y++ {
		for u := 0; u < hashKeep; u++ {
			var s float64
			for x := 0; x < hashSide; x++ {
				s += g[y][x] * dctCos[u][x]
			}
			rows[y][u] = s
		}
	}
	var coef [hashKeep * hashKeep]float64
	for v := 0; v < hashKeep; v++ {
		for u := 0; u < hashKeep; u++ {
			var s float64
			for y := 0; y < hashSide; y++ {
				s += rows[y][u] * dctCos[v][y]
			}
			coef[v*hashKeep+u] = s
		}
	}
	ac := append([]float64(nil), coef[1:]...) // without the DC term, which only says how bright the picture is
	sort.Float64s(ac)
	median := ac[len(ac)/2]
	var h uint64
	for i, c := range coef {
		if c > median {
			h |= 1 << uint(i)
		}
	}
	return h
}

// reduceGrey scales the image down to hashSide x hashSide grey levels by averaging the pixels of each cell.
func reduceGrey(img image.Image) (g [hashSide][hashSide]float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return g
	}
	ycc, _ := img.(*image.YCbCr)
	for cy := 0; cy < hashSide; cy++ {
		y0, y1 := b.Min.Y+cy*h/hashSide, b.Min.Y+(cy+1)*h/hashSide
		if y1 <= y0 {
			y1 = min(y0+1, b.Max.Y)
			y0 = y1 - 1
		}
		for cx := 0; cx < hashSide; cx++ {
			x0, x1 := b.Min.X+cx*w/hashSide, b.Min.X+(cx+1)*w/hashSide
			if x1 <= x0 {
				x1 = min(x0+1, b.Max.X)
				x0 = x1 - 1
			}
			var sum float64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					if ycc != nil {
						sum += float64(ycc.Y[ycc.YOffset(x, y)])
					} else {
						sum += float64(color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y)
					}
				}
			}
			g[cy][cx] = sum / float64((y1-y0)*(x1-x0))
		}
	}
	return g
}

// PHashWebP decodes a WebP picture (lossy or lossless) and returns its perceptual hash.
func PHashWebP(r io.Reader) (h uint64, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("webp decoder panic: %v", p)
		}
	}()
	img, err := webp.Decode(io.LimitReader(r, maxWebPLen))
	if err != nil {
		return 0, fmt.Errorf("decode webp: %w", err)
	}
	return PHash(img), nil
}

// PHashFile is PHashWebP of the file at path.
func PHashFile(path string) (uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return PHashWebP(f)
}

// Hamming returns the number of bits that differ between two hashes.
func Hamming(a, b uint64) int { return bits.OnesCount64(a ^ b) }
