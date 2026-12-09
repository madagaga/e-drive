package media

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestWebPSize(t *testing.T) {
	riff := func(chunk string, payload []byte) []byte {
		b := []byte("RIFF\x00\x00\x00\x00WEBP" + chunk + "\x0a\x00\x00\x00")
		return append(b, payload...)
	}
	// Header of a 640x320 file written by libvips (VP8X).
	vp8x, _ := hexBytes("52494646780200005745425056503858" + "0a00000008000000" + "7f02003f0100")
	vp8l := make([]byte, 10)
	vp8l[0] = 0x2f
	binary.LittleEndian.PutUint32(vp8l[1:], 639|319<<14)
	vp8 := make([]byte, 14)
	copy(vp8[3:], []byte{0x9d, 0x01, 0x2a})
	binary.LittleEndian.PutUint16(vp8[6:], 640)
	binary.LittleEndian.PutUint16(vp8[8:], 320|0x4000) // the top two bits are a scale

	for name, data := range map[string][]byte{"VP8X": vp8x, "VP8L": riff("VP8L", vp8l), "VP8": riff("VP8 ", vp8)} {
		w, h, ok := webpSize(bytes.NewReader(data))
		if !ok || w != 640 || h != 320 {
			t.Errorf("%s: %d x %d, ok=%v; want 640 x 320", name, w, h, ok)
		}
	}
	if _, _, ok := webpSize(bytes.NewReader([]byte("RIFF....WAVEfmt this is not a webp file at all"))); ok {
		t.Error("a non-WebP file must not be recognised")
	}
	if _, _, ok := webpSize(bytes.NewReader([]byte("short"))); ok {
		t.Error("a short file must not be recognised")
	}
}

func hexBytes(s string) ([]byte, error) {
	out := make([]byte, len(s)/2)
	for i := range out {
		var v byte
		for _, c := range []byte(s[2*i : 2*i+2]) {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			default:
				v |= c - 'a' + 10
			}
		}
		out[i] = v
	}
	return out, nil
}
