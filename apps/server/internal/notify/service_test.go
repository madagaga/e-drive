package notify

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/store/sqlite"
)

func newService(t *testing.T, now *time.Time) *Service {
	t.Helper()
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "system.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st, nil, func() time.Time { return *now })
}

func TestNotifySanitizes(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	s := newService(t, &now)
	s.Notify(ctx, domain.Notification{Kind: "k", Severity: "weird", Title: "t", Link: "//evil.example/x"})
	s.Notify(ctx, domain.Notification{Kind: "k", Title: "t", Body: strings.Repeat("é", 5000), Link: "/import"})
	s.Notify(ctx, domain.Notification{Kind: "", Title: "dropped"})
	items, unread, err := s.List(ctx, 0, 10)
	if err != nil || unread != 2 || len(items) != 2 {
		t.Fatalf("%v %d %v", items, unread, err)
	}
	if items[1].Severity != domain.SeverityInfo || items[1].Link != "" {
		t.Fatalf("severity and link not normalized: %+v", items[1])
	}
	if items[0].Link != "/import" || len([]rune(items[0].Body)) != maxBody {
		t.Fatalf("body not clipped: %d", len([]rune(items[0].Body)))
	}
}

func TestNotifyKeepsAtMostMaxAndDropsOldRead(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	s := newService(t, &now)
	s.Notify(ctx, domain.Notification{Kind: "old", Title: "old"})
	if n, _ := s.MarkAllRead(ctx); n != 1 {
		t.Fatalf("read-all = %d", n)
	}
	now = now.Add(ReadRetention + time.Hour)
	s.Notify(ctx, domain.Notification{Kind: "new", Title: "new"})
	items, _, _ := s.List(ctx, 0, 10)
	if len(items) != 1 || items[0].Kind != "new" {
		t.Fatalf("read notification older than the retention must go: %+v", items)
	}
	for i := range MaxKept + 20 {
		now = now.Add(time.Second)
		s.Notify(ctx, domain.Notification{Kind: "n", Title: "n", Body: string(rune('a' + i%20))})
	}
	items, unread, _ := s.List(ctx, 0, 100)
	if unread != MaxKept || len(items) != 100 {
		t.Fatalf("unread = %d, page = %d", unread, len(items))
	}
}

func TestNilServiceIsSafe(t *testing.T) {
	var s *Service
	s.Notify(context.Background(), domain.Notification{Kind: "k", Title: "t"})
}
