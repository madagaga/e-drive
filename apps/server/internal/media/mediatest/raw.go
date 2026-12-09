package mediatest

import (
	"bytes"
	"encoding/binary"
)

var le = binary.LittleEndian

func entry(b *bytes.Buffer, tag, typ uint16, count, value uint32) {
	_ = binary.Write(b, le, tag)
	_ = binary.Write(b, le, typ)
	_ = binary.Write(b, le, count)
	if typ == 3 && count == 1 {
		_ = binary.Write(b, le, uint16(value))
		_ = binary.Write(b, le, uint16(0))
		return
	}
	_ = binary.Write(b, le, value)
}

// Lossless returns the start of a lossless-JPEG frame (SOF3), which no thumbnailer can decode: the raw sensor
// data of a DNG looks like this.
func Lossless() []byte {
	return append([]byte{0xFF, 0xD8, 0xFF, 0xC3, 0x00, 0x0B, 0x08, 0x00, 0x10, 0x00, 0x10, 0x01, 0x01, 0x11, 0x00}, make([]byte, 64)...)
}

// RAW returns a minimal little-endian TIFF-based raw file: IFD0 carries the orientation and a small JPEG
// thumbnail (JPEGInterchangeFormat), a SubIFD carries the large JPEG preview (compression 6), another one a
// lossless strip that must not be taken for a preview. Any of the three data blocks may be nil to leave it out.
func RAW(orientation uint16, thumb, preview []byte) []byte {
	decoy := Lossless()
	const (
		ifd0 = 8
		arr  = ifd0 + 2 + 4*12 + 4
		sub1 = arr + 8
		sub2 = sub1 + 2 + 3*12 + 4
		data = sub2 + 2 + 3*12 + 4
	)
	offThumb := uint32(data)
	offPrev := offThumb + uint32(len(thumb))
	offDecoy := offPrev + uint32(len(preview))
	var b bytes.Buffer
	b.WriteString("II")
	_ = binary.Write(&b, le, uint16(42))
	_ = binary.Write(&b, le, uint32(ifd0))
	_ = binary.Write(&b, le, uint16(4))
	entry(&b, 0x0112, 3, 1, uint32(orientation))
	entry(&b, 0x014A, 4, 2, arr)
	entry(&b, 0x0201, 4, 1, offThumb)
	entry(&b, 0x0202, 4, 1, uint32(len(thumb)))
	_ = binary.Write(&b, le, uint32(0))
	_ = binary.Write(&b, le, uint32(sub1))
	_ = binary.Write(&b, le, uint32(sub2))
	_ = binary.Write(&b, le, uint16(3))
	entry(&b, 0x0103, 3, 1, 6)
	entry(&b, 0x0201, 4, 1, offPrev)
	entry(&b, 0x0202, 4, 1, uint32(len(preview)))
	_ = binary.Write(&b, le, uint32(0))
	_ = binary.Write(&b, le, uint16(3))
	entry(&b, 0x0103, 3, 1, 7)
	entry(&b, 0x0111, 4, 1, offDecoy)
	entry(&b, 0x0117, 4, 1, uint32(len(decoy)))
	_ = binary.Write(&b, le, uint32(0))
	b.Write(thumb)
	b.Write(preview)
	b.Write(decoy)
	return b.Bytes()
}

// thumbTIFF is an Exif block whose IFD1 holds the JPEG thumbnail (offsets relative to its start).
func thumbTIFF(jpeg []byte) []byte {
	var b bytes.Buffer
	b.WriteString("II")
	_ = binary.Write(&b, le, uint16(42))
	_ = binary.Write(&b, le, uint32(8))
	_ = binary.Write(&b, le, uint16(0)) // IFD0: no entries
	_ = binary.Write(&b, le, uint32(14))
	_ = binary.Write(&b, le, uint16(2)) // IFD1
	entry(&b, 0x0201, 4, 1, 44)
	entry(&b, 0x0202, 4, 1, uint32(len(jpeg)))
	_ = binary.Write(&b, le, uint32(0))
	b.Write(jpeg)
	return b.Bytes()
}

func fullBox(typ string, version byte, body ...[]byte) []byte {
	return box(typ, append([][]byte{{version, 0, 0, 0}}, body...)...)
}

func u16(v int) []byte  { return []byte{byte(v >> 8), byte(v)} }
func u32b(v int) []byte { return []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)} }

// HEIC returns a minimal HEIC file: an HEVC primary item that is only a stub, optionally an item coded as JPEG
// (jpegItem) and optionally an Exif item whose IFD1 holds a JPEG thumbnail (exifThumb).
func HEIC(jpegItem, exifThumb []byte) []byte {
	type item struct {
		id   int
		typ  string
		data []byte
	}
	items := []item{{1, "hvc1", bytes.Repeat([]byte{0x42}, 32)}}
	if jpegItem != nil {
		items = append(items, item{2, "jpeg", jpegItem})
	}
	if exifThumb != nil {
		items = append(items, item{3, "Exif", append(u32b(0), thumbTIFF(exifThumb)...)})
	}
	build := func(base int) []byte {
		var infe, loc bytes.Buffer
		off := base
		for _, it := range items {
			infe.Write(fullBox("infe", 2, u16(it.id), u16(0), []byte(it.typ), []byte{0}))
			loc.Write(u16(it.id))
			loc.Write(u16(0))
			loc.Write(u16(1))
			loc.Write(u32b(off))
			loc.Write(u32b(len(it.data)))
			off += len(it.data)
		}
		iinf := fullBox("iinf", 0, u16(len(items)), infe.Bytes())
		iloc := fullBox("iloc", 0, []byte{0x44, 0x00}, u16(len(items)), loc.Bytes())
		return append(box("ftyp", []byte("heic"), u32b(0), []byte("mif1heic")), fullBox("meta", 0, iinf, iloc)...)
	}
	head := build(0)
	head = build(len(head) + 8) // the data follows the 8-byte header of mdat
	var data bytes.Buffer
	for _, it := range items {
		data.Write(it.data)
	}
	return append(head, box("mdat", data.Bytes())...)
}
