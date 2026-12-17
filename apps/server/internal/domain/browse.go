package domain

import (
	"context"
	"sort"
)

// audioExtensions and archiveExtensions complete the file classes of the "kind" filters (documents, images and videos
// come from the text and media tables).
var (
	audioExtensions   = []string{".aac", ".flac", ".m4a", ".mp3", ".oga", ".ogg", ".opus", ".wav", ".wma"}
	archiveExtensions = []string{".7z", ".bz2", ".gz", ".rar", ".tar", ".tgz", ".xz", ".zip", ".zst"}
)

// AudioExtensions returns the extensions (with the dot, lowercase, sorted) of the "audio" kind.
func AudioExtensions() []string { return append([]string(nil), audioExtensions...) }

// ArchiveExtensions returns the extensions (with the dot, lowercase, sorted) of the "archives" kind.
func ArchiveExtensions() []string { return append([]string(nil), archiveExtensions...) }

// FileClasses are the classes a file name falls into, in the order clients show them. Every file is in exactly one.
var FileClasses = []string{KindFilterImages, KindFilterVideos, KindFilterDocuments, KindFilterAudio, KindFilterArchives, KindFilterOther}

var classByExt = func() map[string]string {
	m := map[string]string{}
	for _, e := range audioExtensions {
		m[e] = KindFilterAudio
	}
	for _, e := range archiveExtensions {
		m[e] = KindFilterArchives
	}
	for _, e := range DocumentExtensions() {
		m[e] = KindFilterDocuments
	}
	for e, t := range mediaTypes {
		if t.kind == MediaImage {
			m[e] = KindFilterImages
		} else {
			m[e] = KindFilterVideos
		}
	}
	return m
}()

// FileKindOf classifies a file name by its extension (case-insensitive): one of the FileClasses. It is the Go twin of
// the SQL conditions of the kind filter of the search and of the statistics.
func FileKindOf(name string) string { return FileKindOfExt(extOf(name)) }

// FileKindOfExt is FileKindOf for a lowercase extension with its dot ("" or "." for none).
func FileKindOfExt(ext string) string {
	if c, ok := classByExt[ext]; ok {
		return c
	}
	return KindFilterOther
}

// FileClassExtensions returns the extensions of a class (images, videos, documents, audio, archives), sorted; nil for
// "other" (everything else).
func FileClassExtensions(class string) []string {
	var out []string
	for e, c := range classByExt {
		if c == class {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}

// KindStat is the number and the total size of the visible files of one class.
type KindStat struct {
	Kind  string
	Count int64
	Bytes int64
}

// BrowsePos is the position after which ListBrowse continues.
type BrowsePos struct {
	// Mtime is the modification time of the last entry already returned, unix nanoseconds.
	Mtime int64
	// ID is the node id of that entry; entries with the same time and a smaller id come after it.
	ID int64
	// Inclusive keeps the entries with the same time whatever their id (the cursor is in another space, which sorts
	// before this one among equal times).
	Inclusive bool
}

// BrowseFilter narrows the files of ListBrowse.
type BrowseFilter struct {
	// Kind is "" (any file), "media" or one of the file classes (KindFilter*).
	Kind string
	// Folder, when not nil, restricts the files to that folder of the space (logical path, "" for the root).
	Folder *string
	// Recursive also takes the files of the subfolders of Folder.
	Recursive bool
	// ExcludeDecided leaves out the files of the inbox that the user already accepted or dismissed.
	ExcludeDecided bool
}

// BrowseEntry is a visible file with what a listing needs: its path, its favourite mark and (images and videos) its
// media row.
type BrowseEntry struct {
	Node     Node
	Path     string // logical path of the file, without leading slash
	Favorite bool
	Media    *MediaInfo
}

// BrowseStore lists the visible files of one space by modification time, and counts them per class. Visible means
// not tombstoned, not hidden by the user (the node or a folder above it), not below a tombstoned folder and not
// named with a leading dot (nor below such a folder).
type BrowseStore interface {
	// KindStats counts the visible files per class (the classes without a file are absent). One pass over the files
	// of the space: callers cache it.
	KindStats(ctx context.Context) ([]KindStat, error)
	// ListBrowse returns up to limit visible files after pos (the first ones when nil), newest modification first,
	// then highest node id first. ErrNotFound when the filter names a folder that does not exist; ErrInvalid for an
	// unknown kind.
	ListBrowse(ctx context.Context, pos *BrowsePos, limit int, f BrowseFilter) ([]BrowseEntry, error)
}

// IsFileClass reports whether k is one of the file classes.
func IsFileClass(k string) bool {
	for _, c := range FileClasses {
		if c == k {
			return true
		}
	}
	return false
}

// ValidBrowseKind reports whether k is accepted by ListBrowse ("" = any file).
func ValidBrowseKind(k string) bool {
	return k == "" || k == KindFilterMedia || IsFileClass(k)
}
