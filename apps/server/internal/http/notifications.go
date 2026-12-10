package http

import (
	"context"
	"fmt"
	nethttp "net/http"
	"strconv"
	"time"

	"e-drive/internal/domain"
)

// NotificationService is the in-app notification center.
type NotificationService interface {
	List(ctx context.Context, before int64, limit int) ([]domain.Notification, int, error)
	MarkRead(ctx context.Context, id int64) error
	MarkAllRead(ctx context.Context) (int, error)
	Delete(ctx context.Context, id int64) error
}

func (d Deps) registerNotifications(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/notifications", d.listNotifications)
	mux.HandleFunc("POST /api/notifications/read-all", d.readAllNotifications)
	mux.HandleFunc("POST /api/notifications/{id}/read", d.readNotification)
	mux.HandleFunc("DELETE /api/notifications/{id}", d.deleteNotification)
}

type notificationJSON struct {
	ID        int64          `json:"id"`
	Kind      string         `json:"kind"`
	Code      string         `json:"code"`
	Params    map[string]any `json:"params"`
	Severity  string         `json:"severity"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	Link      string         `json:"link"`
	CreatedAt string         `json:"created_at"`
	ReadAt    *string        `json:"read_at"`
}

func toNotificationJSON(n domain.Notification) notificationJSON {
	params := n.Params
	if params == nil {
		params = map[string]any{}
	}
	out := notificationJSON{
		ID: n.ID, Kind: n.Kind, Code: n.Code, Params: params, Severity: n.Severity, Title: n.Title, Body: n.Body, Link: n.Link,
		CreatedAt: n.CreatedAt.UTC().Format(time.RFC3339),
	}
	if n.ReadAt != nil {
		s := n.ReadAt.UTC().Format(time.RFC3339)
		out.ReadAt = &s
	}
	return out
}

// listNotifications pages the notifications, newest first: ?before= (cursor: the next_before of the previous page),
// ?limit=. unread counts all the unread ones, not only the page.
func (d Deps) listNotifications(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	var before int64
	if v := q.Get("before"); v != "" {
		if _, err := fmt.Sscan(v, &before); err != nil || before < 1 {
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "before must be a positive number"})
			return
		}
	}
	limit := 30
	if v := q.Get("limit"); v != "" {
		if _, err := fmt.Sscan(v, &limit); err != nil || limit < 1 || limit > 100 {
			writeJSON(w, nethttp.StatusBadRequest, map[string]string{"error": "limit must be between 1 and 100"})
			return
		}
	}
	// One more than asked tells whether there is a next page.
	items, unread, err := d.Notifications.List(r.Context(), before, limit+1)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var next *int64
	if len(items) > limit {
		items = items[:limit]
		id := items[len(items)-1].ID
		next = &id
	}
	out := make([]notificationJSON, 0, len(items))
	for _, n := range items {
		out = append(out, toNotificationJSON(n))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out, "next_before": next, "unread": unread})
}

func notificationID(w nethttp.ResponseWriter, r *nethttp.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, nethttp.StatusNotFound, "not_found", "not found")
		return 0, false
	}
	return id, true
}

func (d Deps) readNotification(w nethttp.ResponseWriter, r *nethttp.Request) {
	id, ok := notificationID(w, r)
	if !ok {
		return
	}
	if err := d.Notifications.MarkRead(r.Context(), id); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) readAllNotifications(w nethttp.ResponseWriter, r *nethttp.Request) {
	if _, err := d.Notifications.MarkAllRead(r.Context()); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) deleteNotification(w nethttp.ResponseWriter, r *nethttp.Request) {
	id, ok := notificationID(w, r)
	if !ok {
		return
	}
	if err := d.Notifications.Delete(r.Context(), id); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}
