package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/update"
)

// UpdateService checks for releases and replaces the server binary.
type UpdateService interface {
	Status() update.Status
	Check(ctx context.Context) error
	UpdateBinary(ctx context.Context) (string, error)
	Revert() error
	Restart()
}

func (d Deps) registerUpdates(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/admin/updates", d.getUpdates)
	mux.HandleFunc("POST /api/admin/updates/check", d.checkUpdates)
	mux.HandleFunc("POST /api/admin/updates/binary", d.updateBinary)
	mux.HandleFunc("POST /api/admin/updates/binary/revert", d.revertBinary)
}

func updatesJSON(st update.Status) map[string]any {
	var checked *string
	if st.CheckedAt != nil {
		v := st.CheckedAt.UTC().Format(time.RFC3339)
		checked = &v
	}
	var errMsg *string
	if st.Error != "" {
		e := st.Error
		errMsg = &e
	}
	b := st.Binary
	return map[string]any{
		"binary": map[string]any{
			"current": b.Current, "latest": b.Latest, "available": b.Available, "can_update": b.CanUpdate, "reason": b.Reason,
			"override": b.Override, "installed": b.Installed, "reverted": b.Reverted,
		},
		"image":         map[string]any{"current": st.Image.Current, "latest_min": st.Image.LatestMin, "required": st.Image.Required},
		"app":           map[string]any{"min_app": st.App.MinApp, "latest": st.App.Latest},
		"check_enabled": st.Enabled, "checked_at": checked, "error": errMsg,
	}
}

func (d Deps) getUpdates(w nethttp.ResponseWriter, r *nethttp.Request) {
	writeJSON(w, nethttp.StatusOK, updatesJSON(d.Update.Status()))
}

func (d Deps) checkUpdates(w nethttp.ResponseWriter, r *nethttp.Request) {
	// A failed check is part of the status (its error), not a failure of this request.
	if err := d.Update.Check(r.Context()); err != nil {
		d.Logger.WarnContext(r.Context(), "update check failed", "err", err, "request_id", RequestID(r.Context()))
	}
	writeJSON(w, nethttp.StatusOK, updatesJSON(d.Update.Status()))
}

// updateFail answers 409 with the reason of a refusal (422 for a downloaded file that does not verify), 502 otherwise.
func (d Deps) updateFail(w nethttp.ResponseWriter, r *nethttp.Request, err error) {
	if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrInvalid) {
		status := nethttp.StatusConflict
		if errors.Is(err, domain.ErrInvalid) {
			status = nethttp.StatusUnprocessableEntity
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	d.Logger.WarnContext(r.Context(), "binary update failed", "err", err, "request_id", RequestID(r.Context()))
	writeJSON(w, nethttp.StatusBadGateway, map[string]string{"error": err.Error()})
}

func (d Deps) updateBinary(w nethttp.ResponseWriter, r *nethttp.Request) {
	from := d.Update.Status().Binary.Current
	version, err := d.Update.UpdateBinary(r.Context())
	if err != nil {
		d.updateFail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "update.binary", Details: map[string]any{"from": from, "to": version}})
	writeJSON(w, nethttp.StatusAccepted, map[string]any{"version": version, "restarting": true})
	if f, ok := w.(nethttp.Flusher); ok {
		f.Flush()
	}
	d.Update.Restart()
}

func (d Deps) revertBinary(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Update.Revert(); err != nil {
		d.updateFail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "update.revert"})
	writeJSON(w, nethttp.StatusAccepted, map[string]any{"restarting": true})
	if f, ok := w.(nethttp.Flusher); ok {
		f.Flush()
	}
	d.Update.Restart()
}
