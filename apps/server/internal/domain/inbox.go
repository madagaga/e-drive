package domain

import (
	"context"
	"time"
)

// Origins of a move event.
const (
	MoveOriginManual = "manual" // the user moved the file in the drive
	MoveOriginInbox  = "inbox"  // the move was an acceptance in the inbox
	MoveOriginAlbum  = "album"  // the move was part of applying a virtual album
)

// MoveEvent is one entry of the move journal of a space: a file moved to
// another folder through e-drive (renames inside a folder are not moves).
type MoveEvent struct {
	ID       int64
	NodeUUID string
	// FromParent and ToParent are folder uuids (the root node's uuid for the root).
	FromParent string
	ToParent   string
	Name       string // name of the file after the move
	Ext        string // lowercase extension without the dot, "" when none
	Origin     string
	CreatedAt  time.Time
	// BatchID groups the moves of one "apply album" run ("" otherwise).
	BatchID string
	// FromName is the name of the file before the move ("" when unknown).
	FromName string
}

// Sources of an inbox item.
const (
	InboxSourceUpload = "upload" // uploaded into the root of the space
	InboxSourceScan   = "scan"   // found in the root of the space by a scan
)

// Statuses of an inbox item.
const (
	InboxPending   = "pending"
	InboxAccepted  = "accepted"
	InboxDismissed = "dismissed"
)

// InboxItem is a file of the root of a space that waits to be sorted.
type InboxItem struct {
	NodeUUID string
	AddedAt  time.Time
	Source   string
	Status   string
	// SuggestedParent (folder uuid) and Reason describe the destination chosen
	// when the item was accepted by suggestion; empty otherwise.
	SuggestedParent string
	Reason          string
	DecidedAt       *time.Time
	// FromParent is the folder uuid the file was in when it was accepted (undo target).
	FromParent string
}

// InboxEntry is a pending item with its live node, which still is a file of the root.
type InboxEntry struct {
	Item InboxItem
	Node Node
	Path string // logical path, without leading slash
}

// FolderRef is a visible folder of a space with its logical path.
type FolderRef struct {
	UUID string
	Path string // without leading slash, never empty (the root is not listed)
}

// InboxStore persists the inbox and the move journal of one space (per-space database).
type InboxStore interface {
	// AddInboxItem records a pending item for the node (idempotent: an existing
	// item, whatever its status, is left as it is).
	AddInboxItem(ctx context.Context, nodeUUID, source string, at time.Time) error
	GetInboxItem(ctx context.Context, nodeUUID string) (InboxItem, error) // ErrNotFound
	// UpdateInboxItem overwrites the decision fields (status, suggested parent,
	// reason, decision time, origin folder) of an existing item. ErrNotFound if unknown.
	UpdateInboxItem(ctx context.Context, it InboxItem) error
	// ListPendingInbox returns the pending items whose node is a visible file
	// directly in the root, newest first. Items whose node was deleted or left
	// the root are dropped from the database on the way.
	ListPendingInbox(ctx context.Context) ([]InboxEntry, error)
	// CountPendingInbox is the number of entries ListPendingInbox would return.
	CountPendingInbox(ctx context.Context) (int, error)
	AddMoveEvent(ctx context.Context, ev MoveEvent) error
	// DeleteLastMoveEvent removes the most recent event of the node with that origin (idempotent).
	DeleteLastMoveEvent(ctx context.Context, nodeUUID, origin string) error
	// ListMoveEventsByBatch returns the events of one batch, oldest first.
	ListMoveEventsByBatch(ctx context.Context, batchID string) ([]MoveEvent, error)
	// DeleteMoveEventsByBatch removes the events of one batch (idempotent).
	DeleteMoveEventsByBatch(ctx context.Context, batchID string) error
	// ListMoveEventsByExt returns the most recent events of files with that
	// extension, newest first, bounded.
	ListMoveEventsByExt(ctx context.Context, ext string) ([]MoveEvent, error)
	// ListFolders returns the visible folders of the space (not tombstoned, not
	// below a tombstone, not the vault), bounded.
	ListFolders(ctx context.Context) ([]FolderRef, error)
}
