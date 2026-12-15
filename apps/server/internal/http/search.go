package http

import (
	"fmt"
	nethttp "net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/search"
)

func (d Deps) registerSearch(mux *nethttp.ServeMux) {
	mux.HandleFunc("GET /api/search", d.searchNodes)
	mux.HandleFunc("GET /api/favorites", d.listFavorites)
}

type hitJSON struct {
	SpaceID    string   `json:"space_id"`
	SpaceName  string   `json:"space_name"`
	ParentPath string   `json:"parent_path"`
	Node       nodeJSON `json:"node"`
	// Match is "name" or "content"; Snippet is set for content matches, with the matching words wrapped
	// in U+0002 and U+0003 (the client escapes the text and turns the markers into highlights).
	Match   string `json:"match,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

type skippedJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type hitsJSON struct {
	Query         string        `json:"query,omitempty"`
	Items         []hitJSON     `json:"items"`
	SkippedSpaces []skippedJSON `json:"skipped_spaces"`
}

func toHitsJSON(query string, res search.Result) hitsJSON {
	out := hitsJSON{Query: query, Items: make([]hitJSON, 0, len(res.Hits)), SkippedSpaces: make([]skippedJSON, 0, len(res.Skipped))}
	for _, h := range res.Hits {
		full := path.Join("/", h.Path)
		out.Items = append(out.Items, hitJSON{
			SpaceID: h.SpaceID, SpaceName: h.SpaceName, ParentPath: path.Dir(full),
			Node: nodeJSON{
				ID: h.Node.UUID, Name: h.Node.Name, Path: full, Kind: h.Node.Kind, Size: h.Node.Size,
				Mtime: h.Node.Mtime.UTC().Format(time.RFC3339Nano), Favorite: h.Favorite,
			},
			Match: h.Match, Snippet: tidySnippet(h.Snippet),
		})
	}
	for _, s := range res.Skipped {
		out.SkippedSpaces = append(out.SkippedSpaces, skippedJSON{ID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
	}
	return out
}

// tidySnippet flattens the line breaks of a snippet (the text it comes from has no other control characters).
func tidySnippet(s string) string {
	if s == "" {
		return ""
	}
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func (d Deps) searchNodes(w nethttp.ResponseWriter, r *nethttp.Request) {
	q := r.URL.Query()
	limit := 0
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			d.fail(w, r, fmt.Errorf("limit must be a positive integer: %w", domain.ErrInvalid))
			return
		}
		limit = n
	}
	noContent := false
	if v := q.Get("content"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			d.fail(w, r, fmt.Errorf("content must be true or false: %w", domain.ErrInvalid))
			return
		}
		noContent = !b
	}
	var folder *string
	if q.Has("path") {
		p := q.Get("path")
		folder = &p
	}
	res, err := d.Search.Search(r.Context(), search.Request{Query: q.Get("q"), SpaceID: q.Get("space"), Folder: folder, Limit: limit, Kind: q.Get("kind"), NoContent: noContent})
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toHitsJSON(q.Get("q"), res))
}

func (d Deps) listFavorites(w nethttp.ResponseWriter, r *nethttp.Request) {
	res, err := d.Search.Favorites(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, toHitsJSON("", res))
}
