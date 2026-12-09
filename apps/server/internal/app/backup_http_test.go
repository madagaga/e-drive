package app

import (
	"strings"
	"testing"
	"time"
)

type backupView struct {
	Config struct {
		Enabled  bool   `json:"enabled"`
		Dest     string `json:"dest"`
		Path     string `json:"path"`
		Hour     int    `json:"hour"`
		DBCopies int    `json:"db_copies"`
	} `json:"config"`
	Databases struct {
		Count  int     `json:"count"`
		LastAt *string `json:"last_at"`
	} `json:"databases"`
	Running *struct{} `json:"running"`
	LastRun *struct{} `json:"last_run"`
}

func (l *lenv) backupView() backupView {
	l.t.Helper()
	rec := l.do("GET", "/api/backup", "")
	l.status(rec, 200)
	var v backupView
	decodeJSON(l.t, rec.Body.Bytes(), &v)
	return v
}

func TestBackupEndpoints(t *testing.T) {
	l := newLinkEnv(t)
	v := l.backupView()
	if v.Config.Enabled || v.Config.Hour != 3 || v.Config.DBCopies != 7 || v.Databases.Count != 0 || v.LastRun != nil {
		t.Fatalf("initial view = %+v", v)
	}

	// Saving a configuration is validated and audited; the backup stays off.
	dest := t.TempDir()
	l.status(l.do("PUT", "/api/backup/config", `{"dest":"local","path":"relative/path"}`), 400)
	l.status(l.do("PUT", "/api/backup/config", `{"hour":24}`), 400)
	l.status(l.do("PUT", "/api/backup/config", `{"dest":"ssh","host":"-oProxyCommand=x","user":"bk","path":"/srv/b"}`), 400)
	l.status(l.do("PUT", "/api/backup/config", `{"dest":"ssh","host":"nas","user":"bk","path":"/srv/b; rm -rf /"}`), 400)
	l.status(l.do("PUT", "/api/backup/config", `{"unknown":1}`), 400)
	rec := l.do("PUT", "/api/backup/config", `{"dest":"local","path":`+jsonString(dest)+`,"hour":4}`)
	l.status(rec, 200)
	if v = l.backupView(); v.Config.Hour != 4 || v.Config.Dest != "local" || v.Config.Enabled {
		t.Errorf("saved view = %+v", v)
	}
	if items, _, _ := l.audit("?action=backup.config_update"); len(items) != 1 {
		t.Errorf("config_update events: %d", len(items))
	}

	// The backup cannot run while it is off; the copy of the databases can.
	l.status(l.do("POST", "/api/backup/run", ""), 409)
	l.status(l.do("POST", "/api/backup/db-copy", ""), 202)
	deadline := time.Now().Add(20 * time.Second)
	for l.backupView().Databases.Count == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the copy did not finish")
		}
		time.Sleep(50 * time.Millisecond)
	}
	v = l.backupView()
	if v.Databases.LastAt == nil {
		t.Errorf("view after copy = %+v", v)
	}
	if items, _, _ := l.audit("?action=backup.run"); len(items) != 1 || items[0].Actor != "system" {
		t.Errorf("backup.run events: %+v", items)
	}

	// Enabling needs rsync on the machine; with it, the backup is on and "Back up now" is accepted.
	rec = l.do("PUT", "/api/backup/config", `{"enabled":true}`)
	switch rec.Code {
	case 200:
		if items, _, _ := l.audit("?action=backup.enable"); len(items) != 1 {
			t.Errorf("enable events: %d", len(items))
		}
	case 409:
		if !strings.Contains(rec.Body.String(), "rsync") {
			t.Errorf("409 without the reason: %s", rec.Body.String())
		}
	default:
		t.Fatalf("enable: %d %s", rec.Code, rec.Body.String())
	}

	// Snapshots: none yet; browsing refuses traversal and unknown names.
	rec = l.do("GET", "/api/backup/snapshots", "")
	l.status(rec, 200)
	l.status(l.do("GET", "/api/backup/snapshots/nope/spaces", ""), 400)
	l.status(l.do("GET", "/api/backup/snapshots/2026-12-08T030000/browse?space=../x", ""), 400)
	l.status(l.do("POST", "/api/backup/snapshots/2026-12-08T030000/restore", `{"space":"`+l.space.ID+`","path":"../../etc"}`), 400)
	l.status(l.do("POST", "/api/backup/host-key", `{"host":"bad host","port":22,"fingerprint":"x"}`), 400)
	l.status(l.do("POST", "/api/backup/cancel", ""), 204)
}

func jsonString(s string) string {
	b := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
	return `"` + b + `"`
}
