package importer

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"e-drive/internal/domain"
)

// Limits bound what an archive may contain (protection against zip bombs). The defaults are far above any real Takeout and
// far below what a bomb needs.
type Limits struct {
	// MaxEntries is the number of entries an archive may hold.
	MaxEntries int
	// MaxTotalBytes is the uncompressed size an archive may add up to.
	MaxTotalBytes int64
	// MaxEntryBytes is the uncompressed size of one entry.
	MaxEntryBytes int64
	// MaxRatio is the uncompressed to compressed ratio an entry may reach once it is over RatioFloor bytes.
	MaxRatio   int64
	RatioFloor int64
}

// DefaultLimits are the limits applied unless Config.Limits is set.
var DefaultLimits = Limits{
	MaxEntries:    2_000_000,
	MaxTotalBytes: 4 << 40,
	MaxEntryBytes: 256 << 30,
	MaxRatio:      1000,
	RatioFloor:    1 << 20,
}

// ErrUnsafe is the reason of an entry that is refused: an unsafe path, a bomb, a link or a device.
var ErrUnsafe = fmt.Errorf("unsafe archive entry: %w", domain.ErrInvalid)

// Entry is a regular file of an archive.
type Entry struct {
	// Path is the clean, slash-separated path inside the archive, without leading slash and without "..".
	Path    string
	Size    int64
	ModTime time.Time
}

// SkipKind says why an entry is not a file to import.
type SkipKind int

// Kinds of skipped entries.
const (
	SkipNone    SkipKind = iota
	SkipDir              // directories carry no data
	SkipLink             // symlinks, hard links
	SkipSpecial          // devices, fifos, sockets
	SkipUnsafe           // path escapes the archive, invalid name
)

// Skipped is an entry that is not imported, with the reason.
type Skipped struct {
	Path   string
	Kind   SkipKind
	Reason string
}

// Archive is an archive (zip, tar, tar.gz, tar.bz2), a folder tree or a single file, read without extracting it to disk.
type Archive interface {
	// Walk calls file for every regular file in archive order. The reader is valid until file returns; whatever it
	// leaves unread is skipped. skip, when not nil, is told about the entries that are not files. A bomb or a
	// corrupt archive ends the walk with an error.
	Walk(ctx context.Context, file func(Entry, io.Reader) error, skip func(Skipped)) error
	Close() error
}

// OpenArchive opens the archive or tree at p. The format is recognized by its content, not by its name.
func OpenArchive(p string, lim Limits) (Archive, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return &treeArchive{root: p, lim: lim}, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	var magic [512]byte
	n, _ := io.ReadFull(f, magic[:])
	switch {
	case n >= 4 && magic[0] == 'P' && magic[1] == 'K' && (magic[2] == 3 || magic[2] == 5):
		zr, err := zip.NewReader(f, fi.Size())
		// An archive with an unsafe name is still readable: Walk refuses those entries one by one.
		if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
			f.Close()
			return nil, fmt.Errorf("read zip: %w", errors.Join(err, domain.ErrInvalid))
		}
		return &zipArchive{f: f, zr: zr, lim: lim}, nil
	case n >= 2 && magic[0] == 0x1f && magic[1] == 0x8b:
		return &tarArchive{f: f, comp: compGzip, lim: lim}, nil
	case n >= 3 && magic[0] == 'B' && magic[1] == 'Z' && magic[2] == 'h':
		return &tarArchive{f: f, comp: compBzip2, lim: lim}, nil
	case n >= 262 && string(magic[257:262]) == "ustar":
		return &tarArchive{f: f, comp: compNone, lim: lim}, nil
	case n >= 6 && bytes.Equal(magic[:6], []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		f.Close()
		return nil, fmt.Errorf("%s is an xz archive, which is not supported (use zip, tar, tar.gz or tar.bz2): %w", filepath.Base(p), domain.ErrInvalid)
	case n >= 4 && bytes.Equal(magic[:4], []byte{0x28, 0xb5, 0x2f, 0xfd}):
		f.Close()
		return nil, fmt.Errorf("%s is a zstd archive, which is not supported (use zip, tar, tar.gz or tar.bz2): %w", filepath.Base(p), domain.ErrInvalid)
	}
	f.Close()
	return nil, fmt.Errorf("%s is not a zip, tar, tar.gz or tar.bz2 archive: %w", filepath.Base(p), domain.ErrInvalid)
}

// openLocal opens what an ArchiveSource made available: a plain file as an archive of one entry, anything else
// through OpenArchive.
func openLocal(la LocalArchive, lim Limits) (Archive, error) {
	if la.File != "" {
		return &fileArchive{path: la.Path, name: la.File, mod: la.ModTime, lim: lim}, nil
	}
	return OpenArchive(la.Path, lim)
}

// CleanEntryPath validates the path of an archive entry and returns it clean. A path that is absolute, that has a
// ".." element, a NUL byte or a drive letter, or that is not valid UTF-8, is refused (zip slip).
func CleanEntryPath(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) || !utf8.ValidString(name) {
		return "", fmt.Errorf("%q: %w", name, ErrUnsafe)
	}
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
		return "", fmt.Errorf("%q is absolute: %w", name, ErrUnsafe)
	}
	for _, el := range strings.Split(name, "/") {
		if el == ".." {
			return "", fmt.Errorf("%q leaves the archive: %w", name, ErrUnsafe)
		}
	}
	c := path.Clean(name)
	if c == "." || c == "" {
		return "", fmt.Errorf("%q: %w", name, ErrUnsafe)
	}
	return c, nil
}

// guard counts what an archive yields and refuses a bomb.
type guard struct {
	lim     Limits
	entries int
	total   int64
}

func (g *guard) entry() error {
	g.entries++
	if g.entries > g.lim.MaxEntries {
		return fmt.Errorf("the archive has more than %d entries: %w", g.lim.MaxEntries, ErrUnsafe)
	}
	return nil
}

// declared checks the sizes an entry announces.
func (g *guard) declared(name string, size int64, compressed int64) error {
	if size > g.lim.MaxEntryBytes {
		return fmt.Errorf("%q announces %d bytes: %w", name, size, ErrUnsafe)
	}
	if compressed > 0 && size > g.lim.RatioFloor && size/compressed > g.lim.MaxRatio {
		return fmt.Errorf("%q is compressed %d to 1: %w", name, size/compressed, ErrUnsafe)
	}
	g.total += size
	if g.total > g.lim.MaxTotalBytes {
		return fmt.Errorf("the archive expands to more than %d bytes: %w", g.lim.MaxTotalBytes, ErrUnsafe)
	}
	return nil
}

// exact reads at most size bytes of r and fails when the entry holds more than it announced (a lying header).
type exact struct {
	r    io.Reader
	left int64
	name string
}

func (e *exact) Read(p []byte) (int, error) {
	if e.left < 0 {
		return 0, fmt.Errorf("%q is larger than announced: %w", e.name, ErrUnsafe)
	}
	if int64(len(p)) > e.left+1 {
		p = p[:e.left+1]
	}
	n, err := e.r.Read(p)
	e.left -= int64(n)
	if e.left < 0 {
		return n, fmt.Errorf("%q is larger than announced: %w", e.name, ErrUnsafe)
	}
	return n, err
}

// ---- zip --------------------------------------------------------------------------------------

type zipArchive struct {
	f   *os.File
	zr  *zip.Reader
	lim Limits
}

func (z *zipArchive) Close() error { return z.f.Close() }

func (z *zipArchive) Walk(ctx context.Context, file func(Entry, io.Reader) error, skip func(Skipped)) error {
	g := &guard{lim: z.lim}
	note := func(s Skipped) {
		if skip != nil {
			skip(s)
		}
	}
	for _, f := range z.zr.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := g.entry(); err != nil {
			return err
		}
		p, err := CleanEntryPath(f.Name)
		if err != nil {
			note(Skipped{Path: f.Name, Kind: SkipUnsafe, Reason: err.Error()})
			continue
		}
		mode := f.Mode()
		switch {
		case f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"):
			note(Skipped{Path: p, Kind: SkipDir})
			continue
		case mode&fs.ModeSymlink != 0:
			note(Skipped{Path: p, Kind: SkipLink, Reason: "symbolic link"})
			continue
		case !mode.IsRegular():
			note(Skipped{Path: p, Kind: SkipSpecial, Reason: "not a regular file"})
			continue
		}
		if err := g.declared(p, int64(f.UncompressedSize64), int64(f.CompressedSize64)); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			note(Skipped{Path: p, Kind: SkipUnsafe, Reason: err.Error()})
			continue
		}
		ent := Entry{Path: p, Size: int64(f.UncompressedSize64), ModTime: f.Modified}
		err = file(ent, &exact{r: rc, left: ent.Size, name: p})
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// ---- tar, tar.gz, tar.bz2 --------------------------------------------------------------------------------------

// Compressions of a tar stream.
const (
	compNone = iota
	compGzip
	compBzip2
)

type tarArchive struct {
	f    *os.File
	comp int
	lim  Limits
}

func (t *tarArchive) Close() error { return t.f.Close() }

// countingReader counts the compressed bytes consumed.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (t *tarArchive) Walk(ctx context.Context, file func(Entry, io.Reader) error, skip func(Skipped)) error {
	if _, err := t.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	cr := &countingReader{r: t.f}
	var stream io.Reader = cr
	switch t.comp {
	case compGzip:
		gz, err := gzip.NewReader(cr)
		if err != nil {
			return fmt.Errorf("read gzip: %w", errors.Join(err, domain.ErrInvalid))
		}
		defer gz.Close()
		stream = gz
	case compBzip2:
		stream = bzip2.NewReader(cr)
	}
	tr := tar.NewReader(stream)
	g := &guard{lim: t.lim}
	note := func(s Skipped) {
		if skip != nil {
			skip(s)
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar: %w", err)
		}
		if err := g.entry(); err != nil {
			return err
		}
		p, perr := CleanEntryPath(h.Name)
		if perr != nil {
			note(Skipped{Path: h.Name, Kind: SkipUnsafe, Reason: perr.Error()})
			continue
		}
		switch h.Typeflag {
		case tar.TypeReg:
		case tar.TypeDir:
			note(Skipped{Path: p, Kind: SkipDir})
			continue
		case tar.TypeSymlink, tar.TypeLink:
			note(Skipped{Path: p, Kind: SkipLink, Reason: "link"})
			continue
		case tar.TypeXHeader, tar.TypeXGlobalHeader, tar.TypeGNULongName, tar.TypeGNULongLink:
			continue
		default:
			note(Skipped{Path: p, Kind: SkipSpecial, Reason: "not a regular file"})
			continue
		}
		// A tar has no per-entry compressed size: the overall ratio stands in for it (compressed tars only). Whatever an
		// entry holds is bounded by the size its header announced (exact) and the sizes add up in g.total.
		if err := g.declared(p, h.Size, 0); err != nil {
			return err
		}
		if t.comp != compNone && g.total > t.lim.RatioFloor && cr.n > 0 && g.total/cr.n > t.lim.MaxRatio {
			return fmt.Errorf("the archive is compressed %d to 1: %w", g.total/cr.n, ErrUnsafe)
		}
		ent := Entry{Path: p, Size: h.Size, ModTime: h.ModTime}
		if err := file(ent, &exact{r: tr, left: h.Size, name: p}); err != nil {
			return err
		}
	}
}

// ---- single file ------------------------------------------------------------------------------

// fileArchive is a plain file (a download, a file of the import folder) seen as an archive of one entry.
type fileArchive struct {
	path string
	name string
	mod  time.Time // zero: the modification time of the file
	lim  Limits
}

func (a *fileArchive) Close() error { return nil }

func (a *fileArchive) Walk(ctx context.Context, file func(Entry, io.Reader) error, skip func(Skipped)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Open(a.path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	name := SanitizeName(a.name)
	if !fi.Mode().IsRegular() {
		if skip != nil {
			skip(Skipped{Path: name, Kind: SkipSpecial, Reason: "not a regular file"})
		}
		return nil
	}
	g := &guard{lim: a.lim}
	if err := g.entry(); err != nil {
		return err
	}
	if err := g.declared(name, fi.Size(), 0); err != nil {
		return err
	}
	mod := a.mod
	if mod.IsZero() {
		mod = fi.ModTime()
	}
	return file(Entry{Path: name, Size: fi.Size(), ModTime: mod}, &exact{r: f, left: fi.Size(), name: name})
}

// ---- tree -------------------------------------------------------------------------------------

type treeArchive struct {
	root string
	lim  Limits
}

func (t *treeArchive) Close() error { return nil }

func (t *treeArchive) Walk(ctx context.Context, file func(Entry, io.Reader) error, skip func(Skipped)) error {
	g := &guard{lim: t.lim}
	note := func(s Skipped) {
		if skip != nil {
			skip(s)
		}
	}
	// Files are opened through an os.Root: a path swapped for a link during the walk cannot reach outside the tree.
	root, err := os.OpenRoot(t.root)
	if err != nil {
		return fmt.Errorf("open import tree: %w", err)
	}
	defer root.Close()
	return filepath.WalkDir(t.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == t.root {
			return nil
		}
		rel, rerr := filepath.Rel(t.root, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			return nil
		}
		if err := g.entry(); err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			note(Skipped{Path: rel, Kind: SkipLink, Reason: "symbolic link"})
			return nil
		}
		if !d.Type().IsRegular() {
			note(Skipped{Path: rel, Kind: SkipSpecial, Reason: "not a regular file"})
			return nil
		}
		clean, cerr := CleanEntryPath(rel)
		if cerr != nil {
			note(Skipped{Path: rel, Kind: SkipUnsafe, Reason: cerr.Error()})
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if err := g.declared(clean, info.Size(), 0); err != nil {
			return err
		}
		f, err := root.Open(filepath.FromSlash(rel))
		if err != nil {
			note(Skipped{Path: clean, Kind: SkipUnsafe, Reason: err.Error()})
			return nil
		}
		defer f.Close()
		return file(Entry{Path: clean, Size: info.Size(), ModTime: info.ModTime()}, &exact{r: f, left: info.Size(), name: clean})
	})
}
