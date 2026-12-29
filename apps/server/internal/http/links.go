package http

import (
	"context"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/auth"
	"e-drive/internal/domain"
	"e-drive/internal/links"
)

// LinkService is what the HTTP layer needs from the public links.
type LinkService interface {
	// Owner side.
	Create(ctx context.Context, req links.CreateRequest) (links.View, string, error)
	List(ctx context.Context) ([]links.View, error)
	Get(ctx context.Context, id string) (links.View, error)
	Update(ctx context.Context, id string, req links.UpdateRequest) (links.View, error)
	Revoke(ctx context.Context, id string) error
	Rotate(ctx context.Context, id string) (links.View, string, error)
	MaxDays() int

	// Visitor side.
	Open(ctx context.Context, token string) (*links.Access, error)
	Unlock(ctx context.Context, a *links.Access, ip, password string) error
	Grant(l domain.Link) (string, time.Time)
	Granted(l domain.Link, value string) bool
	Resolve(ctx context.Context, a *links.Access, rel string) (links.Entry, error)
	Children(ctx context.Context, a *links.Access, dir links.Entry) ([]links.Entry, error)
	OpenFile(ctx context.Context, a *links.Access, e links.Entry) (domain.FileContent, error)
	ClaimDownload(ctx context.Context, a *links.Access) error
	Touch(ctx context.Context, a *links.Access)
}

func (d Deps) registerLinks(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/links", d.listLinks)
	mux.HandleFunc("POST /api/links", d.createLink)
	mux.HandleFunc("GET /api/links/{id}", d.getLink)
	mux.HandleFunc("PATCH /api/links/{id}", d.patchLink)
	mux.HandleFunc("DELETE /api/links/{id}", d.revokeLink)
	mux.HandleFunc("POST /api/links/{id}/token", d.rotateLink)
}

type linkJSON struct {
	ID       string `json:"id"`
	SpaceID  string `json:"space_id"`
	NodeID   string `json:"node_id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Status   string `json:"status"`
	Password bool   `json:"has_password"`
	// MaxDownloads is 0 for unlimited.
	MaxDownloads  int  `json:"max_downloads"`
	Downloads     int  `json:"downloads"`
	AllowDownload bool `json:"allow_download"`
	// AllowFederation lets another e-drive claim the link; Role is what it may then do. ClaimedAt is set once an
	// instance consumed the link.
	AllowFederation bool    `json:"allow_federation"`
	Role            string  `json:"role"`
	ClaimedAt       *string `json:"claimed_at"`
	ExpiresAt       string  `json:"expires_at"`
	CreatedAt       string  `json:"created_at"`
	LastAccessAt    *string `json:"last_access_at"`
	RevokedAt       *string `json:"revoked_at"`
	// Token and URL are only set in the answer that creates the link or replaces its token: they cannot be
	// read afterwards (only a hash is stored).
	Token *string `json:"token,omitempty"`
	URL   *string `json:"url,omitempty"`
}

func toLinkJSON(v links.View) linkJSON {
	j := linkJSON{
		ID: v.ID, SpaceID: v.SpaceID, NodeID: v.NodeUUID, Kind: v.Kind, Name: v.Name, Status: v.Status,
		Password: v.PasswordHash != "", MaxDownloads: v.MaxDownloads, Downloads: v.Downloads, AllowDownload: v.AllowDownload,
		ExpiresAt: v.ExpiresAt.UTC().Format(time.RFC3339), CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339),
		AllowFederation: v.AllowFederation, Role: v.RoleOrDefault(), ClaimedAt: rfc3339p(v.ClaimedAt),
	}
	if v.Path != "" {
		j.Path = "/" + v.Path
	}
	if v.LastAccessAt != nil {
		s := v.LastAccessAt.UTC().Format(time.RFC3339)
		j.LastAccessAt = &s
	}
	if v.RevokedAt != nil {
		s := v.RevokedAt.UTC().Format(time.RFC3339)
		j.RevokedAt = &s
	}
	return j
}

// publicBase is the origin the visitors reach the server with, for the URL of a link.
func (d Deps) publicBase(r *nethttp.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if auth.PeerTrusted(r.RemoteAddr, d.TrustedProxies) {
		if p := r.Header.Get("X-Forwarded-Proto"); p == "https" || p == "http" {
			scheme = p
		}
	}
	if scheme == "http" && d.browserUsesHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + d.requestHost(r)
}

// browserUsesHTTPS reports whether the page that sent r was loaded over https from this host. It covers a reverse proxy
// that is not listed in EDRIVE_TRUSTED_PROXIES (the default): its X-Forwarded-Proto is ignored, but an address in http
// would be redirected by the proxy, which breaks the POST requests of the mobile app. It only ever upgrades the scheme.
func (d Deps) browserUsesHTTPS(r *nethttp.Request) bool {
	from := r.Header.Get("Origin")
	if from == "" { // not sent with a same-origin GET
		from = r.Header.Get("Referer")
	}
	u, err := url.Parse(from)
	return err == nil && u.Scheme == "https" && strings.EqualFold(u.Host, d.requestHost(r))
}

func (d Deps) withToken(r *nethttp.Request, v links.View, token string) linkJSON {
	j := toLinkJSON(v)
	u := d.publicBase(r) + "/p/" + token
	j.Token, j.URL = &token, &u
	return j
}

func linkAudit(action string, v links.View, extra map[string]any) audit.Event {
	det := map[string]any{"link_id": v.ID, "kind": v.Kind, "name": v.Name}
	for k, x := range extra {
		det[k] = x
	}
	return audit.Event{Action: action, SpaceID: v.SpaceID, NodeUUID: v.NodeUUID, Path: "/" + v.Path, Details: det}
}

func (d Deps) listLinks(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Links.List(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]linkJSON, 0, len(list))
	for _, v := range list {
		out = append(out, toLinkJSON(v))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out, "max_days": d.Links.MaxDays()})
}

func (d Deps) getLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	v, err := d.Links.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toLinkJSON(v))
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("expires_at must be an RFC 3339 date-time: %w", domain.ErrInvalid)
	}
	return t, nil
}

func (d Deps) createLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		SpaceID         string `json:"space_id"`
		NodeID          string `json:"node_id"`
		Password        string `json:"password"`
		ExpiresAt       string `json:"expires_at"`
		MaxDownloads    int    `json:"max_downloads"`
		AllowDownload   *bool  `json:"allow_download"`
		AllowFederation bool   `json:"allow_federation"`
		Role            string `json:"role"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	exp, err := parseTime(body.ExpiresAt)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	v, token, err := d.Links.Create(r.Context(), links.CreateRequest{
		SpaceID: body.SpaceID, NodeUUID: body.NodeID, Password: body.Password, ExpiresAt: exp,
		MaxDownloads: body.MaxDownloads, AllowDownload: body.AllowDownload == nil || *body.AllowDownload,
		AllowFederation: body.AllowFederation, Role: body.Role,
	})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, linkAudit("link.create", v, map[string]any{
		"expires_at": v.ExpiresAt.UTC().Format(time.RFC3339), "max_downloads": v.MaxDownloads,
		"protected": v.PasswordHash != "", "allow_download": v.AllowDownload, "allow_federation": v.AllowFederation, "role": v.RoleOrDefault(),
	}))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusCreated, d.withToken(r, v, token))
}

func (d Deps) patchLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		ExpiresAt       *string `json:"expires_at"`
		MaxDownloads    *int    `json:"max_downloads"`
		Password        *string `json:"password"`
		AllowDownload   *bool   `json:"allow_download"`
		AllowFederation *bool   `json:"allow_federation"`
		Role            *string `json:"role"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	req := links.UpdateRequest{MaxDownloads: body.MaxDownloads, Password: body.Password, AllowDownload: body.AllowDownload,
		AllowFederation: body.AllowFederation, Role: body.Role}
	changed := []string{}
	if body.ExpiresAt != nil {
		t, err := parseTime(*body.ExpiresAt)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		req.ExpiresAt = &t
		changed = append(changed, "expires_at")
	}
	if body.MaxDownloads != nil {
		changed = append(changed, "max_downloads")
	}
	if body.Password != nil {
		changed = append(changed, "password")
	}
	if body.AllowDownload != nil {
		changed = append(changed, "allow_download")
	}
	if body.AllowFederation != nil {
		changed = append(changed, "allow_federation")
	}
	if body.Role != nil {
		changed = append(changed, "role")
	}
	if len(changed) == 0 {
		writeError(w, nethttp.StatusBadRequest, "nothing_to_update", "nothing to update")
		return
	}
	v, err := d.Links.Update(r.Context(), r.PathValue("id"), req)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, linkAudit("link.update", v, map[string]any{"changed": strings.Join(changed, ",")}))
	writeJSON(w, nethttp.StatusOK, toLinkJSON(v))
}

func (d Deps) revokeLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	id := r.PathValue("id")
	v, err := d.Links.Get(r.Context(), id)
	if err == nil {
		err = d.Links.Revoke(r.Context(), id)
		if err == nil && d.Federation != nil {
			err = d.Federation.RevokeLinkGrants(r.Context(), id) // a consumed link ends the share it gave
		}
	}
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, linkAudit("link.revoke", v, nil))
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) rotateLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	v, token, err := d.Links.Rotate(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, linkAudit("link.rotate", v, nil))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, d.withToken(r, v, token))
}

// ---- Audit log API -----------------------------------------------------------------------------

func (d Deps) registerAudit(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/audit", d.listAudit)
}

type auditJSON struct {
	ID      int64  `json:"id"`
	At      string `json:"at"`
	Actor   string `json:"actor"`
	IP      string `json:"ip"`
	Action  string `json:"action"`
	SpaceID string `json:"space_id"`
	NodeID  string `json:"node_id"`
	Path    string `json:"path"`
	// Details is a JSON object.
	Details any    `json:"details"`
	Result  string `json:"result"`
}

// listAudit pages the audit log, newest first: ?action= (exact, or a prefix ending in a dot such as "link."),
// ?actor=, ?since= and ?until= (RFC 3339), ?before= (cursor: the next_before of the previous page), ?limit=.
func (d Deps) listAudit(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	f := domain.AuditFilter{Action: q.Get("action"), Actor: q.Get("actor"), Limit: 50}
	for _, p := range []struct {
		key string
		dst **time.Time
	}{{"since", &f.Since}, {"until", &f.Until}} {
		if v := q.Get(p.key); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": p.key + " must be an RFC 3339 date-time"})
				return
			}
			*p.dst = &t
		}
	}
	if v := q.Get("before"); v != "" {
		var n int64
		if _, err := fmt.Sscan(v, &n); err != nil || n < 0 {
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "before must be a positive number"})
			return
		}
		f.BeforeID = n
	}
	if v := q.Get("limit"); v != "" {
		var n int
		if _, err := fmt.Sscan(v, &n); err != nil || n < 1 || n > 200 {
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "limit must be between 1 and 200"})
			return
		}
		f.Limit = n
	}
	// One more than asked tells whether there is a next page.
	f.Limit++
	evs, err := d.Audit.List(r.Context(), f)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var next *int64
	if len(evs) == f.Limit {
		evs = evs[:f.Limit-1]
		id := evs[len(evs)-1].ID
		next = &id
	}
	out := make([]auditJSON, 0, len(evs))
	for _, e := range evs {
		out = append(out, toAuditJSON(e))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out, "next_before": next})
}
