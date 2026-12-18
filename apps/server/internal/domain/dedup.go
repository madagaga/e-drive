package domain

import (
	"context"
	"time"
)

// FileCandidate names a file of a space for a fingerprint step. ID is the row id of the node (the keyset of the
// paged candidate listings); Size and Mtime are those of the node when it was listed, and guard the stored result.
type FileCandidate struct {
	ID    int64
	UUID  string
	Size  int64
	Mtime time.Time
}

// ContentCandidate is a file whose quick hash is known and whose full content hash is not.
type ContentCandidate struct {
	FileCandidate
	QuickHash string
}

// FileFingerprint is the content identity of a file that has a full content hash.
type FileFingerprint struct {
	NodeUUID    string
	Name        string // file name, to tell pictures from documents
	Size        int64
	Mtime       time.Time
	QuickHash   string
	ContentHash string
}

// PictureHash is the input of the similar-pictures search: a processed picture with its perceptual hash. QuickHash
// and ContentHash are the fingerprints of the file when it has fresh ones ("" otherwise).
type PictureHash struct {
	NodeUUID    string
	PHash       uint64
	Width       int // displayed size (orientation and rotation applied), 0 when unknown
	Height      int
	Size        int64
	QuickHash   string
	ContentHash string
}

// ContentHashStore persists the BLAKE3 hash (32 bytes) of every live file of one space (per-space database). A row
// belongs to a node and records the size and mtime the hash was computed for: when the node has other values the row
// is stale and ignored (the file is hashed again).
type ContentHashStore interface {
	// ListUnhashed returns up to limit live files with an id above afterID, in id order, without a fresh hash.
	ListUnhashed(ctx context.Context, afterID int64, limit int) ([]FileCandidate, error)
	// CountUnhashed counts the live files without a fresh hash.
	CountUnhashed(ctx context.Context) (int, error)
	// SetFileHash stores the hash of the file, unless it changed meanwhile (the node no longer has c's size and mtime).
	SetFileHash(ctx context.Context, c FileCandidate, hash []byte) (bool, error)
	// FileHash returns the fresh hash of a node, or nil when it has none.
	FileHash(ctx context.Context, nodeUUID string) ([]byte, error)
	// PruneContentHashes drops the rows whose node is gone.
	PruneContentHashes(ctx context.Context) error
	// PresentHashes returns the subset of hashes that belong to a live file with a fresh row.
	PresentHashes(ctx context.Context, hashes [][]byte) ([][]byte, error)
}

// FingerprintStore persists the progressive content fingerprints of the files of one space (per-space database).
// Every listing only covers visible files: not tombstoned, not below a tombstoned or hidden folder, not
// a hidden file (name starting with "."), not masked.
type FingerprintStore interface {
	// PruneFingerprints drops the rows whose node is gone.
	PruneFingerprints(ctx context.Context) error
	// ForEachFileSize calls fn with the size of every visible file of at least minSize bytes (unordered, repeated).
	ForEachFileSize(ctx context.Context, minSize int64, fn func(size int64) error) error
	// ListQuickCandidates returns up to limit files of at least minSize bytes with an id above afterID, in id order,
	// that have no fresh fingerprint row (no row, or a row of another size or mtime).
	ListQuickCandidates(ctx context.Context, afterID, minSize int64, limit int) ([]FileCandidate, error)
	// SetQuickHash stores the quick hash of the file (and forgets any content hash), unless the file changed meanwhile.
	SetQuickHash(ctx context.Context, c FileCandidate, quick string) (bool, error)
	// ForEachQuickKey calls fn with the (size, quick hash) of every visible file that has a fresh fingerprint row.
	ForEachQuickKey(ctx context.Context, fn func(size int64, quick string) error) error
	// ListContentCandidates returns up to limit files with an id above afterID, in id order, that have a fresh row
	// without content hash.
	ListContentCandidates(ctx context.Context, afterID int64, limit int) ([]ContentCandidate, error)
	// SetContentHash stores the full content hash, unless the file changed meanwhile (false then).
	SetContentHash(ctx context.Context, c FileCandidate, hash string) (bool, error)
	// ForEachFingerprint calls fn with every visible file that has a fresh row with a content hash.
	ForEachFingerprint(ctx context.Context, fn func(FileFingerprint) error) error
	// ForEachPictureHash calls fn with every visible, processed picture (not a video) that has a perceptual hash.
	ForEachPictureHash(ctx context.Context, fn func(PictureHash) error) error
	// FilesOfSize returns up to limit files (not tombstoned) of exactly that size: the candidates of an exact
	// comparison by an importer.
	FilesOfSize(ctx context.Context, size int64, limit int) ([]FileCandidate, error)
	// FavoritesOf returns the uuids among the given ones that are favourites.
	FavoritesOf(ctx context.Context, uuids []string) (map[string]bool, error)
}

// MaskedNode is a file hidden from the e-drive views.
type MaskedNode struct {
	Node     Node
	Path     string // logical path, without leading slash
	MaskedAt time.Time
	// Media is the media row of the file, nil when it has none.
	Media *MediaInfo
}

// FlagStore persists the "hidden" (masked) and "archived" marks of the files of one space. Both are columns of the
// node row, so they follow the file and disappear with it.
type FlagStore interface {
	// SetMasked hides (at not nil) or shows (nil) a file. ErrNotFound when the node is unknown or tombstoned,
	// ErrInvalid for a folder.
	SetMasked(ctx context.Context, nodeUUID string, at *time.Time) error
	// SetArchived archives (at not nil) or unarchives (nil) a file; same errors as SetMasked.
	SetArchived(ctx context.Context, nodeUUID string, at *time.Time) error
	// ListMasked returns the masked files that are still on disk (visible otherwise), most recently masked first.
	ListMasked(ctx context.Context, limit int) ([]MaskedNode, error)
	// CountMasked counts them.
	CountMasked(ctx context.Context) (int, error)
	// ListVisibleChildren is ListChildren without the masked nodes (what the drive shows), or with them when
	// includeMasked is set. The second result holds the uuids of the masked nodes of the list (nil when none).
	ListVisibleChildren(ctx context.Context, parentID int64, includeMasked bool) ([]Node, map[string]bool, error)
}

// Kinds of duplicate groups.
const (
	DupExact   = "exact"
	DupSimilar = "similar"
)

// DuplicateReviews persists the "keep all, don't remind me" decisions (system database).
type DuplicateReviews interface {
	// AddDuplicateReview remembers the members of a group of that kind as reviewed.
	AddDuplicateReview(ctx context.Context, kind string, members []NodeRef, now time.Time) error
	// ReviewedSets returns, for every reviewed file of that kind, the ids of the reviews it is in; and for every
	// review the number of its members.
	ReviewedSets(ctx context.Context, kind string) (ReviewIndex, error)
}

// ReviewIndex answers "is this group covered by a review?".
type ReviewIndex struct {
	// ByNode lists, per file, the ids of the reviews that contain it.
	ByNode map[NodeRef][]int64
}

// Covers reports whether one review contains every member.
func (r ReviewIndex) Covers(members []NodeRef) bool {
	if len(members) == 0 || len(r.ByNode) == 0 {
		return false
	}
	cand := r.ByNode[members[0]]
	for _, id := range cand {
		all := true
		for _, m := range members[1:] {
			found := false
			for _, o := range r.ByNode[m] {
				if o == id {
					found = true
					break
				}
			}
			if !found {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}
