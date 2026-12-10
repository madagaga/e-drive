package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func (l *lenv) notifications(query string) (items []map[string]any, unread float64, next any) {
	l.t.Helper()
	rec := l.do("GET", "/api/notifications"+query, "")
	l.status(rec, 200)
	m := l.json(rec)
	for _, it := range m["items"].([]any) {
		items = append(items, it.(map[string]any))
	}
	return items, m["unread"].(float64), m["next_before"]
}

func TestNotificationsAPI(t *testing.T) {
	ctx := context.Background()
	l := newLinkEnv(t)
	for _, title := range []string{"one", "two", "three"} {
		l.core.Notify.Notify(ctx, domain.Notification{Kind: "test." + title, Severity: domain.SeverityWarning, Title: title, Link: "/import"})
		l.clk.Advance(time.Second)
	}
	items, unread, next := l.notifications("")
	if len(items) != 3 || unread != 3 || next != nil || items[0]["title"] != "three" || items[0]["severity"] != "warning" || items[0]["read_at"] != nil {
		t.Fatalf("list: %v unread=%v next=%v", items, unread, next)
	}
	page, unread, next := l.notifications("?limit=2")
	if len(page) != 2 || unread != 3 || next == nil {
		t.Fatalf("page 1: %v %v %v", page, unread, next)
	}
	rest, _, next := l.notifications("?limit=2&before=" + formatFloat(next.(float64)))
	if len(rest) != 1 || rest[0]["title"] != "one" || next != nil {
		t.Fatalf("page 2: %v %v", rest, next)
	}
	l.status(l.do("GET", "/api/notifications?limit=0", ""), 400)
	l.status(l.do("GET", "/api/notifications?before=abc", ""), 400)

	id := formatFloat(items[0]["id"].(float64))
	l.status(l.do("POST", "/api/notifications/"+id+"/read", ""), 204)
	l.status(l.do("POST", "/api/notifications/"+id+"/read", ""), 204) // idempotent
	l.status(l.do("POST", "/api/notifications/99999/read", ""), 404)
	l.status(l.do("POST", "/api/notifications/abc/read", ""), 404)
	items, unread, _ = l.notifications("")
	if unread != 2 || items[0]["read_at"] == nil {
		t.Fatalf("after read: unread=%v %v", unread, items[0])
	}

	l.status(l.do("DELETE", "/api/notifications/"+id, ""), 204)
	l.status(l.do("DELETE", "/api/notifications/"+id, ""), 404)
	l.status(l.do("POST", "/api/notifications/read-all", ""), 204)
	items, unread, _ = l.notifications("")
	if len(items) != 2 || unread != 0 {
		t.Fatalf("after read-all: %v %v", items, unread)
	}

	// Session protected, and CSRF protected.
	anon := l.fork()
	l.status(anon.do("GET", "/api/notifications", ""), 401)
	l.status(anon.do("POST", "/api/notifications/read-all", ""), 401)
	noCSRF := *l.tclient
	noCSRF.noCSRF = true
	l.status(noCSRF.do("DELETE", "/api/notifications/1", ""), 403)
}

func TestLockoutNotifiesOnce(t *testing.T) {
	l := newLinkEnv(t)
	anon := l.fork()
	bad := `{"password":"wrong password!","totp_code":"123456"}`
	for range 5 {
		anon.status(anon.do("POST", "/api/auth/login", bad), 401)
	}
	anon.status(anon.do("POST", "/api/auth/login", bad), 429)
	items, unread, _ := l.notifications("")
	if len(items) != 1 || unread != 1 || items[0]["kind"] != "auth.lockout" || items[0]["severity"] != "warning" || items[0]["link"] != "/settings/security" {
		t.Fatalf("lockout notification: %v", items)
	}
}

func TestSpaceOfflineAndBackNotifies(t *testing.T) {
	ctx := context.Background()
	l := newLinkEnv(t)
	dir := filepath.Dir(l.root)
	rename(t, dir, "share", "share-unmounted")
	if _, err := l.core.Spaces.Scan(ctx, l.space.ID, false); err == nil {
		t.Fatal("scan of a missing root must fail")
	}
	items, _, _ := l.notifications("")
	if len(items) != 1 || items[0]["kind"] != "space.offline" || items[0]["severity"] != "warning" || items[0]["link"] != "/s/"+l.space.ID {
		t.Fatalf("offline notification: %v", items)
	}
	rename(t, dir, "share-unmounted", "share")
	if _, err := l.core.Spaces.Scan(ctx, l.space.ID, false); err != nil {
		t.Fatal(err)
	}
	// Unread: the back-online news replaces the offline one.
	items, unread, _ := l.notifications("")
	if len(items) != 1 || unread != 1 || items[0]["kind"] != "space.online" {
		t.Fatalf("online notification: %v", items)
	}
}
