package http

import (
	"fmt"
	nethttp "net/http"
	"path"
	"strconv"
	"time"

	"e-drive/internal/browse"
	"e-drive/internal/domain"
)

func (d Deps) registerBrowse(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/stats/kinds", d.kindStats)
	mux.HandleFunc("GET /api/recent", d.recentFiles)
	mux.HandleFunc("GET /api/browse", d.browseFiles)
}

type kindTotalJSON struct {
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
	Bytes int64  `json:"bytes"`
}

type kindStatsJSON struct {
	Kinds         []kindTotalJSON `json:"kinds"`
	SkippedSpaces []skippedJSON   `json:"skipped_spaces"`
}

// browseItemJSON is a file with its location. Node carries the size, the date, the favourite flag and, for images
// and videos, the media block with the thumbnail fields (same as a folder listing).
type browseItemJSON struct {
	SpaceID    string   `json:"space_id"`
	SpaceName  string   `json:"space_name"`
	ParentPath string   `json:"parent_path"`
	FileKind   string   `json:"file_kind"`
	Node       nodeJSON `json:"node"`
}

func toBrowseItemJSON(it browse.Item) browseItemJSON {
	full := path.Join("/", it.Path)
	n := nodeJSON{
		ID: it.Node.UUID, Name: it.Node.Name, Path: full, Kind: it.Node.Kind, Size: it.Node.Size,
		Mtime: it.Node.Mtime.UTC().Format(time.RFC3339Nano), Favorite: it.Favorite,
	}
	if it.Media != nil {
		n.Media = toMediaJSON(*it.Media)
	}
	return browseItemJSON{SpaceID: it.SpaceID, SpaceName: it.SpaceName, ParentPath: path.Dir(full), FileKind: domain.FileKindOf(it.Node.Name), Node: n}
}

func toBrowseSkipped(in []browse.Skipped) []skippedJSON {
	out := make([]skippedJSON, 0, len(in))
	for _, s := range in {
		out = append(out, skippedJSON{ID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
	}
	return out
}

// positiveParam reads an optional positive integer query parameter (0 when absent).
func positiveParam(r *nethttp.Request, name string) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer: %w", name, domain.ErrInvalid)
	}
	return n, nil
}

func (d Deps) kindStats(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Browse.Stats(r.Context(), r.URL.Query().Get("space"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := kindStatsJSON{Kinds: make([]kindTotalJSON, 0, len(res.Kinds)), SkippedSpaces: toBrowseSkipped(res.Skipped)}
	for _, k := range res.Kinds {
		out.Kinds = append(out.Kinds, kindTotalJSON{Kind: k.Kind, Count: k.Count, Bytes: k.Bytes})
	}
	writeJSON(w, nethttp.StatusOK, out)
}

type recentGroupJSON struct {
	SpaceID    string `json:"space_id"`
	SpaceName  string `json:"space_name"`
	FolderPath string `json:"folder_path"`
	FolderName string `json:"folder_name"`
	// KindSummary is the number of recent files per kind (images, videos, documents, audio, archives, other); the kinds
	// without a file are absent.
	KindSummary map[string]int   `json:"kind_summary"`
	Count       int              `json:"count"`
	UpdatedAt   string           `json:"updated_at"`
	Items       []browseItemJSON `json:"items"`
}

type recentJSON struct {
	Groups        []recentGroupJSON `json:"groups"`
	SkippedSpaces []skippedJSON     `json:"skipped_spaces"`
}

func (d Deps) recentFiles(w nethttp.ResponseWriter, r *nethttp.Request) {
	limit, err := positiveParam(r, "limit")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	perFolder, err := positiveParam(r, "per_folder")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	res, err := d.Browse.Recent(r.Context(), r.URL.Query().Get("space"), limit, perFolder)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := recentJSON{Groups: make([]recentGroupJSON, 0, len(res.Groups)), SkippedSpaces: toBrowseSkipped(res.Skipped)}
	for _, g := range res.Groups {
		j := recentGroupJSON{
			SpaceID: g.SpaceID, SpaceName: g.SpaceName, FolderPath: g.FolderPath, FolderName: g.FolderName,
			KindSummary: g.Kinds, Count: g.Count, UpdatedAt: g.UpdatedAt.UTC().Format(time.RFC3339Nano),
			Items: make([]browseItemJSON, 0, len(g.Items)),
		}
		for _, it := range g.Items {
			j.Items = append(j.Items, toBrowseItemJSON(it))
		}
		out.Groups = append(out.Groups, j)
	}
	// The thumbnails may be ready a moment later: never cache.
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}

type browsePageJSON struct {
	Items         []browseItemJSON `json:"items"`
	NextCursor    *string          `json:"next_cursor"`
	SkippedSpaces []skippedJSON    `json:"skipped_spaces"`
}

func (d Deps) browseFiles(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	limit, err := positiveParam(r, "limit")
	if err != nil {
		d.fail(w, r, err)
		return
	}
	req := browse.Request{Kind: q.Get("kind"), Space: q.Get("space"), Cursor: q.Get("cursor"), Limit: limit}
	switch src := q.Get("source"); src {
	case "":
	case "inbox":
		req.Inbox = true
	default:
		d.fail(w, r, fmt.Errorf("source must be inbox: %w", domain.ErrInvalid))
		return
	}
	page, err := d.Browse.List(r.Context(), req)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	out := browsePageJSON{Items: make([]browseItemJSON, 0, len(page.Items)), SkippedSpaces: toBrowseSkipped(page.Skipped)}
	for _, it := range page.Items {
		out.Items = append(out.Items, toBrowseItemJSON(it))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, nethttp.StatusOK, out)
}
