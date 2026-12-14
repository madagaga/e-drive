package http

import (
	"context"
	nethttp "net/http"
	"time"

	"e-drive/internal/albums"
	"e-drive/internal/domain"
)

// AlbumService is what the HTTP layer needs from the virtual albums.
type AlbumService interface {
	Create(ctx context.Context, name string, items []domain.NodeRef) (domain.Album, error)
	List(ctx context.Context) ([]albums.Summary, error)
	Get(ctx context.Context, id string) (albums.View, error)
	Rename(ctx context.Context, id, name string) (domain.Album, error)
	SetCover(ctx context.Context, id string, cover *domain.NodeRef) (domain.Album, error)
	Delete(ctx context.Context, id string) error
	Add(ctx context.Context, id string, refs []domain.NodeRef) (int, error)
	Remove(ctx context.Context, id string, refs []domain.NodeRef) error
	Reorder(ctx context.Context, id string, order []domain.NodeRef) error
	AlbumsOf(ctx context.Context, ref domain.NodeRef) ([]albums.Named, error)
	PreviewApply(ctx context.Context, albumID, spaceID, destPath string) (albums.Preview, error)
	Apply(ctx context.Context, albumID, spaceID, destPath string) (albums.Job, error)
	Status(ctx context.Context, albumID string) (*albums.Job, *albums.Applied, error)
	Undo(ctx context.Context, albumID string) (albums.UndoResult, error)
}

func (d Deps) registerAlbums(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/albums", d.listAlbums)
	mux.HandleFunc("POST /api/albums", d.createAlbum)
	mux.HandleFunc("GET /api/albums/{id}", d.getAlbum)
	mux.HandleFunc("PATCH /api/albums/{id}", d.patchAlbum)
	mux.HandleFunc("DELETE /api/albums/{id}", d.deleteAlbum)
	mux.HandleFunc("POST /api/albums/{id}/items", d.addAlbumItems)
	mux.HandleFunc("DELETE /api/albums/{id}/items", d.removeAlbumItems)
	mux.HandleFunc("PUT /api/albums/{id}/items/order", d.reorderAlbumItems)
	mux.HandleFunc("GET /api/albums/{id}/apply", d.albumApplyStatus)
	mux.HandleFunc("POST /api/albums/{id}/apply", d.applyAlbum)
	mux.HandleFunc("POST /api/albums/{id}/apply/preview", d.previewApplyAlbum)
	mux.HandleFunc("POST /api/albums/{id}/apply/undo", d.undoApplyAlbum)
}

type albumJSON struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// Count is the number of items stored; items whose file has vanished are hidden when the album is read, so
	// the album itself may show fewer.
	Count int `json:"count"`
	// Cover is the chosen cover, else the first readable item; null for an empty album.
	Cover *photoJSON `json:"cover"`
}

func toAlbumJSON(a domain.Album, cover *photoJSON) albumJSON {
	return albumJSON{
		ID: a.ID, Name: a.Name, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: a.UpdatedAt.UTC().Format(time.RFC3339),
		Count: a.Count, Cover: cover,
	}
}

// refJSON names a file of a space in the album requests.
type refJSON struct {
	SpaceID string `json:"space_id"`
	ID      string `json:"id"`
}

func toRefs(in []refJSON) []domain.NodeRef {
	out := make([]domain.NodeRef, 0, len(in))
	for _, r := range in {
		out = append(out, domain.NodeRef{SpaceID: r.SpaceID, NodeUUID: r.ID})
	}
	return out
}

func (d Deps) listAlbums(w nethttp.ResponseWriter, r *nethttp.Request) {
	list, err := d.Albums.List(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := make([]albumJSON, 0, len(list))
	for _, s := range list {
		var cover *photoJSON
		if s.CoverItem != nil {
			c := toPhotoJSON(*s.CoverItem)
			cover = &c
		}
		out = append(out, toAlbumJSON(s.Album, cover))
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": out})
}

func (d Deps) createAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Name  string    `json:"name"`
		Items []refJSON `json:"items"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	a, err := d.Albums.Create(r.Context(), body.Name, toRefs(body.Items))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, toAlbumJSON(a, nil))
}

func (d Deps) getAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	v, err := d.Albums.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := struct {
		Album         albumJSON     `json:"album"`
		Items         []photoJSON   `json:"items"`
		SkippedSpaces []skippedJSON `json:"skipped_spaces"`
		// CoverID is the id of the chosen cover (null: the first item).
		CoverID *string `json:"cover_id"`
	}{Items: make([]photoJSON, 0, len(v.Items)), SkippedSpaces: toSkippedJSON(v.Skipped)}
	for _, it := range v.Items {
		out.Items = append(out.Items, toPhotoJSON(it))
	}
	var cover *photoJSON
	if len(out.Items) > 0 {
		cover = &out.Items[0]
	}
	if v.Cover != nil {
		out.CoverID = &v.Cover.NodeUUID
		for i := range out.Items {
			if out.Items[i].ID == v.Cover.NodeUUID && out.Items[i].SpaceID == v.Cover.SpaceID {
				cover = &out.Items[i]
			}
		}
	}
	out.Album = toAlbumJSON(v.Album, cover)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) patchAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Name  *string  `json:"name"`
		Cover *refJSON `json:"cover"`
		// ClearCover returns to "the first item".
		ClearCover bool `json:"clear_cover"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	id := r.PathValue("id")
	var a domain.Album
	var err error
	if body.Name != nil {
		if a, err = d.Albums.Rename(r.Context(), id, *body.Name); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	if body.Cover != nil || body.ClearCover {
		var ref *domain.NodeRef
		if body.Cover != nil && !body.ClearCover {
			ref = &domain.NodeRef{SpaceID: body.Cover.SpaceID, NodeUUID: body.Cover.ID}
		}
		if a, err = d.Albums.SetCover(r.Context(), id, ref); err != nil {
			d.fail(w, r, err)
			return
		}
	}
	if body.Name == nil && body.Cover == nil && !body.ClearCover {
		v, err := d.Albums.Get(r.Context(), id)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		a = v.Album
	}
	writeJSON(w, nethttp.StatusOK, toAlbumJSON(a, nil))
}

func (d Deps) deleteAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	if err := d.Albums.Delete(r.Context(), r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

type itemsBody struct {
	Items []refJSON `json:"items"`
}

func (d Deps) addAlbumItems(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body itemsBody
	if !d.decode(w, r, &body, false) {
		return
	}
	n, err := d.Albums.Add(r.Context(), r.PathValue("id"), toRefs(body.Items))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]int{"added": n})
}

func (d Deps) removeAlbumItems(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body itemsBody
	if !d.decode(w, r, &body, false) {
		return
	}
	if err := d.Albums.Remove(r.Context(), r.PathValue("id"), toRefs(body.Items)); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

func (d Deps) reorderAlbumItems(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body itemsBody
	if !d.decode(w, r, &body, false) {
		return
	}
	if err := d.Albums.Reorder(r.Context(), r.PathValue("id"), toRefs(body.Items)); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

type applyBody struct {
	SpaceID string `json:"space_id"`
	// Path is the destination folder ("" = the root of the space); it is created when missing.
	Path string `json:"path"`
}

type sourceFolderJSON struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

func (d Deps) previewApplyAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body applyBody
	if !d.decode(w, r, &body, false) {
		return
	}
	p, err := d.Albums.PreviewApply(r.Context(), r.PathValue("id"), body.SpaceID, body.Path)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	sources := make([]sourceFolderJSON, 0, len(p.Sources))
	for _, s := range p.Sources {
		sources = append(sources, sourceFolderJSON{Path: s.Path, Count: s.Count})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{
		"space_id": p.SpaceID, "path": p.Path, "dest_exists": p.DestExists, "movable": p.Movable, "sources": sources,
		"already_there": p.AlreadyThere, "other_space": p.OtherSpace, "missing": p.Missing,
	})
}

type applyJobJSON struct {
	ID         string  `json:"id"`
	SpaceID    string  `json:"space_id"`
	Path       string  `json:"path"`
	Status     string  `json:"status"`
	Total      int     `json:"total"`
	Done       int     `json:"done"`
	Moved      int     `json:"moved"`
	Skipped    int     `json:"skipped"`
	Failed     int     `json:"failed"`
	Errors     []any   `json:"errors"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
}

func toApplyJobJSON(j *albums.Job) *applyJobJSON {
	if j == nil {
		return nil
	}
	out := &applyJobJSON{
		ID: j.ID, SpaceID: j.SpaceID, Path: j.DestPath, Status: j.Status, Total: j.Total, Done: j.Done, Moved: j.Moved,
		Skipped: j.Skipped, Failed: j.Failed, Errors: make([]any, 0, len(j.Errors)), StartedAt: j.StartedAt.UTC().Format(time.RFC3339),
	}
	for _, e := range j.Errors {
		item := map[string]string{"name": e.Name, "message": e.Message}
		if e.Err != nil {
			if c := errorCode(e.Err); c != "" {
				item["code"] = c
			}
		}
		out.Errors = append(out.Errors, item)
	}
	if j.FinishedAt != nil {
		s := j.FinishedAt.UTC().Format(time.RFC3339)
		out.FinishedAt = &s
	}
	return out
}

func (d Deps) applyAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body applyBody
	if !d.decode(w, r, &body, false) {
		return
	}
	j, err := d.Albums.Apply(r.Context(), r.PathValue("id"), body.SpaceID, body.Path)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusAccepted, toApplyJobJSON(&j))
}

func (d Deps) albumApplyStatus(w nethttp.ResponseWriter, r *nethttp.Request) {
	job, ap, err := d.Albums.Status(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	var applied any
	if ap != nil {
		var undone *string
		if ap.UndoneAt != nil {
			s := ap.UndoneAt.UTC().Format(time.RFC3339)
			undone = &s
		}
		applied = map[string]any{
			"id": ap.ID, "space_id": ap.SpaceID, "folder_id": ap.DestUUID, "path": ap.FolderPath, "folder_exists": ap.FolderExists,
			"applied_at": ap.AppliedAt.UTC().Format(time.RFC3339), "moved": ap.Moved, "skipped": ap.Skipped, "failed": ap.Failed,
			"undone_at": undone, "can_undo": ap.CanUndo,
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, map[string]any{"job": toApplyJobJSON(job), "applied": applied})
}

func (d Deps) undoApplyAlbum(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Albums.Undo(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	conflicts := make([]map[string]string, 0, len(res.Conflicts))
	for _, c := range res.Conflicts {
		conflicts = append(conflicts, map[string]string{"name": c.Name, "reason": c.Reason})
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"restored": res.Restored, "conflicts": conflicts})
}
