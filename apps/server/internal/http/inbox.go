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
	mux.HandleFunc("POST /api/spaces/{id}/inbox/{nodeId}/trash", d.trashInbox)
	d.registerSorting(mux)
	mux.HandleFunc("GET /api/receiving-folder", d.getReceiving)
	mux.HandleFunc("PUT /api/receiving-folder", d.putReceiving)
}

type suggestionJSON struct {
	// SpaceID and SpaceName say which space the destination folder is in.
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
	Path      string `json:"path"`
	// NewFolder is true when accepting creates the folder.
	NewFolder bool   `json:"new_folder"`
	Reason    string `json:"reason"`
	// ReasonCode and ReasonParams are the translatable form of Reason; Reason stays the English fallback.
	ReasonCode   string         `json:"reason_code"`
	ReasonParams map[string]any `json:"reason_params"`
}

type inboxItemJSON struct {
	SpaceID    string          `json:"space_id"`
	SpaceName  string          `json:"space_name"`
	ReadOnly   bool            `json:"read_only"`
	Node       nodeJSON        `json:"node"`
	Children   int             `json:"children"`
	AddedAt    string          `json:"added_at"`
	Suggestion *suggestionJSON `json:"suggestion"`
}

type inboxResultJSON struct {
	Enabled           bool            `json:"enabled"`
	SpaceID           string          `json:"space_id"`
	Path              string          `json:"path"`
	Parent            string          `json:"parent"`
	IncludeSubfolders bool            `json:"include_subfolders"`
	Problem           *string         `json:"problem"`
	Items             []inboxItemJSON `json:"items"`
	Count             int             `json:"count"`
}

func (d Deps) listInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Spaces.Inbox(r.Context(), r.URL.Query().Get("parent"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	items := make([]inboxItemJSON, 0, len(res.Items))
	for _, it := range res.Items {
		n := it.Node
		j := inboxItemJSON{
			SpaceID: it.SpaceID, SpaceName: it.SpaceName, ReadOnly: it.ReadOnlyReason != "", Children: it.Children,
			AddedAt: n.CreatedAt.UTC().Format(time.RFC3339Nano),
			Node: nodeJSON{
				ID: n.UUID, Name: n.Name, Path: path.Join("/", it.Path), Kind: n.Kind, Size: n.Size,
				Mtime: n.Mtime.UTC().Format(time.RFC3339Nano),
			},
		}
		if it.Media != nil {
			j.Node.Media = toMediaJSON(*it.Media)
		}
		if it.Suggestion != nil {
			sg := it.Suggestion
			params := sg.ReasonParams
			if params == nil {
				params = map[string]any{}
			}
			j.Suggestion = &suggestionJSON{
				SpaceID: sg.SpaceID, SpaceName: sg.SpaceName, Path: path.Join("/", sg.Path), NewFolder: sg.NewFolder, Reason: sg.Reason,
				ReasonCode: sg.ReasonCode, ReasonParams: params,
			}
		}
		items = append(items, j)
	}
	out := inboxResultJSON{
		Enabled: res.Enabled, SpaceID: res.SpaceID, Path: path.Join("/", res.Path), Parent: path.Join("/", res.Parent),
		IncludeSubfolders: res.IncludeSubfolders, Items: items, Count: len(items),
	}
	if res.Problem != "" {
		out.Problem = &res.Problem
	}
	writeJSON(w, nethttp.StatusOK, out)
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
		DestinationSpaceID string  `json:"destination_space_id"`
		DestinationPath    *string `json:"destination_path"`
	}
	if !d.decode(w, r, &body, true) {
		return
	}
	res, err := d.Spaces.AcceptInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId"),
		space.InboxDestination{SpaceID: body.DestinationSpaceID, Path: body.DestinationPath})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := map[string]any{"node": nil, "job": nil}
	status := nethttp.StatusOK
	if res.Move != nil {
		out["node"] = moveResultJSON(*res.Move)
	}
	if res.Job != nil {
		out["job"] = toMoveJobJSON(*res.Job)
		status = nethttp.StatusAccepted
	}
	writeJSON(w, status, out)
}

func (d Deps) dismissInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Spaces.DismissInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) trashInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	it, err := d.Spaces.TrashInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toTrashJSON(it))
}

func (d Deps) undoInbox(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Spaces.UndoInbox(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, moveResultJSON(res))
}

type receivingJSON struct {
	Enabled           bool          `json:"enabled"`
	SpaceID           string        `json:"space_id"`
	SpaceName         string        `json:"space_name"`
	Path              string        `json:"path"`
	IncludeSubfolders bool          `json:"include_subfolders"`
	Problem           *string       `json:"problem"`
	Pending           int           `json:"pending"`
	Proposed          *proposedJSON `json:"proposed"`
}

type proposedJSON struct {
	SpaceID   string `json:"space_id"`
	SpaceName string `json:"space_name"`
	FreeBytes int64  `json:"free_bytes"`
}

func toReceivingJSON(in space.ReceivingInfo) receivingJSON {
	out := receivingJSON{
		Enabled: in.Enabled, SpaceID: in.SpaceID, SpaceName: in.SpaceName, Path: path.Join("/", in.Path),
		IncludeSubfolders: in.IncludeSubfolders, Pending: in.Pending,
	}
	if in.Problem != "" {
		out.Problem = &in.Problem
	}
	if in.Proposed != nil {
		out.Proposed = &proposedJSON{SpaceID: in.Proposed.ID, SpaceName: in.Proposed.Name, FreeBytes: in.Proposed.FreeBytes}
	}
	return out
}

func (d Deps) getReceiving(w nethttp.ResponseWriter, r *nethttp.Request) {
	in, err := d.Spaces.ReceivingFolder(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toReceivingJSON(in))
}

func (d Deps) putReceiving(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Enabled           bool   `json:"enabled"`
		SpaceID           string `json:"space_id"`
		Path              string `json:"path"`
		IncludeSubfolders bool   `json:"include_subfolders"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	in, err := d.Spaces.SetReceivingFolder(r.Context(), space.ReceivingConfig{
		Enabled: body.Enabled, SpaceID: body.SpaceID, Path: body.Path, IncludeSubfolders: body.IncludeSubfolders,
	})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toReceivingJSON(in))
}
