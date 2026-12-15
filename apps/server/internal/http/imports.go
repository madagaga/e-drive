package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	nethttp "net/http"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/importer"
)

// ImportService is the import of files from outside e-drive: a link, or the import folder.
type ImportService interface {
	Settings() importer.Settings
	Running() *importer.Progress
	Jobs(ctx context.Context) ([]importer.JobView, error)
	Job(ctx context.Context, id string) (importer.JobView, error)
	List(root, rel string) (importer.Listing, error)
	Start(ctx context.Context, req importer.Request) (domain.ImportJob, error)
	Resume(ctx context.Context, id string) (domain.ImportJob, error)
	Cancel() bool
	SaveUpload(ctx context.Context, name string, size int64, body io.Reader) (importer.UploadInfo, error)
	DeleteUpload(id string) error
	Delete(ctx context.Context, id string) error
}

func (d Deps) registerImports(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/imports", d.getImports)
	mux.HandleFunc("POST /api/imports", d.startImport)
	mux.HandleFunc("GET /api/imports/archives", d.listImportArchives)
	mux.HandleFunc("POST /api/imports/cancel", d.cancelImport)
	mux.HandleFunc("POST /api/imports/uploads", d.uploadImportArchive)
	mux.HandleFunc("DELETE /api/imports/uploads/{id}", d.deleteImportUpload)
	mux.HandleFunc("GET /api/imports/{id}", d.getImport)
	mux.HandleFunc("DELETE /api/imports/{id}", d.deleteImport)
	mux.HandleFunc("POST /api/imports/{id}/resume", d.resumeImport)
	mux.HandleFunc("GET /api/imports/{id}/report", d.importReport)
}

type importJobJSON struct {
	ID         string  `json:"id"`
	Mode       string  `json:"mode"`
	DryRun     bool    `json:"dry_run"`
	Status     string  `json:"status"`
	CreatedAt  string  `json:"created_at"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
	Error      *string `json:"error"`
	// ErrorCode and ErrorParams are the translatable form of Error (from the report) when it has one.
	ErrorCode   *string             `json:"error_code"`
	ErrorParams map[string]any      `json:"error_params"`
	Source      importer.SourceSpec `json:"source"`
	Rules       importer.Rules      `json:"rules"`
	Report      *importer.Report    `json:"report"`
}

// toImportJobJSON converts a job; slim leaves the list of failed entries out of the report (the history list).
func toImportJobJSON(v importer.JobView, slim bool) importJobJSON {
	j := importJobJSON{
		ID: v.Job.ID, Mode: v.Job.Mode, DryRun: v.Job.DryRun, Status: v.Job.Status,
		CreatedAt: v.Job.CreatedAt.UTC().Format(time.RFC3339), StartedAt: v.Job.StartedAt.UTC().Format(time.RFC3339),
		Source: v.Source, Rules: v.Rules, Report: v.Report,
	}
	if !v.Job.FinishedAt.IsZero() {
		s := v.Job.FinishedAt.UTC().Format(time.RFC3339)
		j.FinishedAt = &s
	}
	if v.Job.Error != "" {
		e := v.Job.Error
		j.Error = &e
		if f := v.Report; f != nil && f.Failure != nil {
			c := f.Failure.Code
			j.ErrorCode, j.ErrorParams = &c, f.Failure.Params
		}
	}
	if slim && v.Report != nil {
		r := *v.Report
		r.ErrorList = []importer.ReportError{}
		j.Report = &r
	}
	return j
}

func (d Deps) getImports(w nethttp.ResponseWriter, r *nethttp.Request) {
	jobs, err := d.Import.Jobs(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]importJobJSON, 0, len(jobs))
	for _, v := range jobs {
		out = append(out, toImportJobJSON(v, true))
	}
	st := d.Import.Settings()
	var dir *string
	if st.ImportDir != "" {
		dir = &st.ImportDir
	}
	var running any
	if p := d.Import.Running(); p != nil {
		running = map[string]any{
			"job_id": p.JobID, "dry_run": p.DryRun, "phase": p.Phase, "item": p.Item, "done": p.Done, "total": p.Total,
			"bytes": p.Bytes, "started_at": p.StartedAt.UTC().Format(time.RFC3339),
		}
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"settings": map[string]any{
			"import_dir": dir, "writable": st.Writable, "allow_http": st.AllowHTTP, "max_download": st.MaxDownload, "max_upload": st.MaxUpload, "drive_available": st.DriveAvailable,
		},
		"running": running,
		"jobs":    out,
	})
}

func (d Deps) listImportArchives(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	root := q.Get("root")
	if root == "" {
		root = importer.RootImport
	}
	l, err := d.Import.List(root, q.Get("path"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type partJSON struct {
		Name       string `json:"name"`
		Path       string `json:"path"`
		Size       int64  `json:"size"`
		ModifiedAt string `json:"modified_at"`
		Number     int    `json:"number"`
	}
	type groupJSON struct {
		Name    string     `json:"name"`
		Size    int64      `json:"size"`
		Parts   []partJSON `json:"parts"`
		Missing []int      `json:"missing"`
	}
	groups := make([]groupJSON, 0, len(l.Groups))
	for _, g := range l.Groups {
		gj := groupJSON{Name: g.Name, Size: g.Size, Parts: make([]partJSON, 0, len(g.Parts)), Missing: g.Missing}
		if gj.Missing == nil {
			gj.Missing = []int{}
		}
		for _, p := range g.Parts {
			gj.Parts = append(gj.Parts, partJSON{Name: p.Name, Path: p.Path, Size: p.Size, ModifiedAt: p.ModTime.UTC().Format(time.RFC3339), Number: p.Number})
		}
		groups = append(groups, gj)
	}
	type folderJSON struct {
		Name       string `json:"name"`
		Mount      bool   `json:"mount"`
		TotalBytes int64  `json:"total_bytes"`
		FreeBytes  int64  `json:"free_bytes"`
	}
	type fileJSON struct {
		Name       string `json:"name"`
		Path       string `json:"path"`
		Size       int64  `json:"size"`
		ModifiedAt string `json:"modified_at"`
	}
	folders := make([]folderJSON, 0, len(l.Folders))
	for _, f := range l.Folders {
		folders = append(folders, folderJSON{Name: f.Name, Mount: f.Mount, TotalBytes: f.TotalBytes, FreeBytes: f.FreeBytes})
	}
	files := make([]fileJSON, 0, len(l.Files))
	for _, f := range l.Files {
		files = append(files, fileJSON{Name: f.Name, Path: f.Path, Size: f.Size, ModifiedAt: f.ModTime.UTC().Format(time.RFC3339)})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"root": l.Root, "path": l.Path, "groups": groups, "folders": folders, "files": files})
}

func (d Deps) startImport(w nethttp.ResponseWriter, r *nethttp.Request) {
	var req importer.Request
	if !d.decode(w, r, &req, false) {
		return
	}
	j, err := d.Import.Start(r.Context(), req)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "import.start", Details: importDetails(j, req)})
	writeJSON(w, nethttp.StatusAccepted, map[string]string{"id": j.ID})
}

func importDetails(j domain.ImportJob, req importer.Request) map[string]any {
	n := len(req.Source.Paths)
	switch req.Source.Kind {
	case domain.ImportModeURL:
		n = len(req.Source.URLs)
	case domain.ImportModeUpload:
		n = len(req.Source.Uploads)
	}
	return map[string]any{
		"job": j.ID, "mode": j.Mode, "dry_run": j.DryRun, "sources": n, "photos_space": req.Rules.PhotosSpace,
		"drive_space": req.Rules.DriveSpace, "layout": req.Rules.PhotosLayout, "albums": req.Rules.Albums,
		"delete_archives": req.Rules.DeleteArchives,
	}
}

func (d Deps) resumeImport(w nethttp.ResponseWriter, r *nethttp.Request) {
	j, err := d.Import.Resume(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "import.start", Details: map[string]any{"job": j.ID, "mode": j.Mode, "resumed": true}})
	writeJSON(w, nethttp.StatusAccepted, map[string]string{"id": j.ID})
}

func (d Deps) cancelImport(w nethttp.ResponseWriter, r *nethttp.Request) {
	if p := d.Import.Running(); p != nil && d.Import.Cancel() {
		d.record(r, audit.Event{Action: "import.cancel", Details: map[string]any{"job": p.JobID, "dry_run": p.DryRun}})
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) getImport(w nethttp.ResponseWriter, r *nethttp.Request) {
	v, err := d.Import.Job(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toImportJobJSON(v, false))
}

func (d Deps) deleteImport(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Import.Delete(r.Context(), r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// importReport serves the report of a finished job as a JSON file.
func (d Deps) importReport(w nethttp.ResponseWriter, r *nethttp.Request) {
	v, err := d.Import.Job(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	if v.Report == nil {
		d.fail(w, r, fmt.Errorf("the import has no report yet: %w", domain.ErrNotFound))
		return
	}
	b, err := json.MarshalIndent(v.Report, "", "  ")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	id := v.Job.ID
	if len(id) > 8 {
		id = id[:8]
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="import-report-`+id+`.json"`)
	_, _ = w.Write(append(b, '\n'))
}

// uploadImportArchive receives a zip archive (the body, streamed to the disk) for an import with source kind "upload".
func (d Deps) uploadImportArchive(w nethttp.ResponseWriter, r *nethttp.Request) {
	name := r.URL.Query().Get("name")
	u, err := d.Import.SaveUpload(r.Context(), name, r.ContentLength, r.Body)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	d.record(r, audit.Event{Action: "import.upload", Details: map[string]any{"upload": u.ID, "name": u.Name, "bytes": u.Size}})
	writeJSON(w, nethttp.StatusCreated, map[string]any{"id": u.ID, "name": u.Name, "size": u.Size, "created_at": u.CreatedAt.UTC().Format(time.RFC3339)})
}

func (d Deps) deleteImportUpload(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Import.DeleteUpload(r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}
