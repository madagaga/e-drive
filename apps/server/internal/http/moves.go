package http

import (
	nethttp "net/http"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

func (d Deps) registerMoves(mux *nethttp.ServeMux) {
	mux.HandleFunc("POST /api/move-jobs", d.startMove)
	mux.HandleFunc("GET /api/move-jobs", d.listMoves)
	mux.HandleFunc("GET /api/move-jobs/{id}", d.getMove)
	mux.HandleFunc("POST /api/move-jobs/{id}/cancel", d.cancelMove)
}

type moveJobJSON struct {
	ID          string         `json:"id"`
	SrcSpaceID  string         `json:"src_space_id"`
	DestSpaceID string         `json:"dest_space_id"`
	DestPath    string         `json:"dest_path"`
	State       string         `json:"state"`
	Total       int            `json:"total"` // entries chosen by the user
	Files       int            `json:"files"`
	Folders     int            `json:"folders"`
	Failed      int            `json:"failed"`
	Bytes       int64          `json:"bytes"`
	Error       string         `json:"error,omitempty"`
	ErrorCode   string         `json:"error_code,omitempty"`
	ErrorParams map[string]any `json:"error_params,omitempty"`
	Origin      string         `json:"origin"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
	FinishedAt  *string        `json:"finished_at"`
}

func toMoveJobJSON(j domain.MoveJob) moveJobJSON {
	out := moveJobJSON{
		ID: j.ID, SrcSpaceID: j.SrcSpaceID, DestSpaceID: j.DestSpaceID, DestPath: "/" + j.DestPath, State: j.State,
		Total: len(j.Items), Files: j.Files, Folders: j.Folders, Failed: j.Failed, Bytes: j.Bytes, Error: j.Error,
		ErrorCode: j.ErrorCode, ErrorParams: j.ErrorParams, Origin: j.Origin,
		CreatedAt: j.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: j.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if out.ErrorCode == "" && out.Error != "" {
		out.ErrorCode, out.ErrorParams = space.MoveErrorCode(out.Error)
	}
	if j.FinishedAt != nil {
		f := j.FinishedAt.UTC().Format(time.RFC3339)
		out.FinishedAt = &f
	}
	return out
}

func (d Deps) startMove(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		SpaceID     string   `json:"space_id"`
		Paths       []string `json:"paths"`
		DestSpaceID string   `json:"dest_space_id"`
		DestPath    string   `json:"dest_path"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	j, err := d.Spaces.StartMove(r.Context(), body.SpaceID, space.CrossMoveRequest{
		Paths: body.Paths, DestSpaceID: body.DestSpaceID, DestPath: body.DestPath,
	})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusAccepted, toMoveJobJSON(j))
}

func (d Deps) listMoves(w nethttp.ResponseWriter, r *nethttp.Request) {
	jobs, err := d.Spaces.ListMoveJobs(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]moveJobJSON, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, toMoveJobJSON(j))
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) getMove(w nethttp.ResponseWriter, r *nethttp.Request) {
	j, err := d.Spaces.GetMoveJob(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toMoveJobJSON(j))
}

func (d Deps) cancelMove(w nethttp.ResponseWriter, r *nethttp.Request) {
	j, err := d.Spaces.CancelMove(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusAccepted, toMoveJobJSON(j))
}
