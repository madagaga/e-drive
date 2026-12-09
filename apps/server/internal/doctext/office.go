package doctext

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
)

// Limits of the Office/ODF reader. They guard against ZIP bombs and hostile XML: nothing is ever
// written to disk, and only the few entries that hold text are read, each through a counting reader
// that stops at the first limit hit.
const (
	MaxOfficeInput   = 100 << 20 // the file itself
	MaxOfficeEntries = 5000      // entries of the archive (checked before the directory is loaded)
	MaxOfficeTotal   = 50 << 20  // bytes read in all, uncompressed
	MaxOfficeEntry   = 20 << 20  // bytes read from one entry, uncompressed
	MaxOfficeRatio   = 100       // uncompressed / compressed, per entry
	MaxXMLDepth      = 100       // nesting of elements
	MaxXMLTokens     = 5_000_000 // tokens of one entry
	ratioFloor       = 64 << 10  // an entry may always expand to this much, whatever the ratio
)

// ExtractOffice returns the visible text of a docx, xlsx, pptx, odt, ods or odp file (judged by
// the content of the archive, not its name). Text found before a limit is hit is returned together
// with an error wrapping ErrLimit.
func ExtractOffice(ctx context.Context, ra io.ReaderAt, size int64) (string, error) {
	if size > MaxOfficeInput {
		return "", fmt.Errorf("%d bytes: %w", size, ErrTooLarge)
	}
	if err := checkEntryCount(ra, size); err != nil {
		return "", err
	}
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return "", fmt.Errorf("not a valid ZIP archive (encrypted or legacy format?): %w", err)
	}
	if len(zr.File) > MaxOfficeEntries {
		return "", fmt.Errorf("%d entries: %w", len(zr.File), ErrLimit)
	}
	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		byName[f.Name] = f
	}
	rd := &officeReader{ctx: ctx, c: newCollector(MaxText)}
	switch {
	case byName["word/document.xml"] != nil:
		err = rd.walk(byName["word/document.xml"], docxSpec)
	case byName["xl/workbook.xml"] != nil:
		if f := byName["xl/sharedStrings.xml"]; f != nil {
			err = rd.walk(f, sharedStringsSpec)
		}
		for _, f := range sortedMatches(zr.File, sheetRe) {
			if err != nil || rd.c.Full() {
				break
			}
			err = rd.walk(f, sheetSpec)
		}
	case byName["ppt/presentation.xml"] != nil:
		for _, f := range sortedMatches(zr.File, slideRe) {
			if err != nil || rd.c.Full() {
				break
			}
			err = rd.walk(f, pptxSpec)
		}
	case byName["content.xml"] != nil && byName["mimetype"] != nil:
		err = rd.walk(byName["content.xml"], odfSpec)
	default:
		return "", fmt.Errorf("no text part found in the archive: %w", ErrBinary)
	}
	return rd.c.String(), err
}

// checkEntryCount refuses an archive that announces too many entries before archive/zip allocates
// a directory for them (the count is in the end-of-central-directory record; 0xFFFF means ZIP64).
func checkEntryCount(ra io.ReaderAt, size int64) error {
	n := min(size, 65535+22+20)
	if n < 22 {
		return fmt.Errorf("not a valid ZIP archive: %w", zip.ErrFormat)
	}
	buf := make([]byte, n)
	if _, err := ra.ReadAt(buf, size-n); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	for i := len(buf) - 22; i >= 0; i-- {
		if buf[i] == 'P' && buf[i+1] == 'K' && buf[i+2] == 5 && buf[i+3] == 6 {
			count := int(binary.LittleEndian.Uint16(buf[i+10:]))
			if count > MaxOfficeEntries {
				return fmt.Errorf("%d entries announced: %w", count, ErrLimit)
			}
			return nil
		}
	}
	return nil // not a ZIP archive: zip.NewReader reports it
}

var (
	sheetRe = regexp.MustCompile(`^xl/worksheets/sheet(\d+)\.xml$`)
	slideRe = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)
)

// sortedMatches returns the entries matching re (one numbered capture), in numeric order.
func sortedMatches(files []*zip.File, re *regexp.Regexp) []*zip.File {
	type numbered struct {
		n int
		f *zip.File
	}
	var found []numbered
	for _, f := range files {
		if m := re.FindStringSubmatch(f.Name); m != nil {
			n, _ := strconv.Atoi(m[1])
			found = append(found, numbered{n, f})
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].n < found[j].n })
	out := make([]*zip.File, len(found))
	for i, x := range found {
		out[i] = x.f
	}
	return out
}

// xmlSpec says which elements of a format carry text; names are local (the namespace is ignored).
type xmlSpec struct {
	text  map[string]bool   // chardata inside these elements is text
	block map[string]bool   // the end of these elements ends a paragraph
	skip  map[string]bool   // these subtrees are ignored
	emit  map[string]string // these elements stand for a piece of text (tab, break...)
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	docxSpec          = xmlSpec{text: set("t"), block: set("p", "tc"), emit: map[string]string{"tab": " ", "br": "\n", "cr": "\n"}}
	sharedStringsSpec = xmlSpec{text: set("t"), block: set("si"), skip: set("rPh")}
	sheetSpec         = xmlSpec{text: set("t"), block: set("is")}
	pptxSpec          = xmlSpec{text: set("t"), block: set("p")}
	odfSpec           = xmlSpec{text: set("p", "h"), block: set("p", "h"), emit: map[string]string{"s": " ", "tab": " ", "line-break": "\n"}}
)

type officeReader struct {
	ctx   context.Context
	c     *collector
	total int64 // uncompressed bytes read so far
}

// walk reads one entry and feeds the text of its XML to the collector.
func (o *officeReader) walk(f *zip.File, spec xmlSpec) error {
	if o.c.Full() {
		return nil
	}
	allowed := min(int64(MaxOfficeEntry), int64(MaxOfficeTotal)-o.total,
		max(int64(f.CompressedSize64)*MaxOfficeRatio, ratioFloor))
	if allowed <= 0 {
		return fmt.Errorf("total size of the entries read: %w", ErrLimit)
	}
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("open %s: %w", f.Name, err)
	}
	defer rc.Close()
	lr := &limitedEntry{r: rc, left: allowed}
	defer func() { o.total += allowed - lr.left }()
	dec := xml.NewDecoder(lr)

	var depth, inText, skipDepth, tokens int
	for {
		tok, err := dec.Token()
		if err != nil {
			switch {
			case errors.Is(err, io.EOF):
				return nil
			case lr.over:
				return fmt.Errorf("%s expands beyond the limits: %w", f.Name, ErrLimit)
			}
			return fmt.Errorf("read %s: %w", f.Name, err)
		}
		if tokens++; tokens > MaxXMLTokens {
			return fmt.Errorf("%s has too many XML tokens: %w", f.Name, ErrLimit)
		}
		if tokens&0xfff == 0 {
			if err := o.ctx.Err(); err != nil {
				return err
			}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth++; depth > MaxXMLDepth {
				return fmt.Errorf("%s is nested too deeply: %w", f.Name, ErrLimit)
			}
			name := t.Name.Local
			if skipDepth > 0 {
				skipDepth++
				continue
			}
			if spec.skip[name] {
				skipDepth = 1
				continue
			}
			if spec.text[name] {
				inText++
			}
			if s, ok := spec.emit[name]; ok && !o.c.WriteString(s) {
				return nil
			}
		case xml.EndElement:
			depth--
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			name := t.Name.Local
			if spec.text[name] && inText > 0 {
				inText--
			}
			if spec.block[name] {
				o.c.Break()
			}
		case xml.CharData:
			if inText > 0 && skipDepth == 0 && !o.c.WriteString(string(t)) {
				return nil
			}
		}
	}
}

// limitedEntry reads at most left bytes and fails (over = true) when the entry holds more.
type limitedEntry struct {
	r    io.Reader
	left int64
	over bool
}

func (l *limitedEntry) Read(p []byte) (int, error) {
	if l.left <= 0 {
		// Is there anything beyond the limit?
		var one [1]byte
		if n, _ := l.r.Read(one[:]); n > 0 {
			l.over = true
			return 0, ErrLimit
		}
		return 0, io.EOF
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}
