package domain

import (
	"context"
	"time"
)

// NodeRef names a file of some space. Like favourites and media rows it is keyed by the node uuid, so it
// follows the file through renames and moves.
type NodeRef struct {
	SpaceID  string
	NodeUUID string
}

// Album is a virtual album: a named, ordered selection of media from any space. Nothing moves on disk, and
// deleting an album never touches a file.
type Album struct {
	ID   string
	Name string
	// Cover is the picture chosen as the cover; nil means the first item.
	Cover     *NodeRef
	CreatedAt time.Time
	UpdatedAt time.Time
	// Count is the number of items stored, including those whose file has vanished (they are hidden lazily).
	Count int
}

// AlbumItem is one entry of an album.
type AlbumItem struct {
	NodeRef
	Position int
	AddedAt  time.Time
}

// AlbumApply is one run of "apply a virtual album": its files were moved into a real folder. ID is also
// the batch id of the moves in the move journal of the space.
type AlbumApply struct {
	ID       string
	AlbumID  string
	SpaceID  string
	DestUUID string // uuid of the destination folder
	DestPath string // its path when the album was applied
	// CreatedPath is the topmost folder the run created on the way to the destination ("" when the destination
	// already existed).
	CreatedPath string
	AppliedAt   time.Time
	Moved       int
	Skipped     int
	Failed      int
	UndoneAt    *time.Time
}

// AlbumStore persists the virtual albums of the instance (system database).
type AlbumStore interface {
	CreateAlbum(ctx context.Context, a Album) error
	// ListAlbums returns the albums, the most recently changed first.
	ListAlbums(ctx context.Context) ([]Album, error)
	GetAlbum(ctx context.Context, id string) (Album, error) // ErrNotFound
	RenameAlbum(ctx context.Context, id, name string, now time.Time) error
	SetAlbumCover(ctx context.Context, id string, cover *NodeRef, now time.Time) error
	// DeleteAlbum removes the album and its items.
	DeleteAlbum(ctx context.Context, id string) error
	// AlbumItems returns the items in order.
	AlbumItems(ctx context.Context, id string) ([]AlbumItem, error)
	// AddAlbumItems appends the references that are not in the album yet, in the given order, and
	// returns how many were added.
	AddAlbumItems(ctx context.Context, id string, refs []NodeRef, now time.Time) (int, error)
	RemoveAlbumItems(ctx context.Context, id string, refs []NodeRef, now time.Time) error
	// ReorderAlbumItems gives the listed references the first positions, in the given order; the other
	// items keep their relative order after them.
	ReorderAlbumItems(ctx context.Context, id string, order []NodeRef, now time.Time) error
	// AlbumsOf returns the albums that contain the file.
	AlbumsOf(ctx context.Context, ref NodeRef) ([]Album, error)
	AddAlbumApply(ctx context.Context, a AlbumApply) error
	// LatestAlbumApply returns the most recent run for the album (ErrNotFound when none).
	LatestAlbumApply(ctx context.Context, albumID string) (AlbumApply, error)
	// MarkAlbumApplyUndone records that the run was undone.
	MarkAlbumApplyUndone(ctx context.Context, id string, at time.Time) error
}
