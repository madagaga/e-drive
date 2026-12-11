package federation

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/links"
	"e-drive/internal/scan"
	"e-drive/internal/space"
	"e-drive/internal/storage"
)

// ---- Verification -----------------------------------------------------------------------------

// VerifyRequest checks the signature of an incoming request against the key pinned for its keyid.
func (s *Service) VerifyRequest(ctx context.Context, r *http.Request, body []byte) (string, error) {
	if err := s.init(ctx); err != nil {
		return "", err
	}
	return s.Verifier.Verify(ctx, r, body, s.KeyOf)
}

// ClaimRequest is the body of POST /fed/v1/claim.
type ClaimRequest struct {
	Token       string `json:"token"`
	InstanceID  string `json:"instance_id"`
	InstanceURL string `json:"instance_url"`
	PublicKey   string `json:"public_key"`
	DisplayName string `json:"display_name"`
}

// ClaimResult is the answer of a claim.
type ClaimResult struct {
	GrantID    string `json:"grant_id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Role       string `json:"role"`
	IssuerName string `json:"issuer_name,omitempty"`
}

// VerifyClaim checks the signature of a claim: the only request signed by a key that is not pinned yet, so the key
// is the one the body announces (the body is covered by the signature).
func (s *Service) VerifyClaim(ctx context.Context, r *http.Request, body []byte, req ClaimRequest) error {
	if err := s.init(ctx); err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(req.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return fmt.Errorf("public key: %w", domain.ErrInvalid)
	}
	id, err := s.Verifier.Verify(ctx, r, body, func(ctx context.Context, instanceID string) (ed25519.PublicKey, error) {
		if instanceID != req.InstanceID {
			return nil, errors.New("keyid is not the claiming instance")
		}
		return ed25519.PublicKey(raw), nil
	})
	if err != nil {
		return err
	}
	if id != req.InstanceID {
		return bad("keyid mismatch")
	}
	return nil
}

func validInstanceID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '-') {
			return false
		}
	}
	return true
}

// Claim consumes a public link on behalf of a peer instance and creates the grant. Every reason why the link
// cannot be claimed gives domain.ErrLinkGone.
func (s *Service) Claim(ctx context.Context, req ClaimRequest, ip string) (ClaimResult, error) {
	if err := s.init(ctx); err != nil {
		return ClaimResult{}, err
	}
	if !validInstanceID(req.InstanceID) || req.InstanceID == s.instance {
		return ClaimResult{}, fmt.Errorf("instance id: %w", domain.ErrInvalid)
	}
	if u, err := url.Parse(req.InstanceURL); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ClaimResult{}, fmt.Errorf("instance url: %w", domain.ErrInvalid)
	}
	if len(req.DisplayName) > 120 {
		req.DisplayName = req.DisplayName[:120]
	}
	if len(req.Token) != links.TokenLen {
		return ClaimResult{}, domain.ErrLinkGone
	}
	l, err := s.cfg.Links.LinkByTokenHash(ctx, links.HashToken(req.Token))
	if errors.Is(err, domain.ErrNotFound) {
		return ClaimResult{}, domain.ErrLinkGone
	}
	if err != nil {
		return ClaimResult{}, err
	}
	peer := domain.Peer{InstanceID: req.InstanceID, BaseURL: strings.TrimRight(req.InstanceURL, "/"), PublicKey: req.PublicKey, DisplayName: req.DisplayName}
	// A retry by the instance that already claimed the link gets its grant back (the answer may have been lost).
	if l.ClaimedAt != nil && l.ClaimedBy == req.InstanceID {
		grants, err := s.cfg.Store.ListGrants(ctx)
		if err != nil {
			return ClaimResult{}, err
		}
		for _, g := range grants {
			if g.LinkID == l.ID && g.PeerID == req.InstanceID && g.Live(s.now()) {
				return ClaimResult{GrantID: g.ID, Name: g.Name, Kind: g.Kind, Role: g.Role, IssuerName: s.displayName(ctx)}, nil
			}
		}
		return ClaimResult{}, domain.ErrLinkGone
	}
	if !l.AllowFederation || l.PasswordHash != "" || l.Status(s.now()) != domain.LinkActive {
		return ClaimResult{}, domain.ErrLinkGone
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, l.SpaceID)
	if err != nil {
		return ClaimResult{}, domain.ErrLinkGone
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return ClaimResult{}, err
	}
	node, p, err := ns.NodeByUUID(ctx, l.NodeUUID)
	if err != nil || p == "" || node.Kind != l.Kind {
		return ClaimResult{}, domain.ErrLinkGone
	}
	// From now on the space records its changes, which feed the changes endpoint.
	if err := ns.EnableChangeLog(ctx); err != nil {
		return ClaimResult{}, err
	}
	id, err := newID()
	if err != nil {
		return ClaimResult{}, err
	}
	g := domain.PeerGrant{ID: id, SpaceID: l.SpaceID, NodeUUID: l.NodeUUID, Kind: l.Kind, Name: node.Name, Role: l.RoleOrDefault()}
	if _, err := s.cfg.Store.ClaimLink(ctx, l.ID, peer, g, s.now()); err != nil {
		return ClaimResult{}, err
	}
	name := peerLabel(peer)
	s.audit(ctx, audit.Event{
		Actor: "peer:" + peer.InstanceID, IP: ip, Action: "fed.claim", SpaceID: l.SpaceID, NodeUUID: l.NodeUUID, Path: "/" + p,
		Details: map[string]any{"grant_id": id, "link_id": l.ID, "peer": name, "role": g.Role},
	})
	s.notify(ctx, domain.Notification{
		Kind: "federation.claimed", Severity: domain.SeverityInfo, Code: "federation.claimed",
		Params: map[string]any{"peer": name, "name": node.Name},
		Title:  "Share added to another e-drive",
		Body:   fmt.Sprintf("%s added %s to their e-drive.", name, node.Name),
		Link:   "/settings/links",
	})
	return ClaimResult{GrantID: id, Name: node.Name, Kind: node.Kind, Role: g.Role, IssuerName: s.displayName(ctx)}, nil
}

func peerLabel(p domain.Peer) string {
	if p.DisplayName != "" {
		return p.DisplayName
	}
	if u, err := url.Parse(p.BaseURL); err == nil && u.Host != "" {
		return u.Host
	}
	return p.InstanceID
}

// ---- Grants -------------------------------------------------------------------------------------

// ErrForbiddenRole is returned when a viewer tries to write (HTTP 403, code read_only_share).
var ErrForbiddenRole = errors.New("this share is read-only")

// Authorize returns the live grant of the peer and records the request (last_seen_at). Unknown grants, grants of
// another peer and ended grants all give domain.ErrGrantEnded, so that nothing leaks about their existence.
func (s *Service) Authorize(ctx context.Context, grantID, peerID string) (domain.PeerGrant, error) {
	g, err := s.cfg.Store.GetGrant(ctx, grantID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && g.PeerID != peerID) {
		return g, domain.ErrGrantEnded
	}
	if err != nil {
		return g, err
	}
	if !g.Live(s.now()) {
		if g.EndedReason == "" { // lazily record the expiry
			if _, err := s.cfg.Store.EndGrant(ctx, g.ID, domain.GrantExpired, s.now()); err != nil {
				s.cfg.Log.Warn("cannot record the expiry of a grant", "grant", g.ID, "err", err)
			}
		}
		return g, domain.ErrGrantEnded
	}
	if err := s.cfg.Store.TouchGrant(ctx, g.ID, s.now()); err != nil {
		s.cfg.Log.Warn("cannot record the use of a grant", "grant", g.ID, "err", err)
	}
	return g, nil
}

// scope is the shared node of a grant, resolved against the live index.
type scope struct {
	g    domain.PeerGrant
	ns   domain.NodeStore
	node domain.Node
	path string // logical path of the shared node, without leading slash
}

func (s *Service) scopeOf(ctx context.Context, g domain.PeerGrant) (scope, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, g.SpaceID)
	if err != nil {
		return scope{}, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return scope{}, err
	}
	n, p, err := ns.NodeByUUID(ctx, g.NodeUUID)
	if err != nil {
		return scope{}, fmt.Errorf("shared item: %w", err)
	}
	if p == "" || n.Kind != g.Kind {
		return scope{}, fmt.Errorf("shared item: %w", domain.ErrNotFound)
	}
	return scope{g: g, ns: ns, node: n, path: p}, nil
}

// Entry is one file or folder of a share.
type Entry struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Mtime    string `json:"mtime"`
	UUID     string `json:"uuid"`
	Version  string `json:"version"`
	HasThumb bool   `json:"has_thumb"`
	Hash     string `json:"hash,omitempty"`
}

type resolved struct {
	node domain.Node
	path string // logical path in the space
	rel  string // path inside the share
}

func toEntry(n domain.Node) Entry {
	e := Entry{Name: n.Name, Kind: n.Kind, Size: n.Size, Mtime: n.Mtime.UTC().Format(time.RFC3339Nano), UUID: n.UUID, Version: Version(n)}
	if n.Kind == domain.KindFile {
		_, _, e.HasThumb = domain.MediaTypeOf(n.Name)
		if n.ContentHash != nil {
			e.Hash = *n.ContentHash
		}
	} else {
		e.Size = 0
	}
	return e
}

// resolve finds what rel designates inside the share, walking down from the shared node only: nothing outside it can
// be reached.
func (sc scope) resolve(ctx context.Context, rel string) (resolved, error) {
	segs, err := links.CleanRel(rel)
	if err != nil {
		return resolved{}, fmt.Errorf("path: %w", err)
	}
	if len(segs) == 0 {
		return resolved{node: sc.node, path: sc.path}, nil
	}
	cur := sc.node
	for _, sg := range segs {
		if cur.Kind != domain.KindFolder {
			return resolved{}, fmt.Errorf("path: %w", domain.ErrNotFound)
		}
		next, err := sc.ns.GetChild(ctx, cur.ID, sg)
		if err != nil {
			return resolved{}, fmt.Errorf("path: %w", err)
		}
		if next.MissingSince != nil {
			return resolved{}, fmt.Errorf("path: %w", domain.ErrNotFound)
		}
		cur = next
	}
	return resolved{node: cur, path: path.Join(sc.path, path.Join(segs...)), rel: strings.Join(segs, "/")}, nil
}

func (sc scope) writable() error {
	if sc.g.Role != domain.RoleEditor {
		return ErrForbiddenRole
	}
	return nil
}

// Listing is the answer of the list endpoint.
type Listing struct {
	Node    Entry   `json:"node"`
	Role    string  `json:"role"`
	Entries []Entry `json:"entries"`
}

// List describes the node at rel and, for a folder, its children.
func (s *Service) List(ctx context.Context, g domain.PeerGrant, rel string) (Listing, error) {
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return Listing{}, err
	}
	r, err := sc.resolve(ctx, rel)
	if err != nil {
		return Listing{}, err
	}
	out := Listing{Node: toEntry(r.node), Role: g.Role, Entries: []Entry{}}
	if r.rel == "" {
		out.Node.Name = r.node.Name
	}
	if r.node.Kind == domain.KindFolder {
		kids, err := sc.ns.ListChildren(ctx, r.node.ID)
		if err != nil {
			return Listing{}, err
		}
		for _, k := range kids {
			if k.Name == scan.VaultDir || strings.HasPrefix(k.Name, storage.TempPrefix) {
				continue
			}
			out.Entries = append(out.Entries, toEntry(k))
		}
	}
	return out, nil
}

// OpenContent opens a file of the share for reading.
func (s *Service) OpenContent(ctx context.Context, g domain.PeerGrant, rel string) (domain.FileContent, error) {
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return domain.FileContent{}, err
	}
	r, err := sc.resolve(ctx, rel)
	if err != nil {
		return domain.FileContent{}, err
	}
	if r.node.Kind != domain.KindFile {
		return domain.FileContent{}, fmt.Errorf("not a file: %w", domain.ErrNotFound)
	}
	return s.cfg.Files.OpenFile(ctx, g.SpaceID, "/"+r.path)
}

// Thumb returns the derivative of a picture or video of the share (grid or large). domain.ThumbQueued means "not
// ready yet": the caller waits and asks again.
func (s *Service) Thumb(ctx context.Context, g domain.PeerGrant, rel string, large bool) (domain.Thumb, error) {
	if s.cfg.Media == nil {
		return domain.Thumb{}, fmt.Errorf("thumbnails: %w", domain.ErrNotFound)
	}
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return domain.Thumb{}, err
	}
	r, err := sc.resolve(ctx, rel)
	if err != nil {
		return domain.Thumb{}, err
	}
	if r.node.Kind != domain.KindFile {
		return domain.Thumb{}, fmt.Errorf("not a file: %w", domain.ErrNotFound)
	}
	if _, _, ok := domain.MediaTypeOf(r.node.Name); !ok {
		return domain.Thumb{}, fmt.Errorf("no thumbnail: %w", domain.ErrNotFound)
	}
	if large {
		return s.cfg.Media.Large(ctx, g.SpaceID, r.node.UUID)
	}
	return s.cfg.Media.Thumbnail(ctx, g.SpaceID, r.node.UUID)
}

// ---- Writes (editor role) -------------------------------------------------------------------------

// ErrVersionConflict is returned when the If-Match version is not the current one of the node.
var ErrVersionConflict = fmt.Errorf("the item changed since it was listed: %w", domain.ErrConflict)

// ErrIfMatchRequired is returned when a rename or delete carries no version.
var ErrIfMatchRequired = fmt.Errorf("If-Match is required: %w", domain.ErrInvalid)

func (s *Service) peerEvent(g domain.PeerGrant, action, p string, details map[string]any) audit.Event {
	if details == nil {
		details = map[string]any{}
	}
	details["grant_id"] = g.ID
	return audit.Event{Actor: "peer:" + g.PeerID, Action: action, SpaceID: g.SpaceID, NodeUUID: g.NodeUUID, Path: p, Details: details}
}

// Mkdir creates a folder inside the share.
func (s *Service) Mkdir(ctx context.Context, g domain.PeerGrant, parentRel, name string) (Entry, error) {
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return Entry{}, err
	}
	if err := sc.writable(); err != nil {
		return Entry{}, err
	}
	parent, err := sc.resolve(ctx, parentRel)
	if err != nil {
		return Entry{}, err
	}
	if parent.node.Kind != domain.KindFolder {
		return Entry{}, fmt.Errorf("parent is not a folder: %w", domain.ErrInvalid)
	}
	n, err := s.cfg.Files.Mkdir(ctx, g.SpaceID, parent.path, name, false)
	if err != nil {
		return Entry{}, err
	}
	s.audit(ctx, s.peerEvent(g, "fed.mkdir", "/"+path.Join(parent.path, n.Name), nil))
	return toEntry(n), nil
}

func checkVersion(n domain.Node, ifMatch string) error {
	ifMatch = strings.Trim(strings.TrimSpace(ifMatch), `"`)
	if ifMatch == "" {
		return ErrIfMatchRequired
	}
	if ifMatch != Version(n) {
		return ErrVersionConflict
	}
	return nil
}

// Rename renames a file or folder of the share. ifMatch is the version of the node as listed.
func (s *Service) Rename(ctx context.Context, g domain.PeerGrant, rel, newName, ifMatch string) (Entry, error) {
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return Entry{}, err
	}
	if err := sc.writable(); err != nil {
		return Entry{}, err
	}
	r, err := sc.resolve(ctx, rel)
	if err != nil {
		return Entry{}, err
	}
	if r.rel == "" {
		return Entry{}, fmt.Errorf("the shared item itself cannot be renamed by the peer: %w", domain.ErrInvalid)
	}
	if err := checkVersion(r.node, ifMatch); err != nil {
		return Entry{}, err
	}
	res, err := s.cfg.Files.Move(ctx, g.SpaceID, space.MoveRequest{Path: "/" + r.path, Name: &newName})
	if err != nil {
		return Entry{}, err
	}
	s.audit(ctx, s.peerEvent(g, "fed.rename", "/"+res.Path, map[string]any{"from": r.node.Name, "to": newName}))
	return toEntry(res.Node), nil
}

// Delete moves a file or folder of the share to the trash of its space.
func (s *Service) Delete(ctx context.Context, g domain.PeerGrant, rel, ifMatch string) error {
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return err
	}
	if err := sc.writable(); err != nil {
		return err
	}
	r, err := sc.resolve(ctx, rel)
	if err != nil {
		return err
	}
	if r.rel == "" {
		return fmt.Errorf("the shared item itself cannot be deleted by the peer: %w", domain.ErrInvalid)
	}
	if err := checkVersion(r.node, ifMatch); err != nil {
		return err
	}
	if _, err := s.cfg.Files.Trash(ctx, g.SpaceID, "/"+r.path); err != nil {
		return err
	}
	s.audit(ctx, s.peerEvent(g, "fed.delete", "/"+r.path, nil))
	return nil
}

// ---- Ending a grant -------------------------------------------------------------------------------

// Release ends a grant at the request of the peer. It is idempotent: a grant that already ended is left as it is.
func (s *Service) Release(ctx context.Context, grantID, peerID string) error {
	g, err := s.cfg.Store.GetGrant(ctx, grantID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && g.PeerID != peerID) {
		return domain.ErrGrantEnded
	}
	if err != nil {
		return err
	}
	ended, err := s.cfg.Store.EndGrant(ctx, g.ID, domain.GrantReleased, s.now())
	if err != nil || !ended {
		return err
	}
	name := s.peerName(ctx, g.PeerID)
	s.audit(ctx, s.peerEvent(g, "fed.release", "", map[string]any{"name": g.Name}))
	s.notify(ctx, domain.Notification{
		Kind: "federation.released", Severity: domain.SeverityInfo, Code: "federation.released",
		Params: map[string]any{"peer": name, "name": g.Name},
		Title:  "Share removed by its recipient",
		Body:   fmt.Sprintf("%s removed %s from their e-drive.", name, g.Name),
		Link:   "/settings/links",
	})
	return nil
}

func (s *Service) peerName(ctx context.Context, id string) string {
	if p, err := s.cfg.Store.GetPeer(ctx, id); err == nil {
		return peerLabel(p)
	}
	return id
}

// GrantView is a grant as the owner sees it.
type GrantView struct {
	domain.PeerGrant
	State    string
	PeerName string
	PeerURL  string
	// Path is the current path of the shared item ("" when it no longer exists).
	Path string
}

// ListGrants returns every grant issued, newest first.
func (s *Service) ListGrants(ctx context.Context) ([]GrantView, error) {
	gs, err := s.cfg.Store.ListGrants(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]GrantView, 0, len(gs))
	for _, g := range gs {
		v := GrantView{PeerGrant: g, State: g.State(now), PeerName: g.PeerID}
		if p, err := s.cfg.Store.GetPeer(ctx, g.PeerID); err == nil {
			v.PeerName, v.PeerURL = peerLabel(p), p.BaseURL
		}
		if sc, err := s.scopeOf(ctx, g); err == nil {
			v.Path, v.Name = sc.path, sc.node.Name
		}
		out = append(out, v)
	}
	return out, nil
}

// Revoke ends a grant at the request of the owner (idempotent). The peer gets 403 from then on.
func (s *Service) Revoke(ctx context.Context, grantID string) (domain.PeerGrant, error) {
	g, err := s.cfg.Store.GetGrant(ctx, grantID)
	if err != nil {
		return g, err
	}
	if _, err := s.cfg.Store.EndGrant(ctx, grantID, domain.GrantRevoked, s.now()); err != nil {
		return g, err
	}
	return g, nil
}

// RevokeLinkGrants ends the grant of a consumed link (the owner revoked the link itself).
func (s *Service) RevokeLinkGrants(ctx context.Context, linkID string) error {
	gs, err := s.cfg.Store.ListLiveGrants(ctx)
	if err != nil {
		return err
	}
	for _, g := range gs {
		if g.LinkID == linkID {
			if _, err := s.cfg.Store.EndGrant(ctx, g.ID, domain.GrantRevoked, s.now()); err != nil {
				return err
			}
		}
	}
	return nil
}

// DeleteGrant removes an ended grant from the history.
func (s *Service) DeleteGrant(ctx context.Context, grantID string) error {
	return s.cfg.Store.DeleteGrant(ctx, grantID)
}

// CheckGrants is the periodic maintenance of the issuer: it ends the grants whose expiry passed, flags the grants
// that have been unused for InactiveAfter and sends the single notification for each of them, and prunes the change
// logs.
func (s *Service) CheckGrants(ctx context.Context) error {
	gs, err := s.cfg.Store.ListLiveGrants(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	for _, g := range gs {
		if !g.Live(now) {
			if _, err := s.cfg.Store.EndGrant(ctx, g.ID, domain.GrantExpired, now); err != nil {
				return err
			}
			continue
		}
		last := g.CreatedAt
		if g.LastSeenAt != nil {
			last = *g.LastSeenAt
		}
		if now.Sub(last) < domain.InactiveAfter {
			continue
		}
		first, err := s.cfg.Store.MarkGrantInactive(ctx, g.ID, now)
		if err != nil {
			return err
		}
		if !first {
			continue
		}
		name := s.peerName(ctx, g.PeerID)
		s.notify(ctx, domain.Notification{
			Kind: "federation.inactive", Severity: domain.SeverityWarning, Code: "federation.inactive",
			Params:   map[string]any{"peer": name, "name": g.Name, "days": int(domain.InactiveAfter / (24 * time.Hour))},
			Title:    "Share unused for 30 days",
			Body:     fmt.Sprintf("%s has not used %s for 30 days. You can revoke it.", name, g.Name),
			Link:     "/settings/links",
			DedupKey: "federation.inactive:" + g.ID,
		})
	}
	// Change logs are only needed for as long as a peer can catch up.
	seen := map[string]bool{}
	for _, g := range gs {
		if seen[g.SpaceID] {
			continue
		}
		seen[g.SpaceID] = true
		sp, err := s.cfg.Spaces.GetSpace(ctx, g.SpaceID)
		if err != nil {
			continue
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			continue
		}
		if _, err := ns.PruneChanges(ctx, now.Add(-changeRetention)); err != nil {
			s.cfg.Log.Warn("cannot prune the change log", "space", g.SpaceID, "err", err)
		}
	}
	return nil
}

// changeRetention is how long the change log of a shared space is kept.
const changeRetention = 14 * 24 * time.Hour

// ---- Changes feed ---------------------------------------------------------------------------------

// ChangeEvent is one change inside a share.
type ChangeEvent struct {
	Seq     int64  `json:"seq"`
	Op      string `json:"op"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
	UUID    string `json:"uuid"`
}

// Changes is the answer of the changes endpoint.
type Changes struct {
	Cursor  string        `json:"cursor"`
	Reset   bool          `json:"reset"`
	Changes []ChangeEvent `json:"changes"`
}

// scopePath reports whether the folder with that uuid is the shared folder or inside it, and its path in the share.
func (sc scope) relOfFolder(ctx context.Context, cache map[string]*string, uuid string) (string, bool) {
	if uuid == "" {
		return "", false
	}
	if v, ok := cache[uuid]; ok {
		if v == nil {
			return "", false
		}
		return *v, true
	}
	_, p, err := sc.ns.NodeByUUID(ctx, uuid)
	if err != nil || sc.node.Kind != domain.KindFolder || (p != sc.path && !strings.HasPrefix(p, sc.path+"/")) {
		cache[uuid] = nil
		return "", false
	}
	rel := strings.Trim(strings.TrimPrefix(p, sc.path), "/")
	cache[uuid] = &rel
	return rel, true
}

// Changes returns the changes of the share after the cursor. An empty cursor only returns the current one.
func (s *Service) Changes(ctx context.Context, g domain.PeerGrant, since string) (Changes, error) {
	sc, err := s.scopeOf(ctx, g)
	if err != nil {
		return Changes{}, err
	}
	if err := sc.ns.EnableChangeLog(ctx); err != nil {
		return Changes{}, err
	}
	out := Changes{Changes: []ChangeEvent{}}
	if since == "" {
		seq, err := sc.ns.LastChangeSeq(ctx)
		if err != nil {
			return out, err
		}
		out.Cursor = strconv.FormatInt(seq, 10)
		return out, nil
	}
	seq, err := strconv.ParseInt(since, 10, 64)
	if err != nil || seq < 0 {
		return out, fmt.Errorf("cursor: %w", domain.ErrInvalid)
	}
	rows, pruned, err := sc.ns.ChangesSince(ctx, seq, 500)
	if err != nil {
		return out, err
	}
	out.Reset = pruned
	out.Cursor = since
	cache := map[string]*string{}
	for _, c := range rows {
		out.Cursor = strconv.FormatInt(c.Seq, 10)
		if sc.node.Kind == domain.KindFile {
			if c.NodeUUID == sc.node.UUID {
				out.Changes = append(out.Changes, ChangeEvent{Seq: c.Seq, Op: c.Op, Kind: c.Kind, Name: c.Name, UUID: c.NodeUUID})
			}
			continue
		}
		rel, in := sc.relOfFolder(ctx, cache, c.ParentUUID)
		oldRel, oldIn := sc.relOfFolder(ctx, cache, c.OldParent)
		ev := ChangeEvent{Seq: c.Seq, Kind: c.Kind, Name: c.Name, UUID: c.NodeUUID}
		switch {
		case in:
			ev.Op, ev.Path = c.Op, path.Join(rel, c.Name)
			if c.OldName != "" && oldIn && (c.OldName != c.Name || oldRel != rel) {
				ev.OldPath = path.Join(oldRel, c.OldName)
			}
		case oldIn: // moved out of the share
			ev.Op, ev.Path = domain.ChangeDelete, path.Join(oldRel, c.OldName)
		default:
			continue
		}
		out.Changes = append(out.Changes, ev)
	}
	return out, nil
}

// StillLive reports whether a grant still gives access (used while a request waits, without recording a use).
func (s *Service) StillLive(ctx context.Context, grantID string) bool {
	g, err := s.cfg.Store.GetGrant(ctx, grantID)
	return err == nil && g.Live(s.now())
}
