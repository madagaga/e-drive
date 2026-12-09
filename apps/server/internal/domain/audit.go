package domain

import (
	"context"
	"time"
)

// Audit actors. A link visitor is "link:<link id>"; an unauthenticated attempt (failed login, setup) is "anonymous".
const (
	ActorOwner     = "owner"
	ActorSystem    = "system"
	ActorAnonymous = "anonymous"
)

// Audit results.
const (
	ResultOK     = "ok"
	ResultDenied = "denied" // refused: bad credentials, bad password, locked out, link not usable
	ResultError  = "error"
)

// AuditEvent is one entry of the append-only audit log. Details is a JSON object ("{}" when empty) that
// never holds a secret, a token or a password.
type AuditEvent struct {
	ID       int64
	At       time.Time
	Actor    string
	IP       string
	Action   string // dotted name: "auth.login", "link.create", "trash.empty", ...
	SpaceID  string
	NodeUUID string
	Path     string
	Details  string
	Result   string
}

// AuditFilter selects and pages audit events, newest first.
type AuditFilter struct {
	// Action matches exactly, or as a prefix when it ends with ".": "link." selects every link action.
	Action string
	Actor  string
	Since  *time.Time // inclusive
	Until  *time.Time // exclusive
	// BeforeID is the paging cursor: only events with a smaller id are returned (0 = from the newest).
	BeforeID int64
	Limit    int
}

// AuditStore persists the audit log in the system database.
type AuditStore interface {
	AddAudit(ctx context.Context, e AuditEvent) error
	ListAudit(ctx context.Context, f AuditFilter) ([]AuditEvent, error)
	// PurgeAudit deletes the events older than the cutoff.
	PurgeAudit(ctx context.Context, cutoff time.Time) (int, error)
}
