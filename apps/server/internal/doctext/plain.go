package doctext

import (
	"bytes"
	"context"
	"encoding/binary"
	"html"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// maxPlainRead is how much of a plain text file is read (the start of it).
const maxPlainRead = MaxText

// ExtractPlain reads the start of a text file (up to 1 MiB) and returns its text. The encoding is
// taken from a byte order mark (UTF-8, UTF-16 LE/BE); without one the bytes are read as UTF-8, or as
// Latin-1 when they are not valid UTF-8. Data with NUL bytes is binary (ErrBinary). name selects the
// markup stripping of .html, .htm and .xml files.
func ExtractPlain(ctx context.Context, r io.Reader, name string) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxPlainRead))
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	truncated := len(raw) == maxPlainRead
	var s string
	switch {
	case bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}):
		s = toValidUTF8(raw[3:], truncated)
	case bytes.HasPrefix(raw, []byte{0xff, 0xfe}):
		s = decodeUTF16(raw[2:], binary.LittleEndian)
	case bytes.HasPrefix(raw, []byte{0xfe, 0xff}):
		s = decodeUTF16(raw[2:], binary.BigEndian)
	default:
		if bytes.IndexByte(raw[:min(len(raw), 8192)], 0) >= 0 {
			return "", ErrBinary
		}
		if utf8.Valid(trimPartialRune(raw, truncated)) {
			s = string(trimPartialRune(raw, truncated))
		} else {
			s = latin1(raw)
		}
	}
	if isMarkup(name) {
		s = stripMarkup(s)
	}
	c := newCollector(MaxText)
	c.WriteString(s)
	return c.String(), nil
}

func isMarkup(name string) bool {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return false
	}
	switch strings.ToLower(name[i:]) {
	case ".html", ".htm", ".xml":
		return true
	}
	return false
}

// trimPartialRune drops an incomplete UTF-8 sequence at the end of data that was cut by the read cap.
func trimPartialRune(b []byte, truncated bool) []byte {
	if !truncated {
		return b
	}
	for k := 1; k <= 3 && k <= len(b); k++ {
		if utf8.RuneStart(b[len(b)-k]) {
			if !utf8.FullRune(b[len(b)-k:]) {
				return b[:len(b)-k]
			}
			break
		}
	}
	return b
}

func toValidUTF8(b []byte, truncated bool) string {
	return strings.ToValidUTF8(string(trimPartialRune(b, truncated)), " ")
}

func decodeUTF16(b []byte, order binary.ByteOrder) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, order.Uint16(b[i:]))
	}
	return string(utf16.Decode(u))
}

func latin1(b []byte) string {
	rs := make([]rune, len(b))
	for i, c := range b {
		rs[i] = rune(c)
	}
	return string(rs)
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// stripMarkup removes the tags, comments, scripts and styles of an HTML or XML text and decodes the
// character references. It is linear: every tag consumes its input, and an unterminated tag ends the text.
func stripMarkup(s string) string {
	low := asciiLower(s)
	var b strings.Builder
	pos := 0
	for pos < len(s) {
		i := strings.IndexByte(s[pos:], '<')
		if i < 0 {
			b.WriteString(s[pos:])
			break
		}
		b.WriteString(s[pos : pos+i])
		pos += i
		rest := low[pos:]
		switch {
		case strings.HasPrefix(rest, "<!--"):
			j := strings.Index(rest[4:], "-->")
			if j < 0 {
				pos = len(s)
			} else {
				pos += 4 + j + 3
			}
			b.WriteByte(' ')
		case strings.HasPrefix(rest, "<script") || strings.HasPrefix(rest, "<style"):
			end := "</script"
			if strings.HasPrefix(rest, "<style") {
				end = "</style"
			}
			j := strings.Index(rest, end)
			if j < 0 {
				pos = len(s)
				break
			}
			k := strings.IndexByte(rest[j:], '>')
			if k < 0 {
				pos = len(s)
				break
			}
			pos += j + k + 1
			b.WriteByte(' ')
		case len(rest) > 1 && (rest[1] == '/' || rest[1] == '!' || rest[1] == '?' || rest[1] >= 'a' && rest[1] <= 'z'):
			j := strings.IndexByte(rest, '>')
			if j < 0 {
				pos = len(s)
			} else {
				pos += j + 1
			}
			b.WriteByte(' ')
		default: // a lone "<" in the text
			b.WriteByte('<')
			pos++
		}
	}
	return html.UnescapeString(b.String())
}
