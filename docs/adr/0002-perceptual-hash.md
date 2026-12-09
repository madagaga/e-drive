# ADR 0002: Perceptual hash of pictures (pHash) and `golang.org/x/image`

Status: accepted (L2.4). Context: PLAN section 4.6 (near-duplicates) and the Lightbox "Similar photos" strip. The hash
must be computed on every machine, including a Raspberry Pi 3, without an extra tool run and without CGO.

## Decision

- **Algorithm**: pHash. The picture is reduced to 32x32 grey levels (box average), a 2-D DCT-II is taken (only the 8x8
  lowest frequencies are computed), and one bit is set per coefficient that is above the median of the 63 AC
  coefficients. 64 bits, stored as a signed integer in `media.phash`; the distance is the Hamming distance.
- **Input**: the grid thumbnail (WebP, at most 400 px high) that the thumbnailer has just written. It is decoded in pure
  Go with [`golang.org/x/image/webp`](https://pkg.go.dev/golang.org/x/image/webp) (BSD-3-Clause, the Go project's own
  module, no dependencies beyond `x/sys` and `x/text` that are already used; decode-only, lossy VP8 and lossless VP8L).
  Alternatives considered: asking libvips for a second 32x32 greyscale output (one more process per picture, about
  50 ms on a Pi 3 against about 5 ms for decoding a 400 px WebP) and hashing the original (a full decode). The
  thumbnail is the cheapest input that is still the picture as displayed (orientation and user rotation applied). Cost:
  a WebP decode of a 400 px picture, measured by `BenchmarkPHashWebP`.
- **Search without a scan**: the hash is cut into four 16-bit bands, each with an expression index
  (`(phash >> 16*i) & 65535`). If two hashes differ by at most `d` bits, some band differs by at most `d/4` bits
  (pigeonhole), so the candidates are the rows that have in some band a value within `d/4` bit flips of the query's
  (1, 17 or 137 values per band for `d/4` = 0, 1, 2): four index lookups. The exact distance is then computed in Go. This
  is exact up to `d` = 11, which is the API limit (the default is 6). A BK-tree was rejected: it needs the whole
  set in memory and a rebuild policy, while the bands live in the per-space databases that already exist.
- Pictures of the same scene at other sizes and qualities land at a distance of 0 to 6; unrelated ones at about 32
  (tests in `internal/media/phash_test.go`, fixtures made by libvips in `mediatest/testdata`).

## Consequences

- One new module in `go.mod`: `golang.org/x/image` v0.48.0 (requires Go 1.26, as the project does).
- A rotated picture is hashed from its rotated thumbnail, so rotating it in the UI changes its hash; a rotation is a
  user edit, the next reprocessing recomputes it.
- Exact duplicates (same content) are the business of L4 and use a content hash, not this one.
