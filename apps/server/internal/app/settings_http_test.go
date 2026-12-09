package app

import (
	"context"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type paramView struct {
	Key     string `json:"key"`
	Env     string `json:"env"`
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	Default string `json:"default"`
	Source  string `json:"source"`
	Locked  bool   `json:"locked"`
}

func (l *lenv) params() map[string]paramView {
	l.t.Helper()
	rec := l.do("GET", "/api/settings", "")
	l.status(rec, 200)
	var out struct {
		Items   []paramView `json:"items"`
		Startup []struct {
			Key string `json:"key"`
			Env string `json:"env"`
		} `json:"startup"`
	}
	decodeJSON(l.t, rec.Body.Bytes(), &out)
	if len(out.Startup) < 4 {
		l.t.Errorf("startup values missing: %+v", out.Startup)
	}
	m := map[string]paramView{}
	for _, p := range out.Items {
		m[p.Key] = p
	}
	return m
}

func TestSettingsEditAppliesLiveAndIsAudited(t *testing.T) {
	l := newLinkEnv(t)
	p := l.params()
	if len(p) != 6 || p["link_max_days"].Value != "90" || p["link_max_days"].Source != "default" || p["miniscan"].Kind != "bool" {
		t.Fatalf("params = %+v", p)
	}

	// A link validity beyond the default maximum is refused, then accepted once the maximum is raised: no restart.
	far := l.clk.Now().Add(120 * 24 * time.Hour).UTC().Format(time.RFC3339)
	body := `{"space_id":"` + l.space.ID + `","node_id":"` + mustNode(t, l.core, l.space.ID, "docs/report.txt").UUID + `","expires_at":"` + far + `"}`
	l.status(l.do("POST", "/api/links", body), 400)
	rec := l.do("PUT", "/api/settings/link_max_days", `{"value":"365"}`)
	l.status(rec, 200)
	var one paramView
	decodeJSON(t, rec.Body.Bytes(), &one)
	if one.Value != "365" || one.Source != "stored" || one.Locked {
		t.Errorf("param = %+v", one)
	}
	l.status(l.do("POST", "/api/links", body), 201)
	if got := l.core.Settings.LinkMaxDays(); got != 365 {
		t.Errorf("LinkMaxDays = %d", got)
	}

	// The change is in the activity log, with the old and the new value.
	items, _, raw := l.audit("?action=settings.update")
	if len(items) != 1 || items[0].Actor != "owner" || items[0].Details["key"] != "link_max_days" ||
		items[0].Details["old"] != "90" || items[0].Details["new"] != "365" {
		t.Fatalf("audit = %s", raw)
	}

	// Refused values and unknown keys.
	l.status(l.do("PUT", "/api/settings/link_max_days", `{"value":"99999"}`), 400)
	l.status(l.do("PUT", "/api/settings/nope", `{"value":"1"}`), 404)
	// null goes back to the default.
	l.status(l.do("PUT", "/api/settings/link_max_days", `{"value":null}`), 200)
	if got := l.core.Settings.LinkMaxDays(); got != 90 {
		t.Errorf("after reset: %d", got)
	}
	// Nothing else was recorded for the refused attempts.
	if items, _, _ := l.audit("?action=settings.update"); len(items) != 2 {
		t.Errorf("%d settings events, want 2 (update and reset)", len(items))
	}
}

func TestSettingsLockedByEnvironment(t *testing.T) {
	e := newEnv(t)
	e.cfg.EnvSet = map[string]bool{"EDRIVE_MINISCAN": true}
	e.cfg.MiniScan = false
	core := e.open(t)
	defer core.Close()
	if core.Settings.MiniScan() {
		t.Fatal("the environment value must win")
	}
	if _, err := core.Settings.Set(context.Background(), "miniscan", "true"); err == nil {
		t.Fatal("a locked setting must refuse a change")
	}
	for _, p := range core.Settings.List() {
		if p.Key == "miniscan" && (!p.Locked || p.Env != "EDRIVE_MINISCAN") {
			t.Errorf("param = %+v", p)
		}
	}
}

func TestSettingsPersistAcrossRestart(t *testing.T) {
	e := newEnv(t)
	core := e.open(t)
	if _, err := core.Settings.Set(context.Background(), "max_upload_size", "5242880"); err != nil {
		t.Fatal(err)
	}
	core.Close()
	core = e.open(t)
	defer core.Close()
	if got := core.Settings.MaxUploadSize(); got != 5242880 {
		t.Errorf("MaxUploadSize = %d after restart", got)
	}
}

func TestProfileDisplayNameAndCredentialDates(t *testing.T) {
	l := newLinkEnv(t)
	var prof struct {
		DisplayName       string  `json:"display_name"`
		CreatedAt         string  `json:"created_at"`
		PasswordChangedAt *string `json:"password_changed_at"`
		TOTPEnrolledAt    *string `json:"totp_enrolled_at"`
	}
	rec := l.do("GET", "/api/account", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &prof)
	if prof.DisplayName != "" || prof.CreatedAt == "" || prof.PasswordChangedAt == nil || prof.TOTPEnrolledAt == nil {
		t.Fatalf("profile = %+v", prof)
	}
	rec = l.do("PATCH", "/api/account", `{"display_name":"  Ada Lovelace "}`)
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &prof)
	if prof.DisplayName != "Ada Lovelace" {
		t.Errorf("name = %q", prof.DisplayName)
	}
	l.status(l.do("PATCH", "/api/account", `{"display_name":"bad\u0007name"}`), 400)
	l.status(l.do("PATCH", "/api/account", `{}`), 400)
	if items, _, _ := l.audit("?action=account.profile_update"); len(items) != 1 {
		t.Errorf("%d profile events, want 1", len(items))
	}
}

func TestSystemStorageAndAlertsEndpoints(t *testing.T) {
	l := newLinkEnv(t)

	var sys struct {
		Version string `json:"version"`
		Uptime  *int64 `json:"uptime_seconds"`
		Go      string `json:"go_version"`
		Arch    string `json:"arch"`
		Tools   []struct {
			Name    string `json:"name"`
			Enables string `json:"enables"`
			Found   bool   `json:"found"`
		} `json:"tools"`
		Workers []struct {
			ID string `json:"id"`
		} `json:"workers"`
		Alerts []struct {
			ID string `json:"id"`
		} `json:"alerts"`
	}
	rec := l.do("GET", "/api/system", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &sys)
	if sys.Version != "test" || sys.Uptime == nil || sys.Go == "" || sys.Arch == "" || len(sys.Tools) != 3 {
		t.Fatalf("system = %s", rec.Body.String())
	}
	ids := map[string]bool{}
	for _, w := range sys.Workers {
		ids[w.ID] = true
	}
	for _, want := range []string{"thumbnails", "documents", "duplicates", "scans"} {
		if !ids[want] {
			t.Errorf("worker %q missing: %s", want, rec.Body.String())
		}
	}

	// The alerts endpoint agrees with the alerts of the system report, and a missing tool is one of them.
	var al struct {
		Items []struct {
			ID, Severity, Message, Tab string
		} `json:"items"`
	}
	rec = l.do("GET", "/api/alerts", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &al)
	if len(al.Items) != len(sys.Alerts) {
		t.Errorf("alerts differ: %d vs %d", len(al.Items), len(sys.Alerts))
	}
	for _, tl := range sys.Tools {
		if tl.Found {
			continue
		}
		var seen bool
		for _, a := range al.Items {
			seen = seen || a.ID == "tool."+tl.Name
		}
		if !seen {
			t.Errorf("no alert for the missing tool %s", tl.Name)
		}
	}

	// Storage: the one space, its filesystem, and the state directory by category.
	var st struct {
		Total  uint64 `json:"total_bytes"`
		Used   uint64 `json:"used_bytes"`
		Spaces []struct {
			SpaceID string  `json:"space_id"`
			Total   uint64  `json:"total"`
			Error   *string `json:"error"`
		} `json:"spaces"`
		State struct {
			Databases  int64 `json:"databases"`
			Thumbnails int64 `json:"thumbnails"`
			Total      int64 `json:"total"`
		} `json:"state"`
	}
	rec = l.do("GET", "/api/storage", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &st)
	if len(st.Spaces) != 1 || st.Spaces[0].SpaceID != l.space.ID || st.Spaces[0].Error != nil || st.Total == 0 || st.Used > st.Total {
		t.Fatalf("storage = %s", rec.Body.String())
	}
	if st.State.Databases == 0 || st.State.Total < st.State.Databases {
		t.Errorf("state = %+v", st.State)
	}

	// Clearing the thumbnail cache removes the files and is recorded.
	thumbs := filepath.Join(l.core.cfg.StateDir, "cache", "thumbs", "ab")
	if err := os.MkdirAll(thumbs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(thumbs, "abcdef0123456789-g.webp"), []byte("webp"), 0o644); err != nil {
		t.Fatal(err)
	}
	var cleared struct{ Files, Bytes int64 }
	rec = l.do("DELETE", "/api/storage/thumbnails", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &cleared)
	if cleared.Files != 1 || cleared.Bytes != 4 {
		t.Errorf("cleared = %+v", cleared)
	}
	if _, err := os.Stat(thumbs); !os.IsNotExist(err) {
		t.Errorf("cache not emptied: %v", err)
	}
	if items, _, _ := l.audit("?action=storage.clear_thumbnails"); len(items) != 1 {
		t.Errorf("%d clear events, want 1", len(items))
	}

	// Space diagnostics.
	var dg struct {
		Items []struct {
			SpaceID string `json:"space_id"`
			Mounted bool   `json:"mounted"`
			Status  string `json:"status"`
			Items   *int   `json:"items"`
			Scan    struct {
				LastFinishedAt *string `json:"last_finished_at"`
				LastDurationMs *int64  `json:"last_duration_ms"`
			} `json:"scan"`
		} `json:"items"`
	}
	rec = l.do("GET", "/api/diagnostics/spaces", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &dg)
	if len(dg.Items) != 1 || !dg.Items[0].Mounted || dg.Items[0].Status != "active" || dg.Items[0].Items == nil || *dg.Items[0].Items == 0 ||
		dg.Items[0].Scan.LastFinishedAt == nil || dg.Items[0].Scan.LastDurationMs == nil {
		t.Fatalf("diagnostics = %s", rec.Body.String())
	}

	// A space whose folder disappeared raises a critical alert and shows as not mounted.
	if err := os.Rename(l.root, l.root+"-gone"); err != nil {
		t.Fatal(err)
	}
	rec = l.do("GET", "/api/alerts", "")
	l.status(rec, 200)
	decodeJSON(t, rec.Body.Bytes(), &al)
	var offline bool
	for _, a := range al.Items {
		offline = offline || a.ID == "space."+l.space.ID && a.Severity == "critical" && a.Tab == "spaces"
	}
	if !offline {
		t.Errorf("no alert for the missing folder: %s", rec.Body.String())
	}
}

func TestUploadLimitFollowsTheSetting(t *testing.T) {
	e := newEnv(t)
	e.cfg.MaxUploadSize = 100
	core := e.open(t)
	defer core.Close()
	sp, _ := seedSpace(t, e, core)
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	c := tusClient{t: t, base: srv.URL}
	m := meta("space_id", sp.ID, "parent_path", "/", "filename", "big")
	if resp, _ := c.create(101, m); resp.StatusCode != nethttp.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
	if _, err := core.Settings.Set(context.Background(), "max_upload_size", "1048576"); err != nil {
		t.Fatal(err)
	}
	if resp, _ := c.create(101, m); resp.StatusCode != 201 { // no restart needed
		t.Fatalf("after raising the limit: status = %d, want 201", resp.StatusCode)
	}
}
