package http

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"e-drive/internal/admin"
	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/media"
	"e-drive/internal/settings"
	"e-drive/internal/sysinfo"
)

// SettingsService lists and edits the runtime settings.
type SettingsService interface {
	List() []settings.Param
	Set(ctx context.Context, key, value string) (settings.Change, error)
}

// AdminService provides the diagnostics of the settings page.
type AdminService interface {
	Startup() []admin.StartupSetting
	Spaces(ctx context.Context) ([]admin.SpaceDiag, error)
	Storage(ctx context.Context, withState bool) (admin.StorageReport, error)
	ClearThumbnails(ctx context.Context) (files int, bytes int64, err error)
	CleanupThumbnails(ctx context.Context) (media.GCReport, error)
	System(ctx context.Context) (admin.SystemReport, error)
	Alerts(ctx context.Context) ([]admin.Alert, error)
}

// maxDisplayNameLen is the longest display name, in characters.
const maxDisplayNameLen = 60

func (d Deps) registerProfile(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/account", d.getProfile)
	mux.HandleFunc("PATCH /api/account", d.patchProfile)
}

func (d Deps) registerAdmin(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/alerts", d.listAlerts)
	mux.HandleFunc("GET /api/system", d.getSystem)
	mux.HandleFunc("GET /api/storage", d.getStorage)
	mux.HandleFunc("DELETE /api/storage/thumbnails", d.clearThumbnails)
	mux.HandleFunc("POST /api/storage/thumbnails/cleanup", d.cleanupThumbnails)
	mux.HandleFunc("GET /api/diagnostics/spaces", d.spaceDiagnostics)
	if d.Settings != nil {
		mux.HandleFunc("GET /api/settings", d.listSettings)
		mux.HandleFunc("PUT /api/settings/{key}", d.putSetting)
	}
}

// ---- Profile ----------------------------------------------------------------------------------

type profileJSON struct {
	DisplayName       string  `json:"display_name"`
	CreatedAt         string  `json:"created_at"`
	PasswordChangedAt *string `json:"password_changed_at"`
	TOTPEnrolledAt    *string `json:"totp_enrolled_at"`
}

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

func toProfileJSON(p domain.Profile) profileJSON {
	return profileJSON{
		DisplayName: p.DisplayName, CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
		PasswordChangedAt: timePtr(p.PasswordChangedAt), TOTPEnrolledAt: timePtr(p.TOTPEnrolledAt),
	}
}

func (d Deps) getProfile(w nethttp.ResponseWriter, r *nethttp.Request) {
	p, err := d.Profiles.Profile(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toProfileJSON(p))
}

func (d Deps) patchProfile(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		DisplayName *string `json:"display_name"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	if body.DisplayName == nil {
		writeError(w, nethttp.StatusBadRequest, "nothing_to_update", "nothing to update")
		return
	}
	name := strings.TrimSpace(*body.DisplayName)
	if utf8.RuneCountInString(name) > maxDisplayNameLen || strings.ContainsFunc(name, unicode.IsControl) {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("the name must be at most %d printable characters", maxDisplayNameLen),
		})
		return
	}
	if err := d.Profiles.SetDisplayName(r.Context(), name); err != nil {
		d.fail(w, r, err)
		return
	}
	p, err := d.Profiles.Profile(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toProfileJSON(p))
}

// ---- Settings ---------------------------------------------------------------------------------

type paramJSON struct {
	Key         string `json:"key"`
	Env         string `json:"env"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Value       string `json:"value"`
	Default     string `json:"default"`
	Source      string `json:"source"`
	Locked      bool   `json:"locked"`
	Min         string `json:"min,omitempty"`
	Max         string `json:"max,omitempty"`
	ZeroOK      bool   `json:"zero_ok"`
}

func toParamJSON(p settings.Param) paramJSON {
	return paramJSON{
		Key: p.Key, Env: p.Env, Label: p.Label, Description: p.Description, Kind: p.Kind, Value: p.Value, Default: p.Default,
		Source: p.Source, Locked: p.Locked, Min: p.Min, Max: p.Max, ZeroOK: p.ZeroOK,
	}
}

type startupJSON struct {
	Key   string `json:"key"`
	Env   string `json:"env"`
	Label string `json:"label"`
	Value string `json:"value"`
}

func (d Deps) listSettings(w nethttp.ResponseWriter, r *nethttp.Request) {
	items := d.Settings.List()
	out := make([]paramJSON, 0, len(items))
	for _, p := range items {
		out = append(out, toParamJSON(p))
	}
	startup := []startupJSON{}
	if d.Admin != nil {
		for _, s := range d.Admin.Startup() {
			startup = append(startup, startupJSON{Key: s.Key, Env: s.Env, Label: s.Label, Value: s.Value})
		}
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out, "startup": startup})
}

func (d Deps) putSetting(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		// Value is the new value; null or "" goes back to the default.
		Value *string `json:"value"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	value := ""
	if body.Value != nil {
		value = strings.TrimSpace(*body.Value)
	}
	key := r.PathValue("key")
	ch, err := d.Settings.Set(r.Context(), key, value)
	if err != nil {
		if errors.Is(err, settings.ErrLocked) {
			writeJSON(w, nethttp.StatusConflict, map[string]string{"error": err.Error(), "code": "locked"})
			return
		}
		d.fail(w, r, err)
		return
	}
	if ch.Old != ch.New {
		d.record(r, audit.Event{Action: "settings.update", Details: map[string]any{"key": ch.Key, "old": ch.Old, "new": ch.New}})
	}
	for _, p := range d.Settings.List() {
		if p.Key == key {
			writeJSON(w, nethttp.StatusOK, toParamJSON(p))
			return
		}
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// ---- Diagnostics ------------------------------------------------------------------------------

type alertJSON struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	// Code and Params are the stable, translatable form of Message (see api/openapi.yaml).
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
	Tab    string         `json:"tab"`
}

func toAlertsJSON(in []admin.Alert) []alertJSON {
	out := make([]alertJSON, 0, len(in))
	for _, a := range in {
		params := a.Params
		if params == nil {
			params = map[string]any{}
		}
		out = append(out, alertJSON{ID: a.ID, Severity: a.Severity, Message: a.Message, Code: a.Code, Params: params, Tab: a.Tab})
	}
	return out
}

func (d Deps) listAlerts(w nethttp.ResponseWriter, r *nethttp.Request) {
	alerts, err := d.Admin.Alerts(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": toAlertsJSON(alerts)})
}

type toolJSON struct {
	Name    string `json:"name"`
	Enables string `json:"enables"`
	Found   bool   `json:"found"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

type workerJSON struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	Queued    int     `json:"queued"`
	Running   int     `json:"running"`
	Failed    int     `json:"failed"`
	LastError *string `json:"last_error"`
}

func (d Deps) getSystem(w nethttp.ResponseWriter, r *nethttp.Request) {
	rep, err := d.Admin.System(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	tools := make([]toolJSON, 0, len(rep.Tools))
	for _, t := range rep.Tools {
		tools = append(tools, toolJSON{Name: t.Name, Enables: t.Enables, Found: t.Found, Path: t.Path, Version: t.Version})
	}
	workers := make([]workerJSON, 0, len(rep.Workers))
	for _, x := range rep.Workers {
		wj := workerJSON{ID: x.ID, Label: x.Label, Queued: x.Queued, Running: x.Running, Failed: x.Failed}
		if x.LastError != "" {
			e := x.LastError
			wj.LastError = &e
		}
		workers = append(workers, wj)
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"version": d.Version, "started_at": rep.Started.UTC().Format(time.RFC3339), "uptime_seconds": int64(rep.Uptime.Seconds()),
		"go_version": rep.GoVersion, "os": rep.OS, "arch": rep.Arch, "cpus": rep.CPUs,
		"tools": tools, "workers": workers, "alerts": toAlertsJSON(rep.Alerts),
	})
}

type diskJSON struct {
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
	Free  uint64 `json:"free"`
}

func toDiskJSON(d sysinfo.Disk) diskJSON { return diskJSON{Total: d.Total, Used: d.Used, Free: d.Free} }

func (d Deps) getStorage(w nethttp.ResponseWriter, r *nethttp.Request) {
	rep, err := d.Admin.Storage(r.Context(), r.URL.Query().Get("state") != "0")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type spaceDiskJSON struct {
		SpaceID       string    `json:"space_id"`
		Name          string    `json:"name"`
		Root          string    `json:"root"`
		FilesBytes    *int64    `json:"files_bytes"`
		VersionsBytes *int64    `json:"versions_bytes"`
		TrashBytes    *int64    `json:"trash_bytes"`
		UsedBytes     *int64    `json:"used_bytes"`
		Disk          *diskJSON `json:"disk"`
		Error         *string   `json:"error"`
		Shared        bool      `json:"shared"`
	}
	spaces := make([]spaceDiskJSON, 0, len(rep.Spaces))
	for _, s := range rep.Spaces {
		j := spaceDiskJSON{SpaceID: s.SpaceID, Name: s.SpaceName, Root: s.Root, Shared: s.Shared}
		if s.UsageKnown {
			files, versions, trash, used := s.Usage.Files, s.Usage.Versions, s.Usage.Trash, s.Usage.Total()
			j.FilesBytes, j.VersionsBytes, j.TrashBytes, j.UsedBytes = &files, &versions, &trash, &used
		}
		if s.Err != "" {
			e := s.Err
			j.Error = &e
		} else {
			v := toDiskJSON(s.Disk)
			j.Disk = &v
		}
		spaces = append(spaces, j)
	}
	var stateDisk *diskJSON
	if rep.StateDisk != nil {
		v := toDiskJSON(*rep.StateDisk)
		stateDisk = &v
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"used_bytes": rep.UsedBytes, "free_bytes": rep.FreeBytes, "total_bytes": rep.TotalBytes, "spaces": spaces,
		"state": map[string]any{
			"databases": rep.State.Databases, "thumbnails": rep.State.Thumbnails, "trash": rep.State.Trash,
			"versions": rep.State.Versions, "other": rep.State.Other, "total": rep.State.Total,
			"truncated": rep.State.Truncated, "measured_at": measuredAt(rep.State.At),
		},
		"state_disk": stateDisk,
	})
}

func (d Deps) clearThumbnails(w nethttp.ResponseWriter, r *nethttp.Request) {
	files, bytes, err := d.Admin.ClearThumbnails(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"files": files, "bytes": bytes})
}

// cleanupThumbnails deletes the cached thumbnails that no media row refers to any more.
func (d Deps) cleanupThumbnails(w nethttp.ResponseWriter, r *nethttp.Request) {
	rep, err := d.Admin.CleanupThumbnails(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"scanned": rep.Scanned, "files": rep.Files, "bytes": rep.Bytes})
}

func (d Deps) spaceDiagnostics(w nethttp.ResponseWriter, r *nethttp.Request) {
	diags, err := d.Admin.Spaces(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type scanDiagJSON struct {
		Running        bool    `json:"running"`
		LastFinishedAt *string `json:"last_finished_at"`
		LastDurationMs *int64  `json:"last_duration_ms"`
		LastError      *string `json:"last_error"`
		Pending        int     `json:"pending"`
	}
	type diagJSON struct {
		SpaceID        string       `json:"space_id"`
		Name           string       `json:"name"`
		Root           string       `json:"root"`
		Status         string       `json:"status"`
		Mounted        bool         `json:"mounted"`
		ReadOnly       bool         `json:"read_only"`
		ReadOnlyReason *string      `json:"read_only_reason"`
		LastScanAt     *string      `json:"last_scan_at"`
		ScanInterval   string       `json:"scan_interval"`
		Items          *int         `json:"items"`
		Scan           scanDiagJSON `json:"scan"`
	}
	out := make([]diagJSON, 0, len(diags))
	for _, x := range diags {
		sj := toSpaceJSON(x.Space)
		j := diagJSON{
			SpaceID: x.Space.ID, Name: x.Space.Name, Root: x.Space.Root, Status: x.Space.Status, Mounted: x.Mounted,
			ReadOnly: sj.ReadOnly, ReadOnlyReason: sj.ReadOnlyReason, LastScanAt: sj.LastScanAt, ScanInterval: sj.ScanInterval,
			Scan: scanDiagJSON{Running: x.Scan.Running},
		}
		if x.Items >= 0 {
			n := x.Items
			j.Items = &n
		}
		if x.Scan.LastError != "" {
			e := x.Scan.LastError
			j.Scan.LastError = &e
		}
		if l := x.Scan.Last; l != nil {
			f := l.FinishedAt.UTC().Format(time.RFC3339)
			ms := l.Stats.Duration.Milliseconds()
			j.Scan.LastFinishedAt, j.Scan.LastDurationMs, j.Scan.Pending = &f, &ms, l.Stats.Pending
		}
		out = append(out, j)
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

// measuredAt formats the time of a state measurement; it is null when the state was not measured.
func measuredAt(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}
