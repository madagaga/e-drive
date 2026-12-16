package http

import (
	"context"
	"encoding/json"
	"errors"
	nethttp "net/http"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/jobs"
)

// JobService runs the long actions in the background.
type JobService interface {
	Submit(ctx context.Context, kind string, params any) (domain.Job, error)
	Get(ctx context.Context, id string) (domain.Job, error)
	List(ctx context.Context, limit int) ([]domain.Job, error)
	Cancel(ctx context.Context, id string) (domain.Job, error)
}

func (d Deps) registerJobs(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/jobs", d.listJobs)
	mux.HandleFunc("GET /api/jobs/{id}", d.getJob)
	mux.HandleFunc("POST /api/jobs/{id}/cancel", d.cancelJob)
}

type jobProgressJSON struct {
	Done       int64 `json:"done"`
	Total      int64 `json:"total"`
	BytesDone  int64 `json:"bytes_done"`
	BytesTotal int64 `json:"bytes_total"`
}

type jobResultJSON struct {
	Done     int                 `json:"done"`
	Groups   int                 `json:"groups"`
	Bytes    int64               `json:"bytes"`
	Failed   int                 `json:"failed"`
	Failures []jobs.Failure      `json:"failures"`
	Skipped  []jobs.SkippedSpace `json:"skipped_spaces"`
	// HasUndo tells that the job trashed things that can be restored; the list itself (Undo) is only sent with
	// the job alone, never in the list of jobs the front polls.
	HasUndo       bool            `json:"has_undo"`
	UndoTruncated bool            `json:"undo_truncated"`
	Undo          []jobs.TrashRef `json:"undo,omitempty"`
}

type jobJSON struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Progress   jobProgressJSON `json:"progress"`
	Result     jobResultJSON   `json:"result"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  string          `json:"created_at"`
	StartedAt  *string         `json:"started_at"`
	FinishedAt *string         `json:"finished_at"`
}

func toJobJSON(j domain.Job, withUndo bool) jobJSON {
	var r jobs.Result
	if len(j.Result) > 0 {
		_ = json.Unmarshal(j.Result, &r) // a malformed result shows as an empty one
	}
	res := jobResultJSON{Done: r.Done, Groups: r.Groups, Bytes: r.Bytes, Failed: r.Failed, Failures: r.Failures,
		Skipped: r.Skipped, HasUndo: len(r.Undo) > 0, UndoTruncated: r.UndoTruncated}
	if res.Failures == nil {
		res.Failures = []jobs.Failure{}
	}
	if res.Skipped == nil {
		res.Skipped = []jobs.SkippedSpace{}
	}
	if withUndo {
		res.Undo = r.Undo
	}
	out := jobJSON{
		ID: j.ID, Kind: j.Kind, Status: j.Status, Error: j.Error, Result: res,
		Progress:  jobProgressJSON{Done: j.Done, Total: j.Total, BytesDone: j.BytesDone, BytesTotal: j.BytesTotal},
		CreatedAt: j.CreatedAt.UTC().Format(time.RFC3339),
	}
	if j.StartedAt != nil {
		s := j.StartedAt.UTC().Format(time.RFC3339)
		out.StartedAt = &s
	}
	if j.FinishedAt != nil {
		s := j.FinishedAt.UTC().Format(time.RFC3339)
		out.FinishedAt = &s
	}
	return out
}

// startJob submits a job and answers 202 with it.
func (d Deps) startJob(w nethttp.ResponseWriter, r *nethttp.Request, kind string, params any) {
	j, err := d.Jobs.Submit(r.Context(), kind, params)
	if errors.Is(err, jobs.ErrBusy) {
		writeError(w, nethttp.StatusTooManyRequests, "too_many_jobs", err.Error())
		return
	}
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusAccepted, toJobJSON(j, false))
}

func (d Deps) listJobs(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Jobs.List(r.Context(), 0)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := struct {
		Items []jobJSON `json:"items"`
	}{Items: make([]jobJSON, 0, len(list))}
	for _, j := range list {
		out.Items = append(out.Items, toJobJSON(j, false))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) getJob(w nethttp.ResponseWriter, r *nethttp.Request) {
	j, err := d.Jobs.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, toJobJSON(j, true))
}

func (d Deps) cancelJob(w nethttp.ResponseWriter, r *nethttp.Request) {
	j, err := d.Jobs.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusAccepted, toJobJSON(j, false))
}
