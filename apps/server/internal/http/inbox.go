package http

import (
	nethttp "net/http"
	"path"
	"time"

	"e-drive/internal/space"
)

func (d Deps) registerInbox(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/inbox", d.listInbox)
	mux.HandleFunc("GET /api/inbox/count", d.inboxCount)
	mux.HandleFunc("POST /api/spaces/{id}/inbox/{nodeId}/accept", d.acceptInbox)
	mux.HandleFunc("POST /api/spaces/{id}/inbox/{nodeId}/dismiss", d.dismissInbox)
	mux.HandleFunc("POST /api/spaces/{id}/inbox/{nodeId}/undo", d.undoInbox)
}

type suggestionJSON struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	// ReasonCode and ReasonParams are the translatable form of Reason; Reason stays the English fallback.
	ReasonCode   string         `json:"reason_code"`
	ReasonParams map[string]any `json:"reason_params"`
}

type inboxItemJSON struct {
	SpaceID    string          `json:"space_id"`
	SpaceName  string          `json:"space_name"`
	ReadOnly   bool            `json:"read_only"`
	Node       nodeJSON        `json:"node"`
	Source     string          `json:"source"`
	AddedAt    string          `json:"added_at"`
	Suggestion *suggestionJSON `json:"suggestion"`
}

func (d Deps) listInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Spaces.Inbox(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	items := make([]inboxItemJSON, 0, len(res.Items))
	for _, it := range res.Items {
		n := it.Entry.Node
		j := inboxItemJSON{
			SpaceID: it.SpaceID, SpaceName: it.SpaceName, ReadOnly: it.ReadOnlyReason != "", Source: it.Entry.Item.Source,
			AddedAt: it.Entry.Item.AddedAt.UTC().Format(time.RFC3339Nano),
			Node: nodeJSON{
				ID: n.UUID, Name: n.Name, Path: path.Join("/", it.Entry.Path), Kind: n.Kind, Size: n.Size,
				Mtime: n.Mtime.UTC().Format(time.RFC3339Nano),
			},
		}
		if it.Suggestion != nil {
			sg := it.Suggestion
			params := sg.ReasonParams
			if params == nil {
				params = map[string]any{}
			}
			j.Suggestion = &suggestionJSON{
				Path: path.Join("/", sg.Path), Reason: sg.Reason, ReasonCode: sg.ReasonCode, ReasonParams: params,
			}
		}
		items = append(items, j)
	}
	skipped := make([]skippedJSON, 0, len(res.Skipped))
	for _, s := range res.Skipped {
		skipped = append(skipped, skippedJSON{ID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": items, "count": len(items), "skipped_spaces": skipped})
}

func (d Deps) inboxCount(w nethttp.ResponseWriter, r *nethttp.Request) {
	n, err := d.Spaces.InboxCount(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]int{"count": n})
}

func moveResultJSON(res space.MoveResult) nodeJSON {
	return nodeJSON{
		ID: res.Node.UUID, Name: res.Node.Name, Path: "/" + res.Path, Kind: res.Node.Kind, Size: res.Node.Size,
		Mtime: res.Node.Mtime.UTC().Format(time.RFC3339Nano),
	}
}

func (d Deps) acceptInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		DestinationPath *string `json:"destination_path"`
	}
	if !d.decode(w, r, &body, true) {
		return
	}
	res, err := d.Spaces.AcceptInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId"), body.DestinationPath)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, moveResultJSON(res))
}

func (d Deps) dismissInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Spaces.DismissInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) undoInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Spaces.UndoInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, moveResultJSON(res))
}
