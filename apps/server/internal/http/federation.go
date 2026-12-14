package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	nethttp "net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/federation"
)

// FederationService is what the HTTP layer needs from the federation service: the issuer side (/fed/v1 and the grants
// of the owner) and the recipient side (remote disks).
type FederationService interface {
	// Issuer side.
	WellKnown(ctx context.Context, baseURL string) (federation.WellKnown, error)
	VerifyRequest(ctx context.Context, r *nethttp.Request, body []byte) (string, error)
	VerifyClaim(ctx context.Context, r *nethttp.Request, body []byte, req federation.ClaimRequest) error
	Claim(ctx context.Context, req federation.ClaimRequest, ip string) (federation.ClaimResult, error)
	Authorize(ctx context.Context, grantID, peerID string) (domain.PeerGrant, error)
	StillLive(ctx context.Context, grantID string) bool
	Release(ctx context.Context, grantID, peerID string) error
	List(ctx context.Context, g domain.PeerGrant, rel string) (federation.Listing, error)
	OpenContent(ctx context.Context, g domain.PeerGrant, rel string) (domain.FileContent, error)
	Thumb(ctx context.Context, g domain.PeerGrant, rel string, large bool) (domain.Thumb, error)
	Changes(ctx context.Context, g domain.PeerGrant, since string) (federation.Changes, error)
	Mkdir(ctx context.Context, g domain.PeerGrant, parentRel, name string) (federation.Entry, error)
	Rename(ctx context.Context, g domain.PeerGrant, rel, newName, ifMatch string) (federation.Entry, error)
	Delete(ctx context.Context, g domain.PeerGrant, rel, ifMatch string) error
	UploadHandler(grantID string, maxSize func() int64) (nethttp.Handler, error)
	// Owner side.
	ListGrants(ctx context.Context) ([]federation.GrantView, error)
	Revoke(ctx context.Context, grantID string) (domain.PeerGrant, error)
	RevokeLinkGrants(ctx context.Context, linkID string) error
	DeleteGrant(ctx context.Context, grantID string) error
	// Recipient side.
	AddRemote(ctx context.Context, rawLink, myBase string) (domain.RemoteDisk, error)
	ListRemote(ctx context.Context) ([]domain.RemoteDisk, error)
	GetRemote(ctx context.Context, id string) (domain.RemoteDisk, error)
	RemoveRemote(ctx context.Context, id string) (federation.RemoveResult, error)
	RemoteList(ctx context.Context, d domain.RemoteDisk, rel string) (federation.Listing, error)
	RemoteContent(ctx context.Context, d domain.RemoteDisk, rel string, hdr nethttp.Header) (*nethttp.Response, error)
	RemoteThumb(ctx context.Context, d domain.RemoteDisk, rel, size, version string) (string, error)
	RemoteChanges(ctx context.Context, d domain.RemoteDisk, since string, wait time.Duration) (federation.Changes, error)
	RemoteMkdir(ctx context.Context, d domain.RemoteDisk, parent, name string) (federation.Entry, error)
	RemoteRename(ctx context.Context, d domain.RemoteDisk, rel, name, version string) (federation.Entry, error)
	RemoteDelete(ctx context.Context, d domain.RemoteDisk, rel, version string) error
	RemoteUpload(ctx context.Context, d domain.RemoteDisk, parent, name string, size int64, body io.Reader) (string, error)
	StartCopy(ctx context.Context, diskID string, paths []string, spaceID, destPath string) (federation.CopyJob, error)
	CopyJobs(ctx context.Context) ([]federation.CopyJob, error)
	CopyJobByID(ctx context.Context, id string) (federation.CopyJob, error)
	CancelCopy(ctx context.Context, id string) error
}

func (d Deps) registerFederation(mux *nethttp.ServeMux) {
	// Issuer side: signed by the peer, no session.
	mux.HandleFunc("GET /.well-known/edrive", d.wellKnown)
	mux.HandleFunc("POST /fed/v1/claim", d.fedClaim)
	mux.HandleFunc("GET /fed/v1/grants/{id}/list", d.fedGrant(d.fedList))
	mux.HandleFunc("GET /fed/v1/grants/{id}/content", d.fedGrant(d.fedContent))
	mux.HandleFunc("GET /fed/v1/grants/{id}/thumb", d.fedGrant(d.fedThumb))
	mux.HandleFunc("GET /fed/v1/grants/{id}/changes", d.fedGrant(d.fedChanges))
	mux.HandleFunc("POST /fed/v1/grants/{id}/mkdir", d.fedGrant(d.fedMkdir))
	mux.HandleFunc("POST /fed/v1/grants/{id}/rename", d.fedGrant(d.fedRename))
	mux.HandleFunc("DELETE /fed/v1/grants/{id}/nodes", d.fedGrant(d.fedDelete))
	mux.HandleFunc("/fed/v1/grants/{id}/uploads/", d.fedGrant(d.fedUploads))
	mux.HandleFunc("DELETE /fed/v1/grants/{id}", d.fedRelease)
	mux.HandleFunc("/fed/", func(w nethttp.ResponseWriter, r *nethttp.Request) {
		writeError(w, nethttp.StatusNotFound, "not_found", "not found")
	})

	// Owner: the grants issued.
	mux.HandleFunc("GET /api/peer-grants", d.listPeerGrants)
	mux.HandleFunc("POST /api/peer-grants/{id}/revoke", d.revokePeerGrant)
	mux.HandleFunc("DELETE /api/peer-grants/{id}", d.deletePeerGrant)

	// Recipient: remote disks.
	mux.HandleFunc("GET /api/remote-disks", d.listRemoteDisks)
	mux.HandleFunc("POST /api/remote-disks", d.addRemoteDisk)
	mux.HandleFunc("DELETE /api/remote-disks/{id}", d.removeRemoteDisk)
	mux.HandleFunc("GET /api/remote-disks/{id}/list", d.remoteList)
	mux.HandleFunc("GET /api/remote-disks/{id}/content", d.remoteContent)
	mux.HandleFunc("GET /api/remote-disks/{id}/thumb", d.remoteThumb)
	mux.HandleFunc("GET /api/remote-disks/{id}/changes", d.remoteChanges)
	mux.HandleFunc("POST /api/remote-disks/{id}/mkdir", d.remoteMkdir)
	mux.HandleFunc("POST /api/remote-disks/{id}/rename", d.remoteRename)
	mux.HandleFunc("DELETE /api/remote-disks/{id}/nodes", d.remoteDelete)
	mux.HandleFunc("PUT /api/remote-disks/{id}/upload", d.remoteUpload)
	mux.HandleFunc("POST /api/remote-disks/{id}/copy", d.remoteCopy)
	mux.HandleFunc("GET /api/remote-copies", d.listRemoteCopies)
	mux.HandleFunc("GET /api/remote-copies/{id}", d.getRemoteCopy)
	mux.HandleFunc("DELETE /api/remote-copies/{id}", d.cancelRemoteCopy)
}

// ---- Issuer side --------------------------------------------------------------------------------------

func (d Deps) wellKnown(w nethttp.ResponseWriter, r *nethttp.Request) {
	wk, err := d.Federation.WellKnown(r.Context(), d.publicBase(r))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, wk)
}

// fedFail maps the errors of the /fed/v1 API.
func (d Deps) fedFail(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	switch {
	case errors.Is(err, federation.ErrBadSignature):
		writeError(w, nethttp.StatusUnauthorized, "bad_signature", "the request signature is not valid")
	case errors.Is(err, domain.ErrGrantEnded):
		writeError(w, nethttp.StatusForbidden, "grant_ended", "this share is no longer available")
	case errors.Is(err, federation.ErrForbiddenRole):
		writeError(w, nethttp.StatusForbidden, "read_only_share", err.Error())
	case errors.Is(err, domain.ErrLinkGone):
		writeError(w, nethttp.StatusNotFound, "link_unavailable", "this link is not available")
	case errors.Is(err, domain.ErrKeyMismatch):
		writeError(w, nethttp.StatusConflict, "key_mismatch", "the instance key does not match the pinned key")
	case errors.Is(err, federation.ErrVersionConflict):
		writeError(w, nethttp.StatusConflict, "version_conflict", err.Error())
	case errors.Is(err, federation.ErrIfMatchRequired):
		writeError(w, nethttp.StatusBadRequest, "if_match_required", err.Error())
	default:
		d.fail(w, r, err)
	}
}

// fedBody reads the JSON body of a signed request (a signature covers it through Content-Digest) and puts it back.
// It returns nil for the requests that carry none.
func (d Deps) fedBody(w nethttp.ResponseWriter, r *nethttp.Request, limit int64) ([]byte, bool) {
	if r.Body == nil || r.Body == nethttp.NoBody || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return nil, true
	}
	b, err := io.ReadAll(nethttp.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		writeError(w, nethttp.StatusRequestEntityTooLarge, "too_large", "the request body is too large")
		return nil, false
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return b, true
}

func (d Deps) fedClaim(w nethttp.ResponseWriter, r *nethttp.Request) {
	body, ok := d.fedBody(w, r, 64<<10)
	if !ok {
		return
	}
	var req federation.ClaimRequest
	if body == nil || jsonUnmarshal(body, &req) != nil {
		writeError(w, nethttp.StatusBadRequest, "invalid_json", "invalid JSON body")
		return
	}
	if err := d.Federation.VerifyClaim(r.Context(), r, body, req); err != nil {
		d.fedFail(w, r, err)
		return
	}
	res, err := d.Federation.Claim(r.Context(), req, d.clientIP(r))
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusCreated, res)
}

type fedHandler func(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, peer string)

// fedGrant verifies the signature of the request and the grant it designates.
func (d Deps) fedGrant(h fedHandler) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		body, ok := d.fedBody(w, r, 1<<20)
		if !ok {
			return
		}
		peer, err := d.Federation.VerifyRequest(r.Context(), r, body)
		if err != nil {
			d.fedFail(w, r, err)
			return
		}
		g, err := d.Federation.Authorize(r.Context(), r.PathValue("id"), peer)
		if err != nil {
			d.fedFail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r, g, peer)
	}
}

func (d Deps) fedRelease(w nethttp.ResponseWriter, r *nethttp.Request) {
	peer, err := d.Federation.VerifyRequest(r.Context(), r, nil)
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	if err := d.Federation.Release(r.Context(), r.PathValue("id"), peer); err != nil {
		d.fedFail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) fedList(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	l, err := d.Federation.List(r.Context(), g, r.URL.Query().Get("path"))
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

func (d Deps) fedContent(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	fc, err := d.Federation.OpenContent(r.Context(), g, r.URL.Query().Get("path"))
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	defer fc.Content.Close()
	h := w.Header()
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fc.Name}))
	h.Set("X-Content-Type-Options", "nosniff")
	nethttp.ServeContent(w, r, fc.Name, fc.ModTime, fc.Content) // Range and conditional requests
}

func (d Deps) fedThumb(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	large := false
	switch r.URL.Query().Get("size") {
	case "", "grid":
	case "large":
		large = true
	default:
		writeError(w, nethttp.StatusBadRequest, "invalid", "size must be grid or large")
		return
	}
	rel := r.URL.Query().Get("path")
	var t domain.Thumb
	var err error
	for i := 0; i < 25; i++ { // a derivative that is not ready is generated with priority: wait a little
		if t, err = d.Federation.Thumb(r.Context(), g, rel, large); err != nil || t.State != domain.ThumbQueued {
			break
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	switch t.State {
	case domain.ThumbQueued:
		w.Header().Set("Retry-After", "2")
		writeError(w, nethttp.StatusServiceUnavailable, "not_ready", "the thumbnail is not ready")
	case domain.ThumbReady:
		f, err := os.Open(t.Path)
		if err != nil {
			writeError(w, nethttp.StatusNotFound, "not_found", "no thumbnail")
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			d.fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		nethttp.ServeContent(w, r, "", fi.ModTime(), f)
	default:
		writeError(w, nethttp.StatusNotFound, "not_found", "no thumbnail")
	}
}

// fedChanges long-polls: it answers as soon as the share changed, or after wait seconds (25 at most).
func (d Deps) fedChanges(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	q := r.URL.Query()
	since := q.Get("since")
	wait := 0
	if v := q.Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeError(w, nethttp.StatusBadRequest, "invalid", "wait must be a number of seconds")
			return
		}
		wait = min(n, 25)
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		c, err := d.Federation.Changes(r.Context(), g, since)
		if err != nil {
			d.fedFail(w, r, err)
			return
		}
		if len(c.Changes) > 0 || c.Reset || since == "" || !time.Now().Before(deadline) {
			writeJSON(w, nethttp.StatusOK, c)
			return
		}
		since = c.Cursor
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
		if !d.Federation.StillLive(r.Context(), g.ID) {
			d.fedFail(w, r, domain.ErrGrantEnded)
			return
		}
	}
}

func (d Deps) fedMkdir(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	var body struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	e, err := d.Federation.Mkdir(r.Context(), g, body.Parent, body.Name)
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, e)
}

func (d Deps) fedRename(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	var body struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	e, err := d.Federation.Rename(r.Context(), g, body.Path, body.Name, r.Header.Get("If-Match"))
	if err != nil {
		d.fedFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, e)
}

func (d Deps) fedDelete(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	if err := d.Federation.Delete(r.Context(), g, r.URL.Query().Get("path"), r.Header.Get("If-Match")); err != nil {
		d.fedFail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) fedUploads(w nethttp.ResponseWriter, r *nethttp.Request, g domain.PeerGrant, _ string) {
	if g.Role != domain.RoleEditor {
		d.fedFail(w, r, federation.ErrForbiddenRole)
		return
	}
	h, err := d.Federation.UploadHandler(g.ID, d.FederationMaxUpload)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	nethttp.StripPrefix("/fed/v1/grants/"+g.ID+"/uploads/", h).ServeHTTP(w, r)
}

// ---- Owner: grants ---------------------------------------------------------------------------------------

type peerGrantJSON struct {
	ID         string  `json:"id"`
	LinkID     string  `json:"link_id"`
	PeerName   string  `json:"peer_name"`
	PeerURL    string  `json:"peer_url"`
	SpaceID    string  `json:"space_id"`
	NodeID     string  `json:"node_id"`
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Path       string  `json:"path"`
	Role       string  `json:"role"`
	State      string  `json:"state"`
	CreatedAt  string  `json:"created_at"`
	LastSeenAt *string `json:"last_seen_at"`
	EndedAt    *string `json:"ended_at"`
	ExpiresAt  *string `json:"expires_at"`
}

func rfc3339p(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func (d Deps) listPeerGrants(w nethttp.ResponseWriter, r *nethttp.Request) {
	gs, err := d.Federation.ListGrants(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]peerGrantJSON, 0, len(gs))
	for _, g := range gs {
		j := peerGrantJSON{
			ID: g.ID, LinkID: g.LinkID, PeerName: g.PeerName, PeerURL: g.PeerURL, SpaceID: g.SpaceID, NodeID: g.NodeUUID, Name: g.Name,
			Kind: g.Kind, Role: g.Role, State: g.State, CreatedAt: g.CreatedAt.UTC().Format(time.RFC3339),
			LastSeenAt: rfc3339p(g.LastSeenAt), EndedAt: rfc3339p(g.EndedAt), ExpiresAt: rfc3339p(g.ExpiresAt),
		}
		if g.Path != "" {
			j.Path = "/" + g.Path
		}
		out = append(out, j)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) revokePeerGrant(w nethttp.ResponseWriter, r *nethttp.Request) {
	g, err := d.Federation.Revoke(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.recordFed(r, "fed.revoke", g)
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) deletePeerGrant(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Federation.DeleteGrant(r.Context(), r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// ---- Recipient: remote disks ----------------------------------------------------------------------------

type remoteDiskJSON struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Role       string  `json:"role"`
	State      string  `json:"state"`
	IssuerName string  `json:"issuer_name"`
	IssuerURL  string  `json:"issuer_url"`
	CreatedAt  string  `json:"created_at"`
	LastOKAt   *string `json:"last_ok_at"`
	LastError  string  `json:"last_error"`
}

func toRemoteJSON(r domain.RemoteDisk) remoteDiskJSON {
	return remoteDiskJSON{
		ID: r.ID, Name: r.Name, Kind: r.Kind, Role: r.Role, State: r.State, IssuerName: r.IssuerName, IssuerURL: r.IssuerURL,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), LastOKAt: rfc3339p(r.LastOKAt), LastError: r.LastError,
	}
}

// remoteFail maps the errors of the remote disks.
func (d Deps) remoteFail(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	var re *federation.RemoteError
	switch {
	case errors.Is(err, federation.ErrRemoteGone):
		writeError(w, nethttp.StatusGone, "remote_gone", "this share is no longer available")
	case errors.Is(err, federation.ErrRemoteUnavailable):
		writeError(w, nethttp.StatusBadGateway, "remote_unavailable", "the other e-drive is not reachable")
	case errors.Is(err, domain.ErrKeyMismatch):
		writeError(w, nethttp.StatusConflict, "key_mismatch", "the other e-drive changed its identity key")
	case errors.Is(err, domain.ErrLinkGone):
		writeError(w, nethttp.StatusNotFound, "link_unavailable", err.Error())
	case errors.As(err, &re) && re.Code != "":
		writeError(w, re.Status, re.Code, re.Msg)
	default:
		d.fail(w, r, err)
	}
}

func (d Deps) remoteDisk(w nethttp.ResponseWriter, r *nethttp.Request) (domain.RemoteDisk, bool) {
	disk, err := d.Federation.GetRemote(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return disk, false
	}
	return disk, true
}

func (d Deps) listRemoteDisks(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Federation.ListRemote(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]remoteDiskJSON, 0, len(list))
	for _, x := range list {
		out = append(out, toRemoteJSON(x))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) addRemoteDisk(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	disk, err := d.Federation.AddRemote(r.Context(), body.URL, d.publicBase(r))
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, toRemoteJSON(disk))
}

func (d Deps) removeRemoteDisk(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Federation.RemoveRemote(r.Context(), r.PathValue("id"))
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, res)
}

type remoteEntryJSON struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Size     int64  `json:"size"`
	Mtime    string `json:"mtime"`
	Version  string `json:"version"`
	HasThumb bool   `json:"has_thumb"`
}

func (d Deps) remoteList(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	rel := strings.Trim(r.URL.Query().Get("path"), "/")
	l, err := d.Federation.RemoteList(r.Context(), disk, rel)
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	conv := func(e federation.Entry, p string) remoteEntryJSON {
		return remoteEntryJSON{Name: e.Name, Path: p, Kind: e.Kind, Size: e.Size, Mtime: e.Mtime, Version: e.Version, HasThumb: e.HasThumb}
	}
	entries := make([]remoteEntryJSON, 0, len(l.Entries))
	for _, e := range l.Entries {
		entries = append(entries, conv(e, path.Join(rel, e.Name)))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"node": conv(l.Node, rel), "role": l.Role, "entries": entries})
}

func (d Deps) remoteContent(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	rel := r.URL.Query().Get("path")
	resp, err := d.Federation.RemoteContent(r.Context(), disk, rel, r.Header)
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	defer resp.Body.Close()
	h := w.Header()
	for _, k := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if v := resp.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	name := path.Base(rel)
	disposition := "attachment"
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		h.Set("Content-Type", ct)
	}
	if r.URL.Query().Get("inline") == "1" {
		if ctype, ok := inlineContentType(name); ok {
			disposition = "inline"
			h.Set("Content-Type", ctype)
			if ctype == "application/pdf" {
				h.Set("Content-Security-Policy", pdfCSP)
			}
		}
	}
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": name}); v != "" {
		h.Set("Content-Disposition", v)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
	w.WriteHeader(resp.StatusCode)
	if r.Method != nethttp.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func (d Deps) remoteThumb(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	size := q.Get("size")
	if size == "" {
		size = "grid"
	}
	if size != "grid" && size != "large" {
		writeError(w, nethttp.StatusBadRequest, "invalid", "size must be grid or large")
		return
	}
	p, err := d.Federation.RemoteThumb(r.Context(), disk, q.Get("path"), size, q.Get("v"))
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	// The cache file name is a hash, never a client path; opening it inside its directory keeps it confined.
	f, err := os.OpenInRoot(filepath.Dir(p), filepath.Base(p))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	nethttp.ServeContent(w, r, "", fi.ModTime(), f)
}

func (d Deps) remoteChanges(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	wait := 0
	if v := q.Get("wait"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 25 {
			writeError(w, nethttp.StatusBadRequest, "invalid", "wait must be between 0 and 25 seconds")
			return
		}
		wait = n
	}
	c, err := d.Federation.RemoteChanges(r.Context(), disk, q.Get("since"), time.Duration(wait)*time.Second)
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, c)
}

func (d Deps) remoteMkdir(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	var body struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	e, err := d.Federation.RemoteMkdir(r.Context(), disk, strings.Trim(body.Parent, "/"), body.Name)
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, e)
}

func (d Deps) remoteRename(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	var body struct {
		Path    string `json:"path"`
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	e, err := d.Federation.RemoteRename(r.Context(), disk, strings.Trim(body.Path, "/"), body.Name, body.Version)
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, e)
}

func (d Deps) remoteDelete(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if err := d.Federation.RemoteDelete(r.Context(), disk, strings.Trim(q.Get("path"), "/"), q.Get("version")); err != nil {
		d.remoteFail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// remoteUpload forwards one file to the issuer: PUT ?path=<parent folder>&name=<file name>, the file as body.
func (d Deps) remoteUpload(w nethttp.ResponseWriter, r *nethttp.Request) {
	disk, ok := d.remoteDisk(w, r)
	if !ok {
		return
	}
	if r.ContentLength < 0 {
		writeError(w, nethttp.StatusLengthRequired, "length_required", "Content-Length is required")
		return
	}
	q := r.URL.Query()
	p, err := d.Federation.RemoteUpload(r.Context(), disk, strings.Trim(q.Get("path"), "/"), q.Get("name"), r.ContentLength, r.Body)
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, map[string]string{"path": p})
}

func (d Deps) remoteCopy(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Paths    []string `json:"paths"`
		SpaceID  string   `json:"space_id"`
		DestPath string   `json:"dest_path"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	paths := make([]string, 0, len(body.Paths))
	for _, p := range body.Paths {
		paths = append(paths, strings.Trim(p, "/"))
	}
	job, err := d.Federation.StartCopy(r.Context(), r.PathValue("id"), paths, body.SpaceID, strings.Trim(body.DestPath, "/"))
	if err != nil {
		d.remoteFail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusAccepted, job)
}

func (d Deps) listRemoteCopies(w nethttp.ResponseWriter, r *nethttp.Request) {
	w.Header().Set("Cache-Control", "no-store")
	jobs, err := d.Federation.CopyJobs(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": jobs})
}

func (d Deps) getRemoteCopy(w nethttp.ResponseWriter, r *nethttp.Request) {
	j, err := d.Federation.CopyJobByID(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, j)
}

func (d Deps) cancelRemoteCopy(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Federation.CancelCopy(r.Context(), r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func (d Deps) recordFed(r *nethttp.Request, action string, g domain.PeerGrant) {
	d.record(r, audit.Event{Action: action, SpaceID: g.SpaceID, NodeUUID: g.NodeUUID, Details: map[string]any{"grant_id": g.ID, "name": g.Name}})
}
