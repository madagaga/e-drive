// Package mediatest builds tiny media files for tests: a JPEG carrying a hand-built
// EXIF segment, and an MP4 with just its movie and track headers.
package mediatest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"time"
)

// EXIF describes the metadata written by JPEG.
type EXIF struct {
	Make, Model string
	Orientation uint16    // 0 = none
	Taken       time.Time // zero = none
	Lat, Lon    float64   // decimal degrees; both zero = no GPS
}

type ent struct {
	tag, typ uint16
	count    uint32
	data     []byte
}

func ascii(tag uint16, s string) ent {
	return ent{tag, 2, uint32(len(s) + 1), append([]byte(s), 0)}
}

func short(tag, v uint16) ent {
	b := make([]byte, 2)
	binary.LittleEndian.PutUint16(b, v)
	return ent{tag, 3, 1, b}
}

func long(tag uint16, v uint32) ent {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return ent{tag, 4, 1, b}
}

// dms returns the three rationals (degrees, minutes, seconds) of a coordinate.
func dms(tag uint16, v float64) ent {
	if v < 0 {
		v = -v
	}
	deg := uint32(v)
	min := uint32((v - float64(deg)) * 60)
	sec := uint32(((v-float64(deg))*60 - float64(min)) * 60 * 10000)
	b := make([]byte, 24)
	for i, p := range [][2]uint32{{deg, 1}, {min, 1}, {sec, 10000}} {
		binary.LittleEndian.PutUint32(b[i*8:], p[0])
		binary.LittleEndian.PutUint32(b[i*8+4:], p[1])
	}
	return ent{tag, 5, 3, b}
}

func ifdSize(n int) int { return 2 + 12*n + 4 }

// tiff serializes the entries of the three directories (IFD0, Exif, GPS) as a little-endian TIFF block.
func tiff(ifd0, exif, gps []ent) []byte {
	if len(exif) > 0 {
		ifd0 = append(ifd0, long(0x8769, 0))
	}
	if len(gps) > 0 {
		ifd0 = append(ifd0, long(0x8825, 0))
	}
	exifOff := 8 + ifdSize(len(ifd0))
	gpsOff := exifOff
	if len(exif) > 0 {
		gpsOff += ifdSize(len(exif))
	}
	for i := range ifd0 {
		switch ifd0[i].tag {
		case 0x8769:
			binary.LittleEndian.PutUint32(ifd0[i].data, uint32(exifOff))
		case 0x8825:
			binary.LittleEndian.PutUint32(ifd0[i].data, uint32(gpsOff))
		}
	}
	dataOff := gpsOff
	if len(gps) > 0 {
		dataOff += ifdSize(len(gps))
	}
	var data bytes.Buffer
	enc := func(es []ent) []byte {
		// entries must be sorted by tag
		for i := 1; i < len(es); i++ {
			for j := i; j > 0 && es[j].tag < es[j-1].tag; j-- {
				es[j], es[j-1] = es[j-1], es[j]
			}
		}
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, uint16(len(es)))
		for _, e := range es {
			_ = binary.Write(&b, binary.LittleEndian, e.tag)
			_ = binary.Write(&b, binary.LittleEndian, e.typ)
			_ = binary.Write(&b, binary.LittleEndian, e.count)
			if len(e.data) <= 4 {
				v := make([]byte, 4)
				copy(v, e.data)
				b.Write(v)
				continue
			}
			_ = binary.Write(&b, binary.LittleEndian, uint32(dataOff+data.Len()))
			data.Write(e.data)
			if data.Len()%2 == 1 {
				data.WriteByte(0)
			}
		}
		_ = binary.Write(&b, binary.LittleEndian, uint32(0))
		return b.Bytes()
	}
	var out bytes.Buffer
	out.WriteString("II")
	_ = binary.Write(&out, binary.LittleEndian, uint16(42))
	_ = binary.Write(&out, binary.LittleEndian, uint32(8))
	out.Write(enc(ifd0))
	if len(exif) > 0 {
		out.Write(enc(exif))
	}
	if len(gps) > 0 {
		out.Write(enc(gps))
	}
	out.Write(data.Bytes())
	return out.Bytes()
}

// JPEG returns a valid w x h JPEG (a few hundred bytes) with the given EXIF block
// (none when x is nil). seed makes the pixel content, hence the bytes, differ.
func JPEG(w, h int, seed uint8, x *EXIF) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for yy := 0; yy < h; yy++ {
		for xx := 0; xx < w; xx++ {
			img.Set(xx, yy, color.RGBA{uint8(xx*8) + seed, uint8(yy*8) + seed, seed, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 60}); err != nil {
		panic(err)
	}
	if x == nil {
		return buf.Bytes()
	}
	var ifd0, exif, gps []ent
	if x.Make != "" {
		ifd0 = append(ifd0, ascii(0x010f, x.Make))
	}
	if x.Model != "" {
		ifd0 = append(ifd0, ascii(0x0110, x.Model))
	}
	if x.Orientation != 0 {
		ifd0 = append(ifd0, short(0x0112, x.Orientation))
	}
	if !x.Taken.IsZero() {
		exif = append(exif, ascii(0x9003, x.Taken.Format("2006:01:02 15:04:05")))
	}
	if x.Lat != 0 || x.Lon != 0 {
		latRef, lonRef := "N", "E"
		if x.Lat < 0 {
			latRef = "S"
		}
		if x.Lon < 0 {
			lonRef = "W"
		}
		gps = append(gps, ascii(0x0001, latRef), dms(0x0002, x.Lat), ascii(0x0003, lonRef), dms(0x0004, x.Lon))
	}
	t := tiff(ifd0, exif, gps)
	seg := append([]byte("Exif\x00\x00"), t...)
	var out bytes.Buffer
	b := buf.Bytes()
	out.Write(b[:2]) // SOI
	out.Write([]byte{0xff, 0xe1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(seg)+2))
	out.Write(seg)
	out.Write(b[2:])
	return out.Bytes()
}

func box(typ string, body ...[]byte) []byte {
	var content []byte
	for _, b := range body {
		content = append(content, b...)
	}
	out := make([]byte, 8, 8+len(content))
	binary.BigEndian.PutUint32(out, uint32(8+len(content)))
	copy(out[4:], typ)
	return append(out, content...)
}

// MP4 returns a minimal MP4 (ftyp, a fake mdat, moov with mvhd and one video track) with the
// given creation time, duration, track size and rotation (0, 90, 180 or 270 degrees).
func MP4(created time.Time, duration time.Duration, w, h, rotation int) []byte {
	return MP4Codec(created, duration, w, h, rotation, "avc1")
}

// MP4Codec is MP4 with the given codec four-character code in the sample description of the video track.
func MP4Codec(created time.Time, duration time.Duration, w, h, rotation int, codec string) []byte {
	const epoch = 2082844800
	u32 := func(v uint32) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, v); return b }
	mvhd := append([]byte{0, 0, 0, 0}, u32(uint32(created.Unix()+epoch))...) // version 0, creation
	mvhd = append(mvhd, u32(0)...)                                           // modification
	mvhd = append(mvhd, u32(1000)...)                                        // timescale
	mvhd = append(mvhd, u32(uint32(duration.Milliseconds()))...)
	mvhd = append(mvhd, make([]byte, 80)...) // rate, volume, matrix, ...
	var a, b int32 = 0x10000, 0
	switch rotation {
	case 90:
		a, b = 0, 0x10000
	case 270:
		a, b = 0, -0x10000
	}
	tkhd := append([]byte{0, 0, 0, 7}, make([]byte, 8)...) // version/flags, times
	tkhd = append(tkhd, u32(1)...)                         // track id
	tkhd = append(tkhd, u32(0)...)                         // reserved
	tkhd = append(tkhd, u32(uint32(duration.Milliseconds()))...)
	tkhd = append(tkhd, make([]byte, 16)...) // reserved, layer, group, volume, reserved
	tkhd = append(tkhd, u32(uint32(a))...)
	tkhd = append(tkhd, u32(uint32(b))...)
	tkhd = append(tkhd, u32(0)...)
	tkhd = append(tkhd, u32(uint32(-b))...)
	tkhd = append(tkhd, u32(uint32(a))...)
	tkhd = append(tkhd, make([]byte, 16)...) // c, d, v, x, y, w: (0, 0, 1.0 as 2.30 fixed) is not needed by the reader
	tkhd = append(tkhd, u32(uint32(w)<<16)...)
	tkhd = append(tkhd, u32(uint32(h)<<16)...)
	var out []byte
	out = append(out, box("ftyp", []byte("isom"), u32(0), []byte("isom"))...)
	out = append(out, box("mdat", make([]byte, 100))...)
	out = append(out, box("moov", box("mvhd", mvhd), box("trak", box("tkhd", tkhd), box("mdia", box("minf", box("stbl", stsd(codec))))))...)
	return out
}

// Scene returns a deterministic synthetic picture with smooth structure (so that a perceptual hash means
// something): kind 0 is a diagonal gradient with a dark disc, kind 1 horizontal bands with a bright block, kind 2
// a radial pattern. Any size can be asked for; the content scales with it.
func Scene(kind, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			var v float64
			switch kind {
			case 0:
				v = 0.25 + 0.5*(fx+fy)/2
				if dx, dy := fx-0.3, fy-0.4; dx*dx+dy*dy < 0.04 {
					v = 0.1
				}
			case 1:
				v = 0.3 + 0.4*float64(int(fy*5)%2)
				if fx > 0.55 && fy > 0.6 {
					v = 0.95
				}
			default:
				dx, dy := fx-0.7, fy-0.3
				v = 0.5 + 0.5*math.Sin(12*math.Sqrt(dx*dx+dy*dy))
			}
			c := uint8(v * 255)
			img.SetRGBA(x, y, color.RGBA{c, uint8(float64(c) * 0.9), uint8(float64(c) * 0.8), 255})
		}
	}
	return img
}

// stsd is a sample description box with one entry of the given type.
func stsd(codec string) []byte {
	entry := append(box(codec), make([]byte, 16)...)
	binary.BigEndian.PutUint32(entry, uint32(len(entry)))
	return box("stsd", []byte{0, 0, 0, 0, 0, 0, 0, 1}, entry)
}
