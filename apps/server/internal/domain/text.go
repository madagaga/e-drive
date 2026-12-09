package domain

import (
	"context"
	"sort"
	"strings"
	"time"
)

// Sources of the extracted text of a file.
const (
	TextPDF    = "pdf"    // pdftotext
	TextOffice = "office" // docx, xlsx, pptx, odt, ods, odp (ZIP/XML, read in Go)
	TextPlain  = "plain"  // text, markdown, csv, html...
)

// Statuses of a node_text row.
const (
	TextPending     = "pending"
	TextDone        = "done"
	TextFailed      = "failed"
	TextUnsupported = "unsupported" // no tool, or a file beyond the limits (may be retried when a tool appears)
	TextEmpty       = "empty"       // extracted fine, nothing to index
)

// TextErrToolPrefix starts the error text of a row left unsupported for want of an external tool.
const TextErrToolPrefix = "tool:"

// MaxTextBytes bounds the text kept for one file (1 MiB).
const MaxTextBytes = 1 << 20

var textSources = map[string]string{
	".pdf":  TextPDF,
	".docx": TextOffice, ".xlsx": TextOffice, ".pptx": TextOffice,
	".docm": TextOffice, ".xlsm": TextOffice, ".pptm": TextOffice,
	".odt": TextOffice, ".ods": TextOffice, ".odp": TextOffice,
	".txt": TextPlain, ".md": TextPlain, ".markdown": TextPlain, ".csv": TextPlain, ".tsv": TextPlain,
	".log": TextPlain, ".json": TextPlain, ".xml": TextPlain, ".html": TextPlain, ".htm": TextPlain,
	".yaml": TextPlain, ".yml": TextPlain, ".ini": TextPlain, ".toml": TextPlain, ".srt": TextPlain,
	".tex": TextPlain, ".rst": TextPlain, ".nfo": TextPlain,
}

// documentOnly lists document extensions whose text is not extracted (legacy binary formats).
var documentOnly = []string{".doc", ".xls", ".ppt", ".rtf", ".epub"}

func extOf(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return ""
	}
	return strings.ToLower(name[i:])
}

// TextSourceOf returns how the text of a file is extracted, judged by its extension.
func TextSourceOf(name string) (source string, ok bool) {
	source, ok = textSources[extOf(name)]
	return
}

// IsPlainTextExt reports whether the extension (with the dot, lowercase) is a plain-text format.
func IsPlainTextExt(ext string) bool { return textSources[ext] == TextPlain }

// TextExtensions returns the extensions (with the dot, lowercase, sorted) whose text is extracted.
func TextExtensions() []string {
	out := make([]string, 0, len(textSources))
	for e := range textSources {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// DocumentExtensions returns the extensions of the "documents" kind: the files whose text is
// extracted and the legacy formats that are not.
func DocumentExtensions() []string {
	out := append(TextExtensions(), documentOnly...)
	sort.Strings(out)
	return out
}

// MediaExtensionsOf returns the extensions of the images or of the videos (kind is MediaImage or MediaVideo).
func MediaExtensionsOf(kind string) []string {
	var out []string
	for e, t := range mediaTypes {
		if t.kind == kind {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}

// TextInfo is the extraction state of one file of a space. Rows are keyed by node uuid, so they
// follow the file through renames and moves; FileSize and FileMtime guard against a changed file.
type TextInfo struct {
	NodeUUID  string
	Source    string
	Status    string
	Error     string
	Chars     int
	FileSize  int64
	FileMtime time.Time
	// Text is the extracted text (only set when the row is stored, never read back in bulk).
	Text      string
	UpdatedAt time.Time
}

// TextStore persists the extracted text of the files of one space (per-space database), with a
// full-text index on it.
type TextStore interface {
	// SyncText drops the rows of files that are gone (or no longer have a text extension) and makes
	// pending the rows of new and changed files. It returns the number of files made pending.
	SyncText(ctx context.Context, now time.Time) (int, error)
	// ListPendingText returns up to limit rows to extract (visible files only).
	ListPendingText(ctx context.Context, limit int) ([]TextInfo, error)
	// UpdateText stores the result of an extraction; false when the file changed meanwhile (the row
	// is then left as it is for the next sync).
	UpdateText(ctx context.Context, t TextInfo) (bool, error)
	// GetText returns the row of a file (without its text). ErrNotFound if there is none.
	GetText(ctx context.Context, nodeUUID string) (TextInfo, error)
	// RetryUnsupportedText makes pending again the PDF rows that were unsupported for want of a tool.
	RetryUnsupportedText(ctx context.Context, source string) (int, error)
}
