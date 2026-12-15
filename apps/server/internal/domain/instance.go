// Package domain contains the e-drive business logic. It imports nothing from the project.
package domain

import (
	"errors"
	"fmt"
	"time"
)

// Typed domain errors. Wrap them with %w to add context.
var (
	// ErrNotFound indicates that a requested entity does not exist.
	ErrNotFound = errors.New("not found")
	// ErrConflict indicates that the operation conflicts with existing state
	// (duplicate name, scan already running, suspended space, ...).
	ErrConflict = errors.New("conflict")
	// ErrInvalid indicates invalid input (bad path, bad name, bad metadata).
	ErrInvalid = errors.New("invalid input")
	// ErrSuspended indicates that a space is suspended and needs an explicit confirmation.
	ErrSuspended = fmt.Errorf("space suspended: %w", ErrConflict)
	// ErrOffline indicates that the storage of a space is absent or is not the
	// one the space was created on (unmounted disk, empty mount point). The
	// index is left untouched.
	ErrOffline = fmt.Errorf("space offline: %w", ErrConflict)
	// ErrScanRunning indicates that a scan of the same space is already running.
	ErrScanRunning = fmt.Errorf("scan already running: %w", ErrConflict)
	// ErrSpaceOnline indicates that a space cannot be removed because its storage is reachable (only an offline space can be).
	ErrSpaceOnline = fmt.Errorf("space is online: %w", ErrConflict)
	// ErrCaseCollision indicates that a new name differs only by case (or by
	// Unicode normalization) from an existing sibling.
	ErrCaseCollision = fmt.Errorf("case collision: %w", ErrConflict)
	// ErrReadOnly indicates that a change was refused because the space is read-only
	// (chosen by the user, or its disk is mounted read-only) or the storage rejected the write.
	ErrReadOnly = fmt.Errorf("space is read-only: %w", ErrConflict)
	// ErrNameTaken indicates that an entry of that name already exists at the target (nothing is replaced).
	ErrNameTaken = fmt.Errorf("name already taken: %w", ErrConflict)
	// ErrReceivingDisabled indicates that something needed the receiving folder (the destination of an upload that
	// names none) while the user has not enabled it.
	ErrReceivingDisabled = fmt.Errorf("the receiving folder is not enabled: %w", ErrConflict)
	// ErrReceivingOffline indicates that the space of the receiving folder cannot be reached.
	ErrReceivingOffline = fmt.Errorf("the space of the receiving folder is offline: %w", ErrOffline)
	// ErrCrossSpace indicates a move between two spaces, which is not supported yet.
	ErrCrossSpace = fmt.Errorf("moving between spaces is not supported: %w", ErrInvalid)
)

// Instance stably identifies this e-drive installation.
type Instance struct {
	ID        string
	CreatedAt time.Time
}
