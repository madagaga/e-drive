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
