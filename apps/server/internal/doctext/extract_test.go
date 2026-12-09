package doctext_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"e-drive/internal/doctext"
	"e-drive/internal/doctext/doctexttest"
)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func office(t *testing.T, data []byte) (string, error) {
	t.Helper()
	return doctext.ExtractOffice(context.Background(), bytes.NewReader(data), int64(len(data)))
}

func plain(t *testing.T, data []byte, name string) (string, error) {
	t.Helper()
	return doctext.ExtractPlain(context.Background(), bytes.NewReader(data), name)
}

func TestOfficeFormats(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want []string
	}{
		{"docx", doctexttest.Docx("Annual report", "Budget for résumé"), []string{"Annual report", "Budget for résumé"}},
		{"xlsx", doctexttest.Xlsx([]string{"Quarterly sales"}, "Inline cell"), []string{"Quarterly sales", "Inline cell"}},
		{"pptx", doctexttest.Pptx("Slide one", "Slide two"), []string{"Slide one", "Slide two"}},
		{"odt", doctexttest.Odt("Heading here", "Body words"), []string{"Heading here", "Start Body words"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := office(t, c.data)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("text %q lacks %q", got, w)
				}
			}
			if strings.Contains(got, "PHONETIC") || strings.Contains(got, "12345") {
				t.Errorf("text %q holds phonetic hints or numbers", got)
			}
		})
	}
}

func TestPptxSlidesInNumericOrder(t *testing.T) {
	slides := make([]string, 12)
	for i := range slides {
		slides[i] = "page" + string(rune('a'+i))
	}
	got, err := office(t, doctexttest.Pptx(slides...))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Join(slides, " "); !strings.Contains(strings.ReplaceAll(got, "\n", " "), want) {
		t.Fatalf("slides out of order: %q", got)
	}
}

func TestOfficeStripsMarkers(t *testing.T) {
	got, err := office(t, doctexttest.Docx("a\x02b\x03c d​e"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(got, "\x02\x03​") {
		t.Fatalf("control characters survived: %q", got)
	}
}

func TestOfficeNotAnArchive(t *testing.T) {
	junk := make([]byte, 4096)
	rand.New(rand.NewSource(1)).Read(junk)
	for name, data := range map[string][]byte{
		"garbage": junk, "empty": nil, "tiny": []byte("PK"), "ole2": append([]byte{0xd0, 0xcf, 0x11, 0xe0}, junk...),
		"truncated zip":          doctexttest.Docx("hello")[:60],
		"zip without text parts": doctexttest.Zip([2]string{"a.bin", "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := office(t, data); err == nil {
				t.Fatalf("no error, text %q", got)
			}
		})
	}
}

func TestOfficeZipBombRatio(t *testing.T) {
	// 40 MiB of one repeated letter deflates about 1000:1. Inside <w:t> the text cap stops the reading
	// first (a clean, truncated result); elsewhere in the part the ratio limit does.
	for _, tag := range []string{"w:t", "w:instrText"} {
		var xmlDoc bytes.Buffer
		xmlDoc.WriteString(`<w:document xmlns:w="w"><w:p><w:r><` + tag + `>`)
		chunk := bytes.Repeat([]byte("a"), 1<<20)
		for i := 0; i < 40; i++ {
			xmlDoc.Write(chunk)
		}
		xmlDoc.WriteString(`</` + tag + `></w:r></w:p></w:document>`)
		data := doctexttest.Zip([2]string{"word/document.xml", xmlDoc.String()})
		if len(data) > 1<<20 {
			t.Fatalf("fixture is %d bytes: not a bomb", len(data))
		}
		got, err := office(t, data)
		if tag == "w:t" && err != nil {
			t.Fatalf("%s: err = %v", tag, err)
		}
		if tag != "w:t" && !errors.Is(err, doctext.ErrLimit) {
			t.Fatalf("%s: err = %v, want ErrLimit", tag, err)
		}
		if len(got) > doctext.MaxText {
			t.Fatalf("text of %d bytes exceeds the cap", len(got))
		}
	}
}

func TestOfficeTooManyEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < doctext.MaxOfficeEntries+10; i++ {
		if _, err := zw.Create(fmt.Sprintf("e%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	zw.Close()
	if _, err := office(t, buf.Bytes()); !errors.Is(err, doctext.ErrLimit) {
		t.Fatalf("err = %v, want ErrLimit", err)
	}
}

func TestOfficeAnnouncedEntryCountIsChecked(t *testing.T) {
	// An end-of-directory record that announces 65535 entries (ZIP64 marker) is refused before the
	// directory is read.
	data := doctexttest.Docx("hello")
	i := bytes.LastIndex(data, []byte("PK\x05\x06"))
	if i < 0 {
		t.Fatal("no end record")
	}
	forged := append([]byte(nil), data...)
	binary.LittleEndian.PutUint16(forged[i+10:], 0xffff)
	if _, err := office(t, forged); !errors.Is(err, doctext.ErrLimit) {
		t.Fatalf("err = %v, want ErrLimit", err)
	}
}

func TestOfficeDeeplyNestedXML(t *testing.T) {
	deep := `<w:document xmlns:w="w">` + strings.Repeat("<a>", 50000) + `<w:t>x</w:t>` + strings.Repeat("</a>", 50000) + `</w:document>`
	start := time.Now()
	_, err := office(t, doctexttest.Zip([2]string{"word/document.xml", deep}))
	if !errors.Is(err, doctext.ErrLimit) {
		t.Fatalf("err = %v, want ErrLimit", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %s", d)
	}
}

func TestOfficeHugeSharedStringsAreCapped(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<sst>`)
	for i := 0; i < 400_000; i++ {
		b.WriteString(`<si><t>lorem ipsum dolor</t></si>`)
	}
	b.WriteString(`</sst>`)
	data := doctexttest.Zip([2]string{"xl/workbook.xml", "<w/>"}, [2]string{"xl/sharedStrings.xml", b.String()})
	got, err := office(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || len(got) > doctext.MaxText {
		t.Fatalf("text of %d bytes, want 1..%d", len(got), doctext.MaxText)
	}
}

func TestOfficeEntityBombIsHarmless(t *testing.T) {
	// A billion-laughs style document: the decoder does not expand custom entities.
	doc := `<?xml version="1.0"?><!DOCTYPE d [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]><w:document xmlns:w="w"><w:t>&b;&b;</w:t></w:document>`
	start := time.Now()
	got, _ := office(t, doctexttest.Zip([2]string{"word/document.xml", doc}))
	if len(got) > 1000 || time.Since(start) > 2*time.Second {
		t.Fatalf("entity expansion: %d bytes in %s", len(got), time.Since(start))
	}
}

func TestOfficeCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var b strings.Builder
	b.WriteString(`<w:document xmlns:w="w">`)
	for i := 0; i < 20000; i++ {
		b.WriteString(`<w:p><w:t>x</w:t></w:p>`)
	}
	b.WriteString(`</w:document>`)
	data := doctexttest.Zip([2]string{"word/document.xml", b.String()})
	if _, err := doctext.ExtractOffice(ctx, bytes.NewReader(data), int64(len(data))); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func utf16Bytes(s string, bom []byte, order binary.AppendByteOrder) []byte {
	out := append([]byte(nil), bom...)
	for _, u := range utf16.Encode([]rune(s)) {
		out = order.AppendUint16(out, u)
	}
	return out
}

func TestPlainEncodings(t *testing.T) {
	cases := map[string][]byte{
		"utf8":      []byte("Café déjà vu\nsecond line"),
		"utf8 bom":  append([]byte{0xef, 0xbb, 0xbf}, "Café déjà vu\nsecond line"...),
		"utf16le":   utf16Bytes("Café déjà vu\nsecond line", []byte{0xff, 0xfe}, binary.LittleEndian),
		"utf16be":   utf16Bytes("Café déjà vu\nsecond line", []byte{0xfe, 0xff}, binary.BigEndian),
		"latin1":    []byte("Caf\xe9 d\xe9j\xe0 vu\nsecond line"),
		"crlf":      []byte("Café déjà vu\r\nsecond line"),
		"zero-wide": []byte("Café​ déjà vu\nsecond line"),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := plain(t, data, "x.txt")
			if err != nil {
				t.Fatal(err)
			}
			if got != "Café déjà vu\nsecond line" {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestPlainInvalidUTF8TruncatedByTheCap(t *testing.T) {
	data := bytes.Repeat([]byte("é"), doctext.MaxText) // 2 MiB of 2-byte runes: the read cap may cut one
	got, err := plain(t, data, "x.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || len(got) > doctext.MaxText || strings.ContainsRune(got, '�') {
		t.Fatalf("got %d bytes", len(got))
	}
}

func TestPlainCap(t *testing.T) {
	data := bytes.Repeat([]byte("word "), 1<<20)
	got, err := plain(t, data, "x.log")
	if err != nil || len(got) > doctext.MaxText || len(got) < doctext.MaxText-8 {
		t.Fatalf("len %d, err %v", len(got), err)
	}
}

func TestPlainBinary(t *testing.T) {
	junk := make([]byte, 100_000)
	rand.New(rand.NewSource(2)).Read(junk)
	junk[10] = 0
	if _, err := plain(t, junk, "x.txt"); !errors.Is(err, doctext.ErrBinary) {
		t.Fatalf("err = %v, want ErrBinary", err)
	}
}

func TestPlainHTMLAndXML(t *testing.T) {
	html := `<html><head><title>My title</title><style>p { color: red }</style><script>var secret = "no";</script></head>` +
		`<body><!-- hidden --><h1>Hello &amp; welcome</h1><p>1 &lt; 2 and a<br/>b</p><a href="x">link</a> < 3</body></html>`
	got, err := plain(t, []byte(html), "page.HTML")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"secret", "color", "hidden", "<h1>", "href"} {
		if strings.Contains(got, bad) {
			t.Errorf("text %q still holds %q", got, bad)
		}
	}
	for _, good := range []string{"My title", "Hello & welcome", "1 < 2", "link"} {
		if !strings.Contains(got, good) {
			t.Errorf("text %q lacks %q", got, good)
		}
	}
	// Hostile markup stays linear and bounded.
	start := time.Now()
	for _, h := range []string{strings.Repeat("<a", 400_000), strings.Repeat("<", 900_000), "<script>" + strings.Repeat("<script>", 100_000), strings.Repeat("<!--", 200_000)} {
		if _, err := plain(t, []byte(h), "x.html"); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("hostile markup took %s", d)
	}
	if got, _ := plain(t, []byte("a < b <c> d"), "x.txt"); got != "a < b <c> d" {
		t.Fatalf("plain text is not markup: %q", got)
	}
}

func TestPlainStripsHighlightMarkers(t *testing.T) {
	got, _ := plain(t, []byte("a\x02b\x03c\x01d"), "x.txt")
	if got != "a b c d" {
		t.Fatalf("got %q", got)
	}
}

func TestPdftotextMissingTool(t *testing.T) {
	var p doctext.Pdftotext // zero value: no tool
	if p.Available() {
		t.Fatal("available")
	}
	if _, err := p.Extract(context.Background(), "x.pdf"); !errors.Is(err, doctext.ErrNoTool) {
		t.Fatalf("err = %v, want ErrNoTool", err)
	}
}

// TestPdftotextReal runs the real tool when it is installed (the Docker integration run installs it).
func TestPdftotextReal(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil || runtime.GOOS == "windows" {
		t.Skip("pdftotext is not installed")
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := doctext.DetectPDF(context.Background(), discardLog())
	if !p.Available() {
		t.Fatal("pdftotext not detected")
	}
	got, err := p.Extract(context.Background(), write("ok.pdf", doctexttest.PDF("Invoice 4711 for the quarterly review")))
	if err != nil || !strings.Contains(got, "Invoice 4711 for the quarterly review") {
		t.Fatalf("text %q, err %v", got, err)
	}
	// Malformed and hostile inputs fail cleanly.
	junk := make([]byte, 50_000)
	rand.New(rand.NewSource(3)).Read(junk)
	for name, data := range map[string][]byte{
		"garbage":   junk,
		"truncated": doctexttest.PDF("hello world")[:120],
		"header":    []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 1 0 R >>\nendobj\n"),
		"empty":     nil,
	} {
		start := time.Now()
		if got, err := p.Extract(context.Background(), write(name+".pdf", data)); err == nil && got != "" {
			t.Errorf("%s: unexpected text %q", name, got)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s took %s", name, d)
		}
	}
	// A canceled context kills the tool.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Extract(ctx, write("c.pdf", doctexttest.PDF("x"))); err == nil {
		t.Error("canceled context: no error")
	}
}
