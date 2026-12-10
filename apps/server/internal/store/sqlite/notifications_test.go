package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func openNotifStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

var t0 = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

func notif(kind, key string, at time.Time) domain.Notification {
	return domain.Notification{Kind: kind, Severity: domain.SeverityInfo, Title: kind, Body: "b", Link: "/x", CreatedAt: at, DedupKey: key}
}

func TestNotificationDedupCollapsesWhileUnread(t *testing.T) {
	ctx := context.Background()
	s := openNotifStore(t)
	a, err := s.UpsertNotification(ctx, notif("k", "same", t0))
	if err != nil {
		t.Fatal(err)
	}
	other, _ := s.UpsertNotification(ctx, notif("o", "", t0.Add(time.Second)))
	again := notif("k", "same", t0.Add(time.Minute))
	again.Body = "newer"
	b, err := s.UpsertNotification(ctx, again)
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != a.ID || b.Body != "newer" || !b.CreatedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("not collapsed: %+v then %+v", a, b)
	}
	if n, _ := s.CountUnreadNotifications(ctx); n != 2 {
		t.Fatalf("unread = %d", n)
	}
	// The refreshed one rises above the newer unrelated one.
	list, _ := s.ListNotifications(ctx, 0, 10)
	if len(list) != 2 || list[0].ID != a.ID || list[1].ID != other.ID {
		t.Fatalf("order: %+v", list)
	}
	// No key: never collapsed.
	s.UpsertNotification(ctx, notif("n", "", t0))
	s.UpsertNotification(ctx, notif("n", "", t0))
	if n, _ := s.CountUnreadNotifications(ctx); n != 4 {
		t.Fatalf("unkeyed unread = %d", n)
	}
	// Once read, the same key inserts a new row.
	if err := s.MarkNotificationRead(ctx, a.ID, t0); err != nil {
		t.Fatal(err)
	}
	c, _ := s.UpsertNotification(ctx, notif("k", "same", t0.Add(time.Hour)))
	if c.ID == a.ID || c.ReadAt != nil {
		t.Fatalf("a read notification was reused: %+v", c)
	}
}

func TestNotificationReadDeleteAndPaging(t *testing.T) {
	ctx := context.Background()
	s := openNotifStore(t)
	var ids []int64
	for i := range 5 {
		n, err := s.UpsertNotification(ctx, notif("k", "", t0.Add(time.Duration(i)*time.Second)))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, n.ID)
	}
	p1, _ := s.ListNotifications(ctx, 0, 2)
	p2, _ := s.ListNotifications(ctx, p1[1].ID, 2)
	p3, _ := s.ListNotifications(ctx, p2[1].ID, 2)
	if len(p1) != 2 || len(p2) != 2 || len(p3) != 1 || p1[0].ID != ids[4] || p2[0].ID != ids[2] || p3[0].ID != ids[0] {
		t.Fatalf("paging: %v %v %v", p1, p2, p3)
	}
	if err := s.MarkNotificationRead(ctx, 999, t0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if err := s.DeleteNotification(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteNotification(ctx, ids[0]); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if n, err := s.MarkAllNotificationsRead(ctx, t0); err != nil || n != 4 {
		t.Fatalf("read-all = %d, %v", n, err)
	}
	if n, _ := s.CountUnreadNotifications(ctx); n != 0 {
		t.Fatalf("unread = %d", n)
	}
}

func TestNotificationRetention(t *testing.T) {
	ctx := context.Background()
	s := openNotifStore(t)
	for i := range 10 {
		s.UpsertNotification(ctx, notif("k", "", t0.Add(time.Duration(i)*time.Second)))
	}
	if n, err := s.PruneNotifications(ctx, 6, t0.Add(-time.Hour)); err != nil || n != 4 {
		t.Fatalf("keep 6: pruned %d, %v", n, err)
	}
	list, _ := s.ListNotifications(ctx, 0, 100)
	if len(list) != 6 || !list[0].CreatedAt.Equal(t0.Add(9*time.Second)) {
		t.Fatalf("the newest must stay: %v", list)
	}
	// A read one older than the cutoff goes, an unread one stays however old.
	if err := s.MarkNotificationRead(ctx, list[5].ID, t0.Add(-100*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.PruneNotifications(ctx, 500, t0.Add(-90*24*time.Hour)); n != 1 {
		t.Fatalf("old read pruned = %d", n)
	}
}

func TestNotificationCodeAndParamsArePersistedAndRefreshed(t *testing.T) {
	ctx := context.Background()
	s := openNotifStore(t)
	n := notif("duplicates.found", "dup", t0)
	n.Code, n.Params = "duplicates.found", map[string]any{"count": 2, "name": "Photos"}
	a, err := s.UpsertNotification(ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	if a.Code != "duplicates.found" || a.Params["name"] != "Photos" || a.Params["count"] != float64(2) {
		t.Fatalf("not stored: %+v", a)
	}
	n.Params, n.CreatedAt = map[string]any{"count": 5}, t0.Add(time.Minute)
	b, err := s.UpsertNotification(ctx, n)
	if err != nil || b.ID != a.ID || b.Params["count"] != float64(5) || b.Params["name"] != nil {
		t.Fatalf("a refresh must replace the params: %+v %v", b, err)
	}
	list, _ := s.ListNotifications(ctx, 0, 10)
	if len(list) != 1 || list[0].Code != "duplicates.found" || list[0].Params["count"] != float64(5) {
		t.Fatalf("list: %+v", list)
	}
	// No params: a nil map comes back (the HTTP layer sends {}).
	c, _ := s.UpsertNotification(ctx, notif("plain", "", t0))
	if c.Code != "" || len(c.Params) != 0 {
		t.Fatalf("plain: %+v", c)
	}
}
