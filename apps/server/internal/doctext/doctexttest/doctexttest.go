// Package doctexttest builds small document fixtures for tests: Office and OpenDocument files (ZIP/XML),
// a minimal PDF and a fake PDF extractor.
package doctexttest

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"strings"
)

// Zip builds a ZIP archive from name/content pairs, in order.
func Zip(entries ...[2]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e[0])
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			panic(err)
		}
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// Docx builds a Word file with one paragraph per argument.
func Docx(paras ...string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, p := range paras {
		fmt.Fprintf(&b, `<w:p><w:pPr><w:pStyle w:val="x"/></w:pPr><w:r><w:rPr><w:b/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, esc(p))
	}
	b.WriteString(`</w:body></w:document>`)
	return Zip([2]string{"[Content_Types].xml", `<Types/>`}, [2]string{"word/document.xml", b.String()})
}

// Xlsx builds an Excel file: shared strings, plus one inline string on the first sheet.
func Xlsx(shared []string, inline string) []byte {
	var ss strings.Builder
	ss.WriteString(`<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for _, s := range shared {
		fmt.Fprintf(&ss, `<si><t>%s</t><rPh sb="0" eb="1"><t>PHONETIC</t></rPh></si>`, esc(s))
	}
	ss.WriteString(`</sst>`)
	sheet := fmt.Sprintf(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="inlineStr"><is><t>%s</t></is></c><c r="C1"><v>12345</v></c></row></sheetData></worksheet>`, esc(inline))
	return Zip([2]string{"xl/workbook.xml", `<workbook/>`}, [2]string{"xl/sharedStrings.xml", ss.String()}, [2]string{"xl/worksheets/sheet1.xml", sheet})
}

// Pptx builds a PowerPoint file with one slide per argument (slide10 sorts after slide2).
func Pptx(slides ...string) []byte {
	entries := [][2]string{{"ppt/presentation.xml", `<p:presentation/>`}}
	for i, s := range slides {
		entries = append(entries, [2]string{fmt.Sprintf("ppt/slides/slide%d.xml", i+1),
			fmt.Sprintf(`<p:sld xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`, esc(s))})
	}
	return Zip(entries...)
}

// Odt builds an OpenDocument text file: a heading and a paragraph with a span.
func Odt(heading, para string) []byte {
	content := fmt.Sprintf(`<?xml version="1.0"?><office:document-content xmlns:office="o" xmlns:text="t"><office:body><office:text><text:h>%s</text:h><text:p>Start<text:s/><text:span>%s</text:span></text:p></office:text></office:body></office:document-content>`, esc(heading), esc(para))
	return Zip([2]string{"mimetype", "application/vnd.oasis.opendocument.text"}, [2]string{"content.xml", content})
}

// PDF builds a minimal valid one-page PDF showing text (ASCII, no parentheses or backslashes).
func PDF(text string) []byte {
	stream := fmt.Sprintf("BT /F1 18 Tf 72 720 Td (%s) Tj ET", text)
	var b bytes.Buffer
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		b.WriteString(s)
	}
	b.WriteString("%PDF-1.4\n")
	obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	obj(fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(stream), stream))
	obj("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return b.Bytes()
}

// FakePDF is a PDFExtractor for tests: it returns the bytes of the file between "TEXT:" and the end
// of the line (or fails when the file contains "BROKEN").
type FakePDF struct {
	Missing bool
	Calls   int
}

// Available implements doctext.PDFExtractor.
func (f *FakePDF) Available() bool { return !f.Missing }

// Extract implements doctext.PDFExtractor.
func (f *FakePDF) Extract(_ context.Context, src string) (string, error) {
	f.Calls++
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	s := string(data)
	if strings.Contains(s, "BROKEN") {
		return "", fmt.Errorf("pdftotext: exit status 1: Syntax Error")
	}
	_, after, _ := strings.Cut(s, "TEXT:")
	line, _, _ := strings.Cut(after, "\n")
	return line, nil
}
