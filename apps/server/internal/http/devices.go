package http

import (
	"context"
	"errors"
	"math"
	nethttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/auth"
	"e-drive/internal/devices"
	"e-drive/internal/domain"
)

// DeviceService pairs and authenticates the mobile devices.
type DeviceService interface {
	CreatePairing(ctx context.Context) (devices.NewPairing, error)
	Pairing(ctx context.Context, id string) (domain.Pairing, error)
	Claim(ctx context.Context, ci auth.ClientInfo, code, name, platform string) (devices.Claimed, error)
	Poll(ctx context.Context, ci auth.ClientInfo, pollToken string) (devices.PollResult, error)
	Approve(ctx context.Context, id string) error
	Deny(ctx context.Context, id string) error
	Authenticate(ctx context.Context, token string) (domain.Device, error)
	List(ctx context.Context) ([]domain.Device, error)
	Revoke(ctx context.Context, id string) error
}

// MaxCheckHashes is the largest batch of POST /api/uploads/check.
const MaxCheckHashes = 1000

type deviceKey struct{}

// DeviceFromContext returns the device of a request authenticated with a bearer token.
func DeviceFromContext(ctx context.Context) (domain.Device, bool) {
	d, ok := ctx.Value(deviceKey{}).(domain.Device)
	return d, ok
}

func (d Deps) registerDevices(mux *nethttp.ServeMux) {
	mux.HandleFunc("POST /api/devices/pairings", d.createPairing)
	mux.HandleFunc("GET /api/devices/pairings/{id}", d.getPairing)
	mux.HandleFunc("POST /api/devices/pairings/{id}/approve", d.approvePairing)
	mux.HandleFunc("POST /api/devices/pairings/{id}/deny", d.denyPairing)
	mux.HandleFunc("POST /api/devices/pair/claim", d.claimPairing)
	mux.HandleFunc("POST /api/devices/pair/poll", d.pollPairing)
	mux.HandleFunc("GET /api/devices", d.listDevices)
	mux.HandleFunc("DELETE /api/devices/{id}", d.revokeDevice)
	if d.Content != nil {
		mux.HandleFunc("POST /api/uploads/check", d.checkUploads)
	}
}

// bearerToken returns the token of an "Authorization: Bearer" header, and whether the header is a bearer one.
func bearerToken(r *nethttp.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 7 || !strings.EqualFold(h[:7], "bearer ") {
		return "", false
	}
	return strings.TrimSpace(h[7:]), true
}

// device resolves the bearer token of r. Store failures are logged and treated as unauthenticated.
func (d Deps) device(r *nethttp.Request) (domain.Device, bool) {
	tok, ok := bearerToken(r)
	if !ok || d.Devices == nil {
		return domain.Device{}, false
	}
	dev, err := d.Devices.Authenticate(r.Context(), tok)
	if err != nil {
		if !isUnauthenticated(err) {
			d.Logger.ErrorContext(r.Context(), "authenticate device", "err", err, "request_id", RequestID(r.Context()))
		}
		return domain.Device{}, false
	}
	return dev, true
}

// deviceRoutes is everything a device token may call: what the mobile app needs to browse, download and back up.
// A route that is not listed is refused, so a new one stays reserved to the owner's browser session until it is added
// here. A lost phone can then neither share anything nor change a setting, and it can only move or trash what waits in
// the receiving folder ("To sort"): nothing is overwritten, and it cannot empty the trash.
var deviceRoutes = func() *nethttp.ServeMux {
	mux := nethttp.NewServeMux()
	for _, pattern := range []string{
		"GET /api/app/android", // the app looks for its own updates (both routes are public anyway)
		"GET /api/app/android/apk",
		"GET /api/spaces",
		"GET /api/spaces/{id}/nodes",
		"GET /api/spaces/{id}/files",
		"GET /api/spaces/{id}/nodes/{nodeId}/thumb",
		"GET /api/spaces/{id}/nodes/{nodeId}/info",
		"GET /api/search",
		"GET /api/recent",
		"GET /api/browse",
		"GET /api/stats/kinds",
		"GET /api/photos",
		"GET /api/photos/summary",
		"GET /api/favorites",
		"GET /api/albums",
		"GET /api/albums/{id}",
		"GET /api/albums/folders",
		"GET /api/links",
		"GET /api/receiving-folder",

		"GET /api/inbox", // sorting the receiving folder, and undoing it
		"POST /api/spaces/{id}/inbox/{nodeId}/accept",
		"POST /api/spaces/{id}/inbox/{nodeId}/dismiss",
		"POST /api/spaces/{id}/inbox/{nodeId}/undo",
		"POST /api/spaces/{id}/inbox/{nodeId}/trash",
		"POST /api/spaces/{id}/trash/{trashId}/restore",

		"POST /api/spaces/{id}/folders", // the destination folders of the backup
		UploadsPath,                     // tus, and POST check; see upload.KeepExisting
	} {
		mux.HandleFunc(pattern, func(nethttp.ResponseWriter, *nethttp.Request) {})
	}
	return mux
}()

// deviceForbidden reports whether a device token is refused on a request.
func deviceForbidden(r *nethttp.Request, dev domain.Device) bool {
	if r.Method == nethttp.MethodDelete && r.URL.Path == "/api/devices/"+dev.ID { // a device can unpair itself
		return false
	}
	_, pattern := deviceRoutes.Handler(r)
	return pattern == ""
}

type pairingJSON struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	ExpiresAt  string `json:"expires_at"`
	DeviceName string `json:"device_name,omitempty"`
	Platform   string `json:"device_platform,omitempty"`
}

func (d Deps) createPairing(w nethttp.ResponseWriter, r *nethttp.Request) {
	np, err := d.Devices.CreatePairing(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	base := d.publicBase(r)
	writeJSON(w, nethttp.StatusCreated, map[string]string{
		"id": np.Pairing.ID, "code": np.Code, "expires_at": np.Pairing.ExpiresAt.UTC().Format(time.RFC3339),
		"qr": "edrive://pair?u=" + url.QueryEscape(base) + "&c=" + url.QueryEscape(np.Code),
	})
}

func (d Deps) getPairing(w nethttp.ResponseWriter, r *nethttp.Request) {
	p, err := d.Devices.Pairing(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, pairingJSON{
		ID: p.ID, State: p.State, ExpiresAt: p.ExpiresAt.UTC().Format(time.RFC3339), DeviceName: p.DeviceName, Platform: p.DevicePlatform,
	})
}

func (d Deps) decidePairing(w nethttp.ResponseWriter, r *nethttp.Request, f func(context.Context, string) error) {
	if err := f(r.Context(), r.PathValue("id")); err != nil {
		if errors.Is(err, devices.ErrNotPending) {
			writeError(w, nethttp.StatusConflict, "pairing_not_pending", "the pairing is not waiting for a decision")
			return
		}
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) approvePairing(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.decidePairing(w, r, d.Devices.Approve)
}

func (d Deps) denyPairing(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.decidePairing(w, r, d.Devices.Deny)
}

// pairFail maps the errors of the unauthenticated pairing endpoints.
func (d Deps) pairFail(w nethttp.ResponseWriter, r *nethttp.Request, op string, err error) {
	var rl *auth.RateLimitedError
	switch {
	case errors.As(err, &rl):
		secs := int(math.Ceil(rl.RetryAfter.Seconds()))
		d.Logger.WarnContext(r.Context(), "pairing rate limited", "op", op, "ip", d.clientIP(r), "retry_after_s", secs,
			"request_id", RequestID(r.Context()))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeJSON(w, nethttp.StatusTooManyRequests, map[string]any{
			"error": "too many failed attempts", "code": "rate_limited", "retry_after_seconds": secs,
		})
	case errors.Is(err, devices.ErrInvalidCode):
		d.Logger.WarnContext(r.Context(), "invalid pairing code", "ip", d.clientIP(r), "request_id", RequestID(r.Context()))
		writeError(w, nethttp.StatusNotFound, "invalid_pairing_code", "invalid or expired pairing code")
	case errors.Is(err, devices.ErrUnknownPoll):
		writeError(w, nethttp.StatusNotFound, "unknown_poll_token", "unknown poll token")
	default:
		d.fail(w, r, err)
	}
}

func (d Deps) claimPairing(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	res, err := d.Devices.Claim(r.Context(), d.clientInfo(r), req.Code, req.Name, req.Platform)
	if err != nil {
		d.pairFail(w, r, "claim", err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]string{"pairing_id": res.PairingID, "poll_token": res.PollToken})
}

func (d Deps) pollPairing(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		PollToken string `json:"poll_token"`
	}
	if !decodeAuth(w, r, &req) {
		return
	}
	res, err := d.Devices.Poll(r.Context(), d.clientInfo(r), req.PollToken)
	if err != nil {
		d.pairFail(w, r, "poll", err)
		return
	}
	out := map[string]string{"state": res.State}
	if res.Token != "" {
		out["token"], out["device_id"] = res.Token, res.DeviceID
		d.record(r, audit.Event{Action: "device.pair", Details: map[string]any{"device": res.DeviceID}})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

type deviceJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Platform   string `json:"platform"`
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at"`
	Current    bool   `json:"current"`
}

func (d Deps) listDevices(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Devices.List(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]deviceJSON, 0, len(list))
	cur, _ := DeviceFromContext(r.Context())
	for _, x := range list {
		out = append(out, deviceJSON{
			ID: x.ID, Name: x.Name, Platform: x.Platform, CreatedAt: x.CreatedAt.UTC().Format(time.RFC3339),
			LastSeenAt: x.LastSeenAt.UTC().Format(time.RFC3339), Current: x.ID == cur.ID,
		})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) revokeDevice(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Devices.Revoke(r.Context(), r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) checkUploads(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req struct {
		Hashes []string `json:"hashes"`
	}
	if !decodeLimited(w, r, &req, 1<<18) { // 1000 hashes of 64 characters do not fit the 64 KiB of decodeAuth
		return
	}
	if len(req.Hashes) > MaxCheckHashes {
		writeError(w, nethttp.StatusBadRequest, "too_many_hashes", "at most 1000 hashes per request")
		return
	}
	seen := make(map[string]bool, len(req.Hashes))
	clean := make([]string, 0, len(req.Hashes))
	for _, h := range req.Hashes {
		h = strings.ToLower(h)
		if len(h) != 64 || strings.Trim(h, "0123456789abcdef") != "" {
			writeError(w, nethttp.StatusBadRequest, "invalid_hash", "hashes must be 64 hexadecimal characters")
			return
		}
		if !seen[h] {
			seen[h] = true
			clean = append(clean, h)
		}
	}
	res, err := d.Content.Check(r.Context(), clean)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	present := make([]string, 0, len(res.Present))
	deleted := make([]string, 0, len(res.Deleted))
	for _, h := range clean { // keep the request order
		if res.Present[h] {
			present = append(present, h)
		} else if res.Deleted[h] {
			deleted = append(deleted, h)
		}
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"present": present, "deleted": deleted, "pending": res.Pending, "complete": res.Complete})
}
