package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
)

// Embedded previews. A raw file (CR2, NEF, ARW, DNG, RW2, ORF, PEF...) carries one or more JPEG previews, and a
// HEIC file may carry JPEG-coded items or an Exif block with a JPEG thumbnail. Decoding those is orders of
// magnitude cheaper than decoding the picture itself, so thumbnails of such files start from the best preview.
//
// The readers below are small and defensive: every size, count and offset comes from the file and is never
// trusted. They read through io.ReaderAt, bound the number of structures they visit and the number of bytes they
// read, check every range against the file size, and only accept data that starts like a baseline or
// progressive JPEG (the sizes come from the JPEG header, not from the container).

// Limits of the preview readers.
const (
	maxPreviewBytes = 32 << 20  // largest preview accepted
	previewSniffLen = 128 << 10 // bytes read from a candidate to find its JPEG frame header
	maxIFDs         = 24        // TIFF directories visited per file
	maxIFDEntries   = 4096      // entries read from one directory
	maxSubIFDs      = 8
	maxPreviewCands = 16 // candidates validated per file
	maxMetaBytes    = 2 << 20
	maxHeifItems    = 8192
)

// ErrNoPreview is returned when a file carries no usable embedded preview.
var ErrNoPreview = errors.New("no embedded preview")

// Preview locates an embedded JPEG preview inside a file.
type Preview struct {
	Offset, Length int64 // byte range in the file
	Width, Height  int   // pixel size from the JPEG frame header (the sensor orientation, EXIF orientation not applied)
}

// LongSide is the length in pixels of the longest side.
func (p Preview) LongSide() int { return max(p.Width, p.Height) }

// FindPreviews returns the JPEG previews embedded in the file r of the given size, smallest first. It understands
// TIFF-based files (raw formats, with the IFD chain and SubIFDs) and ISO-BMFF files (HEIC/HEIF: JPEG-coded items
// and the JPEG thumbnail of the Exif item). The error is ErrNoPreview when there is none; a malformed file never
// panics and never makes it read more than a few hundred kilobytes.
func FindPreviews(r io.ReaderAt, size int64) (ps []Preview, err error) {
	defer func() {
		if p := recover(); p != nil {
			ps, err = nil, fmt.Errorf("preview reader panic: %v", p)
		}
	}()
	var head [12]byte
	n := int64(len(head))
	if size < n {
		return nil, ErrNoPreview
	}
	if _, err := r.ReadAt(head[:], 0); err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	var cands []Preview
	switch {
	case isTiffHeader(head[:4]):
		cands = tiffPreviews(r, 0, size)
	case string(head[4:8]) == "ftyp":
		cands = heifPreviews(r, size)
	}
	seen := map[int64]bool{}
	for _, c := range cands {
		if len(ps) >= maxPreviewCands {
			break
		}
		if seen[c.Offset] || c.Offset < 0 || c.Length <= 0 || c.Length > maxPreviewBytes || c.Offset+c.Length > size {
			continue
		}
		seen[c.Offset] = true
		buf := make([]byte, min(c.Length, previewSniffLen))
		if got, err := r.ReadAt(buf, c.Offset); got < len(buf) {
			_ = err
			continue
		}
		w, h, ok := jpegSize(buf)
		if !ok {
			continue
		}
		c.Width, c.Height = w, h
		ps = append(ps, c)
	}
	if len(ps) == 0 {
		return nil, ErrNoPreview
	}
	sort.SliceStable(ps, func(i, j int) bool {
		if a, b := ps[i].LongSide(), ps[j].LongSide(); a != b {
			return a < b
		}
		return ps[i].Length < ps[j].Length
	})
	return ps, nil
}

// PickPreview chooses among previews (smallest first, as FindPreviews returns them): the smallest whose long
// side is at least want pixels, else the largest.
func PickPreview(ps []Preview, want int) (Preview, bool) {
	if len(ps) == 0 {
		return Preview{}, false
	}
	for _, p := range ps {
		if p.LongSide() >= want {
			return p, true
		}
	}
	return ps[len(ps)-1], true
}

// ReadPreview reads the bytes of a preview found by FindPreviews.
func ReadPreview(r io.ReaderAt, p Preview) ([]byte, error) {
	if p.Length <= 0 || p.Length > maxPreviewBytes {
		return nil, fmt.Errorf("preview length %d out of range", p.Length)
	}
	buf := make([]byte, p.Length)
	if n, err := r.ReadAt(buf, p.Offset); n < len(buf) {
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("read preview: %w", err)
	}
	return buf, nil
}

// jpegSize returns the pixel size of a baseline, extended-sequential or progressive JPEG from its first bytes.
// Lossless, hierarchical and arithmetic-coded frames (and anything that is not a JPEG) are rejected: the
// thumbnailer could not decode them.
func jpegSize(b []byte) (w, h int, ok bool) {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 0, 0, false
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return 0, 0, false
		}
		for i+1 < len(b) && b[i+1] == 0xFF { // fill bytes
			i++
		}
		if i+2 > len(b) {
			break
		}
		m := b[i+1]
		i += 2
		switch {
		case m == 0xD8 || m == 0x01 || (m >= 0xD0 && m <= 0xD7):
			continue // markers without a length
		case m == 0xD9 || m == 0xDA:
			return 0, 0, false // end of image or scan before a frame header
		}
		if i+2 > len(b) {
			break
		}
		l := int(binary.BigEndian.Uint16(b[i:]))
		if l < 2 {
			return 0, 0, false
		}
		switch m {
		case 0xC0, 0xC1, 0xC2:
			if i+7 > len(b) {
				return 0, 0, false
			}
			h, w = int(binary.BigEndian.Uint16(b[i+3:])), int(binary.BigEndian.Uint16(b[i+5:]))
			return w, h, w > 0 && h > 0
		case 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF:
			return 0, 0, false
		}
		i += l
	}
	return 0, 0, false
}

// ---- TIFF ----

// isTiffHeader recognises the first four bytes of a TIFF file, including the variants of Panasonic (RW2, magic
// 0x55) and Olympus (ORF, magic "RO" or "RS").
func isTiffHeader(h []byte) bool {
	var bo binary.ByteOrder
	switch string(h[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return false
	}
	switch bo.Uint16(h[2:4]) {
	case 42, 0x55, 0x4F52, 0x5352:
		return true
	}
	return false
}

// TIFF tags the preview and orientation readers care about.
const (
	tagNewSubfileType = 0x00FE
	tagCompression    = 0x0103
	tagOrientation    = 0x0112
	tagStripOffsets   = 0x0111
	tagStripByteCount = 0x0117
	tagSubIFDs        = 0x014A
	tagJPEGOffset     = 0x0201
	tagJPEGLength     = 0x0202
	tagJpgFromRaw     = 0x002E // Panasonic: the preview is the value of this tag
)

type ifdEntry struct {
	tag, typ uint16
	count    uint32
	raw      [4]byte
}

// tiffReader reads TIFF directories of a block that starts at base in r and is limit bytes long.
type tiffReader struct {
	r           io.ReaderAt
	base, limit int64
	bo          binary.ByteOrder
	firstIFD    int64
}

func newTiffReader(r io.ReaderAt, base, limit int64) (*tiffReader, error) {
	if limit < 8 {
		return nil, ErrNoPreview
	}
	var h [8]byte
	if _, err := r.ReadAt(h[:], base); err != nil {
		return nil, err
	}
	if !isTiffHeader(h[:4]) {
		return nil, ErrNoPreview
	}
	t := &tiffReader{r: r, base: base, limit: limit, bo: binary.LittleEndian}
	if h[0] == 'M' {
		t.bo = binary.BigEndian
	}
	t.firstIFD = int64(t.bo.Uint32(h[4:]))
	return t, nil
}

// readIFD reads the directory at off (relative to the block) and returns its entries and the offset of the next one.
func (t *tiffReader) readIFD(off int64) (entries []ifdEntry, next int64, err error) {
	if off < 8 || off+2 > t.limit {
		return nil, 0, fmt.Errorf("IFD offset %d out of range", off)
	}
	var cb [2]byte
	if _, err := t.r.ReadAt(cb[:], t.base+off); err != nil {
		return nil, 0, err
	}
	count := int(t.bo.Uint16(cb[:]))
	if count > maxIFDEntries || off+2+int64(count)*12+4 > t.limit {
		return nil, 0, fmt.Errorf("IFD of %d entries at %d does not fit", count, off)
	}
	buf := make([]byte, count*12+4)
	if _, err := t.r.ReadAt(buf, t.base+off+2); err != nil {
		return nil, 0, err
	}
	entries = make([]ifdEntry, count)
	for i := range entries {
		e := buf[i*12:]
		entries[i] = ifdEntry{tag: t.bo.Uint16(e), typ: t.bo.Uint16(e[2:]), count: t.bo.Uint32(e[4:])}
		copy(entries[i].raw[:], e[8:12])
	}
	return entries, int64(t.bo.Uint32(buf[count*12:])), nil
}

// scalar returns the value of a SHORT or LONG entry with a single value.
func (t *tiffReader) scalar(e ifdEntry) (int64, bool) {
	if e.count != 1 {
		return 0, false
	}
	switch e.typ {
	case 3:
		return int64(t.bo.Uint16(e.raw[:])), true
	case 4:
		return int64(t.bo.Uint32(e.raw[:])), true
	}
	return 0, false
}

// longs returns up to max LONG values of an entry.
func (t *tiffReader) longs(e ifdEntry, max int) []int64 {
	if e.typ != 4 || e.count == 0 {
		return nil
	}
	n := int(min(int64(e.count), int64(max)))
	if e.count == 1 {
		return []int64{int64(t.bo.Uint32(e.raw[:]))}
	}
	off := int64(t.bo.Uint32(e.raw[:]))
	if off < 8 || off+int64(n)*4 > t.limit {
		return nil
	}
	buf := make([]byte, n*4)
	if _, err := t.r.ReadAt(buf, t.base+off); err != nil {
		return nil
	}
	out := make([]int64, n)
	for i := range out {
		out[i] = int64(t.bo.Uint32(buf[i*4:]))
	}
	return out
}

// tiffPreviews lists the candidate JPEG ranges (offsets are absolute in r) of a TIFF block.
func tiffPreviews(r io.ReaderAt, base, limit int64) []Preview {
	t, err := newTiffReader(r, base, limit)
	if err != nil {
		return nil
	}
	var out []Preview
	add := func(off, length int64) {
		if off > 0 && length > 0 && off+length <= t.limit {
			out = append(out, Preview{Offset: base + off, Length: length})
		}
	}
	queue := []int64{t.firstIFD}
	seen := map[int64]bool{}
	for visited := 0; len(queue) > 0 && visited < maxIFDs; visited++ {
		off := queue[0]
		queue = queue[1:]
		if off == 0 || seen[off] {
			continue
		}
		seen[off] = true
		entries, next, err := t.readIFD(off)
		if err != nil {
			continue
		}
		var comp, jpgOff, jpgLen, stripOff, stripLen int64
		var stripOffEntry ifdEntry
		for _, e := range entries {
			switch e.tag {
			case tagCompression:
				comp, _ = t.scalar(e)
			case tagJPEGOffset:
				jpgOff, _ = t.scalar(e)
			case tagJPEGLength:
				jpgLen, _ = t.scalar(e)
			case tagStripOffsets:
				stripOffEntry = e
				stripOff, _ = t.scalar(e)
			case tagStripByteCount:
				stripLen, _ = t.scalar(e)
			case tagSubIFDs:
				queue = append(queue, t.longs(e, maxSubIFDs)...)
			case tagJpgFromRaw:
				if e.count > 4 {
					add(int64(t.bo.Uint32(e.raw[:])), int64(e.count))
				}
			}
		}
		add(jpgOff, jpgLen)
		if (comp == 6 || comp == 7) && stripOffEntry.count == 1 {
			add(stripOff, stripLen)
		}
		if next != 0 {
			queue = append(queue, next)
		}
	}
	return out
}

// tiffOrientation returns the EXIF orientation (1-8) stored in the first directory of a TIFF block, 0 if none.
func tiffOrientation(r io.ReaderAt, size int64) int {
	t, err := newTiffReader(r, 0, size)
	if err != nil {
		return 0
	}
	entries, _, err := t.readIFD(t.firstIFD)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		if e.tag == tagOrientation {
			if v, ok := t.scalar(e); ok && v >= 1 && v <= 8 {
				return int(v)
			}
		}
	}
	return 0
}

// ---- HEIF ----

type heifItem struct {
	id     uint32
	typ    string
	offset int64
	length int64
	ok     bool // located by iloc with a plain file offset
}

// heifPreviews lists the candidate JPEG ranges of a HEIC/HEIF file: items coded as JPEG, and the JPEG thumbnail
// (IFD1) of the Exif item. (HEVC-coded thumbnails cannot be decoded here and are ignored.)
func heifPreviews(r io.ReaderAt, size int64) []Preview {
	var meta boxHeader
	found := false
	budget := maxBoxes
	for off := int64(0); off < size && budget > 0; budget-- {
		b, err := readBox(r, off, size)
		if err != nil {
			break
		}
		if b.typ == "meta" {
			meta, found = b, true
			break
		}
		off = b.end
	}
	if !found || meta.end-meta.body < 4 || meta.end-meta.body > maxMetaBytes {
		return nil
	}
	items := map[uint32]*heifItem{}
	var order []uint32
	for off := meta.body + 4; off < meta.end; { // meta is a full box: 4 bytes of version and flags
		b, err := readBox(r, off, meta.end)
		if err != nil {
			break
		}
		off = b.end
		switch b.typ {
		case "iinf":
			parseIinf(r, b, items, &order)
		case "iloc":
			parseIloc(r, b, items)
		}
	}
	var out []Preview
	for _, id := range order {
		it := items[id]
		if it == nil || !it.ok || it.length <= 0 {
			continue
		}
		switch it.typ {
		case "jpeg":
			out = append(out, Preview{Offset: it.offset, Length: it.length})
		case "Exif":
			// payload: 4 bytes (offset of the TIFF header after them), then the Exif data.
			if it.length < 12 || it.offset+it.length > size {
				continue
			}
			var h [4]byte
			if _, err := r.ReadAt(h[:], it.offset); err != nil {
				continue
			}
			skip := int64(binary.BigEndian.Uint32(h[:]))
			if skip > it.length-12 {
				continue
			}
			base := it.offset + 4 + skip
			out = append(out, tiffPreviews(r, base, it.offset+it.length-base)...)
		}
	}
	return out
}

func parseIinf(r io.ReaderAt, b boxHeader, items map[uint32]*heifItem, order *[]uint32) {
	body := readBoxBody(r, b, maxMetaBytes)
	if len(body) < 6 {
		return
	}
	p := 4
	var count int
	if body[0] == 0 {
		count = int(binary.BigEndian.Uint16(body[p:]))
		p += 2
	} else {
		if len(body) < 8 {
			return
		}
		count = int(binary.BigEndian.Uint32(body[p:]))
		p += 4
	}
	for i := 0; i < count && i < maxHeifItems && p+8 <= len(body); i++ {
		size := int(binary.BigEndian.Uint32(body[p:]))
		if size < 12 || p+size > len(body) || string(body[p+4:p+8]) != "infe" {
			return
		}
		e := body[p+8 : p+size] // version/flags, then the fields
		p += size
		if len(e) < 4 || e[0] < 2 {
			continue // versions 0 and 1 have no item type
		}
		var id uint32
		var typ string
		if e[0] == 2 {
			if len(e) < 4+2+2+4 {
				continue
			}
			id, typ = uint32(binary.BigEndian.Uint16(e[4:])), string(e[8:12])
		} else {
			if len(e) < 4+4+2+4 {
				continue
			}
			id, typ = binary.BigEndian.Uint32(e[4:]), string(e[10:14])
		}
		if _, dup := items[id]; !dup {
			*order = append(*order, id)
		}
		items[id] = &heifItem{id: id, typ: typ}
	}
}

func parseIloc(r io.ReaderAt, b boxHeader, items map[uint32]*heifItem) {
	body := readBoxBody(r, b, maxMetaBytes)
	if len(body) < 8 {
		return
	}
	version := body[0]
	if version > 2 {
		return
	}
	offSize, lenSize := int(body[4]>>4), int(body[4]&0xF)
	baseSize, idxSize := int(body[5]>>4), int(body[5]&0xF)
	if version == 0 {
		idxSize = 0
	}
	ok := func(n int) bool { return n == 0 || n == 4 || n == 8 }
	if !ok(offSize) || !ok(lenSize) || !ok(baseSize) || !ok(idxSize) {
		return
	}
	p := 6
	var count int
	if version < 2 {
		count = int(binary.BigEndian.Uint16(body[p:]))
		p += 2
	} else {
		if len(body) < 10 {
			return
		}
		count = int(binary.BigEndian.Uint32(body[p:]))
		p += 4
	}
	num := func(n int) (int64, bool) {
		if p+n > len(body) {
			return 0, false
		}
		var v uint64
		for _, c := range body[p : p+n] {
			v = v<<8 | uint64(c)
		}
		p += n
		return int64(v & (1<<62 - 1)), true
	}
	for i := 0; i < count && i < maxHeifItems; i++ {
		var id int64
		var good bool
		if version < 2 {
			id, good = num(2)
		} else {
			id, good = num(4)
		}
		if !good {
			return
		}
		method := int64(0)
		if version >= 1 {
			v, g := num(2)
			if !g {
				return
			}
			method = v & 0xF
		}
		dref, g := num(2)
		base, g2 := num(baseSize)
		extents, g3 := num(2)
		if !g || !g2 || !g3 {
			return
		}
		var off, length int64
		valid := method == 0 && dref == 0 && extents == 1
		for e := int64(0); e < extents && e < 16; e++ {
			if idxSize > 0 {
				if _, g := num(idxSize); !g {
					return
				}
			}
			o, g1 := num(offSize)
			l, g2 := num(lenSize)
			if !g1 || !g2 {
				return
			}
			off, length = o, l
		}
		if it := items[uint32(id)]; it != nil && valid {
			it.offset, it.length, it.ok = base+off, length, true
		}
	}
}

// readBoxBody reads the body of a box (at most limit bytes), nil when it is larger or unreadable.
func readBoxBody(r io.ReaderAt, b boxHeader, limit int64) []byte {
	n := b.end - b.body
	if n <= 0 || n > limit {
		return nil
	}
	buf := make([]byte, n)
	if got, _ := r.ReadAt(buf, b.body); got < len(buf) {
		return nil
	}
	return buf
}

// ---- orientation ----

// WithOrientation returns a JPEG that carries the EXIF orientation o (2 to 8) so that libvips, which turns
// pictures by their own EXIF, shows an embedded preview the way the camera file is oriented: previews of raw
// files rarely say it themselves. A JPEG that already has an orientation is returned as is; its other EXIF
// blocks, which are not needed for a thumbnail, are replaced. Anything that is not a JPEG is returned as is.
func WithOrientation(jpg []byte, o int) []byte {
	if o < 2 || o > 8 || len(jpg) < 4 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		return jpg
	}
	type span struct{ from, to int }
	var drop []span
	i := 2
	for i+4 <= len(jpg) && jpg[i] == 0xFF {
		m := jpg[i+1]
		if m == 0xDA || m == 0xD9 {
			break
		}
		if m == 0xFF { // fill byte
			i++
			continue
		}
		l := int(binary.BigEndian.Uint16(jpg[i+2:]))
		if l < 2 || i+2+l > len(jpg) {
			break
		}
		if m == 0xE1 && l >= 8 && bytes.Equal(jpg[i+4:i+10], []byte("Exif\x00\x00")) {
			if tiffOrientation(bytes.NewReader(jpg[i+10:i+2+l]), int64(l-8)) != 0 {
				return jpg // it knows its orientation
			}
			drop = append(drop, span{i, i + 2 + l})
		}
		i += 2 + l
	}
	seg := []byte{0xFF, 0xE1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
		'I', 'I', 42, 0, 8, 0, 0, 0, // TIFF header, first directory at 8
		1, 0, // one entry
		0x12, 0x01, 3, 0, 1, 0, 0, 0, byte(o), 0, 0, 0, // Orientation, SHORT, 1 value
		0, 0, 0, 0} // no next directory
	out := make([]byte, 0, len(jpg)+len(seg))
	out = append(out, jpg[:2]...)
	out = append(out, seg...)
	prev := 2
	for _, d := range drop {
		out = append(out, jpg[prev:d.from]...)
		prev = d.to
	}
	return append(out, jpg[prev:]...)
}
