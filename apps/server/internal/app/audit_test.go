package app

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func decodeJSON(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("not JSON: %v: %q", err, b)
	}
}

func domainAuditAll() domain.AuditFilter { return domain.AuditFilter{Limit: 500} }

func formatFloat(f float64) string { return strconv.FormatInt(int64(f), 10) }

type auditItem struct {
	ID      float64        `json:"id"`
	At      string         `json:"at"`
	Actor   string         `json:"actor"`
	IP      string         `json:"ip"`
	Action  string         `json:"action"`
	SpaceID string         `json:"space_id"`
	NodeID  string         `json:"node_id"`
	Path    string         `json:"path"`
	Details map[string]any `json:"details"`
	Result  string         `json:"result"`
}

func (l *lenv) audit(query string) (items []auditItem, next *float64, raw string) {
	l.t.Helper()
	rec := l.do("GET", "/api/audit"+query, "")
	l.status(rec, 200)
	var out struct {
		Items      []auditItem `json:"items"`
		NextBefore *float64    `json:"next_before"`
	}
	decodeJSON(l.t, rec.Body.Bytes(), &out)
	return out.Items, out.NextBefore, rec.Body.String()
}

func find(items []auditItem, action string) []auditItem {
	var out []auditItem
	for _, it := range items {
		if it.Action == action {
			out = append(out, it)
		}
	}
	return out
}

func TestAuditLogRecordsTheSecurityEvents(t *testing.T) {
	l := newLinkEnv(t)

	// A failed login is recorded as an anonymous, denied attempt.
	anon := l.fork()
	anon.status(anon.do("POST", "/api/auth/login", `{"password":"wrong password","totp_code":"000000"}`), 401)

	id, token := l.mkLink("docs/report.txt", map[string]any{"password": "swordfish-1", "max_downloads": 5})
	l.status(l.do("PATCH", "/api/links/"+id, `{"max_downloads":6}`), 200)
	const visitor = "198.51.100.77:9999"
	l.status(l.unlock(token, "wrong-password", visitor), 401)
	ck := grantCookie(t, l.unlock(token, "swordfish-1", visitor))
	l.status(l.pub("GET", "/p/"+token, visitor, ck), 200)
	l.status(l.pub("GET", "/p/"+token+"/content", visitor, ck), 200)
	l.status(l.do("DELETE", "/api/spaces/"+l.space.ID+"/nodes?path="+url.QueryEscape("/secret.txt"), ""), 200)
	l.status(l.do("POST", "/api/links/"+id+"/token", ""), 200)
	l.status(l.do("DELETE", "/api/links/"+id, ""), 204)
	l.status(l.do("PATCH", "/api/spaces/"+l.space.ID, `{"scan_interval":"6h"}`), 200)
	writeFile(t, l.root+"-second", "a.txt", "a") // outside the data directory layout of the helper: a sibling mount
	_ = l.do("POST", "/api/spaces", `{"name":"second","root":"share-second"}`)

	items, _, raw := l.audit("?limit=200")
	for _, want := range []string{
		"auth.setup_start", "auth.setup", "auth.login", "link.create", "link.update", "link.password_failure", "link.unlock",
		"link.access", "link.download", "link.rotate", "link.revoke", "trash.move", "space.settings", "space.create",
	} {
		if len(find(items, want)) == 0 {
			t.Errorf("no %q event in %s", want, raw)
		}
	}
	if f := find(items, "auth.login"); len(f) != 1 || f[0].Actor != "anonymous" || f[0].Result != "denied" {
		t.Errorf("failed login: %+v", f)
	}
	if f := find(items, "link.access"); len(f) != 1 || f[0].Actor != "link:"+id || f[0].IP != "198.51.100.0" || f[0].Path != "/docs/report.txt" {
		t.Errorf("link access: %+v", f)
	}
	if f := find(items, "link.password_failure"); len(f) != 1 || f[0].Result != "denied" || f[0].Actor != "link:"+id {
		t.Errorf("password failure: %+v", f)
	}
	if f := find(items, "link.create"); len(f) != 1 || f[0].Actor != "owner" || f[0].SpaceID != l.space.ID || f[0].Details["link_id"] != id {
		t.Errorf("link create: %+v", f)
	}
	if f := find(items, "trash.move"); len(f) != 1 || f[0].Path != "/secret.txt" {
		t.Errorf("trash: %+v", f)
	}
	// Newest first.
	for i := 1; i < len(items); i++ {
		if items[i].ID >= items[i-1].ID {
			t.Fatalf("not newest first at %d", i)
		}
	}
	// Nothing secret is ever written.
	for name, secret := range map[string]string{
		"link token": token, "link password": "swordfish-1", "account password": testPassword, "session": l.cookie,
		"wrong password": "wrong-password",
	} {
		if strings.Contains(raw, secret) {
			t.Errorf("the audit log contains the %s", name)
		}
	}
	all, err := l.core.Store.ListAudit(context.Background(), domainAuditAll())
	if err != nil || len(all) == 0 {
		t.Fatal(err)
	}
	for _, e := range all {
		if strings.Contains(e.Details+e.Path+e.IP+e.Actor, token) || strings.Contains(e.Details, "swordfish") {
			t.Fatalf("secret in stored event %+v", e)
		}
	}
}

func TestAuditFiltersAndPaging(t *testing.T) {
	l := newLinkEnv(t)
	for i := 0; i < 5; i++ {
		l.mkLink("docs/report.txt", nil)
		l.clk.Advance(time.Minute)
	}
	mid := l.clk.Now().Add(-3 * time.Minute).UTC().Format(time.RFC3339)

	items, _, _ := l.audit("?action=link.")
	if len(items) != 5 {
		t.Fatalf("prefix filter: %d events", len(items))
	}
	if items, _, _ := l.audit("?action=link.create"); len(items) != 5 {
		t.Fatalf("exact filter: %d", len(items))
	}
	if items, _, _ := l.audit("?action=link.cre"); len(items) != 0 {
		t.Fatalf("a partial name must not match: %d", len(items))
	}
	if items, _, _ := l.audit("?action=link_"); len(items) != 0 {
		t.Fatalf("LIKE wildcards must be escaped: %d", len(items))
	}
	if items, _, _ := l.audit("?action=link.&since=" + url.QueryEscape(mid)); len(items) != 3 {
		t.Fatalf("since: %d", len(items))
	}
	if items, _, _ := l.audit("?action=link.&until=" + url.QueryEscape(mid)); len(items) != 2 {
		t.Fatalf("until: %d", len(items))
	}
	if items, _, _ := l.audit("?actor=anonymous"); len(items) != 1 { // setup_start of the helper
		t.Fatalf("actor: %d", len(items))
	}

	// Paging walks every event exactly once.
	total, _, _ := l.audit("?limit=200")
	seen := map[float64]bool{}
	q := "?limit=3"
	for pages := 0; ; pages++ {
		if pages > 20 {
			t.Fatal("paging does not end")
		}
		page, next, _ := l.audit(q)
		if len(page) > 3 {
			t.Fatalf("page of %d", len(page))
		}
		for _, it := range page {
			if seen[it.ID] {
				t.Fatalf("event %v listed twice", it.ID)
			}
			seen[it.ID] = true
		}
		if next == nil {
			break
		}
		q = "?limit=3&before=" + url.QueryEscape(formatFloat(*next))
	}
	if len(seen) != len(total) {
		t.Fatalf("paging saw %d events of %d", len(seen), len(total))
	}
	for _, bad := range []string{"?limit=0", "?limit=999", "?before=x", "?since=yesterday", "?until=1"} {
		l.status(l.do("GET", "/api/audit"+bad, ""), 400)
	}
}

func TestAuditRetentionPurge(t *testing.T) {
	l := newLinkEnv(t)
	l.mkLink("docs/report.txt", nil)
	l.clk.Advance(48 * time.Hour)
	l.mkLink("docs/report.txt", nil)
	n, err := l.core.Audit.Purge(context.Background(), 24*time.Hour)
	if err != nil || n == 0 {
		t.Fatalf("purge: %d %v", n, err)
	}
	items, _, _ := l.audit("?limit=200")
	if len(find(items, "link.create")) != 1 {
		t.Fatalf("only the recent link.create must remain: %+v", items)
	}
	if n, _ := l.core.Audit.Purge(context.Background(), 0); n != 0 {
		t.Fatal("retention 0 keeps everything")
	}
}
