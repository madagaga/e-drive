package importer

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"e-drive/internal/domain"
)

// ExtractStats is what ExtractZip wrote.
type ExtractStats struct {
	Files int
	Bytes int64
}

// extractedFile is a file of the archive, checked and ready to be written.
type extractedFile struct {
	zf   *zip.File
	path string
}

// ExtractZip extracts the zip archive at src into the folder dest (created when missing), entry by entry and as a
// stream: nothing but the central directory of the archive is held in memory.
//
// The archive is refused as a whole, before anything is written, when it holds a path that is absolute or leaves
// the archive (zip slip), a link or a device, too many entries, an entry or a total that is too large, or an entry
// compressed more than lim.MaxRatio to 1 (zip bomb). The free space of dest must cover the uncompressed size plus
// reserve (free reports the free bytes of a folder; nil skips the check). What each entry really yields is also
// bounded by the size it announced. Files are created through an os.Root, so nothing can be written outside dest.
// On error dest is left as it is: the caller removes it.
func ExtractZip(ctx context.Context, src, dest string, lim Limits, free func(dir string) (int64, error), reserve int64) (ExtractStats, error) {
	f, err := os.Open(src)
	if err != nil {
		return ExtractStats{}, fmt.Errorf("open archive: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return ExtractStats{}, fmt.Errorf("stat archive: %w", err)
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return ExtractStats{}, fmt.Errorf("read zip: %w", errors.Join(err, domain.ErrInvalid))
	}

	// Pass 1: the central directory. Nothing is written until the whole archive is acceptable.
	g := &guard{lim: lim}
	var files []extractedFile
	var dirs []string
	for _, zf := range zr.File {
		if err := ctx.Err(); err != nil {
			return ExtractStats{}, err
		}
		if err := g.entry(); err != nil {
			return ExtractStats{}, err
		}
		p, err := CleanEntryPath(zf.Name)
		if err != nil {
			return ExtractStats{}, err
		}
		mode := zf.Mode()
		switch {
		case zf.FileInfo().IsDir() || strings.HasSuffix(zf.Name, "/"):
			dirs = append(dirs, p)
			continue
		case mode&fs.ModeSymlink != 0:
			return ExtractStats{}, fmt.Errorf("%q is a symbolic link: %w", p, ErrUnsafe)
		case !mode.IsRegular():
			return ExtractStats{}, fmt.Errorf("%q is not a regular file: %w", p, ErrUnsafe)
		}
		if err := g.declared(p, int64(zf.UncompressedSize64), int64(zf.CompressedSize64)); err != nil {
			return ExtractStats{}, err
		}
		files = append(files, extractedFile{zf: zf, path: p})
	}

	if err := os.MkdirAll(dest, 0o700); err != nil {
		return ExtractStats{}, fmt.Errorf("create extraction folder: %w", err)
	}
	if free != nil {
		avail, err := free(dest)
		if err == nil && avail >= 0 && g.total+reserve > avail {
			return ExtractStats{}, withCode(
				fmt.Errorf("not enough room to extract the archive: %d bytes are needed and %d are free: %w", g.total+reserve, avail, domain.ErrConflict),
				CodeExtractNoRoom, map[string]any{"needed": g.total + reserve, "free": avail})
		}
	}

	// Pass 2: the files, through a root that cannot be escaped.
	root, err := os.OpenRoot(dest)
	if err != nil {
		return ExtractStats{}, fmt.Errorf("open extraction folder: %w", err)
	}
	defer root.Close()
	for _, d := range dirs {
		if err := root.MkdirAll(filepath.FromSlash(d), 0o700); err != nil {
			return ExtractStats{}, fmt.Errorf("create folder %q: %w", d, err)
		}
	}
	var st ExtractStats
	for _, ef := range files {
		if err := ctx.Err(); err != nil {
			return st, err
		}
		n, err := extractOne(ctx, root, ef)
		if err != nil {
			return st, err
		}
		st.Files++
		st.Bytes += n
	}
	return st, nil
}

// extractOne writes one entry. It refuses an entry that yields more than it announced and a name already taken.
func extractOne(ctx context.Context, root *os.Root, ef extractedFile) (int64, error) {
	rel := filepath.FromSlash(ef.path)
	if dir := path.Dir(ef.path); dir != "." {
		if err := root.MkdirAll(filepath.FromSlash(dir), 0o700); err != nil {
			return 0, fmt.Errorf("create folder %q: %w", dir, err)
		}
	}
	rc, err := ef.zf.Open()
	if err != nil {
		return 0, fmt.Errorf("open entry %q: %w", ef.path, errors.Join(err, domain.ErrInvalid))
	}
	defer rc.Close()
	out, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fmt.Errorf("create %q: %w", ef.path, err)
	}
	size := int64(ef.zf.UncompressedSize64)
	n, err := copyCtx(ctx, out, &exact{r: rc, left: size, name: ef.path})
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, fmt.Errorf("extract %q: %w", ef.path, err)
	}
	return n, nil
}
