package http

import (
	"context"
	"errors"
	nethttp "net/http"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/backup"
	"e-drive/internal/domain"
)

// BackupService is the backup feature.
type BackupService interface {
	Status(ctx context.Context) (backup.Status, error)
	SetConfig(ctx context.Context, c backup.Config) (backup.Change, error)
	StartBackup(trigger string) error
	StartDBCopy(trigger string) error
	Cancel() bool
	EnsureKey(ctx context.Context) (string, error)
	TestConnection(ctx context.Context, c backup.Config) (backup.TestResult, error)
	AcceptHostKey(ctx context.Context, host string, port int, fingerprint string) error
	Snapshots(ctx context.Context) ([]backup.SnapshotInfo, error)
	SnapshotSpaces(ctx context.Context, snapshot string) ([]backup.SnapshotSpace, error)
	Browse(ctx context.Context, snapshot, spaceID, rel string) ([]backup.Entry, error)
	Restore(ctx context.Context, snapshot, spaceID, rel string) (backup.RestoreResult, error)
}

func (d Deps) registerBackup(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/backup", d.getBackup)
	mux.HandleFunc("PUT /api/backup/config", d.putBackupConfig)
	mux.HandleFunc("POST /api/backup/run", d.runBackup)
	mux.HandleFunc("POST /api/backup/db-copy", d.runDBCopy)
	mux.HandleFunc("POST /api/backup/cancel", d.cancelBackup)
	mux.HandleFunc("POST /api/backup/ssh-key", d.postBackupKey)
	mux.HandleFunc("POST /api/backup/test", d.testBackup)
	mux.HandleFunc("POST /api/backup/host-key", d.acceptHostKey)
	mux.HandleFunc("GET /api/backup/snapshots", d.listSnapshots)
	mux.HandleFunc("GET /api/backup/snapshots/{name}/spaces", d.snapshotSpaces)
	mux.HandleFunc("GET /api/backup/snapshots/{name}/browse", d.browseSnapshot)
	mux.HandleFunc("POST /api/backup/snapshots/{name}/restore", d.restoreSnapshot)
}

type backupConfigJSON struct {
	Enabled        bool     `json:"enabled"`
	Dest           string   `json:"dest"`
	Path           string   `json:"path"`
	Host           string   `json:"host"`
	User           string   `json:"user"`
	Port           int      `json:"port"`
	ExcludedSpaces []string `json:"excluded_spaces"`
	Hour           int      `json:"hour"`
	KeepDaily      int      `json:"keep_daily"`
	KeepWeekly     int      `json:"keep_weekly"`
	KeepMonthly    int      `json:"keep_monthly"`
	DBCopies       int      `json:"db_copies"`
}

func toBackupConfigJSON(c backup.Config) backupConfigJSON {
	ex := c.ExcludedSpaces
	if ex == nil {
		ex = []string{}
	}
	return backupConfigJSON{
		Enabled: c.Enabled, Dest: c.Dest, Path: c.Path, Host: c.Host, User: c.User, Port: c.Port, ExcludedSpaces: ex,
		Hour: c.Hour, KeepDaily: c.KeepDaily, KeepWeekly: c.KeepWeekly, KeepMonthly: c.KeepMonthly, DBCopies: c.DBCopies,
	}
}

func (j backupConfigJSON) config() backup.Config {
	return backup.Config{
		Enabled: j.Enabled, Dest: j.Dest, Path: j.Path, Host: j.Host, User: j.User, Port: j.Port, ExcludedSpaces: j.ExcludedSpaces,
		Hour: j.Hour, KeepDaily: j.KeepDaily, KeepWeekly: j.KeepWeekly, KeepMonthly: j.KeepMonthly, DBCopies: j.DBCopies,
	}
}

type backupRunJSON struct {
	Kind       string  `json:"kind"`
	StartedAt  string  `json:"started_at"`
	FinishedAt string  `json:"finished_at"`
	Result     string  `json:"result"`
	Snapshot   string  `json:"snapshot"`
	Bytes      int64   `json:"bytes"`
	Error      *string `json:"error"`
	// ErrorCode and ErrorParams are the translatable form of Error when the service wrote it itself (canceled, warnings,
	// skipped); both are empty for the free-text error of a failed run.
	ErrorCode   *string        `json:"error_code"`
	ErrorParams map[string]any `json:"error_params"`
}

func toBackupRunJSON(r *domain.BackupRun) *backupRunJSON {
	if r == nil {
		return nil
	}
	j := &backupRunJSON{
		Kind: r.Kind, StartedAt: r.StartedAt.UTC().Format(time.RFC3339), FinishedAt: r.FinishedAt.UTC().Format(time.RFC3339),
		Result: r.Result, Snapshot: r.Snapshot, Bytes: r.Bytes,
	}
	if r.Error != "" {
		e := r.Error
		j.Error = &e
		if c, p := backup.ErrorCode(e); c != "" {
			j.ErrorCode, j.ErrorParams = &c, p
		}
	}
	return j
}

type toolStateJSON struct {
	Found   bool   `json:"found"`
	Version string `json:"version"`
}

func (d Deps) getBackup(w nethttp.ResponseWriter, r *nethttp.Request) {
	st, err := d.Backup.Status(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type spaceJSON struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Status   string `json:"status"`
		Selected bool   `json:"selected"`
	}
	spaces := []spaceJSON{}
	if d.Spaces != nil {
		list, err := d.Spaces.List(r.Context())
		if err != nil {
			d.fail(w, r, err)
			return
		}
		for _, sp := range list {
			spaces = append(spaces, spaceJSON{ID: sp.ID, Name: sp.Name, Status: sp.Status, Selected: st.Config.SpaceIncluded(sp.ID)})
		}
	}
	type copyJSON struct {
		Name string `json:"name"`
		At   string `json:"at"`
		Size int64  `json:"size"`
	}
	copies := make([]copyJSON, 0, len(st.DBCopies))
	var total int64
	for _, c := range st.DBCopies {
		copies = append(copies, copyJSON{Name: c.Name, At: c.At.UTC().Format(time.RFC3339), Size: c.Size})
		total += c.Size
	}
	var lastCopy *string
	if len(st.DBCopies) > 0 {
		v := st.DBCopies[0].At.UTC().Format(time.RFC3339)
		lastCopy = &v
	}
	var running any
	if p := st.Running; p != nil {
		running = map[string]any{
			"kind": p.Kind, "phase": p.Phase, "item": p.Item, "bytes": p.Bytes, "started_at": p.StartedAt.UTC().Format(time.RFC3339),
		}
	}
	var publicKey *string
	if st.PublicKey != "" {
		publicKey = &st.PublicKey
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"config": toBackupConfigJSON(st.Config),
		"tools":  map[string]toolStateJSON{"rsync": {st.Rsync.Found, st.Rsync.Version}, "ssh": {st.SSH.Found, st.SSH.Version}},
		"databases": map[string]any{
			"count": len(st.DBCopies), "size": total, "last_at": lastCopy, "last_run": toBackupRunJSON(st.LastDBRun),
			"next_at": st.NextDBCopy.UTC().Format(time.RFC3339), "copies": copies,
		},
		"public_key": publicKey, "host_key_accepted": st.HostKnown, "spaces": spaces, "running": running,
		"last_run": toBackupRunJSON(st.LastRun), "next_run": nextRunJSON(st.NextRun),
	})
}

func nextRunJSON(t *time.Time) *string {
	if t == nil {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

func (d Deps) putBackupConfig(w nethttp.ResponseWriter, r *nethttp.Request) {
	st, err := d.Backup.Status(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	body := toBackupConfigJSON(st.Config) // fields that are absent keep their value
	if !d.decode(w, r, &body, false) {
		return
	}
	ch, err := d.Backup.SetConfig(r.Context(), body.config())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	action := "backup.config_update"
	switch {
	case ch.New.Enabled && !ch.Old.Enabled:
		action = "backup.enable"
	case !ch.New.Enabled && ch.Old.Enabled:
		action = "backup.disable"
	}
	details := map[string]any{"dest": ch.New.Dest, "path": ch.New.Path, "host": ch.New.Host, "hour": ch.New.Hour}
	d.record(r, audit.Event{Action: action, Details: details})
	d.getBackup(w, r)
}

func (d Deps) runBackup(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Backup.StartBackup("manual"); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusAccepted)
}

func (d Deps) runDBCopy(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Backup.StartDBCopy("manual"); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusAccepted)
}

func (d Deps) cancelBackup(w nethttp.ResponseWriter, _ *nethttp.Request) {
	d.Backup.Cancel()
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) postBackupKey(w nethttp.ResponseWriter, r *nethttp.Request) {
	pub, err := d.Backup.EnsureKey(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]string{"public_key": pub})
}

func (d Deps) testBackup(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body backupConfigJSON
	if !d.decode(w, r, &body, false) {
		return
	}
	res, err := d.Backup.TestConnection(r.Context(), body.config())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var hk any
	if res.HostKey != nil {
		hk = map[string]string{"type": res.HostKey.Type, "fingerprint": res.HostKey.Fingerprint, "state": string(res.HostKey.State)}
	}
	params := res.Params
	if params == nil {
		params = map[string]any{}
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"ok": res.OK, "message": res.Message, "code": res.Code, "params": params, "host_key": hk})
}

func (d Deps) acceptHostKey(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Host        string `json:"host"`
		Port        int    `json:"port"`
		Fingerprint string `json:"fingerprint"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	if err := backup.ValidateHost(body.Host); err != nil {
		d.fail(w, r, err)
		return
	}
	if body.Port < 1 || body.Port > 65535 {
		writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "invalid port"})
		return
	}
	if err := d.Backup.AcceptHostKey(r.Context(), body.Host, body.Port, body.Fingerprint); err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "backup.host_key_accept", Details: map[string]any{"host": body.Host, "port": body.Port, "fingerprint": body.Fingerprint}})
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) listSnapshots(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Backup.Snapshots(r.Context())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) { // nothing configured yet
			writeJSON(w, nethttp.StatusOK, map[string]any{"items": []any{}})
			return
		}
		d.fail(w, r, err)
		return
	}
	type snapJSON struct {
		Name   string `json:"name"`
		At     string `json:"at"`
		Latest bool   `json:"latest"`
	}
	out := make([]snapJSON, 0, len(list))
	for _, s := range list {
		out = append(out, snapJSON{Name: s.Name, At: s.At.UTC().Format(time.RFC3339), Latest: s.Latest})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) snapshotSpaces(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Backup.SnapshotSpaces(r.Context(), r.PathValue("name"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type spJSON struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	out := make([]spJSON, 0, len(list))
	for _, s := range list {
		out = append(out, spJSON{ID: s.ID, Name: s.Name})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) browseSnapshot(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	list, err := d.Backup.Browse(r.Context(), r.PathValue("name"), q.Get("space"), q.Get("path"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type entryJSON struct {
		Name       string `json:"name"`
		Dir        bool   `json:"dir"`
		Size       int64  `json:"size"`
		ModifiedAt string `json:"modified_at"`
	}
	out := make([]entryJSON, 0, len(list))
	for _, e := range list {
		out = append(out, entryJSON{Name: e.Name, Dir: e.Dir, Size: e.Size, ModifiedAt: e.ModTime.UTC().Format(time.RFC3339)})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) restoreSnapshot(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Space string `json:"space"`
		Path  string `json:"path"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	name := r.PathValue("name")
	res, err := d.Backup.Restore(r.Context(), name, body.Space, body.Path)
	ev := audit.Event{Action: "backup.restore", SpaceID: body.Space, Path: body.Path,
		Details: map[string]any{"snapshot": name, "files": res.Files, "bytes": res.Bytes}}
	if err != nil {
		ev.Result = domain.ResultError
		d.record(r, ev)
		d.fail(w, r, err)
		return
	}
	d.record(r, ev)
	writeJSON(w, nethttp.StatusOK, map[string]any{"folder": res.Folder, "files": res.Files, "bytes": res.Bytes, "skipped": res.Skipped})
}
