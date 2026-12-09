# ADR 0001: Pure-Go media metadata (EXIF, XMP, MP4/MOV)

Status: accepted (L2.1). Context: the media features require metadata extraction in pure Go (no `exiftool`, no CGO,
single static binary, Raspberry Pi 3 as the minimum target).

## Decision

- **Images** (JPEG, TIFF, PNG, HEIC/HEIF/AVIF, CR3 and TIFF-based raw such as CR2/DNG/NEF/ARW/RW2): use
  [`github.com/evanoberholster/imagemeta`](https://github.com/evanoberholster/imagemeta) **v1.0.0**.
  - Licence: **MIT**.
  - Why: it is the only maintained pure-Go library found that reads EXIF and XMP from the JPEG, TIFF-raw *and* ISO-BMFF
    (HEIC, AVIF, CR3) containers with one `Decode(io.ReadSeeker)` call, streams the file (it reads headers only),
    has few dependencies (`tinylib/msgp`, `philhofer/fwd`, `pkg/errors`, all small and permissively licensed) and
    exposes what we need: capture date, camera make/model, orientation, GPS, and `PreviewCR3` for the embedded raw
    preview. Alternatives: `rwcarlsen/goexif` (BSD, unmaintained since 2019, JPEG/TIFF only); `dsoprea/go-exif`
    (lower level, JPEG/TIFF oriented, more code to write on our side).
  - Version pin: v1.1.0 raised the `go` directive of its module to 1.27, while this project stays on `go 1.26` (CI
    and the Docker build image). v1.0.0 requires Go 1.24. Bump it together with the toolchain.
  - Known behaviours handled in `internal/media`: the camera make is normalised by the library (lower case, e.g.
    `canon`); parsing is wrapped so that a malformed file cannot panic a worker; pixel sizes come from the standard
    library (`image.DecodeConfig`) for JPEG/PNG/GIF and from a 40-line WebP header reader, because EXIF dimensions
    are often missing or wrong.
- **MP4 / MOV / M4V / 3GP**: not covered by the library, so `internal/media/mp4.go` is a minimal box walker (about
  150 lines) that seeks through the top-level boxes and reads only `mvhd` (creation time, timescale, duration) and
  `tkhd` (displayed width/height, with the 90/270 degree rotation of the transformation matrix applied). It never
  reads sample tables or media data, so its cost does not depend on the length of the video, and it bounds the
  number of boxes it visits. Other containers (WebM, MKV, AVI) fall back to the file time and the poster frame only.

## Consequences

- No external process is needed to read metadata; only thumbnails use external tools (`vipsthumbnail`, `ffmpeg`).
- Embedded previews: the library exposes the preview of CR3 only (v1.0.0), so since L2.4 `internal/media/preview.go` reads
  the JPEG previews of TIFF-based raw files and of HEIC/HEIF itself (bounded readers). HEIC/AVIF without a usable preview
  are thumbnailed by libvips when it was built with libheif.
- GPS is stored in the per-space `media` table (nullable); it is not exposed by the API yet.
