package domain

import (
	"context"
	"time"
)

// Modes of an import (where the archives come from).
const (
	ImportModeFolder = "folder" // archives or an extracted tree in a folder of the server
	ImportModeURL    = "url"    // archives downloaded from a public https address
	ImportModeUpload = "upload" // zip archives uploaded to the server, extracted for the job
	ImportModeDrive  = "drive"  // Google Drive over OAuth: not available yet
)

// Statuses of an import job.
const (
	ImportRunning     = "running"
	ImportDone        = "done"
	ImportFailed      = "failed"
	ImportCanceled    = "canceled"
	ImportInterrupted = "interrupted" // the server stopped while it ran: it can be resumed
)

// Outcomes of one entry of an archive.
const (
	ImportOutcomeImported  = "imported"
	ImportOutcomeDuplicate = "duplicate" // the same content is already in the destination
	ImportOutcomeError     = "error"
)

// ImportJob is one run of the Takeout import. Source, Rules and Report are JSON documents owned by the importer.
type ImportJob struct {
	ID         string
	Mode       string
	DryRun     bool
	Source     string
	Rules      string
	Status     string
	CreatedAt  time.Time
	StartedAt  time.Time
	FinishedAt time.Time // zero while it runs
	Error      string
	// Report is set when the job ended (done, failed or canceled), "" before.
	Report string
}

// ImportEntry is the recorded outcome of one entry of an archive of a job: what makes a restarted job skip what
// it already did.
type ImportEntry struct {
	JobID   string
	Archive string
	Path    string // path of the entry inside the archive
	Size    int64
	Outcome string
	// Album is the name of the album the entry belongs to ("" when none).
	Album    string
	SpaceID  string // the space of the stored file, or of the existing one for a duplicate
	NodeUUID string // the stored file, or the existing one for a duplicate
	Dest     string // logical path of the stored file
	Error    string
}

// ImportTotal is the count and size of the entries of a job with one outcome in one album.
type ImportTotal struct {
	Outcome string
	Album   string
	Count   int
	Bytes   int64
}

// ImportAlbumItem is a file of an album of a job.
type ImportAlbumItem struct {
	Album    string
	SpaceID  string
	NodeUUID string
}

// ImportStore keeps the jobs of the import and the progress that makes them resumable (system database).
type ImportStore interface {
	CreateImportJob(ctx context.Context, j ImportJob) error
	// UpdateImportJob replaces the status, times, error and report of a job.
	UpdateImportJob(ctx context.Context, j ImportJob) error
	GetImportJob(ctx context.Context, id string) (ImportJob, error) // ErrNotFound
	// ListImportJobs returns the jobs, newest first.
	ListImportJobs(ctx context.Context, limit int) ([]ImportJob, error)
	// DeleteImportJob removes a job with its entries.
	DeleteImportJob(ctx context.Context, id string) error
	// PurgeImportJobs keeps the newest keep jobs.
	PurgeImportJobs(ctx context.Context, keep int) error
	// InterruptImportJobs marks the jobs left running by a stopped server as interrupted and returns their number.
	InterruptImportJobs(ctx context.Context) (int, error)

	// AddImportEntry records an entry (replacing one with the same job, archive and path).
	AddImportEntry(ctx context.Context, e ImportEntry) error
	// DeleteImportEntries forgets the entries and the albums of a job (its report was stored).
	DeleteImportEntries(ctx context.Context, jobID string) error
	// HasImportEntry says whether the entry was recorded as done: imported or a duplicate. An entry that failed is not\n	// done, so that a resumed job tries it again.
	HasImportEntry(ctx context.Context, jobID, archive, path string) (bool, error)
	// ImportTotals counts the recorded entries by outcome and album.
	ImportTotals(ctx context.Context, jobID string) ([]ImportTotal, error)
	// ImportErrors returns up to limit entries that failed, in path order.
	ImportErrors(ctx context.Context, jobID string, limit int) ([]ImportEntry, error)
	// ForEachImportAlbumItem calls fn with the files of the albums of a job, album by album, in path order.
	ForEachImportAlbumItem(ctx context.Context, jobID string, fn func(ImportAlbumItem) error) error
	// GetImportAlbumID returns the album already created for a name by a job, "" when none.
	GetImportAlbumID(ctx context.Context, jobID, name string) (string, error)
	SetImportAlbumID(ctx context.Context, jobID, name, albumID string) error
}
