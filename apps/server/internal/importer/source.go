package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"e-drive/internal/domain"
)

// LocalArchive is an archive, a folder or a plain file that an ArchiveSource made available on the disk of the server.
type LocalArchive struct {
	// Name identifies the item in the job: it is the key of the progress that makes a job resumable, so a source
	// must give the same name to the same item every time.
	Name string
	Path string
	// Tree is true for a folder.
	Tree bool
	// File is set when Path is a plain file, not an archive: the name it is imported under.
	File string
	// ModTime is the modification time of a plain file when the source knows a better one than the file's own.
	ModTime time.Time
	// Deletable is true when the archive may be deleted after a successful import (an archive of the import folder).
	Deletable bool
}

// ArchiveSource is the extension point for the ways of getting the items of an import. The import folder (mode B)
// and the public address (mode C) are implemented here; Google Drive over OAuth (mode A) would be a third one,
// registered under domain.ImportModeDrive, that downloads the archives of the Takeout folder of the Drive.
type ArchiveSource interface {
	// Acquire makes the archives of spec available as local files. progress, when not nil, is told what is being
	// fetched and how far.
	Acquire(ctx context.Context, spec SourceSpec, progress func(item string, done, total int64)) ([]LocalArchive, error)
	// Release is called when the job succeeded: the source may free what it holds (downloads).
	Release(archives []LocalArchive)
}

// folderSource reads archives, folders and files from the import folder.
type folderSource struct {
	roots func(root string) (string, error)
}

func (f folderSource) Acquire(_ context.Context, spec SourceSpec, _ func(string, int64, int64)) ([]LocalArchive, error) {
	dir, err := f.roots(spec.Root)
	if err != nil {
		return nil, err
	}
	var out []LocalArchive
	for _, p := range spec.Paths {
		full, err := resolveUnder(dir, p)
		if err != nil {
			return nil, err
		}
		fi, err := os.Stat(full)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", p, domain.ErrNotFound)
		}
		la := LocalArchive{Name: filepath.ToSlash(filepath.Clean(p)), Path: full, Tree: fi.IsDir()}
		if !fi.IsDir() {
			if IsArchiveName(fi.Name()) {
				la.Deletable = true
			} else {
				la.File, la.ModTime = fi.Name(), fi.ModTime()
			}
		}
		out = append(out, la)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (folderSource) Release([]LocalArchive) {}

// urlSource downloads archives from public addresses.
type urlSource struct {
	dl *Downloader
}

// downloadKeep is how long an unused download stays in the cache.
const downloadKeep = 14 * 24 * time.Hour

func (u urlSource) Acquire(ctx context.Context, spec SourceSpec, progress func(string, int64, int64)) ([]LocalArchive, error) {
	u.prune()
	var out []LocalArchive
	seen := map[string]int{}
	for i, raw := range spec.URLs {
		d, err := u.dl.Fetch(ctx, raw, func(done, total int64) {
			if progress != nil {
				progress(fmt.Sprintf("address %d of %d", i+1, len(spec.URLs)), done, total)
			}
		})
		if err != nil {
			return nil, fmt.Errorf("address %d: %w", i+1, err)
		}
		name := d.Name
		if n := seen[name]; n > 0 {
			name = fmt.Sprintf("%d-%s", n+1, name)
		}
		seen[d.Name]++
		la := LocalArchive{Name: name, Path: d.Path}
		if !isArchiveDownload(d) {
			la.File, la.ModTime = d.Name, d.ModTime
		}
		out = append(out, la)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Release removes the downloads: the job has read them.
func (u urlSource) Release(archives []LocalArchive) {
	for _, a := range archives {
		_ = os.RemoveAll(filepath.Dir(a.Path))
	}
}

// prune removes the downloads nobody asked for in a while (an abandoned simulation, a cancelled job).
func (u urlSource) prune() {
	entries, err := os.ReadDir(u.dl.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > downloadKeep {
			_ = os.RemoveAll(filepath.Join(u.dl.dir, e.Name()))
		}
	}
}
