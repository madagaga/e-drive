package http

import (
	"encoding/json"
	nethttp "net/http"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
)

func toAuditJSON(e domain.AuditEvent) auditJSON {
	var details any = map[string]any{}
	if e.Details != "" {
		var m map[string]any
		if json.Unmarshal([]byte(e.Details), &m) == nil {
			details = m
		}
	}
	return auditJSON{
		ID: e.ID, At: e.At.UTC().Format(time.RFC3339), Actor: e.Actor, IP: e.IP, Action: e.Action, SpaceID: e.SpaceID,
		NodeID: e.NodeUUID, Path: e.Path, Details: details, Result: e.Result,
	}
}

// record appends an event for the owner's request: the actor is the owner and the address is the caller's
// (unless the event says otherwise).
func (d Deps) record(r *nethttp.Request, e audit.Event) {
	if d.Audit == nil {
		return
	}
	if e.IP == "" {
		e.IP = d.clientIP(r)
	}
	d.Audit.Record(r.Context(), e)
}

// auditRoute describes how a route of the API is recorded.
type auditRoute struct {
	action string
	// failures records the refused attempts too (bad credentials, lockout); the other routes are only
	// recorded when they succeed.
	failures bool
	// anonymous makes the actor "anonymous" when the attempt did not succeed (the caller has no session yet).
	anonymous bool
	// always makes it "anonymous" even on success (the step happens before the account exists).
	always bool
	// target extracts the space, node, path and details from the request (after routing).
	target func(r *nethttp.Request) (space, node, path string, details map[string]any)
}

func spaceTarget(r *nethttp.Request) (string, string, string, map[string]any) {
	return r.PathValue("id"), "", "", nil
}

// auditRoutes lists the owner operations recorded by the audit middleware, by the route pattern they are
// registered with. The operations that need to report more than the request tells (space creation, links,
// link visitors) record themselves.
var auditRoutes = map[string]auditRoute{
	"POST /api/auth/login":             {action: "auth.login", failures: true, anonymous: true},
	"POST /api/auth/setup/start":       {action: "auth.setup_start", failures: true, anonymous: true, always: true},
	"POST /api/auth/setup/finish":      {action: "auth.setup", failures: true, anonymous: true},
	"POST /api/auth/logout":            {action: "auth.logout"},
	"POST /api/account/password":       {action: "account.password_change", failures: true},
	"POST /api/account/recovery-codes": {action: "account.recovery_codes_regenerate", failures: true},
	"POST /api/account/totp/start":     {action: "account.totp_start", failures: true},
	"POST /api/account/totp/confirm":   {action: "account.totp_replace", failures: true},
	"DELETE /api/account/sessions/{id}": {action: "session.revoke", target: func(r *nethttp.Request) (string, string, string, map[string]any) {
		id := r.PathValue("id")
		if len(id) > 12 {
			id = id[:12] // the id is a hash, not a credential; a prefix is enough to tell sessions apart
		}
		return "", "", "", map[string]any{"session": id}
	}},
	"DELETE /api/account/sessions":            {action: "session.revoke_others"},
	"POST /api/devices/pair/claim":            {action: "device.pair_claim", failures: true, anonymous: true},
	"POST /api/devices/pairings/{id}/approve": {action: "device.pair_approve", target: pairingTarget},
	"POST /api/devices/pairings/{id}/deny":    {action: "device.pair_deny", target: pairingTarget},
	"DELETE /api/devices/{id}": {action: "device.revoke", target: func(r *nethttp.Request) (string, string, string, map[string]any) {
		return "", "", "", map[string]any{"device": r.PathValue("id")}
	}},
	"PATCH /api/spaces/{id}":               {action: "space.settings", target: spaceTarget},
	"PATCH /api/account":                   {action: "account.profile_update"},
	"DELETE /api/storage/thumbnails":       {action: "storage.clear_thumbnails"},
	"POST /api/storage/thumbnails/cleanup": {action: "storage.cleanup_thumbnails"},
	"DELETE /api/spaces/{id}/nodes": {action: "trash.move", target: func(r *nethttp.Request) (string, string, string, map[string]any) {
		return r.PathValue("id"), "", r.URL.Query().Get("path"), nil
	}},
	"DELETE /api/spaces/{id}/trash": {action: "trash.empty", target: spaceTarget},
	"POST /api/trash/restore":       {action: "trash.restore_many"},
	"POST /api/trash/purge":         {action: "trash.purge_many"},
	"POST /api/trash/empty":         {action: "trash.empty_all"},
	"PUT /api/photos/exclusions":    {action: "photos.exclude", target: photoExclusionTarget},
	"DELETE /api/photos/exclusions": {action: "photos.include", target: photoExclusionTarget},
	"POST /api/spaces/{id}/trash/{trashId}/restore": {action: "trash.restore", target: func(r *nethttp.Request) (string, string, string, map[string]any) {
		return r.PathValue("id"), "", "", map[string]any{"trash_id": r.PathValue("trashId")}
	}},
	"DELETE /api/spaces/{id}/trash/{trashId}": {action: "trash.purge", target: func(r *nethttp.Request) (string, string, string, map[string]any) {
		return r.PathValue("id"), "", "", map[string]any{"trash_id": r.PathValue("trashId")}
	}},
	"POST /api/spaces/{id}/nodes/{nodeId}/versions/{v}/restore": {action: "version.restore", target: versionTarget},
	"DELETE /api/spaces/{id}/nodes/{nodeId}/versions/{v}":       {action: "version.delete", target: versionTarget},
}

func pairingTarget(r *nethttp.Request) (string, string, string, map[string]any) {
	return "", "", "", map[string]any{"pairing": r.PathValue("id")}
}

func photoExclusionTarget(r *nethttp.Request) (string, string, string, map[string]any) {
	return r.URL.Query().Get("space"), "", r.URL.Query().Get("path"), nil
}

func versionTarget(r *nethttp.Request) (string, string, string, map[string]any) {
	return r.PathValue("id"), r.PathValue("nodeId"), "", map[string]any{"version": r.PathValue("v")}
}

func resultOf(status int) string {
	switch {
	case status < 400:
		return domain.ResultOK
	case status == nethttp.StatusUnauthorized || status == nethttp.StatusForbidden || status == nethttp.StatusTooManyRequests:
		return domain.ResultDenied
	}
	return domain.ResultError
}

// audited wraps the router: once the route is known (the mux sets Request.Pattern), the operations listed in
// auditRoutes are recorded with their outcome. Request bodies are never read, so nothing secret can reach the log.
func (d Deps) audited(next nethttp.Handler) nethttp.Handler {
	if d.Audit == nil {
		return next
	}
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		rt, ok := auditRoutes[r.Pattern]
		if !ok {
			return
		}
		status := sw.status
		if status == 0 {
			status = nethttp.StatusOK
		}
		res := resultOf(status)
		if res != domain.ResultOK && !rt.failures {
			return
		}
		ev := audit.Event{Action: rt.action, Result: res}
		if rt.anonymous && (rt.always || res != domain.ResultOK) {
			ev.Actor = domain.ActorAnonymous
		}
		if rt.target != nil {
			ev.SpaceID, ev.NodeUUID, ev.Path, ev.Details = rt.target(r)
		}
		d.record(r, ev)
	})
}
