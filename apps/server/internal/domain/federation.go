package domain

import (
	"context"
	"errors"
	"time"
)

// Roles of a grant: what the peer may do inside the shared node.
const (
	RoleViewer = "viewer"
	RoleEditor = "editor"
)

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool { return r == RoleViewer || r == RoleEditor }

// Reasons why a grant ended (PeerGrant.EndedReason; "" while it is live).
const (
	GrantRevoked  = "revoked"  // the owner revoked it
	GrantReleased = "released" // the peer removed the share from its e-drive
	GrantExpired  = "expired"  // its expiry date passed
)

// Grant states as shown to the owner (computed).
const (
	GrantActive   = "active"
	GrantInactive = "inactive" // live, but the peer has not used it for InactiveAfter
)

// InactiveAfter is how long a live grant may go without a signed request before it is flagged inactive.
const InactiveAfter = 30 * 24 * time.Hour

// ErrGrantEnded is returned for every call on a grant that is revoked, released or expired (HTTP 403).
var ErrGrantEnded = errors.New("grant ended")

// ErrKeyMismatch is returned when an instance presents a key other than the one pinned at first contact.
var ErrKeyMismatch = errors.New("instance key does not match the pinned key")

// Peer is another e-drive instance, with the Ed25519 public key pinned at first contact.
type Peer struct {
	InstanceID  string
	BaseURL     string
	PublicKey   string // base64 (std) of the 32-byte key
	DisplayName string
	FirstSeenAt time.Time
}

// PeerGrant is the access an issued public link gave to a peer instance (issuer side, system database).
type PeerGrant struct {
	ID       string
	LinkID   string
	PeerID   string // instance id of the peer
	SpaceID  string
	NodeUUID string
	Kind     string // KindFile or KindFolder
	Name     string // name of the shared node when the grant was made
	Role     string // RoleViewer or RoleEditor
	// ExpiresAt is an optional end date.
	ExpiresAt *time.Time
	CreatedAt time.Time
	// LastSeenAt is the last signed request of the peer (the creation time until then).
	LastSeenAt *time.Time
	// InactiveAt is set by the periodic check when the peer has not used the grant for InactiveAfter, and cleared
	// by the next signed request.
	InactiveAt *time.Time
	// InactiveNotified is true once the single "not used for 30 days" notification was sent.
	InactiveNotified bool
	// EndedReason is "" while the grant is live.
	EndedReason string
	EndedAt     *time.Time
}

// Live reports whether the grant still gives access at now.
func (g PeerGrant) Live(now time.Time) bool {
	if g.EndedReason != "" {
		return false
	}
	return g.ExpiresAt == nil || now.Before(*g.ExpiresAt)
}

// State is the state shown to the owner: active, inactive, or the reason it ended.
func (g PeerGrant) State(now time.Time) string {
	switch {
	case g.EndedReason != "":
		return g.EndedReason
	case g.ExpiresAt != nil && !now.Before(*g.ExpiresAt):
		return GrantExpired
	case g.InactiveAt != nil:
		return GrantInactive
	}
	return GrantActive
}

// Remote disk states (recipient side).
const (
	RemoteActive = "active"
	RemoteGone   = "gone" // the issuer answered 403: revoked, released or expired
)

// RemoteDisk is a share received from another instance (links_in): shown like a space in the drive.
type RemoteDisk struct {
	ID         string
	IssuerID   string // instance id of the issuer, pinned in the peers table
	IssuerURL  string // base URL of the issuer
	GrantID    string // id of the grant at the issuer
	Name       string
	Kind       string
	Role       string
	State      string // RemoteActive or RemoteGone
	CreatedAt  time.Time
	LastOKAt   *time.Time
	LastError  string
	IssuerName string // display name of the issuer instance
}

// OutboxItem is a DELETE (release) that could not reach the issuer and is retried.
type OutboxItem struct {
	ID        string
	IssuerID  string
	IssuerURL string
	GrantID   string
	CreatedAt time.Time
	NextTryAt time.Time
	Attempts  int
}

// Copy job states ("Copy to my e-drive").
const (
	CopyQueued   = "queued"
	CopyRunning  = "running"
	CopyDone     = "done"
	CopyFailed   = "failed"
	CopyCanceled = "canceled"
)

// CopyJob is a persisted "Copy to my e-drive": what to copy, where, and the progress.
type CopyJob struct {
	ID       string
	DiskID   string   // remote disk
	Paths    []string // relative to the share ("" is the whole share)
	SpaceID  string
	DestPath string
	State    string
	Files    int // files copied
	Skipped  int // files already in the space (same content)
	Failed   int
	Folders  int
	Bytes    int64
	Error    string
	Started  time.Time
	Updated  time.Time
	Finished *time.Time
}

// FederationStore persists the federation state in the system database.
type FederationStore interface {
	// Identity returns the Ed25519 key pair of this instance (private key and public key, raw bytes), creating it on
	// first use.
	Identity(ctx context.Context) (priv, pub []byte, err error)

	// PinPeer records a peer at first contact, or checks it afterwards: ErrKeyMismatch when the instance is known
	// with another key. It refreshes the base URL and the display name.
	PinPeer(ctx context.Context, p Peer) (Peer, error)
	GetPeer(ctx context.Context, instanceID string) (Peer, error) // ErrNotFound

	// ClaimLink consumes the link for the peer and creates the grant, in one transaction. It returns ErrLinkGone
	// when the link was already consumed (or is revoked, expired) and ErrKeyMismatch for a peer known with another
	// key. The peer is pinned by the same transaction.
	ClaimLink(ctx context.Context, linkID string, peer Peer, g PeerGrant, now time.Time) (Peer, error)

	GetGrant(ctx context.Context, id string) (PeerGrant, error) // ErrNotFound
	ListGrants(ctx context.Context) ([]PeerGrant, error)
	// ListLiveGrants returns the grants that have not ended.
	ListLiveGrants(ctx context.Context) ([]PeerGrant, error)
	// TouchGrant records a signed request and clears the inactive mark.
	TouchGrant(ctx context.Context, id string, at time.Time) error
	// EndGrant ends a live grant with a reason; it reports false when it had already ended.
	EndGrant(ctx context.Context, id, reason string, at time.Time) (bool, error)
	// MarkGrantInactive flags a live grant as inactive and reports whether this was the first time (the
	// notification is sent once).
	MarkGrantInactive(ctx context.Context, id string, at time.Time) (first bool, err error)
	DeleteGrant(ctx context.Context, id string) error // only an ended grant; ErrNotFound otherwise

	CreateRemoteDisk(ctx context.Context, d RemoteDisk) error
	GetRemoteDisk(ctx context.Context, id string) (RemoteDisk, error) // ErrNotFound
	ListRemoteDisks(ctx context.Context) ([]RemoteDisk, error)
	// RemoteDiskByGrant finds the disk already created for a grant of an issuer (ErrNotFound).
	RemoteDiskByGrant(ctx context.Context, issuerID, grantID string) (RemoteDisk, error)
	SetRemoteState(ctx context.Context, id, state, lastError string, okAt *time.Time) error
	// DeleteRemoteDisk removes the disk and, when outbox is not nil, queues it in the same transaction.
	DeleteRemoteDisk(ctx context.Context, id string, outbox *OutboxItem) error

	DueOutbox(ctx context.Context, now time.Time, limit int) ([]OutboxItem, error)
	RescheduleOutbox(ctx context.Context, id string, next time.Time) error
	DeleteOutbox(ctx context.Context, id string) error
	// PurgeOutbox drops the items created before the cutoff (given up).
	PurgeOutbox(ctx context.Context, cutoff time.Time) (int, error)

	CreateCopyJob(ctx context.Context, j CopyJob) error
	// UpdateCopyJob saves the state, the counters, the error and the finish time of a job (ErrNotFound when unknown).
	UpdateCopyJob(ctx context.Context, j CopyJob) error
	GetCopyJob(ctx context.Context, id string) (CopyJob, error) // ErrNotFound
	// ListCopyJobs returns the newest jobs first, at most limit.
	ListCopyJobs(ctx context.Context, limit int) ([]CopyJob, error)
	// UnfinishedCopyJobs returns the jobs still queued or running (the ones a restart interrupted), oldest first.
	UnfinishedCopyJobs(ctx context.Context) ([]CopyJob, error)
	// PruneCopyJobs drops the finished jobs that ended before the cutoff.
	PruneCopyJobs(ctx context.Context, cutoff time.Time) (int, error)

	// RememberNonce records the nonce of a verified signature until expires and reports false when it was already
	// recorded (a replay).
	RememberNonce(ctx context.Context, keyID, nonce string, expires time.Time) (fresh bool, err error)
	// PruneNonces drops the nonces expired before now.
	PruneNonces(ctx context.Context, now time.Time) (int, error)
}

// NodeChange is one entry of the change log of a space (per-space database).
type NodeChange struct {
	Seq        int64
	NodeUUID   string
	Kind       string
	Name       string
	OldName    string // "" for an insert
	ParentUUID string // "" when unknown
	OldParent  string // "" for an insert
	Op         string // ChangePut or ChangeDelete
	At         time.Time
}

// Change operations.
const (
	ChangePut    = "put"
	ChangeDelete = "delete"
)

// ChangeStore is the change log of the nodes of one space. It only records once enabled (a space nobody shares
// pays nothing).
type ChangeStore interface {
	// EnableChangeLog turns the recording on (idempotent).
	EnableChangeLog(ctx context.Context) error
	// LastChangeSeq returns the sequence number of the newest entry (0 when none).
	LastChangeSeq(ctx context.Context) (int64, error)
	// ChangesSince returns up to limit entries after seq, oldest first, and whether the log was pruned past seq
	// (the caller missed entries and must resynchronize).
	ChangesSince(ctx context.Context, seq int64, limit int) (changes []NodeChange, pruned bool, err error)
	// PruneChanges drops the entries older than the cutoff.
	PruneChanges(ctx context.Context, cutoff time.Time) (int, error)
}
