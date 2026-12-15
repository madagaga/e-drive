package http

import (
	"fmt"
	nethttp "net/http"
	"net/url"
	"path"
	"strconv"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/photos"
)

func (d Deps) registerPhotos(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/photos", d.listPhotos)
	mux.HandleFunc("GET /api/photos/summary", d.photosSummary)
	mux.HandleFunc("GET /api/photos/cameras", d.photoCameras)
	mux.HandleFunc("GET /api/photos/exclusions", d.photoExclusions)
	mux.HandleFunc("PUT /api/photos/exclusions", d.excludeFromPhotos)
	mux.HandleFunc("DELETE /api/photos/exclusions", d.includeInPhotos)
	mux.HandleFunc("GET /api/albums/folders", d.folderAlbums)
	mux.HandleFunc("GET /api/photos/{space}/{node}/similar", d.similarPhotos)
}

type photoJSON struct {
	SpaceID     string  `json:"space_id"`
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Kind        string  `json:"kind"`
	Mime        string  `json:"mime"`
	TakenAt     string  `json:"taken_at"`
	TakenSource *string `json:"taken_source"`
	Width       *int    `json:"width"`
	Height      *int    `json:"height"`
	DurationMs  *int64  `json:"duration_ms"`
	HasThumb    bool    `json:"has_thumb"`
	ThumbKey    *string `json:"thumb_key"`
	ThumbStatus string  `json:"thumb_status"`
	Favorite    bool    `json:"favorite"`
	Rotation    int     `json:"rotation"`
	LiveVideo   *string `json:"live_video"`
	Codec       *string `json:"codec"`
	// ThumbFromPreview: the thumbnail comes from a preview embedded in the file.
	ThumbFromPreview bool `json:"thumb_from_preview"`
}

func toPhotoJSON(it photos.Item) photoJSON {
	m := toMediaJSON(it.Info)
	taken := time.Time{}
	if it.Info.TakenAt != nil {
		taken = *it.Info.TakenAt
	}
	return photoJSON{
		SpaceID: it.SpaceID, ID: it.Node.UUID, Name: it.Node.Name, Path: "/" + it.Path, Kind: m.Kind, Mime: m.Mime,
		TakenAt: taken.UTC().Format(time.RFC3339), TakenSource: m.TakenSource, Width: m.Width, Height: m.Height,
		DurationMs: m.DurationMs, HasThumb: m.HasThumb, ThumbKey: m.ThumbKey, ThumbStatus: m.ThumbStatus, Favorite: it.Favorite,
		Rotation: m.Rotation, LiveVideo: m.LiveVideo, Codec: m.Codec, ThumbFromPreview: m.ThumbFromPreview,
	}
}

// folderParams reads the optional space and folder filter of the timeline.
func folderParams(q url.Values) (space string, folder *string, err error) {
	space = q.Get("space")
	if q.Has("folder") {
		f := q.Get("folder")
		folder = &f
		if space == "" {
			return "", nil, fmt.Errorf("folder needs a space: %w", domain.ErrInvalid)
		}
	}
	return space, folder, nil
}

// narrowParams reads the optional filters of the timeline: favorite=1, kind=image|video, camera, album (id), and the
// period from/to (RFC 3339; from is inclusive, to exclusive).
func narrowParams(q url.Values) (photos.Narrow, error) {
	n := photos.Narrow{Favorite: q.Get("favorite") == "1", Kind: q.Get("kind"), Camera: q.Get("camera"), Text: q.Get("q"), Album: q.Get("album")}
	for _, p := range []struct {
		name string
		dst  **time.Time
	}{{"from", &n.From}, {"to", &n.To}} {
		if v := q.Get(p.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return n, fmt.Errorf("%s must be an RFC 3339 time: %w", p.name, domain.ErrInvalid)
			}
			*p.dst = &t
		}
	}
	return n, nil
}

type photosPageJSON struct {
	Items         []photoJSON   `json:"items"`
	NextCursor    *string       `json:"next_cursor"`
	SkippedSpaces []skippedJSON `json:"skipped_spaces"`
}

type photoMonthJSON struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Count int `json:"count"`
}

type photosSummaryJSON struct {
	Months []photoMonthJSON `json:"months"`
	Total  int              `json:"total"`
	// Indexing counts the media whose metadata is not extracted yet; ThumbnailsPending those that only wait for their
	// thumbnail; Pending is their sum.
	Indexing          int           `json:"indexing"`
	ThumbnailsPending int           `json:"thumbnails_pending"`
	Pending           int           `json:"pending"`
	SkippedSpaces     []skippedJSON `json:"skipped_spaces"`
}

func toSkippedJSON(in []photos.Skipped) []skippedJSON {
	out := make([]skippedJSON, 0, len(in))
	for _, s := range in {
		out = append(out, skippedJSON{ID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
	}
	return out
}

func (d Deps) listPhotos(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	req := photos.Request{Cursor: q.Get("cursor")}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			d.fail(w, r, fmt.Errorf("limit must be a positive integer: %w", domain.ErrInvalid))
			return
		}
		req.Limit = n
	}
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			d.fail(w, r, fmt.Errorf("before must be an RFC 3339 time: %w", domain.ErrInvalid))
			return
		}
		req.Before = &t
	}
	req.Archived = q.Get("archived") == "1"
	var err error
	if req.Space, req.Folder, err = folderParams(q); err != nil {
		d.fail(w, r, err)
		return
	}
	if req.Narrow, err = narrowParams(q); err != nil {
		d.fail(w, r, err)
		return
	}
	page, err := d.Photos.List(r.Context(), req)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := photosPageJSON{Items: make([]photoJSON, 0, len(page.Items)), SkippedSpaces: toSkippedJSON(page.Skipped)}
	for _, it := range page.Items {
		out.Items = append(out.Items, toPhotoJSON(it))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	// The thumbnails of the page may be ready a moment later: never cache the listing.
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) photosSummary(w nethttp.ResponseWriter, r *nethttp.Request) {
	tz := 0
	if v := r.URL.Query().Get("tz_offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < -14*60 || n > 14*60 {
			d.fail(w, r, fmt.Errorf("tz_offset must be a number of minutes between -840 and 840: %w", domain.ErrInvalid))
			return
		}
		tz = n
	}
	space, folder, err := folderParams(r.URL.Query())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	narrow, err := narrowParams(r.URL.Query())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	s, err := d.Photos.Summary(r.Context(), tz, photos.Filter{Space: space, Folder: folder, Narrow: narrow})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := photosSummaryJSON{Months: make([]photoMonthJSON, 0, len(s.Months)), Total: s.Total, Indexing: s.Indexing, ThumbnailsPending: s.ThumbPending, Pending: s.Indexing + s.ThumbPending, SkippedSpaces: toSkippedJSON(s.Skipped)}
	for _, m := range s.Months {
		out.Months = append(out.Months, photoMonthJSON{Year: m.Year, Month: m.Month, Count: m.Count})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

type folderAlbumJSON struct {
	SpaceID   string    `json:"space_id"`
	SpaceName string    `json:"space_name"`
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Count     int       `json:"count"`
	FirstAt   string    `json:"first_at"`
	LastAt    string    `json:"last_at"`
	Cover     photoJSON `json:"cover"`
}

// folderAlbums lists the folders that directly contain media, in every space (hidden folders excluded).
func (d Deps) folderAlbums(w nethttp.ResponseWriter, r *nethttp.Request) {
	folders, skipped, err := d.Photos.Folders(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := struct {
		Items         []folderAlbumJSON `json:"items"`
		SkippedSpaces []skippedJSON     `json:"skipped_spaces"`
	}{Items: make([]folderAlbumJSON, 0, len(folders)), SkippedSpaces: toSkippedJSON(skipped)}
	for _, f := range folders {
		name := path.Base(f.Path)
		if f.Path == "" {
			name = f.SpaceName
		}
		out.Items = append(out.Items, folderAlbumJSON{
			SpaceID: f.SpaceID, SpaceName: f.SpaceName, Path: "/" + f.Path, Name: name, Count: f.Count,
			FirstAt: f.First.UTC().Format(time.RFC3339), LastAt: f.Last.UTC().Format(time.RFC3339),
			Cover: toPhotoJSON(photos.Item{SpaceID: f.SpaceID, SpaceName: f.SpaceName, Photo: f.Cover}),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

// photoCameras lists the cameras of the library, for the camera filter.
func (d Deps) photoCameras(w nethttp.ResponseWriter, r *nethttp.Request) {
	cams, skipped, err := d.Photos.Cameras(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type cameraJSON struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	out := struct {
		Items         []cameraJSON  `json:"items"`
		SkippedSpaces []skippedJSON `json:"skipped_spaces"`
	}{Items: make([]cameraJSON, 0, len(cams)), SkippedSpaces: toSkippedJSON(skipped)}
	for _, c := range cams {
		out.Items = append(out.Items, cameraJSON{Name: c.Name, Count: c.Count})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

// photoExclusions lists what the owner left out of Photos, and the folder names that are always left out.
func (d Deps) photoExclusions(w nethttp.ResponseWriter, r *nethttp.Request) {
	ex, skipped, err := d.Photos.Exclusions(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	type exclusionJSON struct {
		SpaceID   string `json:"space_id"`
		SpaceName string `json:"space_name"`
		Path      string `json:"path"`
	}
	out := struct {
		Items         []exclusionJSON `json:"items"`
		Defaults      []string        `json:"defaults"`
		SkippedSpaces []skippedJSON   `json:"skipped_spaces"`
	}{Items: make([]exclusionJSON, 0, len(ex)), Defaults: domain.DefaultPhotoExcludedFolders, SkippedSpaces: toSkippedJSON(skipped)}
	for _, e := range ex {
		out.Items = append(out.Items, exclusionJSON{SpaceID: e.SpaceID, SpaceName: e.SpaceName, Path: "/" + e.Path})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

func (d Deps) setPhotoExcluded(w nethttp.ResponseWriter, r *nethttp.Request, excluded bool) {
	q := r.URL.Query()
	space := q.Get("space")
	if space == "" {
		d.fail(w, r, fmt.Errorf("space is required: %w", domain.ErrInvalid))
		return
	}
	if err := d.Photos.SetExcluded(r.Context(), space, q.Get("path"), excluded); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(nethttp.StatusNoContent)
}

// excludeFromPhotos leaves a folder (or, with no path, a whole space) out of Photos.
func (d Deps) excludeFromPhotos(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.setPhotoExcluded(w, r, true)
}

// includeInPhotos puts a folder back into Photos.
func (d Deps) includeInPhotos(w nethttp.ResponseWriter, r *nethttp.Request) {
	d.setPhotoExcluded(w, r, false)
}

type similarJSON struct {
	photoJSON
	// Distance is the Hamming distance of the perceptual hashes (0 = visually identical).
	Distance int `json:"distance"`
}

// similarPhotos lists the pictures of every space that look like the given one.
func (d Deps) similarPhotos(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	maxDist, limit := domain.DefaultSimilarDistance, 30
	if v := q.Get("max_distance"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > domain.MaxSimilarDistance {
			d.fail(w, r, fmt.Errorf("max_distance must be an integer between 0 and %d: %w", domain.MaxSimilarDistance, domain.ErrInvalid))
			return
		}
		maxDist = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			d.fail(w, r, fmt.Errorf("limit must be an integer between 1 and 100: %w", domain.ErrInvalid))
			return
		}
		limit = n
	}
	res, err := d.Photos.Similar(r.Context(), r.PathValue("space"), r.PathValue("node"), maxDist, limit)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := struct {
		Items         []similarJSON `json:"items"`
		Pending       bool          `json:"pending"`
		SkippedSpaces []skippedJSON `json:"skipped_spaces"`
	}{Items: make([]similarJSON, 0, len(res.Items)), Pending: res.Pending, SkippedSpaces: toSkippedJSON(res.Skipped)}
	for _, it := range res.Items {
		out.Items = append(out.Items, similarJSON{photoJSON: toPhotoJSON(it.Item), Distance: it.Distance})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}
