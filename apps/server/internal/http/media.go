package http

import (
	"context"
	"fmt"
	nethttp "net/http"
	"os"
	"path"
	"time"

	"e-drive/internal/domain"
)

// MediaService is what the HTTP layer needs from the media service.
type MediaService interface {
	// Thumbnail answers a request for the grid thumbnail of a file; one that is
	// not ready yet is queued with the highest priority.
	Thumbnail(ctx context.Context, spaceID, nodeUUID string) (domain.Thumb, error)
	// Large answers a request for the large (lightbox) derivative of an image.
	Large(ctx context.Context, spaceID, nodeUUID string) (domain.Thumb, error)
	// Info returns the details of a media file.
	Info(ctx context.Context, spaceID, nodeUUID string) (domain.MediaDetail, error)
	// SetRotation stores the rotation of a picture in degrees clockwise (0, 90, 180, 270).
	SetRotation(ctx context.Context, spaceID, nodeUUID string, degrees int) (domain.MediaInfo, error)
}

// mediaJSON is the media part of a node.
type mediaJSON struct {
	Kind string `json:"kind"`
	Mime string `json:"mime"`
	// TakenAt is the capture time; TakenSource says where it comes from ("exif", "file" or "upload").
	// Both are null until the file has been processed.
	TakenAt     *string `json:"taken_at"`
	TakenSource *string `json:"taken_source"`
	// Width and Height are the displayed size in pixels (orientation and rotation applied), null when unknown.
	Width      *int   `json:"width"`
	Height     *int   `json:"height"`
	DurationMs *int64 `json:"duration_ms"`
	HasThumb   bool   `json:"has_thumb"`
	// ThumbStatus is "pending", "done", "failed" or "unsupported".
	ThumbStatus string `json:"thumb_status"`
	// ThumbKey identifies the thumbnail content (rotation included): add it as ?v= to the thumb URL to cache it for good.
	ThumbKey *string `json:"thumb_key"`
	// Rotation is the user rotation in degrees clockwise (0, 90, 180 or 270).
	Rotation int `json:"rotation"`
	// LiveVideo is the id of the video of a Live Photo (same space), null for anything else.
	LiveVideo *string `json:"live_video"`
	// Codec is the video codec as a four-character code (avc1, hvc1, av01...), null when unknown: lets a client
	// ask video.canPlayType before it loads the file.
	Codec *string `json:"codec"`
	// ThumbFromPreview is true when the thumbnail comes from a preview embedded in the file (raw, HEIC), not from
	// a full decode.
	ThumbFromPreview bool `json:"thumb_from_preview"`
}

func toMediaJSON(m domain.MediaInfo) *mediaJSON {
	j := &mediaJSON{Kind: m.Kind, Mime: m.Mime, HasThumb: m.HasThumb(), ThumbStatus: m.ThumbStatus, Rotation: m.Rotation}
	if m.MetaDone && m.TakenAt != nil {
		v, src := m.TakenAt.UTC().Format(time.RFC3339), m.TakenSource
		j.TakenAt, j.TakenSource = &v, &src
	}
	if w, h := m.DisplaySize(); w > 0 && h > 0 {
		j.Width, j.Height = &w, &h
	}
	j.ThumbFromPreview = m.ThumbPreview
	if m.Kind == domain.MediaImage && m.LiveWith != "" {
		v := m.LiveWith
		j.LiveVideo = &v
	}
	if m.Codec != "" {
		v := m.Codec
		j.Codec = &v
	}
	if m.DurationMs > 0 {
		v := m.DurationMs
		j.DurationMs = &v
	}
	if m.HasThumb() {
		k := m.ThumbKey()
		j.ThumbKey = &k
	}
	return j
}

func (d Deps) registerMedia(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/spaces/{id}/nodes/{nodeId}/thumb", d.thumb)
	mux.HandleFunc("GET /api/spaces/{id}/nodes/{nodeId}/info", d.mediaInfo)
	mux.HandleFunc("PUT /api/spaces/{id}/nodes/{nodeId}/rotation", d.setRotation)
}

// thumb serves the grid thumbnail of an image or video (WebP), or with ?size=large the large derivative of an
// image (WebP of about 1920 px; the original itself when it is a browser-native picture that is small enough).
// While it is being generated the answer is 202 with Retry-After; 404 with the code "unsupported" or
// "thumb_failed" when none will be produced.
func (d Deps) thumb(w nethttp.ResponseWriter, r *nethttp.Request) {
	var t domain.Thumb
	var err error
	suffix := "-g"
	switch size := r.URL.Query().Get("size"); size {
	case "", "grid":
		t, err = d.Media.Thumbnail(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	case "large":
		suffix = "-l"
		t, err = d.Media.Large(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	default:
		err = fmt.Errorf("size must be grid or large: %w", domain.ErrInvalid)
	}
	if err != nil {
		d.fail(w, r, err)
		return
	}
	switch t.State {
	case domain.ThumbQueued:
		w.Header().Set("Retry-After", "1")
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, nethttp.StatusAccepted, map[string]string{"status": "pending"})
		return
	case domain.ThumbNone, domain.ThumbFailedState:
		code := "unsupported"
		if t.State == domain.ThumbFailedState {
			code = "thumb_failed"
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, nethttp.StatusNotFound, map[string]string{"error": "no thumbnail: " + t.Error, "code": code})
		return
	}
	if t.State == domain.ThumbOriginal {
		d.thumbOriginal(w, r, t)
		return
	}
	f, err := os.Open(t.Path)
	if err != nil {
		d.fail(w, r, fmt.Errorf("open thumbnail: %w", domain.ErrNotFound))
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		d.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "image/webp")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+t.Key+suffix+`"`)
	setThumbCache(w, r, t.Key)
	nethttp.ServeContent(w, r, "", fi.ModTime(), f) // conditional requests (ETag) and Range
}

func setThumbCache(w nethttp.ResponseWriter, r *nethttp.Request, key string) {
	if r.URL.Query().Get("v") == key {
		// The URL names the content: it can never change.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
}

// thumbOriginal serves the original file inline as the large derivative.
func (d Deps) thumbOriginal(w nethttp.ResponseWriter, r *nethttp.Request, t domain.Thumb) {
	fc, err := d.Spaces.OpenFile(r.Context(), r.PathValue("id"), "/"+t.FilePath)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("ETag", `"`+t.Key+`-o"`)
	setThumbCache(w, r, t.Key)
	q := r.URL.Query()
	q.Set("inline", "1")
	r.URL.RawQuery = q.Encode()
	serveFile(w, r, fc)
}

type albumRefJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type mediaInfoJSON struct {
	ID          string         `json:"id"`
	SpaceID     string         `json:"space_id"`
	SpaceName   string         `json:"space_name"`
	Name        string         `json:"name"`
	Path        string         `json:"path"`
	FolderPath  string         `json:"folder_path"`
	Size        int64          `json:"size"`
	Mtime       string         `json:"mtime"`
	CameraMake  *string        `json:"camera_make"`
	CameraModel *string        `json:"camera_model"`
	Favorite    bool           `json:"favorite"`
	Albums      []albumRefJSON `json:"albums"`
	*mediaJSON
}

// mediaInfo returns the details of an image or video that the listings leave out (camera, folder, albums...).
func (d Deps) mediaInfo(w nethttp.ResponseWriter, r *nethttp.Request) {
	det, err := d.Media.Info(r.Context(), r.PathValue("id"), r.PathValue("nodeId"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := mediaInfoJSON{
		ID: det.Node.UUID, SpaceID: det.SpaceID, SpaceName: det.SpaceName, Name: det.Node.Name, Path: "/" + det.Path,
		FolderPath: "/" + path.Dir(det.Path), Size: det.Node.Size, Mtime: det.Node.Mtime.UTC().Format(time.RFC3339),
		Favorite: det.Favorite, Albums: []albumRefJSON{}, mediaJSON: toMediaJSON(det.Info),
	}
	if out.FolderPath == "/." {
		out.FolderPath = "/"
	}
	if det.Info.CameraMake != "" {
		v := det.Info.CameraMake
		out.CameraMake = &v
	}
	if det.Info.CameraModel != "" {
		v := det.Info.CameraModel
		out.CameraModel = &v
	}
	if d.Albums != nil {
		named, err := d.Albums.AlbumsOf(r.Context(), domain.NodeRef{SpaceID: det.SpaceID, NodeUUID: det.Node.UUID})
		if err != nil {
			d.fail(w, r, err)
			return
		}
		for _, n := range named {
			out.Albums = append(out.Albums, albumRefJSON{ID: n.ID, Name: n.Name})
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

// setRotation stores the rotation of a picture; the original file is never written.
func (d Deps) setRotation(w nethttp.ResponseWriter, r *nethttp.Request) {
	var body struct {
		Degrees *int `json:"degrees"`
	}
	if !d.decode(w, r, &body, false) {
		return
	}
	if body.Degrees == nil {
		d.fail(w, r, fmt.Errorf("degrees is required: %w", domain.ErrInvalid))
		return
	}
	m, err := d.Media.SetRotation(r.Context(), r.PathValue("id"), r.PathValue("nodeId"), *body.Degrees)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toMediaJSON(m))
}
