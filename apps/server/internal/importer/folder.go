package importer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/sysinfo"
)

// RootImport is the only folder an import reads from the server: the import folder (EDRIVE_IMPORT_DIR), where the host
// mounts its drives. Importing is always from outside e-drive: the data folder is not a source.
const RootImport = "import"

// Group is the archives of a folder that belong together: the parts of one Takeout ("takeout-…-001.zip",
// "takeout-…-002.zip"), or a single archive.
type Group struct {
	// Name is what the parts share ("takeout-20240101T000000Z"), or the name of a single archive.
	Name  string
	Parts []Part
	Size  int64
	// Missing lists the numbers of the parts that are absent from the sequence (a part that was not downloaded).
	Missing []int
}

// Part is one archive file.
type Part struct {
	Name    string // file name
	Path    string // path relative to the root
	Size    int64
	ModTime time.Time
	// Number is the part number, 0 for a single archive.
	Number int
}

// Folder is a sub-folder of a listing.
type Folder struct {
	Name string
	// Mount is true for a first-level folder of the import folder that is a drive of its own (another device).
	Mount bool
	// TotalBytes and FreeBytes are the size of the drive of a mount, -1 when unknown or not a mount.
	TotalBytes int64
	FreeBytes  int64
}

// File is a regular file of a listing that is not an archive: it is imported as it is.
type File struct {
	Name    string
	Path    string // relative to the root
	Size    int64
	ModTime time.Time
}

// Listing is what a folder offers to import.
type Listing struct {
	Root string
	Path string
	// Groups are the archives, one group per Takeout.
	Groups []Group
	// Folders are the sub-folders: drives, folders to import as they are, extracted Takeouts.
	Folders []Folder
	// Files are the other regular files.
	Files []File
}

var partRe = regexp.MustCompile(`(?i)^(.+)-(\d{3})\.(zip|tar|tgz|tar\.gz|tbz2|tar\.bz2)$`)
var archiveRe = regexp.MustCompile(`(?i)\.(zip|tar|tgz|tar\.gz|tbz2|tar\.bz2)$`)

// IsArchiveName reports whether a file name looks like a Takeout archive.
func IsArchiveName(name string) bool { return archiveRe.MatchString(name) }

// GroupArchives groups archive files by their common prefix: "takeout-X-001.zip" and "takeout-X-002.zip" are two
// parts of "takeout-X". Files that do not look like a part form a group of their own. Groups are sorted by name,
// parts by number.
func GroupArchives(parts []Part) []Group {
	byName := map[string]*Group{}
	var order []string
	for _, p := range parts {
		key := p.Name
		if m := partRe.FindStringSubmatch(p.Name); m != nil {
			p.Number, _ = strconv.Atoi(m[2])
			key = m[1]
		}
		g := byName[key]
		if g == nil {
			g = &Group{Name: key}
			byName[key] = g
			order = append(order, key)
		}
		g.Parts = append(g.Parts, p)
		g.Size += p.Size
	}
	sort.Strings(order)
	out := make([]Group, 0, len(order))
	for _, k := range order {
		g := byName[k]
		sort.Slice(g.Parts, func(i, j int) bool {
			if g.Parts[i].Number != g.Parts[j].Number {
				return g.Parts[i].Number < g.Parts[j].Number
			}
			return g.Parts[i].Name < g.Parts[j].Name
		})
		// Takeout numbers its parts from 001 without gaps.
		if len(g.Parts) > 0 && g.Parts[0].Number > 0 {
			seen := map[int]bool{}
			max := 0
			for _, p := range g.Parts {
				seen[p.Number] = true
				if p.Number > max {
					max = p.Number
				}
			}
			for n := 1; n <= max; n++ {
				if !seen[n] {
					g.Missing = append(g.Missing, n)
				}
			}
		}
		out = append(out, *g)
	}
	return out
}

// resolveUnder resolves rel below root and checks that the result, links followed, stays inside root.
func resolveUnder(root, rel string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("this folder is not configured: %w", domain.ErrNotFound)
	}
	rel = filepath.ToSlash(rel)
	if strings.ContainsRune(rel, 0) || strings.Contains(rel, `\`) {
		return "", fmt.Errorf("invalid path: %w", domain.ErrInvalid)
	}
	for _, el := range strings.Split(rel, "/") {
		if el == ".." {
			return "", fmt.Errorf("invalid path: %w", domain.ErrInvalid)
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("the folder %q is not available: %w", root, domain.ErrNotFound)
	}
	rel = strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+rel)), "/")
	full, err := filepath.EvalSymlinks(filepath.Join(realRoot, filepath.FromSlash(rel)))
	if err != nil {
		return "", fmt.Errorf("%q does not exist: %w", rel, domain.ErrNotFound)
	}
	r, err := filepath.Rel(realRoot, full)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", fmt.Errorf("%q is outside the folder: %w", rel, domain.ErrInvalid)
	}
	return full, nil
}

// listFolder lists the archives, files and sub-folders of rel below root. The sub-folders of the root itself that are
// mount points are flagged: they are the drives the host mounted.
func listFolder(root, rootName, rel string) (Listing, error) {
	full, err := resolveUnder(root, rel)
	if err != nil {
		return Listing{}, err
	}
	entries, err := os.ReadDir(full)
	if err != nil {
		return Listing{}, fmt.Errorf("read the folder: %w", err)
	}
	cleanRel := strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+filepath.ToSlash(rel))), "/")
	l := Listing{Root: rootName, Path: cleanRel, Folders: []Folder{}, Files: []File{}}
	rootDev, rootDevOK := deviceOf(full)
	var parts []Part
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.Type()&os.ModeSymlink != 0 {
			continue // links are never followed
		}
		if e.IsDir() {
			f := Folder{Name: e.Name(), TotalBytes: -1, FreeBytes: -1}
			if cleanRel == "" && rootDevOK {
				sub := filepath.Join(full, e.Name())
				if dev, ok := deviceOf(sub); ok && dev != rootDev {
					f.Mount = true
					if d, err := sysinfo.DiskUsage(sub); err == nil {
						f.TotalBytes, f.FreeBytes = int64(d.Total), int64(d.Free)
					}
				}
			}
			l.Folders = append(l.Folders, f)
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		p := strings.TrimPrefix(cleanRel+"/"+e.Name(), "/")
		if IsArchiveName(e.Name()) {
			parts = append(parts, Part{Name: e.Name(), Path: p, Size: info.Size(), ModTime: info.ModTime()})
		} else {
			l.Files = append(l.Files, File{Name: e.Name(), Path: p, Size: info.Size(), ModTime: info.ModTime()})
		}
	}
	sort.Slice(l.Folders, func(i, j int) bool { return l.Folders[i].Name < l.Folders[j].Name })
	sort.Slice(l.Files, func(i, j int) bool { return l.Files[i].Name < l.Files[j].Name })
	l.Groups = GroupArchives(parts)
	return l, nil
}

// dirWritable reports whether files can be created in dir (a read-only mount, a read-only volume: they cannot).
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".edrive-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}
