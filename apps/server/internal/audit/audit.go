// Package audit records the security-relevant events (logins, link accesses, deletions, settings) in the
// append-only audit log of the system database. Recording never fails the operation it describes.
package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"e-drive/internal/domain"
)

const (
	// DefaultRetention is how long events are kept.
	DefaultRetention = 365 * 24 * time.Hour

	maxDetailsLen = 2048
	maxFieldLen   = 512
)

// Event is what a caller reports. Result defaults to domain.ResultOK, Actor to domain.ActorOwner.
type Event struct {
	Actor    string
	IP       string
	Action   string
	SpaceID  string
	NodeUUID string
	Path     string
	Result   string
	// Details is serialized as a JSON object. Keys that look like secrets are dropped (see Scrub).
	Details map[string]any
}

// Log is the audit recorder.
type Log struct {
	store domain.AuditStore
	log   *slog.Logger
	now   func() time.Time
}

// New builds a Log. now defaults to time.Now.
func New(store domain.AuditStore, log *slog.Logger, now func() time.Time) *Log {
	if log == nil {
		log = slog.Default()
	}
	if now == nil {
		now = time.Now
	}
	return &Log{store: store, log: log, now: now}
}

// Record appends an event. A failure is logged, never returned: an audit problem must not turn a successful
// operation into an error (nor hide a failed one). The write survives the cancellation of the request.
func (l *Log) Record(ctx context.Context, e Event) {
	if l == nil {
		return
	}
	if e.Actor == "" {
		e.Actor = domain.ActorOwner
	}
	if e.Result == "" {
		e.Result = domain.ResultOK
	}
	ev := domain.AuditEvent{
		At: l.now().UTC(), Actor: e.Actor, IP: clip(e.IP, 64), Action: e.Action, SpaceID: clip(e.SpaceID, 64),
		NodeUUID: clip(e.NodeUUID, 64), Path: clip(e.Path, maxFieldLen), Result: e.Result, Details: encodeDetails(e.Details),
	}
	if err := l.store.AddAudit(context.WithoutCancel(ctx), ev); err != nil {
		l.log.Error("audit write failed", "action", e.Action, "err", err)
	}
}

// List returns events, newest first.
func (l *Log) List(ctx context.Context, f domain.AuditFilter) ([]domain.AuditEvent, error) {
	return l.store.ListAudit(ctx, f)
}

// Purge deletes the events older than retention (0 or negative keeps everything) and returns how many.
func (l *Log) Purge(ctx context.Context, retention time.Duration) (int, error) {
	if retention <= 0 {
		return 0, nil
	}
	return l.store.PurgeAudit(ctx, l.now().Add(-retention))
}

// secretKeys are the fragments that mark a details key as holding a secret.
var secretKeys = []string{"password", "passwd", "token", "secret", "totp", "recovery", "cookie", "hash", "authorization"}

// Scrub returns a copy of d without the keys that name a secret (password, token, cookie, ...).
func Scrub(d map[string]any) map[string]any {
	out := make(map[string]any, len(d))
	for k, v := range d {
		lk := strings.ToLower(k)
		secret := false
		for _, s := range secretKeys {
			if strings.Contains(lk, s) {
				secret = true
				break
			}
		}
		if !secret {
			out[k] = v
		}
	}
	return out
}

func encodeDetails(d map[string]any) string {
	if len(d) == 0 {
		return "{}"
	}
	b, err := json.Marshal(Scrub(d))
	if err != nil || len(b) > maxDetailsLen {
		return `{"truncated":true}`
	}
	return string(b)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// TruncateIP anonymizes the address of a link visitor: the last octet of an IPv4 address and everything but
// the first 48 bits of an IPv6 address are zeroed. An unparsable value is dropped.
func TruncateIP(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	a = a.Unmap()
	bits := 24
	if a.Is6() {
		bits = 48
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return ""
	}
	return p.Masked().Addr().String()
}
