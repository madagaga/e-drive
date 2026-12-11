// Package links implements the public links: creation and management by the owner, and the resolution of a
// token into the file or folder it exposes, with every restriction (expiry, quota, password, scope).
//
// A link is bound to a node uuid, not to a path, so it survives a rename or a move. Only the SHA-256 of the
// token is stored: the full URL is shown once, when the link is created or its token is replaced.
package links

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"e-drive/internal/auth"
	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
)

const (
	// DefaultMaxDays is the longest validity of a link (90 days by default, adjustable).
	DefaultMaxDays = 90
	// TokenLen is the length of a token: 24 random bytes (192 bits) in unpadded base64url.
	TokenLen = 32
	// GrantTTL is how long the cookie issued after a correct password stays valid.
	GrantTTL = 2 * time.Hour

	MinPasswordLen = 8
	MaxPasswordLen = 256
)

// Hasher hashes and verifies link passwords (Argon2id, the account's hasher).
type Hasher interface {
	HashSecret(ctx context.Context, secret string) (string, error)
	VerifySecret(ctx context.Context, secret, encoded string) (bool, error)
}

// FileOpener opens a file of a space for reading.
type FileOpener interface {
	OpenFile(ctx context.Context, spaceID, logicalPath string) (domain.FileContent, error)
}

// Config groups the dependencies of a Service.
type Config struct {
	Store  domain.LinkStore
	Spaces domain.SpaceStore
	Nodes  domain.NodeStores
	Files  FileOpener
	Hasher Hasher
	Log    *slog.Logger
	// Now is the clock (time.Now when nil).
	Now func() time.Time
	// MaxDays is the longest validity of a link (DefaultMaxDays when 0).
	MaxDays int
	// MaxDaysFn, when set, supplies the value at the time it is used (it can change while the server runs) and
	// replaces MaxDays.
	MaxDaysFn func() int
}

// Service implements the link use cases.
type Service struct {
	cfg Config
	key []byte // signs the grant cookies; regenerated at each start (visitors enter the password again)

	perIP   *auth.Limiter // failed passwords per link and client address
	perLink *auth.Limiter // failed passwords per link, from anywhere (distributed guessing)
}

// New builds a Service.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.MaxDays <= 0 {
		cfg.MaxDays = DefaultMaxDays
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic("links: random key: " + err.Error()) // no entropy: cannot run safely
	}
	perLink := auth.NewLimiter(cfg.Now)
	perLink.Threshold = 40
	return &Service{cfg: cfg, key: key, perIP: auth.NewLimiter(cfg.Now), perLink: perLink}
}

// MaxDays returns the longest validity of a link.
func (s *Service) MaxDays() int {
	if s.cfg.MaxDaysFn != nil {
		if n := s.cfg.MaxDaysFn(); n > 0 {
			return n
		}
		return DefaultMaxDays
	}
	return s.cfg.MaxDays
}

// ---- Owner side -------------------------------------------------------------------------------

// CreateRequest describes a new link.
type CreateRequest struct {
	SpaceID  string
	NodeUUID string
	// Password protects the link; "" for none.
	Password string
	// ExpiresAt is mandatory and at most MaxDays from now.
	ExpiresAt time.Time
	// MaxDownloads is the quota of downloads (0 = unlimited).
	MaxDownloads  int
	AllowDownload bool
	// AllowFederation lets another e-drive claim the link (it cannot be combined with a password); Role is what
	// that instance may then do: domain.RoleViewer (default) or domain.RoleEditor.
	AllowFederation bool
	Role            string
}

// UpdateRequest changes a link; nil fields are left alone.
type UpdateRequest struct {
	ExpiresAt     *time.Time
	MaxDownloads  *int
	Password      *string // "" removes the password
	AllowDownload *bool
	// AllowFederation and Role change the federation options of a link that was not claimed yet.
	AllowFederation *bool
	Role            *string
}

// View is a link as the owner sees it.
type View struct {
	domain.Link
	Status string
	// Path is the current logical path of the target ("" when it no longer exists).
	Path string
}

func newToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken returns the stored form of a token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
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

func validPassword(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < MinPasswordLen || n > MaxPasswordLen || strings.ContainsFunc(pw, unicode.IsControl) {
		return fmt.Errorf("link password must be %d-%d printable characters: %w", MinPasswordLen, MaxPasswordLen, domain.ErrInvalid)
	}
	return nil
}

func (s *Service) checkExpiry(t time.Time) error {
	now := s.cfg.Now()
	if !t.After(now) {
		return fmt.Errorf("the expiry date must be in the future: %w", domain.ErrInvalid)
	}
	if maxDays := s.MaxDays(); t.After(now.Add(time.Duration(maxDays) * 24 * time.Hour)) {
		return fmt.Errorf("a link cannot be valid for more than %d days: %w", maxDays, domain.ErrInvalid)
	}
	return nil
}

// target finds the live node of (spaceID, nodeUUID) and its logical path.
func (s *Service) target(ctx context.Context, spaceID, nodeUUID string) (domain.Space, domain.NodeStore, domain.Node, string, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return sp, nil, domain.Node{}, "", err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return sp, nil, domain.Node{}, "", err
	}
	n, p, err := ns.NodeByUUID(ctx, nodeUUID)
	return sp, ns, n, p, err
}

// Create makes a link and returns it with its token, which cannot be read again.
func (s *Service) Create(ctx context.Context, req CreateRequest) (View, string, error) {
	if err := s.checkExpiry(req.ExpiresAt); err != nil {
		return View{}, "", err
	}
	if req.MaxDownloads < 0 || req.MaxDownloads > 1_000_000 {
		return View{}, "", fmt.Errorf("max downloads must be between 0 (unlimited) and 1000000: %w", domain.ErrInvalid)
	}
	if req.Role == "" {
		req.Role = domain.RoleViewer
	}
	if !domain.ValidRole(req.Role) {
		return View{}, "", fmt.Errorf("role must be %q or %q: %w", domain.RoleViewer, domain.RoleEditor, domain.ErrInvalid)
	}
	if req.AllowFederation && req.Password != "" {
		return View{}, "", fmt.Errorf("a link protected by a password cannot be added to an e-drive: %w", domain.ErrInvalid)
	}
	_, _, node, p, err := s.target(ctx, req.SpaceID, req.NodeUUID)
	if err != nil {
		return View{}, "", err
	}
	if p == "" {
		return View{}, "", fmt.Errorf("the root of a space cannot be shared: %w", domain.ErrInvalid)
	}
	l := domain.Link{
		SpaceID: req.SpaceID, NodeUUID: node.UUID, Kind: node.Kind, Name: node.Name, ExpiresAt: req.ExpiresAt.UTC(),
		MaxDownloads: req.MaxDownloads, AllowDownload: req.AllowDownload, CreatedAt: s.cfg.Now().UTC(),
		AllowFederation: req.AllowFederation, Role: req.Role,
	}
	if req.Password != "" {
		if err := validPassword(req.Password); err != nil {
			return View{}, "", err
		}
		if l.PasswordHash, err = s.cfg.Hasher.HashSecret(ctx, req.Password); err != nil {
			return View{}, "", fmt.Errorf("hash link password: %w", err)
		}
	}
	if l.ID, err = newID(); err != nil {
		return View{}, "", err
	}
	token, err := newToken()
	if err != nil {
		return View{}, "", err
	}
	l.TokenHash = HashToken(token)
	if err := s.cfg.Store.CreateLink(ctx, l); err != nil {
		return View{}, "", err
	}
	return View{Link: l, Status: domain.LinkActive, Path: p}, token, nil
}

// List returns every link of the owner, newest first, with its state and the current path of its target.
func (s *Service) List(ctx context.Context) ([]View, error) {
	all, err := s.cfg.Store.ListLinks(ctx)
	if err != nil {
		return nil, err
	}
	now := s.cfg.Now()
	out := make([]View, 0, len(all))
	for _, l := range all {
		out = append(out, s.view(ctx, l, now))
	}
	return out, nil
}

func (s *Service) view(ctx context.Context, l domain.Link, now time.Time) View {
	v := View{Link: l, Status: l.Status(now)}
	if _, _, n, p, err := s.target(ctx, l.SpaceID, l.NodeUUID); err == nil {
		v.Path, v.Name = p, n.Name
	} else if v.Status == domain.LinkActive {
		v.Status = domain.LinkBroken
	}
	return v
}

// Get returns one link (domain.ErrNotFound when unknown).
func (s *Service) Get(ctx context.Context, id string) (View, error) {
	l, err := s.cfg.Store.LinkByID(ctx, id)
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, l, s.cfg.Now()), nil
}

// Update changes the options of a link. A new password replaces the old one; an empty one removes it.
func (s *Service) Update(ctx context.Context, id string, req UpdateRequest) (View, error) {
	var p domain.LinkPatch
	if req.AllowFederation != nil || req.Role != nil {
		cur, err := s.cfg.Store.LinkByID(ctx, id)
		if err != nil {
			return View{}, err
		}
		if cur.ClaimedAt != nil {
			return View{}, fmt.Errorf("the link was already added to an e-drive: %w", domain.ErrConflict)
		}
		if req.Role != nil && !domain.ValidRole(*req.Role) {
			return View{}, fmt.Errorf("role must be %q or %q: %w", domain.RoleViewer, domain.RoleEditor, domain.ErrInvalid)
		}
		fed := cur.AllowFederation
		if req.AllowFederation != nil {
			fed = *req.AllowFederation
		}
		hasPw := cur.PasswordHash != ""
		if req.Password != nil {
			hasPw = *req.Password != ""
		}
		if fed && hasPw {
			return View{}, fmt.Errorf("a link protected by a password cannot be added to an e-drive: %w", domain.ErrInvalid)
		}
		p.AllowFederation, p.Role = req.AllowFederation, req.Role
	} else if req.Password != nil && *req.Password != "" {
		cur, err := s.cfg.Store.LinkByID(ctx, id)
		if err != nil {
			return View{}, err
		}
		if cur.AllowFederation {
			return View{}, fmt.Errorf("a link that can be added to an e-drive cannot have a password: %w", domain.ErrInvalid)
		}
	}
	if req.ExpiresAt != nil {
		if err := s.checkExpiry(*req.ExpiresAt); err != nil {
			return View{}, err
		}
		t := req.ExpiresAt.UTC()
		p.ExpiresAt = &t
	}
	if req.MaxDownloads != nil {
		if *req.MaxDownloads < 0 || *req.MaxDownloads > 1_000_000 {
			return View{}, fmt.Errorf("max downloads must be between 0 (unlimited) and 1000000: %w", domain.ErrInvalid)
		}
		p.MaxDownloads = req.MaxDownloads
	}
	if req.Password != nil {
		h := ""
		if *req.Password != "" {
			if err := validPassword(*req.Password); err != nil {
				return View{}, err
			}
			var err error
			if h, err = s.cfg.Hasher.HashSecret(ctx, *req.Password); err != nil {
				return View{}, fmt.Errorf("hash link password: %w", err)
			}
		}
		p.PasswordHash = &h
	}
	p.AllowDownload = req.AllowDownload
	l, err := s.cfg.Store.UpdateLink(ctx, id, p)
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, l, s.cfg.Now()), nil
}

// Revoke kills a link for good (idempotent; the row stays in the list until it is purged).
func (s *Service) Revoke(ctx context.Context, id string) error {
	return s.cfg.Store.RevokeLink(ctx, id, s.cfg.Now())
}

// Rotate gives the link a new token: the old URL stops working at once, the options are kept and the
// downloads are not reset. A revoked link is not revived (domain.ErrConflict).
func (s *Service) Rotate(ctx context.Context, id string) (View, string, error) {
	l, err := s.cfg.Store.LinkByID(ctx, id)
	if err != nil {
		return View{}, "", err
	}
	if l.RevokedAt != nil {
		return View{}, "", fmt.Errorf("the link is revoked: %w", domain.ErrConflict)
	}
	if l.ClaimedAt != nil {
		return View{}, "", fmt.Errorf("the link was added to an e-drive: %w", domain.ErrConflict)
	}
	token, err := newToken()
	if err != nil {
		return View{}, "", err
	}
	if err := s.cfg.Store.SetLinkToken(ctx, id, HashToken(token)); err != nil {
		return View{}, "", err
	}
	l.TokenHash = HashToken(token)
	return s.view(ctx, l, s.cfg.Now()), token, nil
}

// Purge deletes the links that ended (revoked or expired) before the cutoff.
func (s *Service) Purge(ctx context.Context, cutoff time.Time) (int, error) {
	return s.cfg.Store.PurgeLinks(ctx, cutoff)
}

// ---- Visitor side -----------------------------------------------------------------------------

// Access is a usable link with its live target. It is only valid for the request that opened it.
type Access struct {
	Link domain.Link
	Node domain.Node // the shared file or folder
	Path string      // its current logical path in the space
	ns   domain.NodeStore
}

// Open resolves a token. Every reason why a link cannot be used (unknown token, revoked, expired, quota used
// up, target trashed or deleted, space unavailable) gives the same domain.ErrLinkGone, so that a visitor
// learns nothing from the failure. Other errors are internal.
func (s *Service) Open(ctx context.Context, token string) (*Access, error) {
	if len(token) != TokenLen {
		return nil, domain.ErrLinkGone
	}
	l, err := s.cfg.Store.LinkByTokenHash(ctx, HashToken(token))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrLinkGone
	}
	if err != nil {
		return nil, err
	}
	if l.Status(s.cfg.Now()) != domain.LinkActive {
		return nil, domain.ErrLinkGone
	}
	_, ns, n, p, err := s.target(ctx, l.SpaceID, l.NodeUUID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrLinkGone
	}
	if err != nil {
		return nil, err
	}
	if p == "" || n.Kind != l.Kind {
		return nil, domain.ErrLinkGone
	}
	return &Access{Link: l, Node: n, Path: p, ns: ns}, nil
}

// NeedsPassword reports whether the visitor must prove the password before seeing anything.
func (a *Access) NeedsPassword() bool { return a.Link.PasswordHash != "" }

// ErrBadPassword is returned by Unlock for a wrong password.
var ErrBadPassword = errors.New("wrong password")

// Unlock checks a password attempt. Failures are limited per link and client address, and, more loosely,
// per link overall; a locked key answers *auth.RateLimitedError without even hashing.
func (s *Service) Unlock(ctx context.Context, a *Access, ip, password string) error {
	ipKey := "link:" + a.Link.ID + "|" + ip
	linkKey := "link:" + a.Link.ID
	if wait := max(s.perIP.Check(ipKey), s.perLink.Check(linkKey)); wait > 0 {
		return &auth.RateLimitedError{RetryAfter: wait}
	}
	ok, err := s.cfg.Hasher.VerifySecret(ctx, password, a.Link.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify link password: %w", err)
	}
	if !ok {
		s.perIP.Fail(ipKey)
		s.perLink.Fail(linkKey)
		return ErrBadPassword
	}
	s.perIP.Reset(ipKey)
	return nil
}

func (s *Service) grantMAC(l domain.Link, exp int64) []byte {
	m := hmac.New(sha256.New, s.key)
	// The password hash is part of the input: changing the password ends every grant.
	ph := sha256.Sum256([]byte(l.PasswordHash))
	fmt.Fprintf(m, "grant|%s|%s|%x|%d", l.ID, l.TokenHash, ph[:8], exp)
	return m.Sum(nil)
}

// Grant returns the value of the cookie that proves the password of l, and when it expires.
func (s *Service) Grant(l domain.Link) (string, time.Time) {
	exp := s.cfg.Now().Add(GrantTTL)
	return strconv.FormatInt(exp.Unix(), 10) + "." + hex.EncodeToString(s.grantMAC(l, exp.Unix())), exp
}

// Granted reports whether a cookie value was issued by Grant for this very link (same id, token and
// password) and has not expired. A value issued for another link never validates.
func (s *Service) Granted(l domain.Link, value string) bool {
	if l.PasswordHash == "" {
		return true
	}
	expStr, macHex, ok := strings.Cut(value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !s.cfg.Now().Before(time.Unix(exp, 0)) {
		return false
	}
	got, err := hex.DecodeString(macHex)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, s.grantMAC(l, exp)) == 1
}

// Entry is one file or folder reachable through a link.
type Entry struct {
	Node domain.Node
	// Path is its logical path in the space.
	Path string
	// Rel is its path inside the shared folder ("" for the shared target itself), slash-separated.
	Rel string
}

// CleanRel validates a path relative to the shared folder. It rejects anything that could leave the folder
// (".." and "." elements, backslashes, NUL, absolute paths with a drive) and the reserved names, and returns
// the segments. "" and "/" are the folder itself.
func CleanRel(rel string) ([]string, error) {
	if strings.ContainsRune(rel, 0) || strings.Contains(rel, `\`) || !utf8.ValidString(rel) {
		return nil, domain.ErrNotFound
	}
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return nil, nil
	}
	segs := strings.Split(rel, "/")
	for _, sg := range segs {
		if sg == "" || sg == "." || sg == ".." || sg == scan.VaultDir || strings.HasPrefix(sg, storage.TempPrefix) {
			return nil, domain.ErrNotFound
		}
	}
	return segs, nil
}

// Resolve finds what rel designates inside the shared target. The walk starts at the shared node and only
// descends through its children, so nothing outside the shared folder can be reached. A file link only has
// itself (rel must be empty). Unknown or hidden entries give domain.ErrNotFound.
func (s *Service) Resolve(ctx context.Context, a *Access, rel string) (Entry, error) {
	segs, err := CleanRel(rel)
	if err != nil {
		return Entry{}, fmt.Errorf("path: %w", err)
	}
	if len(segs) == 0 {
		return Entry{Node: a.Node, Path: a.Path}, nil
	}
	if a.Node.Kind != domain.KindFolder {
		return Entry{}, fmt.Errorf("path: %w", domain.ErrNotFound)
	}
	cur := a.Node
	for _, sg := range segs {
		if cur.Kind != domain.KindFolder {
			return Entry{}, fmt.Errorf("path: %w", domain.ErrNotFound)
		}
		next, err := a.ns.GetChild(ctx, cur.ID, sg)
		if err != nil {
			return Entry{}, fmt.Errorf("path: %w", err)
		}
		if next.MissingSince != nil {
			return Entry{}, fmt.Errorf("path: %w", domain.ErrNotFound)
		}
		cur = next
	}
	return Entry{Node: cur, Path: path.Join(a.Path, path.Join(segs...)), Rel: strings.Join(segs, "/")}, nil
}

// Children lists the visible children of a folder of the link (read-only, indexed entries only).
func (s *Service) Children(ctx context.Context, a *Access, dir Entry) ([]Entry, error) {
	if dir.Node.Kind != domain.KindFolder {
		return nil, fmt.Errorf("not a folder: %w", domain.ErrNotFound)
	}
	nodes, err := a.ns.ListChildren(ctx, dir.Node.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(nodes))
	for _, n := range nodes {
		if n.Name == scan.VaultDir || strings.HasPrefix(n.Name, storage.TempPrefix) {
			continue
		}
		out = append(out, Entry{Node: n, Path: path.Join(dir.Path, n.Name), Rel: path.Join(dir.Rel, n.Name)})
	}
	return out, nil
}

// OpenFile opens the content of a file entry.
func (s *Service) OpenFile(ctx context.Context, a *Access, e Entry) (domain.FileContent, error) {
	if e.Node.Kind != domain.KindFile {
		return domain.FileContent{}, fmt.Errorf("not a file: %w", domain.ErrNotFound)
	}
	return s.cfg.Files.OpenFile(ctx, a.Link.SpaceID, "/"+e.Path)
}

// ClaimDownload counts one download against the quota, atomically. domain.ErrLinkGone when the quota is
// used up (or the link ended meanwhile).
func (s *Service) ClaimDownload(ctx context.Context, a *Access) error {
	ok, err := s.cfg.Store.ClaimDownload(ctx, a.Link.ID, s.cfg.Now())
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrLinkGone
	}
	return nil
}

// Touch records an access to the link.
func (s *Service) Touch(ctx context.Context, a *Access) {
	if err := s.cfg.Store.TouchLink(ctx, a.Link.ID, s.cfg.Now()); err != nil {
		s.cfg.Log.Warn("cannot record link access", "err", err)
	}
}
