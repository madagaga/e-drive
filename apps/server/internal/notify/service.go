// Package notify is the in-app notification center: the services report what happened (an import finished, a
// backup failed, a space went offline...) through a callback, and the owner reads, dismisses and clears them from
// the top bar. Reporting never fails the operation it describes.
package notify

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"e-drive/internal/domain"
)

const (
	// MaxKept is how many notifications are kept; the oldest go first.
	MaxKept = 500
	// ReadRetention is how long a read notification is kept.
	ReadRetention = 90 * 24 * time.Hour

	maxTitle = 200
	maxBody  = 1000
	maxLink  = 300
)

// Service stores and serves the notifications.
type Service struct {
	store domain.NotificationStore
	log   *slog.Logger
	now   func() time.Time
}

// New builds a Service. now defaults to time.Now.
func New(store domain.NotificationStore, log *slog.Logger, now func() time.Time) *Service {
	if log == nil {
		log = slog.Default()
	}
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, log: log, now: now}
}

// Notify records a notification (or refreshes the unread one that has the same DedupKey). A failure is logged, never
// returned, and the write survives the cancellation of ctx. It is safe to call on a nil Service.
func (s *Service) Notify(ctx context.Context, n domain.Notification) {
	if s == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	switch n.Severity {
	case domain.SeverityInfo, domain.SeverityWarning, domain.SeverityError:
	default:
		n.Severity = domain.SeverityInfo
	}
	n.Title, n.Body = clip(n.Title, maxTitle), clip(n.Body, maxBody)
	if n.Code == "" {
		n.Code = n.Kind
	}
	if !strings.HasPrefix(n.Link, "/") || strings.HasPrefix(n.Link, "//") {
		n.Link = "" // only app-relative paths
	}
	n.Link = clip(n.Link, maxLink)
	if n.Kind == "" || n.Title == "" {
		s.log.Warn("notification dropped: kind and title are required", "kind", n.Kind)
		return
	}
	now := s.now().UTC()
	n.CreatedAt, n.ReadAt = now, nil
	if _, err := s.store.UpsertNotification(ctx, n); err != nil {
		s.log.Warn("cannot record a notification", "kind", n.Kind, "err", err)
		return
	}
	s.prune(ctx, now)
}

func (s *Service) prune(ctx context.Context, now time.Time) {
	if _, err := s.store.PruneNotifications(ctx, MaxKept, now.Add(-ReadRetention)); err != nil {
		s.log.Warn("cannot trim the notifications", "err", err)
	}
}

// Maintain applies the retention (it also runs after each notification).
func (s *Service) Maintain(ctx context.Context) { s.prune(ctx, s.now().UTC()) }

// List returns a page of notifications, newest first, and the number of unread ones in all.
func (s *Service) List(ctx context.Context, before int64, limit int) ([]domain.Notification, int, error) {
	items, err := s.store.ListNotifications(ctx, before, limit)
	if err != nil {
		return nil, 0, err
	}
	unread, err := s.store.CountUnreadNotifications(ctx)
	if err != nil {
		return nil, 0, err
	}
	return items, unread, nil
}

// MarkRead marks one notification as read.
func (s *Service) MarkRead(ctx context.Context, id int64) error {
	return s.store.MarkNotificationRead(ctx, id, s.now().UTC())
}

// MarkAllRead marks every notification as read and returns how many were unread.
func (s *Service) MarkAllRead(ctx context.Context) (int, error) {
	n, err := s.store.MarkAllNotificationsRead(ctx, s.now().UTC())
	if err != nil {
		return 0, fmt.Errorf("mark all read: %w", err)
	}
	return n, nil
}

// Delete dismisses one notification.
func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.store.DeleteNotification(ctx, id)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
