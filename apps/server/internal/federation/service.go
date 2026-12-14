package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/space"
)

// ProtocolVersion is what /.well-known/edrive announces.
const ProtocolVersion = "edrive-fed/1"

// Files is the write and read path of the spaces (the space service).
type Files interface {
	OpenFile(ctx context.Context, spaceID, p string) (domain.FileContent, error)
	Mkdir(ctx context.Context, spaceID, parentPath, name string, allowCaseCollision bool) (domain.Node, error)
	Move(ctx context.Context, spaceID string, req space.MoveRequest) (space.MoveResult, error)
	Trash(ctx context.Context, spaceID, p string) (domain.TrashItem, error)
	Ingest(ctx context.Context, req space.IngestRequest) (space.IngestResult, error)
	ValidateUploadOnConflict(ctx context.Context, spaceID, parentPath, filename string, allowCaseCollision bool, onConflict string) error
}

// Media produces the derivatives served to the peers.
type Media interface {
	Thumbnail(ctx context.Context, spaceID, nodeUUID string) (domain.Thumb, error)
	Large(ctx context.Context, spaceID, nodeUUID string) (domain.Thumb, error)
}

// Dest is where "Copy to my e-drive" writes: the spaces of this instance.
type Dest interface {
	// Check verifies that the space exists, is active and (when write) is not read-only.
	Check(ctx context.Context, spaceID string, write bool) error
	EnsureDir(ctx context.Context, spaceID, rel string) error
	Ingest(ctx context.Context, spaceID, folder, name, src string, mod time.Time) error
	// FilesOfSize lists the logical paths of the files of that size already in the space.
	FilesOfSize(ctx context.Context, spaceID string, size int64) ([]string, error)
	HashFile(ctx context.Context, spaceID, p string, size int64) (string, error)
}

// Config groups the dependencies of a Service.
type Config struct {
	Store    domain.FederationStore
	Links    domain.LinkStore
	Spaces   domain.SpaceStore
	Nodes    domain.NodeStores
	Files    Files
	Media    Media // optional
	Dest     Dest  // optional: enables "Copy to my e-drive"
	Profiles domain.ProfileStore
	// Instance returns the id of this instance.
	Instance func(ctx context.Context) (string, error)
	Notify   domain.Notifier
	Audit    *audit.Log
	Log      *slog.Logger
	Now      func() time.Time
	// AllowHTTP accepts plain http addresses of other instances (local development and tests; https otherwise).
	AllowHTTP bool
	// HTTPClient reaches the other instances (a default client with timeouts when nil).
	HTTPClient *http.Client
	// StateDir holds the caches (thumbnails of remote disks) and the temporary files of the copies.
	StateDir string
}

// Service implements both sides of the protocol: the issuer (claims, grants, the /fed/v1 API) and the recipient
// (remote disks, copies, releases).
type Service struct {
	cfg      Config
	signer   Signer
	pub      ed25519.PublicKey
	instance string
	Verifier *Verifier

	initOnce sync.Once
	initErr  error

	upMu    sync.Mutex
	uploads map[string]http.Handler // tus handlers by grant id

	jobs jobRegistry
	seen sync.Map // remote disk id -> last time its health was written
}

// New builds a Service. The key pair and the instance id are loaded on first use.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{
			Timeout: 0, // per-call contexts bound each call: downloads may be long
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse // a signed request is never replayed to another address
			},
		}
	}
	s := &Service{cfg: cfg, uploads: map[string]http.Handler{}}
	s.Verifier = &Verifier{Now: cfg.Now, Audience: func() string { return s.instance }, Nonces: cfg.Store}
	return s
}

func (s *Service) now() time.Time { return s.cfg.Now() }

// init loads the identity once.
func (s *Service) init(ctx context.Context) error {
	s.initOnce.Do(func() {
		priv, pub, err := s.cfg.Store.Identity(ctx)
		if err != nil {
			s.initErr = err
			return
		}
		id, err := s.cfg.Instance(ctx)
		if err != nil {
			s.initErr = err
			return
		}
		s.instance, s.pub = id, ed25519.PublicKey(pub)
		s.signer = Signer{ID: id, Priv: ed25519.PrivateKey(priv), Now: s.cfg.Now}
	})
	if s.initErr != nil {
		// Do not stay broken for good on a transient failure.
		err := s.initErr
		s.initOnce, s.initErr = sync.Once{}, nil
		return fmt.Errorf("load federation identity: %w", err)
	}
	return nil
}

// InstanceID returns the id of this instance.
func (s *Service) InstanceID(ctx context.Context) (string, error) {
	if err := s.init(ctx); err != nil {
		return "", err
	}
	return s.instance, nil
}

// WellKnown is the unsigned document served at /.well-known/edrive.
type WellKnown struct {
	Protocol   string `json:"protocol"`
	InstanceID string `json:"instance_id"`
	PublicKey  string `json:"public_key"`
	BaseURL    string `json:"base_url"`
	Name       string `json:"name,omitempty"`
}

// WellKnown describes this instance; baseURL is the origin the caller used.
func (s *Service) WellKnown(ctx context.Context, baseURL string) (WellKnown, error) {
	if err := s.init(ctx); err != nil {
		return WellKnown{}, err
	}
	return WellKnown{
		Protocol: ProtocolVersion, InstanceID: s.instance, PublicKey: base64.StdEncoding.EncodeToString(s.pub),
		BaseURL: baseURL, Name: s.displayName(ctx),
	}, nil
}

func (s *Service) displayName(ctx context.Context) string {
	if s.cfg.Profiles != nil {
		if p, err := s.cfg.Profiles.Profile(ctx); err == nil && p.DisplayName != "" {
			return p.DisplayName
		}
	}
	return ""
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// Version is the opaque version of a node, the value of If-Match: it changes when the content, the name or the
// place of the node change.
func Version(n domain.Node) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%d|%s|%s", n.UUID, n.Size, n.Mtime.UnixNano(), n.UpdatedAt.UTC().Format(time.RFC3339Nano), n.Name))
	return hex.EncodeToString(sum[:8])
}

// KeyOf returns the pinned key of an instance (the lookup of the verifier).
func (s *Service) KeyOf(ctx context.Context, instanceID string) (ed25519.PublicKey, error) {
	p, err := s.cfg.Store.GetPeer(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(p.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("bad pinned key")
	}
	return ed25519.PublicKey(raw), nil
}

func (s *Service) notify(ctx context.Context, n domain.Notification) {
	if s.cfg.Notify != nil {
		s.cfg.Notify(ctx, n)
	}
}

func (s *Service) audit(ctx context.Context, e audit.Event) {
	if s.cfg.Audit != nil {
		s.cfg.Audit.Record(ctx, e)
	}
}
