// Package storage defines the StorageDriver contract (PLAN §6.6). Drivers live
// in sub-packages (local); storagetest holds the shared conformance suite.
//
// Paths handed to a driver are logical: slash-separated, relative to the
// datasource root, with "" or "." meaning the root. Absolute paths and ".."
// elements are rejected with ErrInvalidPath.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"e-drive/internal/domain"
)

// TempPrefix is the prefix of in-flight temporary files written by drivers.
// They are never listed by drivers.
const TempPrefix = ".edrive-tmp-"

// ErrInvalidPath is returned for paths that are malformed or escape the root.
// It wraps domain.ErrInvalid.
var ErrInvalidPath = fmt.Errorf("invalid path: %w", domain.ErrInvalid)

// SkipDir can be returned by a WalkFunc to skip a directory.
var SkipDir = fs.SkipDir

// Object describes a file or directory of a datasource.
type Object struct {
	Path       string // logical path
	ExternalID string // stable id on connectors (unused by local)
	// FileID is the stable identity of the entry on its filesystem (inode,
	// file index): unchanged by renames and moves. Listings fill it only when
	// that is free (Unix); otherwise it is "" and Driver.FileID resolves it.
	FileID  string
	Name    string
	Size    int64
	ModTime time.Time
	IsDir   bool
	Hash    string // if the backend provides one
	Mime    string
}

// Caps lists the optional capabilities of a driver.
type Caps struct {
	AtomicRename bool
	Watch        bool
	Range        bool
	Versions     bool
	StableIDs    bool
	MaxPath      int
}

// WalkFunc is called for each entry, parents before children, in lexical
// order. Returning SkipDir on a directory skips its content.
type WalkFunc func(Object) error

// File is an open file.
type File interface {
	io.ReadSeekCloser
}

// Driver is the storage contract. Errors wrap domain.ErrNotFound,
// domain.ErrConflict or ErrInvalidPath where applicable.
type Driver interface {
	Stat(ctx context.Context, p string) (Object, error)
	// List returns the direct children of a directory. cursor is "" for the
	// first page; the returned cursor is "" when there is no more page.
	List(ctx context.Context, p, cursor string) ([]Object, string, error)
	// Open opens a regular file for reading (seekable, for HTTP Range).
	Open(ctx context.Context, p string) (File, Object, error)
	// OpenRange streams length bytes from offset (length < 0: up to the end).
	OpenRange(ctx context.Context, p string, offset, length int64) (io.ReadCloser, error)
	// Create atomically writes r to p (temporary file in the target
	// directory, fsync, rename), replacing an existing file. size < 0 means
	// unknown; otherwise a mismatch fails the write. The parent must exist.
	Create(ctx context.Context, p string, r io.Reader, size int64) (Object, error)
	// Import atomically moves the external file src into p without replacing
	// anything (ErrConflict if p exists). Same volume: rename. Otherwise:
	// copy to a temporary file in the target directory, fsync, rename. src is
	// removed on success.
	Import(ctx context.Context, p, src string) (Object, error)
	Mkdir(ctx context.Context, p string) error
	// Rename moves a file or directory; it fails with ErrConflict if to exists.
	Rename(ctx context.Context, from, to string) error
	// Remove deletes a file or an empty directory.
	Remove(ctx context.Context, p string) error
	Walk(ctx context.Context, root string, fn WalkFunc) error
	// FileID returns the stable identity of the entry at p ("" when the driver
	// has none). It may cost an extra system call per entry, which is why
	// listings do not always carry it (see Object.FileID).
	FileID(ctx context.Context, p string) (string, error)
	// FSID identifies the filesystem holding the root (device id, volume
	// serial), "" when the driver cannot tell. It fails when the root is
	// unreachable.
	FSID(ctx context.Context) (string, error)
	Capabilities() Caps
}

// ReadOnlyReporter is an optional interface of drivers that can tell, without
// writing anything, that their storage rejects writes (read-only mount).
type ReadOnlyReporter interface {
	ReadOnly(ctx context.Context) (bool, error)
}

// LocalPather is an optional interface of drivers whose files are plain files of
// the local filesystem: external tools can then read them in place.
type LocalPather interface {
	// LocalPath returns the OS path of the file at the logical path p, checked
	// like any other access (invalid paths and links leaving the root are refused).
	LocalPath(p string) (string, error)
}

// DetectReadOnly asks the driver whether its storage is read-only. Drivers
// that cannot tell, and failures of the check, count as writable: the write
// itself then fails with domain.ErrReadOnly if the storage refuses it.
func DetectReadOnly(ctx context.Context, d Driver) bool {
	r, ok := d.(ReadOnlyReporter)
	if !ok {
		return false
	}
	ro, err := r.ReadOnly(ctx)
	return err == nil && ro
}

// Factory builds the driver of a space.
type Factory func(s domain.Space) (Driver, error)

// IsNotFound reports whether err means "does not exist".
func IsNotFound(err error) bool {
	return errors.Is(err, domain.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}
