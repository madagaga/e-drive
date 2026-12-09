package domain

import (
	"context"
	"time"
)

// Sidecar is metadata about a media file that was delivered next to it instead of inside it (the JSON files of a
// Google Takeout). It is kept in the database of the space and never written into the space. It is keyed by the
// node uuid like media rows, so it follows the file through renames and moves.
type Sidecar struct {
	NodeUUID string
	// TakenAt is the capture time the sidecar states, nil when it has none.
	TakenAt *time.Time
	// GPSLat and GPSLon are the position the sidecar states, nil when it has none.
	GPSLat, GPSLon *float64
	Description    string
	// Source names where the sidecar comes from ("takeout").
	Source string
}

// SidecarStore persists the sidecars of the files of one space (per-space database).
//
// Precedence of the capture time of a media file: the metadata inside the file (EXIF, QuickTime) wins, then the
// sidecar (TakenSidecar), then the modification time of the file, then the time the file entered the index.
type SidecarStore interface {
	// SetSidecar stores the sidecar of a file, replacing a previous one, and applies it to the media row of the
	// file when that row was already processed. A row that is processed later gets it in the same transaction that
	// stores its metadata (UpdateMedia), so that no reader sees the file time instead.
	SetSidecar(ctx context.Context, s Sidecar) error
	// GetSidecar returns the sidecar of a file, ErrNotFound when it has none.
	GetSidecar(ctx context.Context, nodeUUID string) (Sidecar, error)
}
