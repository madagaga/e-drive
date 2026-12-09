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
)

// Folder roots a Takeout can be read from.
const (
	RootImport = "import" // the import folder (EDRIVE_IMPORT_DIR), the only one archives may be deleted from
	RootData   = "data"   // the data folder (the mounts that hold the spaces)
)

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

// Listing is what a folder offers to import.
type Listing struct {
	Root string
	Path string
	// Groups are the archives, one group per Takeout.
	Groups []Group
	// Folders are the sub-folders: an extracted Takeout, or a folder that holds archives.
	Folders []string
}

var partRe = regexp.MustCompile(`(?i)^(.+)-(\d{3})\.(zip|tgz|tar\.gz)$`)
var archiveRe = regexp.MustCompile(`(?i)\.(zip|tgz|tar\.gz)$`)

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

// listFolder lists the archives and the sub-folders of rel below root.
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
	l := Listing{Root: rootName, Path: cleanRel}
	var parts []Part
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.Type()&os.ModeSymlink != 0 {
			continue // links are never followed
		}
		if e.IsDir() {
			l.Folders = append(l.Folders, e.Name())
			continue
		}
		if !e.Type().IsRegular() || !IsArchiveName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		parts = append(parts, Part{
			Name: e.Name(), Path: strings.TrimPrefix(cleanRel+"/"+e.Name(), "/"), Size: info.Size(), ModTime: info.ModTime(),
		})
	}
	sort.Strings(l.Folders)
	l.Groups = GroupArchives(parts)
	return l, nil
}
