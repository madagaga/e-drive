package http

import (
	"fmt"
	nethttp "net/http"
	"strconv"

	"e-drive/internal/domain"
	"e-drive/internal/jobs"
	"e-drive/internal/space"
)

func (d Deps) registerUnifiedTrash(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/trash", d.listAllTrash)
	if d.Jobs != nil {
		mux.HandleFunc("POST /api/trash/restore", d.bulkTrash(jobs.KindTrashRestore))
		mux.HandleFunc("POST /api/trash/purge", d.bulkTrash(jobs.KindTrashPurge))
		mux.HandleFunc("POST /api/trash/empty", d.emptyAllTrash)
	}
}

type trashEntryJSON struct {
	trashJSON
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
}

func toSkippedSpacesJSON(in []space.SkippedSpace) []skippedJSON {
	out := make([]skippedJSON, 0, len(in))
	for _, s := range in {
		out = append(out, skippedJSON{ID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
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

// bulkTrash starts a job that applies a kind of operation (restore or purge) to the given items.
func (d Deps) bulkTrash(kind string) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		var body trashRefsBody
		if !d.decode(w, r, &body, false) {
			return
		}
		if len(body.Items) == 0 || len(body.Items) > space.MaxTrashBatch {
			d.fail(w, r, fmt.Errorf("items must hold between 1 and %d trash items: %w", space.MaxTrashBatch, domain.ErrInvalid))
			return
		}
		p := jobs.TrashParams{Items: make([]jobs.TrashRef, 0, len(body.Items))}
		for _, it := range body.Items {
			p.Items = append(p.Items, jobs.TrashRef{SpaceID: it.SpaceID, TrashID: it.TrashID})
		}
		d.startJob(w, r, kind, p)
	}
}

// emptyAllTrash starts a job that empties the trash of every space, or of the one given.
func (d Deps) emptyAllTrash(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		SpaceID string `json:"space_id"`
	}
	if !d.decode(w, r, &body, true) {
		return
	}
	d.startJob(w, r, jobs.KindTrashEmpty, jobs.EmptyParams{SpaceID: body.SpaceID})
}
