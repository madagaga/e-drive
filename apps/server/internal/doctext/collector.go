// Package doctext extracts the visible text of documents for the full-text search: PDF (the external
// pdftotext tool), Office and OpenDocument files (ZIP/XML read in Go, with strict limits) and plain
// text. Nothing is rendered or executed; every extractor is bounded in input, memory, output and time.
package doctext

import (
	"errors"
	"unicode"
	"unicode/utf8"

	"e-drive/internal/domain"
)

// MaxText is the most text kept for one file.
const MaxText = domain.MaxTextBytes

// Errors of the extractors. ErrLimit may come with the text collected before the limit was hit.
var (
	ErrLimit    = errors.New("document exceeds the extraction limits")
	ErrBinary   = errors.New("binary content")
	ErrNoTool   = errors.New("no tool for this document")
	ErrTooLarge = errors.New("file is too large")
)

// collector accumulates text up to a byte cap, normalising it on the way in: control characters,
// format characters and invalid bytes are dropped (so the highlight markers of the search snippets,
// U+0002 and U+0003, can never come from a document), and runs of white space collapse into one
// space, or one newline when the run contains a line break. It is an io.Writer, so a tool's output
// can be streamed into it; a write that reaches the cap reports it and the caller stops reading.
type collector struct {
	buf   []byte
	cap   int
	ws    byte // pending white space: 0 none, ' ' or '\n'
	carry []byte
	full  bool
}

func newCollector(capBytes int) *collector { return &collector{cap: capBytes} }

// Full reports whether the cap was reached.
func (c *collector) Full() bool { return c.full }

// String returns the text collected so far (trimmed).
func (c *collector) String() string { return string(c.buf) }

// Write implements io.Writer. It returns errFull once the cap is reached.
func (c *collector) Write(p []byte) (int, error) {
	n := len(p)
	if c.full {
		return n, errFull
	}
	if len(c.carry) > 0 {
		p = append(c.carry, p...)
		c.carry = nil
	}
	for len(p) > 0 {
		if !utf8.FullRune(p) {
			c.carry = append([]byte(nil), p...)
			break
		}
		r, w := utf8.DecodeRune(p)
		p = p[w:]
		if r == utf8.RuneError && w == 1 {
			c.ws = maxWS(c.ws, ' ')
			continue
		}
		if !c.rune(r) {
			return n, errFull
		}
	}
	return n, nil
}

var errFull = errors.New("text cap reached")

// WriteString adds text; it reports false once the cap is reached.
func (c *collector) WriteString(s string) bool {
	_, err := c.Write([]byte(s))
	return err == nil
}

// Break adds a line break (a paragraph end).
func (c *collector) Break() { c.ws = maxWS(c.ws, '\n') }

func maxWS(a, b byte) byte {
	if a == '\n' || b == '\n' {
		return '\n'
	}
	if a == ' ' || b == ' ' {
		return ' '
	}
	return 0
}

// rune adds one rune; false when the cap is reached.
func (c *collector) rune(r rune) bool {
	switch {
	case r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029 || r == 0x85:
		c.ws = maxWS(c.ws, '\n')
		return true
	case unicode.IsSpace(r) || r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
		c.ws = maxWS(c.ws, ' ')
		return true
	case unicode.Is(unicode.Cf, r) || r == utf8.RuneError || (r >= 0xd800 && r <= 0xdfff):
		return true // zero-width and format characters, replacement characters: no text
	}
	need := utf8.RuneLen(r)
	if c.ws != 0 && len(c.buf) > 0 {
		need++
	}
	if len(c.buf)+need > c.cap {
		c.full = true
		return false
	}
	if c.ws != 0 && len(c.buf) > 0 {
		c.buf = append(c.buf, c.ws)
	}
	c.ws = 0
	c.buf = utf8.AppendRune(c.buf, r)
	return true
}
