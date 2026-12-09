package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// A tiny reader of the ISO base media file format (MP4, MOV, M4V, 3GP): it
// walks the box tree by seeking, reading only the movie header (mvhd: creation
// time and duration) and the track headers (tkhd: displayed size and rotation).
// Sample tables and media data are never read, so the cost does not depend on
// the length of the video.

const (
	maxBoxes     = 4096       // boxes visited at most (bounds the work on a crafted file)
	maxHeaderLen = 1 << 10    // header boxes are far smaller than this
	maxMoovDepth = 6          // moov > trak > mdia > minf > stbl > stsd is the deepest path that matters
	mp4Epoch     = 2082844800 // seconds between 1904-01-01 and the Unix epoch
)

var errNotMP4 = errors.New("not an ISO base media file")

type mp4Info struct {
	Created    time.Time // zero when absent
	DurationMs int64
	Width      int
	Height     int
	// Codec is the four-character code of the first sample entry of the first visual track (avc1, hvc1, hev1,
	// av01, vp09, mp4v...), "" when unknown.
	Codec string
}

type boxHeader struct {
	typ   string
	start int64 // offset of the box
	body  int64 // offset of the content
	end   int64 // offset after the box
}

// readBox reads the box header at off, within [off, limit).
func readBox(r io.ReaderAt, off, limit int64) (boxHeader, error) {
	var h [16]byte
	if limit-off < 8 {
		return boxHeader{}, io.EOF
	}
	if _, err := r.ReadAt(h[:8], off); err != nil {
		return boxHeader{}, err
	}
	size := int64(binary.BigEndian.Uint32(h[:4]))
	b := boxHeader{typ: string(h[4:8]), start: off, body: off + 8}
	switch size {
	case 0: // extends to the end of the enclosing space
		size = limit - off
	case 1: // 64-bit size
		if limit-off < 16 {
			return boxHeader{}, io.ErrUnexpectedEOF
		}
		if _, err := r.ReadAt(h[8:16], off+8); err != nil {
			return boxHeader{}, err
		}
		size = int64(binary.BigEndian.Uint64(h[8:16]))
		b.body = off + 16
	}
	if size < b.body-off || off+size > limit {
		return boxHeader{}, fmt.Errorf("invalid box %q size %d", b.typ, size)
	}
	b.end = off + size
	return b, nil
}

// parseMP4 reads the headers of an ISO base media file of the given size.
func parseMP4(r io.ReaderAt, size int64) (mp4Info, error) {
	var info mp4Info
	budget := maxBoxes
	first := true
	for off := int64(0); off < size; {
		b, err := readBox(r, off, size)
		if err != nil {
			if first {
				return info, errNotMP4
			}
			break // truncated file: keep what was found
		}
		if first && b.typ != "ftyp" && b.typ != "moov" && b.typ != "mdat" && b.typ != "wide" && b.typ != "free" && b.typ != "skip" {
			return info, errNotMP4
		}
		first = false
		if b.typ == "moov" {
			if err := parseMoov(r, b, &info, &budget, 0); err != nil {
				return info, err
			}
			return info, nil
		}
		off = b.end
		if budget--; budget <= 0 {
			break
		}
	}
	return info, nil
}

func parseMoov(r io.ReaderAt, parent boxHeader, info *mp4Info, budget *int, depth int) error {
	if depth > maxMoovDepth {
		return nil
	}
	for off := parent.body; off < parent.end; {
		b, err := readBox(r, off, parent.end)
		if err != nil {
			return nil // a damaged box ends the walk; keep what we have
		}
		off = b.end
		if *budget--; *budget <= 0 {
			return nil
		}
		switch b.typ {
		case "trak":
			var t mp4Info
			if err := parseMoov(r, b, &t, budget, depth+1); err != nil {
				return err
			}
			if info.Width == 0 && t.Width > 0 { // the first visual track
				info.Width, info.Height, info.Codec = t.Width, t.Height, t.Codec
			}
		case "mdia", "minf", "stbl":
			if err := parseMoov(r, b, info, budget, depth+1); err != nil {
				return err
			}
		case "stsd":
			readStsd(r, b, info)
		case "mvhd":
			readMvhd(r, b, info)
		case "tkhd":
			readTkhd(r, b, info)
		}
	}
	return nil
}

func readBody(r io.ReaderAt, b boxHeader) []byte {
	n := b.end - b.body
	if n <= 0 || n > maxHeaderLen {
		return nil
	}
	buf := make([]byte, n)
	if _, err := r.ReadAt(buf, b.body); err != nil {
		return nil
	}
	return buf
}

func readMvhd(r io.ReaderAt, b boxHeader, info *mp4Info) {
	d := readBody(r, b)
	if len(d) < 20 {
		return
	}
	var created uint64
	var timescale uint32
	var duration uint64
	switch d[0] {
	case 0:
		created = uint64(binary.BigEndian.Uint32(d[4:8]))
		timescale = binary.BigEndian.Uint32(d[12:16])
		duration = uint64(binary.BigEndian.Uint32(d[16:20]))
	case 1:
		if len(d) < 32 {
			return
		}
		created = binary.BigEndian.Uint64(d[4:12])
		timescale = binary.BigEndian.Uint32(d[20:24])
		duration = binary.BigEndian.Uint64(d[24:32])
	default:
		return
	}
	if created > mp4Epoch { // 0 means "unset"; values before 1970 are bogus too
		info.Created = time.Unix(int64(created)-mp4Epoch, 0).UTC()
	}
	if timescale > 0 && duration != ^uint64(0) && duration>>40 == 0 {
		info.DurationMs = int64(duration) * 1000 / int64(timescale)
	}
}

// readStsd takes the codec from the first sample entry of a sample description box.
func readStsd(r io.ReaderAt, b boxHeader, info *mp4Info) {
	if info.Codec != "" || b.end-b.body < 16 {
		return
	}
	var d [16]byte // version/flags, entry count, then the size and type of the first entry
	if _, err := r.ReadAt(d[:], b.body); err != nil {
		return
	}
	if binary.BigEndian.Uint32(d[4:8]) == 0 {
		return
	}
	info.Codec = sanitizeFourCC(d[12:16])
}

// sanitizeFourCC returns the code as a string, "" when it holds anything but printable ASCII.
func sanitizeFourCC(b []byte) string {
	for _, c := range b {
		if c < 0x20 || c > 0x7E {
			return ""
		}
	}
	return string(b)
}

// readTkhd takes the size of the first track that has one (a video track), swapping
// width and height when the transformation matrix rotates it by 90 or 270 degrees.
func readTkhd(r io.ReaderAt, b boxHeader, info *mp4Info) {
	if info.Width > 0 {
		return
	}
	d := readBody(r, b)
	if len(d) < 4 {
		return
	}
	skip := 4 + 8 + 4 + 4 + 4 // version/flags, times, track id, reserved, duration (version 0)
	if d[0] == 1 {
		skip = 4 + 16 + 4 + 4 + 8
	}
	// reserved(8) layer(2) alt group(2) volume(2) reserved(2) matrix(36) width(4) height(4)
	if len(d) < skip+8+2+2+2+2+36+8 {
		return
	}
	m := d[skip+16 : skip+16+36]
	w := binary.BigEndian.Uint32(d[skip+16+36:]) >> 16
	h := binary.BigEndian.Uint32(d[skip+16+36+4:]) >> 16
	if w == 0 || h == 0 {
		return // not a visual track
	}
	a, bb := int32(binary.BigEndian.Uint32(m[0:4])), int32(binary.BigEndian.Uint32(m[4:8]))
	if a == 0 && bb != 0 { // 90 or 270 degrees
		w, h = h, w
	}
	info.Width, info.Height = int(w), int(h)
}
