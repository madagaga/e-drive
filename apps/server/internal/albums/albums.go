// Package albums implements the virtual albums: named, ordered selections of media from any space. An album
// only holds references (space, node uuid); reading it resolves them against the space databases, and the items
// whose file is gone (or whose space is not active) are left out of the answer, not deleted, because a file that
// is missing today may come back (an unplugged disk, a move that a later scan recognizes).
package albums

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/photos"
)

// MaxNameLen bounds the length of an album name, in characters.
const MaxNameLen = 200

// maxCoverProbe is how many items are tried to find a cover for an album that has none chosen.
const maxCoverProbe = 8

// Config groups the dependencies.
type Config struct {
	Store  domain.AlbumStore
	Spaces domain.SpaceStore
	Nodes  domain.NodeStores
	// Files moves the files when an album is applied; nil disables Apply.
	Files Files
	Log   *slog.Logger
	Now   func() time.Time
}

// Service manages the virtual albums.
type Service struct {
	cfg  Config
	jobs jobs
}

// New builds the service.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Service{cfg: cfg, jobs: jobs{last: map[string]*Job{}}}
}

// Summary is an album with its cover, for the list of albums.
type Summary struct {
	domain.Album
	// Cover is the chosen cover, else the first item that can be read; nil when there is none.
	CoverItem *photos.Item
}

// View is an album with its readable items, in order.
type View struct {
	domain.Album
	Items   []photos.Item
	Skipped []photos.Skipped
}

// Named is the album a file belongs to.
type Named struct{ ID, Name string }

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("album name is empty: %w", domain.ErrInvalid)
	}
	if len([]rune(name)) > MaxNameLen {
		return "", fmt.Errorf("album name is longer than %d characters: %w", MaxNameLen, domain.ErrInvalid)
	}
	return name, nil
}

// resolver reads media files by reference, with a cache of the per-space stores.
type resolver struct {
	s      *Service
	spaces map[string]*spaceCtx
}

type spaceCtx struct {
	sp   domain.Space
	ns   domain.NodeStore
	err  error
	favs map[int64]map[string]bool
}

func (s *Service) resolver() *resolver { return &resolver{s: s, spaces: map[string]*spaceCtx{}} }

func (r *resolver) space(ctx context.Context, id string) *spaceCtx {
	if sc, ok := r.spaces[id]; ok {
		return sc
	}
	sc := &spaceCtx{favs: map[int64]map[string]bool{}}
	r.spaces[id] = sc
	sc.sp, sc.err = r.s.cfg.Spaces.GetSpace(ctx, id)
	if sc.err == nil && sc.sp.Status != domain.SpaceActive {
		sc.err = fmt.Errorf("space %q is %s", id, sc.sp.Status)
	}
	if sc.err == nil {
		sc.ns, sc.err = r.s.cfg.Nodes.For(ctx, sc.sp)
	}
	return sc
}

// item resolves a reference; ok is false when the file cannot be read (gone, not a media file, space inactive).
func (r *resolver) item(ctx context.Context, ref domain.NodeRef) (photos.Item, bool) {
	sc := r.space(ctx, ref.SpaceID)
	if sc.err != nil {
		return photos.Item{}, false
	}
	node, p, err := sc.ns.NodeByUUID(ctx, ref.NodeUUID)
	if err != nil || node.Kind != domain.KindFile {
		return photos.Item{}, false
	}
	m, err := sc.ns.GetMedia(ctx, ref.NodeUUID)
	if err != nil {
		return photos.Item{}, false
	}
	fav := false
	if node.ParentID != nil {
		favs, ok := sc.favs[*node.ParentID]
		if !ok {
			if favs, err = sc.ns.FavoritesIn(ctx, *node.ParentID); err != nil {
				favs = nil
			}
			sc.favs[*node.ParentID] = favs
		}
		fav = favs[ref.NodeUUID]
	}
	if m.TakenAt == nil { // not processed yet: the file time stands in until it is
		t := node.Mtime
		m.TakenAt = &t
	}
	return photos.Item{SpaceID: sc.sp.ID, SpaceName: sc.sp.Name, Photo: domain.Photo{Node: node, Path: p, Info: m, Favorite: fav}}, true
}

// ByName returns the album called name (case-insensitive), ok false when there is none.
func (s *Service) ByName(ctx context.Context, name string) (domain.Album, bool, error) {
	list, err := s.cfg.Store.ListAlbums(ctx)
	if err != nil {
		return domain.Album{}, false, err
	}
	for _, a := range list {
		if strings.EqualFold(a.Name, strings.TrimSpace(name)) {
			return a, true, nil
		}
	}
	return domain.Album{}, false, nil
}

// Create makes an album, optionally with first items (which must be media files).
func (s *Service) Create(ctx context.Context, name string, items []domain.NodeRef) (domain.Album, error) {
	name, err := cleanName(name)
	if err != nil {
		return domain.Album{}, err
	}
	if err := s.checkMedia(ctx, items); err != nil {
		return domain.Album{}, err
	}
	now := s.cfg.Now().UTC()
	a := domain.Album{ID: newID(), Name: name, CreatedAt: now, UpdatedAt: now}
	if err := s.cfg.Store.CreateAlbum(ctx, a); err != nil {
		return domain.Album{}, err
	}
	if len(items) > 0 {
		if _, err := s.cfg.Store.AddAlbumItems(ctx, a.ID, items, now); err != nil {
			return domain.Album{}, err
		}
	}
	return s.cfg.Store.GetAlbum(ctx, a.ID)
}

// checkMedia makes sure that every reference is a readable media file.
func (s *Service) checkMedia(ctx context.Context, refs []domain.NodeRef) error {
	r := s.resolver()
	for _, ref := range refs {
		if ref.SpaceID == "" || ref.NodeUUID == "" {
			return fmt.Errorf("an item needs a space_id and an id: %w", domain.ErrInvalid)
		}
		if _, ok := r.item(ctx, ref); !ok {
			return fmt.Errorf("item %s/%s is not a media file of an active space: %w", ref.SpaceID, ref.NodeUUID, domain.ErrNotFound)
		}
	}
	return nil
}

// List returns the albums with their covers.
func (s *Service) List(ctx context.Context) ([]Summary, error) {
	albums, err := s.cfg.Store.ListAlbums(ctx)
	if err != nil {
		return nil, err
	}
	r := s.resolver()
	out := make([]Summary, 0, len(albums))
	for _, a := range albums {
		sum := Summary{Album: a}
		if a.Cover != nil {
			if it, ok := r.item(ctx, *a.Cover); ok {
				sum.CoverItem = &it
			}
		}
		if sum.CoverItem == nil && a.Count > 0 {
			items, err := s.cfg.Store.AlbumItems(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			for i, ref := range items {
				if i >= maxCoverProbe {
					break
				}
				if it, ok := r.item(ctx, ref.NodeRef); ok {
					sum.CoverItem = &it
					break
				}
			}
		}
		out = append(out, sum)
	}
	return out, nil
}

// Get returns an album with its readable items.
func (s *Service) Get(ctx context.Context, id string) (View, error) {
	a, err := s.cfg.Store.GetAlbum(ctx, id)
	if err != nil {
		return View{}, err
	}
	refs, err := s.cfg.Store.AlbumItems(ctx, id)
	if err != nil {
		return View{}, err
	}
	r := s.resolver()
	v := View{Album: a, Items: make([]photos.Item, 0, len(refs))}
	seen := map[string]bool{}
	for _, ref := range refs {
		it, ok := r.item(ctx, ref.NodeRef)
		if !ok {
			if sc := r.space(ctx, ref.SpaceID); sc.err != nil && !seen[ref.SpaceID] {
				seen[ref.SpaceID] = true
				reason := "error"
				if sc.sp.Status != "" && sc.sp.Status != domain.SpaceActive {
					reason = sc.sp.Status
				}
				v.Skipped = append(v.Skipped, photos.Skipped{SpaceID: ref.SpaceID, SpaceName: sc.sp.Name, Reason: reason})
			}
			continue
		}
		v.Items = append(v.Items, it)
	}
	return v, nil
}

// Rename changes the name of an album.
func (s *Service) Rename(ctx context.Context, id, name string) (domain.Album, error) {
	name, err := cleanName(name)
	if err != nil {
		return domain.Album{}, err
	}
	if err := s.cfg.Store.RenameAlbum(ctx, id, name, s.cfg.Now().UTC()); err != nil {
		return domain.Album{}, err
	}
	return s.cfg.Store.GetAlbum(ctx, id)
}

// SetCover chooses the cover of an album among its items (nil returns to "the first item").
func (s *Service) SetCover(ctx context.Context, id string, cover *domain.NodeRef) (domain.Album, error) {
	if cover != nil {
		items, err := s.cfg.Store.AlbumItems(ctx, id)
		if err != nil {
			return domain.Album{}, err
		}
		found := false
		for _, it := range items {
			if it.NodeRef == *cover {
				found = true
				break
			}
		}
		if !found {
			return domain.Album{}, fmt.Errorf("the cover must be an item of the album: %w", domain.ErrInvalid)
		}
	}
	if err := s.cfg.Store.SetAlbumCover(ctx, id, cover, s.cfg.Now().UTC()); err != nil {
		return domain.Album{}, err
	}
	return s.cfg.Store.GetAlbum(ctx, id)
}

// Delete removes an album. Its files are not touched.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.cfg.Store.DeleteAlbum(ctx, id)
}

// Add appends media files to an album (those already in it are skipped) and returns how many were added.
func (s *Service) Add(ctx context.Context, id string, refs []domain.NodeRef) (int, error) {
	if _, err := s.cfg.Store.GetAlbum(ctx, id); err != nil {
		return 0, err
	}
	if err := s.checkMedia(ctx, refs); err != nil {
		return 0, err
	}
	return s.cfg.Store.AddAlbumItems(ctx, id, refs, s.cfg.Now().UTC())
}

// Remove takes items out of an album (the files stay where they are).
func (s *Service) Remove(ctx context.Context, id string, refs []domain.NodeRef) error {
	return s.cfg.Store.RemoveAlbumItems(ctx, id, refs, s.cfg.Now().UTC())
}

// Reorder puts the listed items first, in that order.
func (s *Service) Reorder(ctx context.Context, id string, order []domain.NodeRef) error {
	return s.cfg.Store.ReorderAlbumItems(ctx, id, order, s.cfg.Now().UTC())
}

// AlbumsOf lists the albums that contain a file.
func (s *Service) AlbumsOf(ctx context.Context, ref domain.NodeRef) ([]Named, error) {
	as, err := s.cfg.Store.AlbumsOf(ctx, ref)
	if err != nil {
		return nil, err
	}
	out := make([]Named, 0, len(as))
	for _, a := range as {
		out = append(out, Named{ID: a.ID, Name: a.Name})
	}
	return out, nil
}
