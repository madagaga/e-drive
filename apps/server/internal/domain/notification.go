package domain

import (
	"context"
	"time"
)

// Notification severities.
const (
	SeverityInfo    = "info"
	SeverityWarning = "warning"
	SeverityError   = "error"
)

// Notification is one entry of the in-app notification center.
type Notification struct {
	ID       int64
	Kind     string // dotted name: "import.done", "backup.failed", "update.available", ...
	Severity string // SeverityInfo, SeverityWarning or SeverityError
	// Code is the stable, translatable identifier of the message ("import.done", "import.preview.failed"); Params
	// are its values (strings and numbers). Title and Body stay the English text, the fallback for a client that
	// does not know the code. Code defaults to Kind; both are empty-safe for the rows written before they existed.
	Code   string
	Params map[string]any
	Title  string
	Body   string
	// Link is an app-relative path ("/import", "/settings/backup"), or "" for none.
	Link      string
	CreatedAt time.Time
	ReadAt    *time.Time
	// DedupKey collapses repeats: while a notification with the key is unread, notifying again with the same key
	// updates its body and time instead of adding a row. "" means never collapsed.
	DedupKey string
}

// Notifier is how a producer reports an event. Producers hold it as an optional callback, so a nil one is skipped.
type Notifier func(ctx context.Context, n Notification)

// NotificationStore persists the notifications in the system database.
type NotificationStore interface {
	// UpsertNotification inserts n, or refreshes the unread notification that has the same DedupKey. It returns the
	// stored row.
	UpsertNotification(ctx context.Context, n Notification) (Notification, error)
	// ListNotifications returns the newest first; before is the id of the last one of the previous page (0 = from the newest).
	ListNotifications(ctx context.Context, before int64, limit int) ([]Notification, error)
	CountUnreadNotifications(ctx context.Context) (int, error)
	// MarkNotificationRead returns ErrNotFound for an unknown id; reading a read one is not an error.
	MarkNotificationRead(ctx context.Context, id int64, at time.Time) error
	MarkAllNotificationsRead(ctx context.Context, at time.Time) (int, error)
	DeleteNotification(ctx context.Context, id int64) error
	// PruneNotifications keeps at most keep rows (the newest) and drops the ones read before readBefore.
	PruneNotifications(ctx context.Context, keep int, readBefore time.Time) (int, error)
}
