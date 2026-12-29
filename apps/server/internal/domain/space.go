package domain

import (
	"context"
	"io"
	"time"
)

// Space layouts. Only native is implemented.
const (
	LayoutNative  = "native"
	LayoutManaged = "managed"
)

// Storage drivers.
const DriverLocal = "local"

// Space statuses.
const (
	SpaceActive    = "active"
	SpaceSuspended = "suspended" // mass disappearance detected; needs confirmation
	SpaceOffline   = "offline"
)

// Space is one datasource, with its own index database.
type Space struct {
	ID     string
	Name   string
	Driver string
	Root   string // absolute directory for the local driver
	Layout string
	// ReadOnly is the user's choice (persisted). Use IsReadOnly for the effective state.
	ReadOnly bool
	// MountReadOnly is true when the storage itself is read-only (disk mounted
	// read-only). It is detected at run time, never persisted, and refreshed each
	// time the space is read through the space service.
	MountReadOnly bool
	Status        string
	DBPath        string
	LastScanAt    *time.Time
	CreatedAt     time.Time
	// ScanInterval is the period of the scheduled full scan; 0 disables it.
	ScanInterval time.Duration
	// FsID identifies the filesystem the root was on when the space was
	// created (device id, volume serial); "" when unknown.
	FsID string
}

// Reasons why a space is read-only (Space.ReadOnlyReason).
const (
	ReadOnlyMount = "mount" // the disk is mounted read-only
	ReadOnlyUser  = "user"  // the user marked the space read-only
)

// IsReadOnly reports whether changes to the space are refused.
func (s Space) IsReadOnly() bool { return s.ReadOnly || s.MountReadOnly }

// ReadOnlyReason returns why the space is read-only ("" when it is not). A
// read-only mount wins over the user's choice since it cannot be lifted from here.
func (s Space) ReadOnlyReason() string {
	switch {
	case s.MountReadOnly:
		return ReadOnlyMount
	case s.ReadOnly:
		return ReadOnlyUser
	}
	return ""
}

// Node kinds.
const (
	KindFile   = "file"
	KindFolder = "folder"
)

// Node is one entry of a space index. The disk is the truth in native layout.
type Node struct {
	ID          int64
	UUID        string
	ParentID    *int64 // nil for the root node only
	Kind        string
	Name        string // empty for the root node
	Size        int64
	Mtime       time.Time
	ContentHash *string
	// FileID is the stable identity of the file on its filesystem (inode,
	// file index), "" when the driver cannot provide one. It survives renames
	// and moves, which is how an external move is told from a delete + add.
	FileID string
	// QuickHash is a cheap content fingerprint (first and last 64 KiB + size),
	// kept only for files without FileID: it is the move-detection fallback.
	QuickHash string
	// MissingSince is set when a scan no longer finds the entry (tombstone): the
	// node is hidden from listings but keeps its uuid so that a later scan can
	// recognize the entry as moved. Only a full scan purges tombstones.
	MissingSince *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// IsFolder reports whether the node is a folder.
func (n Node) IsFolder() bool { return n.Kind == KindFolder }

// Change describes the outcome of NodeStore.Upsert.
type Change int

// Upsert outcomes.
const (
	Unchanged Change = iota
	Created
	Updated
)

// SpaceStore persists spaces in the system database.
type SpaceStore interface {
	CreateSpace(ctx context.Context, s Space) error // ErrConflict on duplicate name
	GetSpace(ctx context.Context, id string) (Space, error)
	GetSpaceByName(ctx context.Context, name string) (Space, error)
	ListSpaces(ctx context.Context) ([]Space, error)
	SetSpaceStatus(ctx context.Context, id, status string) error
	SetSpaceLastScan(ctx context.Context, id string, at time.Time) error
	SetSpaceScanInterval(ctx context.Context, id string, d time.Duration) error
	SetSpaceFsID(ctx context.Context, id, fsID string) error
}

// SpaceUsage is the number of bytes a space holds according to its index (a du-like figure).
type SpaceUsage struct {
	// Files is the size of the live indexed files (tombstones excluded).
	Files int64
	// Versions is the size of the archived previous versions.
	Versions int64
	// Trash is the size of the trashed entries.
	Trash int64
}

// Total is the sum of the three figures.
func (u SpaceUsage) Total() int64 { return u.Files + u.Versions + u.Trash }

// Capacity is the size of the filesystem that holds a space, in bytes.
type Capacity struct {
	TotalBytes int64
	FreeBytes  int64
}

// NodeStore persists the nodes of one space (per-space database).
type NodeStore interface {
	Root(ctx context.Context) (Node, error)
	// GetChild returns the child with that name, tombstones included (scans revive them).
	GetChild(ctx context.Context, parentID int64, name string) (Node, error) // ErrNotFound
	// ListChildren returns the visible (not tombstoned) children ordered by name.
	ListChildren(ctx context.Context, parentID int64) ([]Node, error)
	// Upsert inserts or updates the node identified by (ParentID, Name). Only
	// kind, size and mtime are compared (a differing non-empty FileID or
	// QuickHash is refreshed silently). A kind change replaces the node.
	Upsert(ctx context.Context, n Node) (Node, Change, error)
	// CountNodes returns the number of nodes excluding the root.
	CountNodes(ctx context.Context) (int, error)
	// Usage sums the sizes recorded in the index, without touching the disk.
	Usage(ctx context.Context) (SpaceUsage, error)
	// Batch returns a writer that groups the writes of one scan into
	// transactions. While it holds a transaction (until Flush) other writes to
	// the same store wait, so a scan must write only through it.
	Batch() NodeBatch
	// ListMissing returns the tombstoned nodes and everything below them.
	ListMissing(ctx context.Context) ([]Node, error)
	// ListSubtreeIDs returns the ids of all descendants of the node (excluded).
	ListSubtreeIDs(ctx context.Context, id int64) ([]int64, error)
	// GetNodes returns the nodes with the given ids, tombstones included
	// (unknown ids are ignored).
	GetNodes(ctx context.Context, ids []int64) ([]Node, error)
	// Move re-parents and renames a node, keeping its id and uuid, and
	// refreshes its size, mtime and identity. ErrConflict if the target name is taken.
	Move(ctx context.Context, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error
	// MarkMissing tombstones the nodes.
	MarkMissing(ctx context.Context, ids []int64, at time.Time) error
	// DeleteMany deletes the nodes (and their descendants).
	DeleteMany(ctx context.Context, ids []int64) error
	// MoveReplacing is Move that first deletes any other node (stale index
	// entry or tombstone) already registered under the target name, in one
	// transaction. Used after the disk move succeeded, which proves that the
	// target name is free on disk.
	MoveReplacing(ctx context.Context, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error
	// SetUUID gives the node a specific uuid (restore from the trash).
	// ErrConflict if another node already has it.
	SetUUID(ctx context.Context, id int64, uuid string) error
	TrashStore
	SearchStore
	FavoriteStore
	BrowseStore
	VersionStore
	InboxStore
	MediaStore
	TextStore
	DedupStore
	ContentHashStore
	FlagStore
	SidecarStore
	ChangeStore
	IdentityStore
}

// Version retention: at most MaxVersionsPerFile are kept per file (the oldest
// is dropped first) and none is kept longer than VersionRetention.
const (
	MaxVersionsPerFile = 10
	VersionRetention   = 90 * 24 * time.Hour
)

// FileVersion is a previous content of a file. The blob lives outside the
// space, in <state>/spaces-data/<space-id>/<StoragePath>.
type FileVersion struct {
	ID          int64
	NodeUUID    string
	VersionNo   int
	Size        int64
	Mtime       time.Time
	ContentHash *string
	CreatedAt   time.Time
	StoragePath string // slash-separated, relative to spaces-data/<space-id>
}

// VersionStore persists the versions of the files of one space (per-space database).
type VersionStore interface {
	// NodeByUUID returns the visible node with that uuid and its logical path.
	// ErrNotFound if unknown, tombstoned or below a tombstoned folder.
	NodeByUUID(ctx context.Context, uuid string) (Node, string, error)
	// AddVersion records v with the next version number of its node (v.VersionNo is
	// ignored) and returns the stored version.
	AddVersion(ctx context.Context, v FileVersion) (FileVersion, error)
	// ListVersions returns the versions of a node, newest first.
	ListVersions(ctx context.Context, nodeUUID string) ([]FileVersion, error)
	GetVersion(ctx context.Context, nodeUUID string, no int) (FileVersion, error) // ErrNotFound
	DeleteVersion(ctx context.Context, nodeUUID string, no int) error             // ErrNotFound
	// ListOldVersions returns the versions archived at or before the cutoff.
	ListOldVersions(ctx context.Context, cutoff time.Time) ([]FileVersion, error)
	// ListOrphanVersions returns the versions whose node has no row in the index
	// and is not the node of a trash item.
	ListOrphanVersions(ctx context.Context) ([]FileVersion, error)
}

// TrashRetention is how long an item stays in the trash before it is purged.
const TrashRetention = 30 * 24 * time.Hour

// TrashItem is one entry of the trash of a space. The data lives outside the
// space, in <state>/spaces-data/<space-id>/trash/<ID>/<Name>.
//
// For a trashed folder, only the uuid of its root node (NodeUUID) is kept: the
// node rows of the subtree are deleted and the descendants get new uuids when
// the folder is restored and re-indexed.
type TrashItem struct {
	ID           string // uuid of the trash entry (name of its directory in the trash)
	NodeUUID     string // uuid the node had before it was trashed
	OriginalPath string // logical path in the space ("a/b.txt")
	Name         string
	IsDir        bool
	Size         int64 // bytes (for a folder: sum of the indexed files)
	TrashedAt    time.Time
	PurgeAfter   time.Time
}

// TrashCursor is the position of an item in the trash order (most recent first, then by id). Ids are uuids, so
// the position is unique across the trash of every space.
type TrashCursor struct {
	TrashedAt time.Time
	ID        string
}

// TrashStore persists the trash records of one space (per-space database).
type TrashStore interface {
	AddTrash(ctx context.Context, it TrashItem) error
	GetTrash(ctx context.Context, id string) (TrashItem, error) // ErrNotFound
	// ListTrash returns the items, most recently trashed first.
	ListTrash(ctx context.Context) ([]TrashItem, error)
	// ListTrashPage returns at most limit items in the order of ListTrash (trashed_at desc, id asc), starting
	// after the cursor (nil: from the beginning). A non-empty text keeps only the items whose name contains every
	// word of it (case-insensitive).
	ListTrashPage(ctx context.Context, after *TrashCursor, limit int, text string) ([]TrashItem, error)
	// ListExpiredTrash returns the items whose PurgeAfter is not after now.
	ListExpiredTrash(ctx context.Context, now time.Time) ([]TrashItem, error)
	DeleteTrash(ctx context.Context, id string) error // ErrNotFound
}

// NodeBatch is the write side of a scan: the operations of NodeStore with the
// same semantics, committed in groups. Upsert, Move and the revival of a
// tombstoned node clear MissingSince.
type NodeBatch interface {
	Upsert(ctx context.Context, n Node) (Node, Change, error)
	Move(ctx context.Context, id, parentID int64, name string, size int64, mtime time.Time, fileID, quickHash string) error
	MarkMissing(ctx context.Context, ids []int64, at time.Time) error
	DeleteMany(ctx context.Context, ids []int64) error
	// Flush commits what is pending. Reads through the store only see flushed writes.
	Flush(ctx context.Context) error
	// Yield commits the pending writes if they have been pending for a while
	// (a few tens of milliseconds), so that other writers are not kept waiting
	// while the scan reads the disk. It is cheap to call often.
	Yield(ctx context.Context) error
}

// NodeStores opens the per-space node databases (creating and migrating them
// when missing, which is what makes a rebuild by scan possible).
type NodeStores interface {
	For(ctx context.Context, s Space) (NodeStore, error)
	Close() error
}

// ScanStats summarises a scan.
type ScanStats struct {
	Added     int
	Updated   int
	Removed   int // nodes purged from the index (full scans only)
	Missing   int // nodes tombstoned: no longer on disk, kept for move detection
	Moved     int // renamed or moved externally, node identity kept
	Unchanged int
	Pending   int // entries still being written: skipped, picked up by a later scan
	Duration  time.Duration
}

// ScanRequest asks for a scan of a sub-path of a space.
type ScanRequest struct {
	Path      string // "" or "/" = the whole space
	Recursive bool
	Force     bool
}

// ScanResult is the outcome of the last finished scan of a space.
type ScanResult struct {
	Path       string
	Recursive  bool
	FinishedAt time.Time
	Stats      ScanStats
}

// ScanStatus is the in-memory scan state of a space (lost on restart).
type ScanStatus struct {
	Running   bool
	Path      string // current path, while running
	Recursive bool
	StartedAt *time.Time
	Last      *ScanResult
	LastError string // error of the last finished scan, "" if it succeeded
}

// Listing is a folder listing with the freshness of the index.
type Listing struct {
	Nodes []Node
	// SpaceStatus is the status of the space after the listing was prepared.
	SpaceStatus string
	// Refreshed is true when the folder was reconciled with the disk first.
	Refreshed bool
	// Favorites holds the uuids of the nodes of the listing that are favourites.
	Favorites map[string]bool
	// Media holds the media rows of the files of the listing, by node uuid.
	Media map[string]MediaInfo
	// Hidden holds the uuids of the nodes of the listing that are hidden: flagged by the user, or named with a
	// leading dot. Only filled when the listing includes the hidden nodes.
	Hidden map[string]bool
}

// BrowseOptions tunes a folder listing.
type BrowseOptions struct {
	// IncludeHidden lists the hidden nodes too (flagged by the user, or whose name starts with a dot); they are
	// reported in Listing.Hidden.
	IncludeHidden bool
}

// IsDotName reports whether a node name starts with a dot: such nodes count as hidden in the drive listing.
func IsDotName(name string) bool { return len(name) > 0 && name[0] == '.' }

// FileContent is an open file ready to be served (supports Seek for HTTP Range).
type FileContent struct {
	Name    string
	Size    int64
	ModTime time.Time
	Content io.ReadSeekCloser
}

// SettingReceivingFolder is the key of the receiving folder setting (a JSON value with a "space_id" member).
const SettingReceivingFolder = "receiving_folder"

// SpaceRemover deletes everything the system database holds about a space, in one transaction. It never touches
// the files of the space or its per-space database file.
type SpaceRemover interface {
	// RemoveSpaceData deletes the space row and what refers to it: album items (an album cover that pointed at one
	// is cleared), public links and peer grants, duplicate review members (and the reviews left empty), applied
	// albums, move and copy jobs that involve it, its status notifications, and the receiving folder setting when
	// it points into the space. ErrNotFound when the space is unknown.
	RemoveSpaceData(ctx context.Context, id string) error
}
