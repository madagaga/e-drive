package domain

import (
	"context"
	"errors"
	"time"
)

// ErrLinkGone is returned for every public link that cannot be used: unknown token, revoked, expired,
// download quota used up, or target missing (trashed, deleted). The public side never tells these apart.
var ErrLinkGone = errors.New("link not available")

// Public link statuses (computed, not stored).
const (
	LinkActive    = "active"
	LinkExpired   = "expired"
	LinkRevoked   = "revoked"
	LinkExhausted = "exhausted"
	LinkBroken    = "broken" // the target is gone (trashed, deleted)
	// LinkConsumed: the link was claimed by another e-drive instance (federation); a peer grant carries the share
	// from then on and the link is no longer usable in a browser.
	LinkConsumed = "consumed"
)

// Link is a public link to a file or a folder of a space. It follows the node uuid, so it survives a
// rename or a move. Only the SHA-256 of the token is stored.
type Link struct {
	ID        string
	TokenHash string // hex SHA-256 of the token
	SpaceID   string
	NodeUUID  string
	Kind      string // KindFile or KindFolder
	Name      string // name of the target when the link was created or last listed
	// PasswordHash is the PHC Argon2id hash of the password, "" when there is none.
	PasswordHash string
	ExpiresAt    time.Time
	// MaxDownloads is the quota of downloads, 0 for unlimited.
	MaxDownloads int
	Downloads    int
	// AllowDownload is false for a view-only link (media are shown, the download buttons are absent).
	AllowDownload bool
	CreatedAt     time.Time
	LastAccessAt  *time.Time
	RevokedAt     *time.Time
	// AllowFederation lets another e-drive claim the link; Role is what that instance may then do (RoleViewer or
	// RoleEditor).
	AllowFederation bool
	Role            string
	// ClaimedAt and ClaimedBy are set once an instance consumed the link.
	ClaimedAt *time.Time
	ClaimedBy string
}

// Status is the state of the link at now, ignoring whether its target still exists.
func (l Link) Status(now time.Time) string {
	switch {
	case l.RevokedAt != nil:
		return LinkRevoked
	case l.ClaimedAt != nil:
		return LinkConsumed
	case !now.Before(l.ExpiresAt):
		return LinkExpired
	case l.MaxDownloads > 0 && l.Downloads >= l.MaxDownloads:
		return LinkExhausted
	}
	return LinkActive
}

// LinkPatch lists the changes of a link; nil fields are left alone.
type LinkPatch struct {
	ExpiresAt     *time.Time
	MaxDownloads  *int    // 0 = unlimited
	PasswordHash  *string // "" removes the password
	AllowDownload *bool
	// AllowFederation and Role change the federation options (Role "" leaves it alone).
	AllowFederation *bool
	Role            *string
}

// LinkStore persists public links in the system database.
type LinkStore interface {
	CreateLink(ctx context.Context, l Link) error
	// LinkByTokenHash returns ErrNotFound for an unknown hash.
	LinkByTokenHash(ctx context.Context, hash string) (Link, error)
	LinkByID(ctx context.Context, id string) (Link, error) // ErrNotFound
	// ListLinks returns every link, newest first.
	ListLinks(ctx context.Context) ([]Link, error)
	UpdateLink(ctx context.Context, id string, p LinkPatch) (Link, error) // ErrNotFound
	// SetLinkToken replaces the token hash (the old link URL stops working) and clears the revocation.
	SetLinkToken(ctx context.Context, id, tokenHash string) error
	RevokeLink(ctx context.Context, id string, at time.Time) error // ErrNotFound; idempotent
	// SetLinkName refreshes the display name of the target.
	SetLinkName(ctx context.Context, id, name string) error
	// ClaimDownload atomically counts one download and reports false when the quota is used up
	// (or the link is revoked or expired): concurrent requests can never exceed MaxDownloads.
	ClaimDownload(ctx context.Context, id string, now time.Time) (bool, error)
	// TouchLink records the last access.
	TouchLink(ctx context.Context, id string, at time.Time) error
	// PurgeLinks deletes the links that were revoked or expired before the cutoff.
	PurgeLinks(ctx context.Context, cutoff time.Time) (int, error)
}

// RoleOrDefault is the role of the link, RoleViewer when none was set.
func (l Link) RoleOrDefault() string {
	if l.Role == RoleEditor {
		return RoleEditor
	}
	return RoleViewer
}
