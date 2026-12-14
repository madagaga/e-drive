package dedup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/bits"
	"path"
	"sort"
	"time"

	"e-drive/internal/domain"
)

const (
	// DefaultLimit is the page size when none is asked for; MaxLimit the largest accepted.
	DefaultLimit = 20
	MaxLimit     = 100
)

// Type filters of a listing.
const (
	TypeAll       = "all"
	TypePhotos    = ClassPhotos
	TypeDocuments = ClassDocuments
)

// ListRequest asks for a page of groups, biggest gain first.
type ListRequest struct {
	Kind   string // domain.DupExact (default) or domain.DupSimilar
	Space  string // only the groups that have a file in that space
	Type   string // TypeAll (default), TypePhotos or TypeDocuments
	Cursor string
	Limit  int
}

// MemberView is a member of a group with what the comparison shows.
type MemberView struct {
	Member
	SpaceName string
	Path      string // logical path, without leading slash
	Name      string
	Mtime     time.Time
	// Media is the media row of the file, nil for anything that is not a picture or a video.
	Media    *domain.MediaInfo
	Favorite bool
	Albums   int
	// Suggested marks the original the service would keep; Reason says why (on that member only).
	Suggested bool
	Reason    string
}

// GroupView is a group ready to be displayed.
type GroupView struct {
	*Group
	Members []MemberView
	// SuggestedIndex is the index in Members of the suggested original.
	SuggestedIndex int
	// Similarity is the lowest similarity, in percent, between two members (similar groups).
	Similarity int
}

// Page is a page of groups.
type Page struct {
	Items      []GroupView
	NextCursor string
	// Total is the number of groups that match the filters.
	Total int
}

type listCursor struct {
	R  int64  `json:"r"` // reclaimable bytes of the last group returned
	ID string `json:"i"`
}

func (s *Service) matches(g *Group, req ListRequest) bool {
	switch req.Type {
	case TypePhotos, TypeDocuments:
		if g.Class != req.Type {
			return false
		}
	}
	if req.Space != "" {
		for _, m := range g.Members {
			if m.Space == req.Space {
				return true
			}
		}
		return false
	}
	return true
}

// List returns a page of groups. Members that have vanished since the last round are left out, and so are the
// groups that no longer have two members.
func (s *Service) List(ctx context.Context, req ListRequest) (Page, error) {
	if req.Kind == "" {
		req.Kind = domain.DupExact
	}
	if req.Kind != domain.DupExact && req.Kind != domain.DupSimilar {
		return Page{}, fmt.Errorf("kind must be exact or similar: %w", domain.ErrInvalid)
	}
	switch req.Type {
	case "", TypeAll, TypePhotos, TypeDocuments:
	default:
		return Page{}, fmt.Errorf("type must be photos, documents or all: %w", domain.ErrInvalid)
	}
	limit := req.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	var cur *listCursor
	if req.Cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(req.Cursor)
		var c listCursor
		if err == nil {
			err = json.Unmarshal(b, &c)
		}
		if err != nil || c.ID == "" {
			return Page{}, fmt.Errorf("invalid cursor: %w", domain.ErrInvalid)
		}
		cur = &c
	}
	snap := s.snapshot()
	all := snap.exact
	if req.Kind == domain.DupSimilar {
		all = snap.similar
	}
	var page Page
	var picked []*Group
	for _, g := range all {
		if !s.matches(g, req) {
			continue
		}
		page.Total++
		if cur != nil && (g.Reclaimable > cur.R || g.Reclaimable == cur.R && g.ID <= cur.ID) {
			continue
		}
		if len(picked) < limit {
			picked = append(picked, g)
		}
	}
	if len(picked) == limit && page.Total > 0 {
		// There may be more: say so when a group follows the last one.
		last := picked[len(picked)-1]
		more := false
		for _, g := range all {
			if s.matches(g, req) && (g.Reclaimable < last.Reclaimable || g.Reclaimable == last.Reclaimable && g.ID > last.ID) {
				more = true
				break
			}
		}
		if more {
			b, _ := json.Marshal(listCursor{R: last.Reclaimable, ID: last.ID})
			page.NextCursor = base64.RawURLEncoding.EncodeToString(b)
		}
	}
	rts := newOpener(s)
	for _, g := range picked {
		v, ok, err := s.view(ctx, rts, g)
		if err != nil {
			return Page{}, err
		}
		if ok {
			page.Items = append(page.Items, v)
		}
	}
	return page, nil
}

// opener caches the opened spaces of one request.
type opener struct {
	s      *Service
	spaces map[string]*spaceRT
}

func newOpener(s *Service) *opener { return &opener{s: s, spaces: map[string]*spaceRT{}} }

func (o *opener) get(ctx context.Context, id string) (*spaceRT, error) {
	if rt, ok := o.spaces[id]; ok {
		if rt == nil {
			return nil, fmt.Errorf("space %q: %w", id, domain.ErrNotFound)
		}
		return rt, nil
	}
	sp, err := o.s.cfg.Spaces.GetSpace(ctx, id)
	if err == nil && sp.Status != domain.SpaceActive {
		err = fmt.Errorf("space %q is %s: %w", id, sp.Status, domain.ErrNotFound)
	}
	var rt *spaceRT
	if err == nil {
		var ns domain.NodeStore
		if ns, err = o.s.cfg.Nodes.For(ctx, sp); err == nil {
			rt = &spaceRT{sp: sp, ns: ns}
			if drv, derr := o.s.cfg.Drivers(sp); derr == nil {
				rt.drv = drv
			}
		}
	}
	o.spaces[id] = rt
	if rt == nil {
		return nil, err
	}
	return rt, nil
}

func exifScore(m *domain.MediaInfo) int {
	if m == nil {
		return 0
	}
	n := 0
	if m.TakenSource == domain.TakenExif {
		n++
	}
	if m.CameraMake != "" || m.CameraModel != "" {
		n++
	}
	if m.GPSLat != nil {
		n++
	}
	if m.Orientation > 0 {
		n++
	}
	return n
}

// view reads the members of a group from their spaces and picks the suggested original. ok is false when fewer
// than two members are left.
func (s *Service) view(ctx context.Context, o *opener, g *Group) (GroupView, bool, error) {
	v := GroupView{Group: g}
	favs := map[string]map[string]bool{}
	for _, m := range g.Members {
		rt, err := o.get(ctx, m.Space)
		if err != nil {
			continue
		}
		n, p, err := rt.ns.NodeByUUID(ctx, m.UUID)
		if err != nil {
			continue
		}
		mv := MemberView{Member: m, SpaceName: rt.sp.Name, Path: p, Name: n.Name, Mtime: n.Mtime}
		if info, err := rt.ns.GetMedia(ctx, m.UUID); err == nil {
			mv.Media = &info
		}
		if favs[m.Space] == nil {
			var uu []string
			for _, o := range g.Members {
				if o.Space == m.Space {
					uu = append(uu, o.UUID)
				}
			}
			if favs[m.Space], err = rt.ns.FavoritesOf(ctx, uu); err != nil {
				return v, false, err
			}
		}
		mv.Favorite = favs[m.Space][m.UUID]
		if s.cfg.Albums != nil {
			if as, err := s.cfg.Albums.AlbumsOf(ctx, m.Ref()); err == nil {
				mv.Albums = len(as)
			}
		}
		v.Members = append(v.Members, mv)
	}
	if len(v.Members) < 2 {
		return v, false, nil
	}
	sigs := make([]Signals, len(v.Members))
	for i, m := range v.Members {
		sg := Signals{Path: path.Join(m.SpaceName, m.Path), ExifScore: exifScore(m.Media), Time: m.Mtime, Favorite: m.Favorite, Albums: m.Albums}
		if m.Media != nil {
			sg.Width, sg.Height = m.Media.DisplaySize()
			if m.Media.TakenAt != nil && m.Media.TakenSource == domain.TakenExif {
				sg.Time = *m.Media.TakenAt
			}
		}
		sigs[i] = sg
	}
	idx, reason := Suggest(sigs)
	v.SuggestedIndex = idx
	v.Members[idx].Suggested, v.Members[idx].Reason = true, reason
	if g.Kind == domain.DupSimilar {
		maxDist := 0
		for i := range g.Members {
			for j := i + 1; j < len(g.Members); j++ {
				maxDist = max(maxDist, bits.OnesCount64(g.Members[i].PHash^g.Members[j].PHash))
			}
		}
		v.Similarity = domain.SimilarityPercent(maxDist)
	}
	return v, true, nil
}

// Hidden is a file hidden from the e-drive views.
type Hidden struct {
	SpaceID, SpaceName string
	domain.MaskedNode
}

// ListHidden returns the hidden files of every active space, most recently hidden first.
func (s *Service) ListHidden(ctx context.Context, limit int) ([]Hidden, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, err
	}
	var out []Hidden
	for _, sp := range spaces {
		if sp.Status != domain.SpaceActive {
			continue
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			return nil, err
		}
		items, err := ns.ListMasked(ctx, limit)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			out = append(out, Hidden{SpaceID: sp.ID, SpaceName: sp.Name, MaskedNode: it})
		}
	}
	sortHidden(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func sortHidden(h []Hidden) {
	sort.SliceStable(h, func(i, j int) bool { return h[i].MaskedAt.After(h[j].MaskedAt) })
}
