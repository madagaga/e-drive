package domain

import (
	"context"
	"time"
)

// States of a MoveJob.
const (
	MoveQueued   = "queued"
	MoveRunning  = "running"
	MoveDone     = "done"
	MoveFailed   = "failed"
	MoveCanceled = "canceled"
)

// MoveItem is one entry the user asked to move: a file or a folder of the source space.
type MoveItem struct {
	// Path is the logical path of the entry in the source space when the job was created.
	Path string `json:"path"`
	// DestName is the name it gets in the destination folder. It is chosen when the job is created, with a " (n)"
	// suffix when the name is taken there, so that a resumed job lands at the same place.
	DestName string `json:"dest_name"`
}

// MoveJob is a persisted move of files and folders to another space ("Move to another space..."). It copies the
// trees, verifies each file (size and BLAKE3), transfers the identity of the nodes (uuid, albums, favourites, shares,
// metadata) and deletes the source. After a restart an unfinished job is resumed (see space.Service.ResumeMoves).
type MoveJob struct {
	ID          string
	SrcSpaceID  string
	DestSpaceID string
	// DestPath is the destination folder in the destination space ("" is its root).
	DestPath string
	Items    []MoveItem
	State    string
	Files    int // files moved
	Folders  int // folders moved (counted once their content is done)
	Failed   int // files left in the source because they could not be moved
	Bytes    int64
	// Error is the English text of the failure of the job as a whole (or "some files could not be moved"). ErrorCode
	// and ErrorParams are its translatable form.
	Error       string
	ErrorCode   string
	ErrorParams map[string]any
	// Origin tells why the job exists: "" for a manual move, MoveOriginInbox for the acceptance of an inbox item.
	Origin     string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	FinishedAt *time.Time
}

// Active reports whether the job is still queued or running.
func (j MoveJob) Active() bool { return j.State == MoveQueued || j.State == MoveRunning }

// Phases of a file in a move job.
const (
	// MovePhaseCopying: the destination path is reserved and the copy may be partial or complete but not yet
	// verified and registered.
	MovePhaseCopying = "copying"
	// MovePhaseCopied: the copy is verified, registered in the destination index with the identity of the source;
	// only the removal of the source is left.
	MovePhaseCopied = "copied"
)

// MoveFile is the progress record of one file of a job. It makes the job resumable: the destination path chosen for
// the file is remembered, so a resumed job reuses (or redoes) its own copy instead of suffixing around it.
type MoveFile struct {
	JobID    string
	SrcPath  string
	DestPath string // logical path in the destination space
	Phase    string
	// Size, Mtime (unix nanoseconds) and Hash are those of the source when the copy was verified.
	Size  int64
	Mtime int64
	Hash  string
}

// MoveJobStore persists the move jobs in the system database.
type MoveJobStore interface {
	CreateMoveJob(ctx context.Context, j MoveJob) error
	// UpdateMoveJob saves the state, the counters, the error and the finish time (ErrNotFound when unknown).
	UpdateMoveJob(ctx context.Context, j MoveJob) error
	GetMoveJob(ctx context.Context, id string) (MoveJob, error) // ErrNotFound
	// ListMoveJobs returns the newest jobs first, at most limit.
	ListMoveJobs(ctx context.Context, limit int) ([]MoveJob, error)
	// UnfinishedMoveJobs returns the jobs still queued or running (the ones a restart interrupted), oldest first.
	UnfinishedMoveJobs(ctx context.Context) ([]MoveJob, error)
	// PruneMoveJobs drops the finished jobs that ended before the cutoff, with their file records.
	PruneMoveJobs(ctx context.Context, cutoff time.Time) (int, error)
	// GetMoveFile returns the record of a file of a job (ErrNotFound when there is none yet).
	GetMoveFile(ctx context.Context, jobID, srcPath string) (MoveFile, error)
	// PutMoveFile inserts or replaces the record of a file.
	PutMoveFile(ctx context.Context, f MoveFile) error
}

// IdentityTables are the per-space tables whose rows hang on a node uuid and travel with the node when it moves to
// another space (see NodeIdentity). Derived data that is cheap to rebuild is not listed. The first column of each is
// the node uuid.
var IdentityTables = []string{
	"favorites", "media", "media_sidecar", "photo_exclusions", "node_text", "content_hashes", "file_versions",
}

// NodeIdentity is everything the per-space database knows about a node by its uuid, ready to be written to the
// database of another space: one map (column to value) per row, by table, plus the flags kept on the node itself.
type NodeIdentity struct {
	UUID string
	// Rows are the rows of the IdentityTables. The surrogate column "id" is dropped.
	Rows map[string][]map[string]any
	// MaskedAt and ArchivedAt are the "hidden" and "archived" flags of the node (unix nanoseconds, 0 when not set).
	MaskedAt, ArchivedAt int64
}

// IdentityStore moves the identity of a node between per-space databases (per-space database).
type IdentityStore interface {
	// ExportIdentity reads the rows that hang on the node uuid.
	ExportIdentity(ctx context.Context, nodeUUID string) (NodeIdentity, error)
	// ImportIdentity writes them, replacing the rows the database may already have for that uuid. The node itself
	// must already exist here with that uuid.
	ImportIdentity(ctx context.Context, id NodeIdentity) error
	// DeleteIdentity removes the rows that hang on the node uuid (the node row is deleted separately).
	DeleteIdentity(ctx context.Context, nodeUUID string) error
}

// Rehomer repoints the references the system database holds on nodes (albums, covers, public links, duplicate
// reviews, applied albums) when nodes change space, keeping their uuid.
type Rehomer interface {
	// RehomeNode makes the references to (fromSpace, nodeUUID) refer to (toSpace, nodeUUID).
	RehomeNode(ctx context.Context, fromSpace, toSpace, nodeUUID string) error
}
