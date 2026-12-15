package http

import (
	"fmt"
	nethttp "net/http"
	"strconv"
	"strings"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

func (d Deps) registerUnifiedTrash(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/trash", d.listAllTrash)
	mux.HandleFunc("POST /api/trash/restore", d.restoreTrashItems)
	mux.HandleFunc("POST /api/trash/purge", d.purgeTrashItems)
	mux.HandleFunc("POST /api/trash/empty", d.emptyAllTrash)
}

type trashEntryJSON struct {
	trashJSON
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
}

type trashFailureJSON struct {
	SpaceID string `json:"space_id"`
	TrashID string `json:"trash_id,omitempty"`
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
}

func toSkippedSpacesJSON(in []space.SkippedSpace) []skippedJSON {
	out := make([]skippedJSON, 0, len(in))
	for _, s := range in {
		out = append(out, skippedJSON{ID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
	}
	return out
}

func toTrashFailuresJSON(in []space.TrashFailure) []trashFailureJSON {
	out := make([]trashFailureJSON, 0, len(in))
	for _, f := range in {
		msg := f.Err.Error()
		if i := strings.Index(msg, "\n"); i >= 0 {
			msg = msg[:i]
		}
		out = append(out, trashFailureJSON{SpaceID: f.SpaceID, TrashID: f.TrashID, Error: msg, Code: errorCode(f.Err)})
	}
	return out
}

func (d Deps) listAllTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	limit := 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			d.fail(w, r, fmt.Errorf("limit must be a positive integer: %w", domain.ErrInvalid))
			return
		}
		limit = n
	}
	page, err := d.Spaces.ListAllTrash(r.Context(), q.Get("space"), q.Get("cursor"), limit, q.Get("q"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	items := make([]trashEntryJSON, 0, len(page.Items))
	for _, e := range page.Items {
		items = append(items, trashEntryJSON{trashJSON: toTrashJSON(e.Item), SpaceID: e.SpaceID, SpaceName: e.SpaceName})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"items": items, "next_cursor": page.Next, "skipped_spaces": toSkippedSpacesJSON(page.Skipped),
	})
}

type trashRefsBody struct {
	Items []struct {
		SpaceID string `json:"space_id"`
		TrashID string `json:"trash_id"`
	} `json:"items"`
}

func (b trashRefsBody) refs() []space.TrashRef {
	out := make([]space.TrashRef, 0, len(b.Items))
	for _, it := range b.Items {
		out = append(out, space.TrashRef{SpaceID: it.SpaceID, TrashID: it.TrashID})
	}
	return out
}

func (d Deps) bulkTrash(w nethttp.ResponseWriter, r *nethttp.Request, do func(refs []space.TrashRef) ([]space.TrashFailure, error)) {
	var body trashRefsBody
	if !d.decode(w, r, &body, false) {
		return
	}
	refs := body.refs()
	failed, err := do(refs)
	if err != nil && len(failed) == 0 {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"done": len(refs) - len(failed), "failed": toTrashFailuresJSON(failed)})
}

func (d Deps) restoreTrashItems(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.bulkTrash(w, r, func(refs []space.TrashRef) ([]space.TrashFailure, error) {
		return d.Spaces.RestoreTrashItems(r.Context(), refs)
	})
}

func (d Deps) purgeTrashItems(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.bulkTrash(w, r, func(refs []space.TrashRef) ([]space.TrashFailure, error) {
		return d.Spaces.PurgeTrashItems(r.Context(), refs)
	})
}

func (d Deps) emptyAllTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		SpaceID string `json:"space_id"`
	}
	if !d.decode(w, r, &body, true) {
		return
	}
	res, err := d.Spaces.EmptyAllTrash(r.Context(), body.SpaceID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"purged": res.Purged, "failed": toTrashFailuresJSON(res.Failed), "skipped_spaces": toSkippedSpacesJSON(res.Skipped),
	})
}
