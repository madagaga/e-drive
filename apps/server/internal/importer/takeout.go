package importer

import (
	"context"
	"errors"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Products of a Takeout that the importer understands.
const (
	productPhotos = "photos"
	productDrive  = "drive"
)

// classified is where an archive entry sits in a Takeout.
type classified struct {
	// Product is productPhotos, productDrive, or the name of another product folder ("Gmail", "My Activity").
	Product string
	// Dir is the folder of the file below the product folder, slash-separated, "" for the product folder itself.
	Dir  string
	Name string
	// Album is the name of the Google Photos album the file belongs to, "" for a year folder or the product root.
	Album string
	// Trashed is true for a file of the Google Photos trash.
	Trashed bool
}

// classify places an entry path of an archive in the Takeout layout: "Takeout/Google Photos/<folder>/<file>",
// "Takeout/Drive/<path>". The leading "Takeout" is optional (an extracted tree may start below it).
func classify(p string) classified {
	parts := strings.Split(p, "/")
	if len(parts) > 1 && strings.EqualFold(parts[0], "Takeout") {
		parts = parts[1:]
	}
	c := classified{Name: parts[len(parts)-1]}
	if len(parts) == 1 { // a file at the top of the Takeout: archive_browser.html and the like
		c.Product = ""
		return c
	}
	switch {
	case isPhotosProduct(parts[0]):
		c.Product = productPhotos
	case strings.EqualFold(parts[0], "Drive") || strings.EqualFold(parts[0], "Google Drive"):
		c.Product = productDrive
	default:
		c.Product = parts[0]
		return c
	}
	rest := parts[1 : len(parts)-1]
	c.Dir = strings.Join(rest, "/")
	if c.Product == productPhotos && len(rest) > 0 {
		switch f := rest[0]; {
		case isTrashFolder(f):
			c.Trashed = true
		case isYearFolder(f):
		default:
			c.Album = f
		}
	}
	return c
}

// classifyPlain places an entry of anything that is not a Takeout: every file is a plain file that keeps its folder.
func classifyPlain(p string) classified {
	c := classified{Product: productDrive, Name: path.Base(p)}
	if d := path.Dir(p); d != "." {
		c.Dir = d
	}
	return c
}

// plainPrefix is the folder a plain (non-Takeout) item lands in: a selected folder keeps its own name, while the
// content of an archive or a single file goes straight into the destination.
func plainPrefix(la LocalArchive) string {
	if la.Tree {
		return path.Base(filepath.ToSlash(filepath.Clean(la.Path)))
	}
	return ""
}

// isJunk recognizes the files a drive or an operating system adds on its own: they are not imported from a plain folder.
func isJunk(p string) bool {
	parts := strings.Split(p, "/")
	switch strings.ToLower(parts[len(parts)-1]) {
	case ".ds_store", "thumbs.db", "desktop.ini":
		return true
	}
	switch top := strings.ToLower(parts[0]); {
	case len(parts) == 1:
		return false
	case top == "$recycle.bin", top == "system volume information", top == "lost+found", top == ".spotlight-v100",
		top == ".fseventsd", top == ".trashes", top == ".trash", strings.HasPrefix(top, ".trash-"):
		return true
	}
	return false
}

// looksTakeout says what a path tells about its source being a Google Takeout. strong: it sits in a product folder
// of a Takeout ("Takeout/<anything>/…", "Google Photos/…", "Google Drive/…"). index: it is the index page of a Takeout.
func looksTakeout(p string) (strong, index bool) {
	parts := strings.Split(p, "/")
	prefixed := len(parts) > 1 && strings.EqualFold(parts[0], "Takeout")
	if prefixed {
		parts = parts[1:]
	}
	if len(parts) == 1 {
		return false, strings.EqualFold(parts[0], "archive_browser.html")
	}
	if prefixed {
		return true, false
	}
	return isPhotosProduct(parts[0]) || strings.EqualFold(parts[0], "Google Drive"), false
}

// detectEntries is how many files are looked at to tell a Takeout: every part of a Takeout holds product folders from
// its very first entries.
const detectEntries = 500

var errDetectDone = errors.New("detection done")

// detectTakeout reports whether an archive or a folder is (a part of) a Google Takeout. Only the names of the first
// entries are read; a plain folder is never mistaken for one unless it is laid out like one.
func detectTakeout(ctx context.Context, ar Archive) bool {
	found, n := false, 0
	_ = ar.Walk(ctx, func(e Entry, _ io.Reader) error {
		if strong, index := looksTakeout(e.Path); strong || index {
			found = true
			return errDetectDone
		}
		if n++; n >= detectEntries {
			return errDetectDone
		}
		return nil
	}, nil)
	return found
}

// isPhotosProduct recognizes the Google Photos folder, which Takeout names after the language of the account
// ("Google Photos", "Google Fotos", "Google Foto", ...).
func isPhotosProduct(name string) bool {
	l := strings.ToLower(name)
	if !strings.HasPrefix(l, "google ") {
		return false
	}
	for _, w := range []string{"photo", "foto", "фото", "フォト", "照片", "相簿", "사진", "φωτογραφ", "zdjęcia", "fotky"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

var yearFolderRe = regexp.MustCompile(`(?i)^(photos from|photos de|fotos de|fotos aus|fotos desde|foto's uit|foto's van|foto del|foto dal|foto da|zdjęcia z|fotky z|bilder fra|bilder från|фото за|φωτογραφίες από)\s+\d{4}$`)

// isYearFolder recognizes the folders "Photos from 2021" that Google Photos makes for the photos that are in no
// album. Folders of other languages that are not listed are taken for albums, which is harmless.
func isYearFolder(name string) bool { return yearFolderRe.MatchString(strings.TrimSpace(name)) }

// isTrashFolder recognizes the Google Photos trash, whose files are not imported.
func isTrashFolder(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "trash", "bin", "corbeille", "papierkorb", "papelera", "cestino", "lixeira", "prullenbak", "kosz", "корзина", "ゴミ箱":
		return true
	}
	return false
}

// ---- names ------------------------------------------------------------------------------------

const maxNameBytes = 255

// SanitizeName makes a file or folder name that a space accepts: separators and control characters become "_",
// leading and trailing blanks go, an over-long name is cut before its extension, and a reserved or empty name
// gets a prefix.
func SanitizeName(name string) string {
	name = strings.ToValidUTF8(name, "_")
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "_" + name
	}
	if len(name) > maxNameBytes {
		ext := path.Ext(name)
		if len(ext) > 32 {
			ext = ""
		}
		base := name[:len(name)-len(ext)]
		for len(base)+len(ext) > maxNameBytes {
			_, n := utf8.DecodeLastRuneInString(base)
			base = base[:len(base)-n]
		}
		name = base + ext
	}
	if name == ".vault" || strings.HasPrefix(name, ".edrive-tmp-") { // the names a space reserves
		name = "_" + name
	}
	return name
}

// sanitizePath sanitizes every element of a slash-separated relative path.
func sanitizePath(p string) string {
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	out := parts[:0]
	for _, el := range parts {
		if el == "" || el == "." {
			continue
		}
		out = append(out, SanitizeName(el))
	}
	return strings.Join(out, "/")
}

// ---- layout -----------------------------------------------------------------------------------

// Photo layouts.
const (
	LayoutAlbums = "albums" // keep the folders of the Takeout ("Photos from 2020", the albums)
	LayoutDate   = "date"   // YYYY/MM by capture date
)

// destination returns the folder (relative to the root of the space) and the file name where an entry goes. taken
// is the capture time, used by the date layout.
func (r Rules) destination(c classified, taken time.Time) (folder, name string) {
	name = SanitizeName(c.Name)
	switch c.Product {
	case productPhotos:
		if r.PhotosLayout == LayoutDate {
			t := taken.UTC()
			return joinPath(sanitizePath(r.PhotosFolder), t.Format("2006"), t.Format("01")), name
		}
		return joinPath(sanitizePath(r.PhotosFolder), sanitizePath(c.Dir)), name
	default:
		return joinPath(sanitizePath(r.DriveFolder), sanitizePath(c.Dir)), name
	}
}

func joinPath(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "/")
}
