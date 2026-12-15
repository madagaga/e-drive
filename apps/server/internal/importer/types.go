package importer

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// SourceSpec says where the archives of a job come from. It is stored with the job as JSON.
type SourceSpec struct {
	// Kind is domain.ImportModeFolder or domain.ImportModeURL (domain.ImportModeDrive is not available yet).
	Kind string `json:"kind"`
	// Root and Paths (folder mode): the archives or extracted trees to read, relative to RootImport or RootData.
	Root  string   `json:"root,omitempty"`
	Paths []string `json:"paths,omitempty"`
	// URLs (url mode): public addresses of archives.
	URLs []string `json:"urls,omitempty"`
	// Uploads (upload mode): ids of zip archives uploaded with Service.SaveUpload.
	Uploads []string `json:"uploads,omitempty"`
}

// maxSources bounds the archives of one job.
const maxSources = 200

// Rules are the choices of one import.
type Rules struct {
	// PhotosSpace and PhotosFolder are where Google Photos goes; no space means Google Photos is not imported.
	PhotosSpace  string `json:"photos_space"`
	PhotosFolder string `json:"photos_folder"`
	// DriveSpace and DriveFolder are where Google Drive goes; no space means Google Drive is not imported.
	DriveSpace  string `json:"drive_space"`
	DriveFolder string `json:"drive_folder"`
	// PhotosLayout is LayoutAlbums (keep the folders of the Takeout, the default) or LayoutDate (YYYY/MM).
	PhotosLayout string `json:"photos_layout"`
	// Albums recreates the albums of Google Photos as virtual albums.
	Albums bool `json:"albums"`
	// DeleteArchives deletes the archives of the import folder once everything was imported without an error.
	DeleteArchives bool `json:"delete_archives"`
}

func cleanFolder(p string) (string, error) {
	if strings.ContainsRune(p, 0) || strings.Contains(p, `\`) {
		return "", fmt.Errorf("invalid folder %q: %w", p, domain.ErrInvalid)
	}
	for _, el := range strings.Split(p, "/") {
		if el == ".." {
			return "", fmt.Errorf("invalid folder %q: %w", p, domain.ErrInvalid)
		}
	}
	return strings.TrimPrefix(path.Clean("/"+p), "/"), nil
}

// normalize validates the rules and fills in the defaults.
func (r *Rules) normalize() error {
	var err error
	if r.PhotosFolder, err = cleanFolder(strings.TrimSpace(r.PhotosFolder)); err != nil {
		return err
	}
	if r.DriveFolder, err = cleanFolder(strings.TrimSpace(r.DriveFolder)); err != nil {
		return err
	}
	if r.PhotosSpace == "" && r.DriveSpace == "" {
		return fmt.Errorf("choose a destination for Google Photos or for Google Drive: %w", domain.ErrInvalid)
	}
	switch r.PhotosLayout {
	case "":
		r.PhotosLayout = LayoutAlbums
	case LayoutAlbums, LayoutDate:
	default:
		return fmt.Errorf("photos_layout must be %q or %q: %w", LayoutAlbums, LayoutDate, domain.ErrInvalid)
	}
	if r.PhotosSpace == "" {
		r.Albums = false
	}
	return nil
}

// Request asks for an import.
type Request struct {
	Source SourceSpec `json:"source"`
	Rules  Rules      `json:"rules"`
	// DryRun makes the job a simulation: everything is read, nothing is written.
	DryRun bool `json:"dry_run"`
}

// Report is the outcome of a job: what it imported (or would import, for a simulation), skipped and failed on.
type Report struct {
	JobID           string    `json:"job_id"`
	Mode            string    `json:"mode"`
	DryRun          bool      `json:"dry_run"`
	Status          string    `json:"status"`
	StartedAt       time.Time `json:"started_at"`
	FinishedAt      time.Time `json:"finished_at"`
	DurationSeconds int64     `json:"duration_seconds"`
	// Archives are the archives and folders that were read.
	Archives []string `json:"archives"`

	Imported       int   `json:"imported"`
	ImportedBytes  int64 `json:"imported_bytes"`
	Duplicates     int   `json:"duplicates"`
	DuplicateBytes int64 `json:"duplicate_bytes"`
	// Unsupported counts the entries that are not imported, by reason ("Gmail is not imported").
	Unsupported     int            `json:"unsupported"`
	UnsupportedBy   map[string]int `json:"unsupported_by"`
	Errors          int            `json:"errors"`
	ErrorList       []ReportError  `json:"error_list"`
	ErrorsTruncated bool           `json:"errors_truncated"`
	MetadataFiles   int            `json:"metadata_files"`
	Albums          []AlbumReport  `json:"albums"`
	AlbumsCreated   int            `json:"albums_created"`
	Destinations    []Destination  `json:"destinations"`
	ArchivesDeleted []string       `json:"archives_deleted"`
	Warnings        []string       `json:"warnings"`
	// WarningCodes is parallel to Warnings: the stable code and parameters of each note, for translation.
	WarningCodes []Coded `json:"warning_codes"`
	// UnsupportedCodes gives the code and parameters of the reasons that are keys of UnsupportedBy (when known).
	UnsupportedCodes map[string]Coded `json:"unsupported_codes"`
	Resumed          bool             `json:"resumed"`
	// Tree previews the folders a simulation would create (empty for a real import), see TreeNode.
	Tree          []TreeNode `json:"tree"`
	TreeTruncated bool       `json:"tree_truncated"`
	// Failure is the translatable form of the error of a failed job (see failureOf), null when there is none or when the
	// error is the free text of an underlying one.
	Failure *Coded `json:"failure"`
}

// TreeNode aggregates what a simulation would write into one folder of a destination space. Only the first
// maxTreeDepth levels below the destination folder are kept: the files below are counted in their ancestor of that level.
type TreeNode struct {
	// Space is the id of the destination space and SpaceName its name.
	Space     string `json:"space"`
	SpaceName string `json:"space_name"`
	// Path is relative to the root of the space and uses the final names ("" is the root of the space).
	Path string `json:"path"`
	// Files and Bytes are the new files (and their size) that go into the folder and its deeper folders cut off.
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
	// Duplicates are the files not imported because the space already has them.
	Duplicates int `json:"duplicates"`
}

const (
	// maxTreeDepth is how many levels below the destination folder the preview keeps.
	maxTreeDepth = 3
	// maxTreeNodes bounds the memory and the size of the preview.
	maxTreeNodes = 500
)

// ReportError is one entry that failed.
type ReportError struct {
	Archive string `json:"archive"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	// ReasonCode and ReasonParams are the translatable form of Reason when the importer wrote it itself ("archive.notRead",
	// "archive.stopped": param error); both are empty for the free text of an underlying error.
	ReasonCode   string         `json:"reason_code,omitempty"`
	ReasonParams map[string]any `json:"reason_params,omitempty"`
}

// AlbumReport counts the files of one album of Google Photos.
type AlbumReport struct {
	Name       string `json:"name"`
	Imported   int    `json:"imported"`
	Duplicates int    `json:"duplicates"`
}

// Destination is where files go, with what they need and the room there is.
type Destination struct {
	Space         string `json:"space"`
	SpaceName     string `json:"space_name"`
	Folder        string `json:"folder"`
	RequiredBytes int64  `json:"required_bytes"`
	// FreeBytes is the free space of the disk, -1 when unknown.
	FreeBytes int64 `json:"free_bytes"`
}

// Progress is what a running job reports.
type Progress struct {
	JobID     string
	DryRun    bool
	Phase     string
	Archive   string
	Item      string
	Done      int   // entries handled
	Total     int   // entries to handle, 0 while still counting
	Bytes     int64 // bytes of the entries handled
	StartedAt time.Time
}

const maxReportErrors = 200

// Coded is a message in its translatable form: a stable code and its parameters (strings and numbers). The English
// text always travels beside it as the fallback.
type Coded struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

// Codes of the failures of a job (Report.Failure) and of the refusals of an archive (ReportError.ReasonCode).
const (
	// CodeTooManyErrors: the job stopped after many consecutive entry errors.
	CodeTooManyErrors = "import.tooManyErrors"
	// CodeNotEnoughRoom: params space, needed and free (bytes).
	CodeNotEnoughRoom = "import.notEnoughRoom"
	// CodeArchiveNotRead and CodeArchiveStopped: param error.
	CodeArchiveNotRead = "archive.notRead"
	CodeArchiveStopped = "archive.stopped"
	// CodeExtractNoRoom: params needed and free (bytes of the disk that holds the state folder).
	CodeExtractNoRoom = "import.extractNoRoom"
)

// codedError is an error that also has a translatable form.
type codedError struct {
	coded Coded
	err   error
}

func (e *codedError) Error() string { return e.err.Error() }
func (e *codedError) Unwrap() error { return e.err }

// withCode attaches a code and its parameters to err.
func withCode(err error, code string, params map[string]any) error {
	return &codedError{coded: Coded{Code: code, Params: params}, err: err}
}

// failureOf gives the translatable form of the error that ended a job: nil when it has none.
func failureOf(err error) *Coded {
	var ce *codedError
	if errors.As(err, &ce) {
		c := ce.coded
		if c.Params == nil {
			c.Params = map[string]any{}
		}
		return &c
	}
	return nil
}

// Reasons why an entry of an archive is not imported. They are the keys of Report.UnsupportedBy.
const (
	reasonSystemFiles   = "System files"
	reasonNoDestination = "No destination is selected for these files"
	reasonIndexPages    = "Files at the top of the Takeout (index pages)"
	reasonPhotosOff     = "Google Photos is not selected"
	reasonPhotosTrash   = "In the Google Photos trash"
	reasonDriveOff      = "Google Drive is not selected"
	reasonLinks         = "Links and special files"
	reasonNotImported   = " is not imported" // after the name of a Google product
)

// reasonCoded gives the code of a reason of Report.UnsupportedBy; false for a reason without one.
func reasonCoded(reason string) (Coded, bool) {
	switch reason {
	case reasonSystemFiles:
		return Coded{Code: "skip.systemFiles"}, true
	case reasonNoDestination:
		return Coded{Code: "skip.noDestination"}, true
	case reasonIndexPages:
		return Coded{Code: "skip.indexPages"}, true
	case reasonPhotosOff:
		return Coded{Code: "skip.photosOff"}, true
	case reasonPhotosTrash:
		return Coded{Code: "skip.photosTrash"}, true
	case reasonDriveOff:
		return Coded{Code: "skip.driveOff"}, true
	case reasonLinks:
		return Coded{Code: "skip.links"}, true
	}
	if product, ok := strings.CutSuffix(reason, reasonNotImported); ok && product != "" {
		return Coded{Code: "skip.product", Params: map[string]any{"product": product}}, true
	}
	return Coded{}, false
}
