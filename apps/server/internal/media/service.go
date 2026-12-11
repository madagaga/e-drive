package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/evanoberholster/imagemeta"

	"e-drive/internal/domain"
	"e-drive/internal/storage"
)

// Defaults of Config.
const (
	defaultRecentWindow = time.Hour
	defaultQueueCap     = 512
	feedBatch           = 256
	feedEvery           = 30 * time.Second
)

// Config groups the service dependencies.
type Config struct {
	Spaces   domain.SpaceStore
	Nodes    domain.NodeStores
	Drivers  storage.Factory
	StateDir string // the cache lives in <state>/cache/thumbs, temporary files in <state>/tmp/media
	Log      *slog.Logger
	// Thumbnailer produces the thumbnails; nil means "detect vipsthumbnail and ffmpeg when Run starts".
	Thumbnailer Thumbnailer
	// Workers is the number of image workers (default max(1, GOMAXPROCS/2), which follows a container's CPU
	// limit, unlike NumCPU); videos have one more, alone.
	Workers int
	// Drained, when set, is called with every space whose media were processed once the queue is empty again:
	// the duplicates service uses it to group pictures by perceptual hash after a backfill.
	Drained func(spaceID string)
	// RecentWindow is how long a new file keeps the "recently added" priority (default one hour).
	RecentWindow time.Duration
	// QueueCap bounds the backfill held in memory (default 512).
	QueueCap int
	Now      func() time.Time
}

// Service extracts the metadata and generates the thumbnails of the media of
// every space. The work items are the media rows with thumb_status = pending:
// a feeder moves them into an in-memory priority queue (on-demand requests, then
// recently added files, then the backfill of the rest) consumed by a small
// pool of workers. It is safe for concurrent use.
type Service struct {
	cfg   Config
	cache *Cache
	q     *queue

	gcMu  sync.Mutex // one cache cleanup at a time
	mu    sync.Mutex
	tn    Thumbnailer
	dirty map[string]struct{} // spaces with new work to feed
	all   bool                // feed every space (the queue ran dry)
	// failed remembers the derivatives that could not be generated (cache file path -> reason), so that a
	// client that keeps asking does not make the server retry forever.
	failed map[string]string
	// lastErr is the most recent derivation failure (for the status page).
	lastErr string
	// touched lists the spaces with media processed since the queue was last empty (for Drained).
	touched map[string]struct{}
	wake    chan struct{}
}

// New builds the service; call Run to start it.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Workers <= 0 {
		cfg.Workers = max(1, runtime.GOMAXPROCS(0)/2)
	}
	if cfg.RecentWindow <= 0 {
		cfg.RecentWindow = defaultRecentWindow
	}
	if cfg.QueueCap <= 0 {
		cfg.QueueCap = defaultQueueCap
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Service{cfg: cfg, cache: NewCache(cfg.StateDir), tn: cfg.Thumbnailer, dirty: map[string]struct{}{}, failed: map[string]string{}, touched: map[string]struct{}{}, wake: make(chan struct{}, 1)}
	s.q = newQueue(cfg.QueueCap, func() {
		s.mu.Lock()
		s.all = true
		s.mu.Unlock()
		s.signal()
	})
	return s
}

func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Kick tells the service that a space has new or changed media rows.
func (s *Service) Kick(spaceID string) {
	s.mu.Lock()
	s.dirty[spaceID] = struct{}{}
	s.mu.Unlock()
	s.signal()
}

func (s *Service) thumbnailer() Thumbnailer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tn
}

// Run starts the workers and the feeder and blocks until ctx is canceled, then
// waits for the workers (the tools they started are killed with the context).
func (s *Service) Run(ctx context.Context) {
	s.mu.Lock()
	if s.tn == nil {
		s.mu.Unlock()
		tn := DetectTools(ctx, s.cfg.Log)
		s.mu.Lock()
		s.tn = tn
	}
	s.mu.Unlock()
	s.cache.Sweep()

	stop := context.AfterFunc(ctx, s.q.close)
	defer stop()
	var wg sync.WaitGroup
	for i := 0; i < s.cfg.Workers; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.work(ctx, domain.MediaImage) }()
	}
	wg.Add(1)
	go func() { defer wg.Done(); s.work(ctx, domain.MediaVideo) }() // a single slot for video posters
	s.cfg.Log.Info("media workers started", "image_workers", s.cfg.Workers, "video_workers", 1)

	s.catchUp(ctx)
	t := time.NewTicker(feedEvery)
	defer t.Stop()
	s.feed(ctx, nil)
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-s.wake:
			s.mu.Lock()
			only := s.dirty
			if s.all {
				only = nil // the queue ran dry: look at every space
			}
			s.all = false
			s.dirty = map[string]struct{}{}
			s.mu.Unlock()
			s.feed(ctx, only)
		case <-t.C:
			s.feed(ctx, nil)
		}
		s.notifyDrained()
	}
	wg.Wait()
}

// notifyDrained calls Drained for the spaces processed since the queue was last empty, once it is empty again
// (checked after a feed, so a backfill refilled in batches only counts as drained at its real end).
func (s *Service) notifyDrained() {
	if s.cfg.Drained == nil || !s.q.idle() {
		return
	}
	s.mu.Lock()
	ids := s.touched
	s.touched = map[string]struct{}{}
	s.mu.Unlock()
	for id := range ids {
		s.cfg.Drained(id)
	}
}

// catchUp runs once at start: it indexes the media of every active space that
// the sync has not seen yet (a space scanned before this version), and retries
// the files that were unsupported for want of a tool that is now installed.
func (s *Service) catchUp(ctx context.Context) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		s.cfg.Log.Warn("media catch-up: list spaces", "err", err)
		return
	}
	for _, sp := range spaces {
		if ctx.Err() != nil {
			return
		}
		if sp.Status != domain.SpaceActive || sp.LastScanAt == nil {
			continue // a space that was never scanned has nothing indexed yet
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			s.cfg.Log.Warn("media catch-up: open space", "space_id", sp.ID, "err", err)
			continue
		}
		if n, err := ns.SyncMedia(ctx, domain.MediaOriginBackfill, s.cfg.Now()); err != nil {
			s.cfg.Log.Warn("media catch-up: sync", "space_id", sp.ID, "err", err)
		} else if n > 0 {
			s.cfg.Log.Info("media indexed", "space_id", sp.ID, "files", n)
		}
		for _, kind := range []string{domain.MediaImage, domain.MediaVideo} {
			if s.thumbnailer().Supports(kind) {
				if n, err := ns.RetryUnsupportedMedia(ctx, kind); err == nil && n > 0 {
					s.cfg.Log.Info("retrying thumbnails after tool detection", "space_id", sp.ID, "kind", kind, "files", n)
				}
			}
		}
	}
}

// feed moves the pending rows of the given spaces (all when only is nil) into the queue.
func (s *Service) feed(ctx context.Context, only map[string]struct{}) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.cfg.Log.Warn("media feed: list spaces", "err", err)
		}
		return
	}
	for _, sp := range spaces {
		if ctx.Err() != nil {
			return
		}
		if _, ok := only[sp.ID]; only != nil && !ok || sp.Status != domain.SpaceActive {
			continue
		}
		ns, err := s.cfg.Nodes.For(ctx, sp)
		if err != nil {
			s.cfg.Log.Warn("media feed: open space", "space_id", sp.ID, "err", err)
			continue
		}
		rows, err := ns.ListPendingMedia(ctx, feedBatch)
		if err != nil {
			if ctx.Err() == nil {
				s.cfg.Log.Warn("media feed: list pending", "space_id", sp.ID, "err", err)
			}
			continue
		}
		now := s.cfg.Now()
		for _, m := range rows {
			prio := PrioBackfill
			if m.Origin != domain.MediaOriginBackfill && now.Sub(m.AddedAt) < s.cfg.RecentWindow {
				prio = PrioRecent
			}
			s.q.push(ref{SpaceID: sp.ID, NodeUUID: m.NodeUUID}, m.Kind, prio)
		}
	}
}

func (s *Service) work(ctx context.Context, kind string) {
	for {
		it, ok := s.q.pop(kind)
		if !ok {
			return
		}
		s.safeProcess(ctx, it)
		if it.Tag == "" {
			s.mu.Lock()
			s.touched[it.SpaceID] = struct{}{}
			s.mu.Unlock()
		}
		s.q.done(it.ref)
	}
}

func (s *Service) safeProcess(ctx context.Context, it *item) {
	defer func() {
		if p := recover(); p != nil {
			s.cfg.Log.Error("media worker panic", "space_id", it.SpaceID, "node", it.NodeUUID, "panic", p)
		}
	}()
	if it.Tag != "" {
		s.derive(ctx, it)
		return
	}
	s.process(ctx, it)
}

// derive generates one derivative (large, or rotated) of a file whose row is already processed.
func (s *Service) derive(ctx context.Context, it *item) {
	log := s.cfg.Log.With("space_id", it.SpaceID, "node", it.NodeUUID, "variant", it.Tag)
	v, ok := parseTag(it.Tag)
	if !ok {
		return
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, it.SpaceID)
	if err != nil || sp.Status != domain.SpaceActive {
		return
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		log.Warn("media: open space", "err", err)
		return
	}
	m, err := ns.GetMedia(ctx, it.NodeUUID)
	if err != nil || m.ThumbStatus != domain.ThumbDone || m.ContentKey == "" || s.cache.HasFor(m.ContentKey, v) {
		return
	}
	_, p, err := ns.NodeByUUID(ctx, it.NodeUUID)
	if err != nil {
		return
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		log.Warn("media: open storage", "err", err)
		return
	}
	f, _, err := drv.Open(ctx, p)
	if err != nil {
		if ctx.Err() == nil {
			s.setFailure(s.cache.PathFor(m.ContentKey, v), "open: "+firstLine(err.Error()))
		}
		return
	}
	defer f.Close()
	status, msg, _ := s.generate(ctx, drv, f, p, m.Kind, m, m.ContentKey, v, log)
	if ctx.Err() != nil {
		return
	}
	if status != domain.ThumbDone {
		s.setFailure(s.cache.PathFor(m.ContentKey, v), msg)
	}
}

// parseTag is the inverse of Variant.tag.
func parseTag(tag string) (Variant, bool) {
	if len(tag) == 0 || (tag[0] != 'g' && tag[0] != 'l') {
		return Variant{}, false
	}
	v := Variant{Large: tag[0] == 'l'}
	if len(tag) > 1 {
		n, err := strconv.Atoi(tag[1:])
		if err != nil || !domain.ValidRotation(n) {
			return Variant{}, false
		}
		v.Rotation = n
	}
	return v, true
}

// Thumbnail answers a request for the grid thumbnail of a file. A thumbnail that
// is not ready is queued with the highest priority and ThumbQueued is returned.
func (s *Service) Thumbnail(ctx context.Context, spaceID, nodeUUID string) (domain.Thumb, error) {
	return s.derivative(ctx, spaceID, nodeUUID, false)
}

// Large answers a request for the large (lightbox) derivative of an image: a WebP of LargeSize on the long
// side, generated at the first request and cached. A browser-native picture that is small enough, and not
// rotated, is its own derivative (ThumbOriginal); so is any native picture whose derivative cannot be made.
func (s *Service) Large(ctx context.Context, spaceID, nodeUUID string) (domain.Thumb, error) {
	return s.derivative(ctx, spaceID, nodeUUID, true)
}

// nativeMimes are the image formats every browser renders.
var nativeMimes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true, "image/avif": true}

// nativeLarge reports whether the original can stand for the large derivative.
func nativeLarge(m domain.MediaInfo) bool {
	w, h := m.DisplaySize()
	return m.Rotation == 0 && nativeMimes[m.Mime] && w > 0 && h > 0 && max(w, h) <= LargeSize
}

// mediaRow returns the media row of a node, indexing the file first when a running scan has not done it yet.
func (s *Service) mediaRow(ctx context.Context, ns domain.NodeStore, node domain.Node) (domain.MediaInfo, error) {
	m, err := ns.GetMedia(ctx, node.UUID)
	if errors.Is(err, domain.ErrNotFound) {
		if node.Kind != domain.KindFile {
			return domain.MediaInfo{}, fmt.Errorf("node %q is not a file: %w", node.UUID, domain.ErrNotFound)
		}
		if _, _, ok := domain.MediaTypeOf(node.Name); !ok {
			return domain.MediaInfo{}, fmt.Errorf("node %q is not an image or a video: %w", node.UUID, domain.ErrNotFound)
		}
		// Not indexed yet (the scan that found it is still running): index it now.
		if _, err = ns.SyncMedia(ctx, domain.MediaOriginScan, s.cfg.Now()); err == nil {
			m, err = ns.GetMedia(ctx, node.UUID)
		}
	}
	return m, err
}

func (s *Service) derivative(ctx context.Context, spaceID, nodeUUID string, large bool) (domain.Thumb, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return domain.Thumb{}, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return domain.Thumb{}, err
	}
	node, p, err := ns.NodeByUUID(ctx, nodeUUID)
	if err != nil {
		return domain.Thumb{}, err
	}
	m, err := s.mediaRow(ctx, ns, node)
	if err != nil {
		return domain.Thumb{}, err
	}
	if large && m.Kind != domain.MediaImage {
		return domain.Thumb{State: domain.ThumbNone, Error: "no large version of a video"}, nil
	}
	switch m.ThumbStatus {
	case domain.ThumbDone:
		v := Variant{Large: large, Rotation: m.Rotation}
		key := m.ContentKey
		if large && nativeLarge(m) {
			return domain.Thumb{State: domain.ThumbOriginal, Key: m.ThumbKey(), FilePath: p}, nil
		}
		if s.cache.HasFor(key, v) {
			return domain.Thumb{State: domain.ThumbReady, Key: m.ThumbKey(), Path: s.cache.PathFor(key, v)}, nil
		}
		if msg, bad := s.failure(s.cache.PathFor(key, v)); bad {
			return s.failedThumb(m, large, msg), nil
		}
		if !large && m.Rotation == 0 {
			// The cache was emptied: generate again.
			if err := ns.RequeueMedia(ctx, nodeUUID); err != nil {
				return domain.Thumb{}, err
			}
			break
		}
		s.q.push(ref{SpaceID: sp.ID, NodeUUID: nodeUUID, Tag: v.tag()}, m.Kind, PrioOnDemand)
		return domain.Thumb{State: domain.ThumbQueued}, nil
	case domain.ThumbUnsupported:
		if large && m.Rotation == 0 && nativeMimes[m.Mime] {
			return domain.Thumb{State: domain.ThumbOriginal, Key: m.ContentKey, FilePath: p}, nil
		}
		return domain.Thumb{State: domain.ThumbNone, Error: m.ThumbError}, nil
	case domain.ThumbFailed:
		if large && m.Rotation == 0 && nativeMimes[m.Mime] {
			return domain.Thumb{State: domain.ThumbOriginal, Key: m.ContentKey, FilePath: p}, nil
		}
		return domain.Thumb{State: domain.ThumbFailedState, Error: m.ThumbError}, nil
	}
	s.q.push(ref{SpaceID: spaceID, NodeUUID: nodeUUID}, m.Kind, PrioOnDemand)
	return domain.Thumb{State: domain.ThumbQueued}, nil
}

// failedThumb turns a remembered derivation error into an answer.
func (s *Service) failedThumb(m domain.MediaInfo, large bool, msg string) domain.Thumb {
	if large && m.Rotation == 0 && nativeMimes[m.Mime] {
		// Cannot be made, but the browser can show the original.
		return domain.Thumb{State: domain.ThumbNone, Error: msg}
	}
	if strings.HasPrefix(msg, "format:") || strings.HasPrefix(msg, "tool:") {
		return domain.Thumb{State: domain.ThumbNone, Error: msg}
	}
	return domain.Thumb{State: domain.ThumbFailedState, Error: msg}
}

// failure returns the remembered error of a derivative that could not be generated (until restart, or until
// the file changes, which gives it another content key and so another path).
func (s *Service) failure(path string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg, ok := s.failed[path]
	return msg, ok
}

func (s *Service) setFailure(path, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.failed) >= 1000 {
		s.failed = map[string]string{}
	}
	s.failed[path] = msg
	s.lastErr = msg
}

// Info returns the details of a media file for the lightbox.
func (s *Service) Info(ctx context.Context, spaceID, nodeUUID string) (domain.MediaDetail, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return domain.MediaDetail{}, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return domain.MediaDetail{}, err
	}
	node, p, err := ns.NodeByUUID(ctx, nodeUUID)
	if err != nil {
		return domain.MediaDetail{}, err
	}
	m, err := s.mediaRow(ctx, ns, node)
	if err != nil {
		return domain.MediaDetail{}, err
	}
	d := domain.MediaDetail{SpaceID: sp.ID, SpaceName: sp.Name, Node: node, Path: p, Info: m}
	if node.ParentID != nil {
		favs, err := ns.FavoritesIn(ctx, *node.ParentID)
		if err != nil {
			return domain.MediaDetail{}, err
		}
		d.Favorite = favs[nodeUUID]
	}
	return d, nil
}

// rotationWait bounds how long SetRotation waits for the new grid thumbnail.
const rotationWait = 8 * time.Second

// SetRotation stores the rotation of a picture (0, 90, 180 or 270 degrees clockwise) and returns the row. The
// original is never written. The grid thumbnail of the new rotation is generated right away (and waited for, up
// to a few seconds) so that the listings that carry the new thumb key find it ready.
func (s *Service) SetRotation(ctx context.Context, spaceID, nodeUUID string, degrees int) (domain.MediaInfo, error) {
	if !domain.ValidRotation(degrees) {
		return domain.MediaInfo{}, fmt.Errorf("rotation must be 0, 90, 180 or 270 degrees: %w", domain.ErrInvalid)
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, spaceID)
	if err != nil {
		return domain.MediaInfo{}, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return domain.MediaInfo{}, err
	}
	node, _, err := ns.NodeByUUID(ctx, nodeUUID)
	if err != nil {
		return domain.MediaInfo{}, err
	}
	m, err := s.mediaRow(ctx, ns, node)
	if err != nil {
		return domain.MediaInfo{}, err
	}
	if err := ns.SetMediaRotation(ctx, nodeUUID, degrees); err != nil {
		return domain.MediaInfo{}, err
	}
	m.Rotation = degrees
	if m.ThumbStatus == domain.ThumbDone && m.ContentKey != "" {
		v := Variant{Rotation: degrees}
		if !s.cache.HasFor(m.ContentKey, v) {
			s.q.push(ref{SpaceID: sp.ID, NodeUUID: nodeUUID, Tag: v.tag()}, m.Kind, PrioOnDemand)
			deadline := time.Now().Add(rotationWait)
			tick := time.NewTicker(25 * time.Millisecond)
			defer tick.Stop()
			for time.Now().Before(deadline) && !s.cache.HasFor(m.ContentKey, v) {
				if _, bad := s.failure(s.cache.PathFor(m.ContentKey, v)); bad {
					break
				}
				select {
				case <-ctx.Done():
					return m, nil
				case <-tick.C:
				}
			}
		}
	}
	return m, nil
}

// readerAt gives random access to an open file that is only seekable.
type readerAt struct {
	mu sync.Mutex
	f  io.ReadSeeker
}

func (r *readerAt) ReadAt(p []byte, off int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.f.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}
	return io.ReadFull(r.f, p)
}

// process extracts the metadata of one file and generates its thumbnail.
func (s *Service) process(ctx context.Context, it *item) {
	log := s.cfg.Log.With("space_id", it.SpaceID, "node", it.NodeUUID)
	sp, err := s.cfg.Spaces.GetSpace(ctx, it.SpaceID)
	if err != nil || sp.Status != domain.SpaceActive {
		return
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		log.Warn("media: open space", "err", err)
		return
	}
	m, err := ns.GetMedia(ctx, it.NodeUUID)
	if err != nil || m.ThumbStatus != domain.ThumbPending {
		return
	}
	_, p, err := ns.NodeByUUID(ctx, it.NodeUUID)
	if err != nil {
		return // gone: the next sync drops the row
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		log.Warn("media: open storage", "err", err)
		return
	}
	out := m // what is written back: the row as it was, plus the results
	f, obj, err := drv.Open(ctx, p)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		out.ThumbStatus, out.ThumbError = domain.ThumbFailed, "open: "+firstLine(err.Error())
		s.store(ctx, ns, out, log)
		return
	}
	defer f.Close()
	ra := &readerAt{f: f}
	key, err := Key(ra, obj.Size, obj.ModTime)
	if err != nil {
		out.ThumbStatus, out.ThumbError = domain.ThumbFailed, "read: "+firstLine(err.Error())
		s.store(ctx, ns, out, log)
		return
	}
	out.ContentKey = key

	// Metadata. A file without any is normal; it falls back to the file time.
	var md Metadata
	var merr error
	if m.Kind == domain.MediaVideo {
		md, merr = ExtractVideo(ra, obj.Size)
	} else {
		if _, err := f.Seek(0, io.SeekStart); err == nil {
			md, merr = ExtractImage(f)
		}
	}
	if merr != nil {
		log.Debug("media: no metadata", "err", merr)
	}
	out.MetaDone = true
	out.Width, out.Height, out.Orientation = md.Width, md.Height, md.Orientation
	out.CameraMake, out.CameraModel, out.GPSLat, out.GPSLon, out.DurationMs = md.CameraMake, md.CameraModel, md.GPSLat, md.GPSLon, md.DurationMs
	out.Codec = md.Codec
	switch {
	case !md.TakenAt.IsZero():
		t := md.TakenAt.UTC()
		out.TakenAt, out.TakenSource = &t, domain.TakenExif
	case obj.ModTime.Year() >= 1980:
		t := obj.ModTime.UTC()
		out.TakenAt, out.TakenSource = &t, domain.TakenFile
	default:
		t := m.AddedAt
		out.TakenAt, out.TakenSource = &t, domain.TakenUpload
	}

	// Thumbnail.
	grid := Variant{Rotation: m.Rotation}
	switch {
	case s.cache.HasFor(key, grid):
		// Already made (the row is processed again): a raw file's thumbnail is always from a preview.
		out.ThumbStatus = domain.ThumbDone
		out.ThumbPreview = m.ThumbPreview || rawExts[strings.ToLower(path.Ext(p))]
	default:
		out.ThumbStatus, out.ThumbError, out.ThumbPreview = s.generate(ctx, drv, f, p, m.Kind, out, key, grid, log)
		if ctx.Err() != nil {
			return // shutting down: leave the row pending
		}
	}
	if out.ThumbStatus == domain.ThumbDone && m.Kind == domain.MediaImage {
		if h, err := PHashFile(s.cache.PathFor(key, grid)); err == nil {
			out.PHash = &h
		} else {
			log.Debug("media: no perceptual hash", "err", err)
		}
	}
	s.store(ctx, ns, out, log)
	if err := ns.PairLive(ctx, it.NodeUUID); err != nil && ctx.Err() == nil {
		log.Warn("media: live photo pairing", "err", err)
	}
}

func (s *Service) store(ctx context.Context, ns domain.NodeStore, m domain.MediaInfo, log *slog.Logger) {
	if _, err := ns.UpdateMedia(ctx, m); err != nil && ctx.Err() == nil {
		log.Warn("media: store result", "err", err)
	}
}

var rawExts = map[string]bool{".cr2": true, ".cr3": true, ".dng": true, ".nef": true, ".arw": true, ".rw2": true, ".orf": true, ".pef": true}

// thumbSource is a file handed to the thumbnailer.
type thumbSource struct {
	path    string
	preview bool // an embedded preview, not the original
}

// generate produces the derivative v of key and returns the resulting status and error text, and whether the
// derivative was made from a preview embedded in the file.
//
// Raw files always start from their embedded JPEG preview (the smallest that is large enough for the size asked
// for). HEIC/HEIF files use an embedded JPEG preview for the grid thumbnail when one is large enough, and are
// otherwise decoded by libvips (libheif), which is also what the large derivative uses; a small preview is the
// last resort when libvips cannot decode them. Everything else is handed to libvips as is.
func (s *Service) generate(ctx context.Context, drv storage.Driver, f storage.File, p, kind string, m domain.MediaInfo, key string, v Variant, log *slog.Logger) (status, errText string, fromPreview bool) {
	tn := s.thumbnailer()
	if tn == nil || !tn.Supports(kind) {
		return domain.ThumbUnsupported, "tool: " + kind + " thumbnail tools are not installed", false
	}
	ext := strings.ToLower(path.Ext(p))
	var cleanup []string
	defer func() {
		for _, c := range cleanup {
			_ = os.Remove(c)
		}
	}()
	tmpFile := func(suffix string) (*os.File, error) {
		dir := filepath.Join(s.cfg.StateDir, "tmp", "media")
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
		tf, err := os.CreateTemp(dir, "src-*"+suffix)
		if err == nil {
			cleanup = append(cleanup, tf.Name())
		}
		return tf, err
	}
	writeTmp := func(data []byte, suffix string) (string, error) {
		tf, err := tmpFile(suffix)
		if err != nil {
			return "", err
		}
		_, werr := tf.Write(data)
		if cerr := tf.Close(); werr == nil {
			werr = cerr
		}
		return tf.Name(), werr
	}
	// preview returns the embedded preview of the file as a temporary JPEG; want is the long side that is
	// worth having, strict means "nothing if no preview is that large".
	preview := func(want int, strict bool) (string, error) {
		size, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			return "", err
		}
		ra := &readerAt{f: f}
		ps, err := FindPreviews(ra, size)
		if err != nil {
			if ext == ".cr3" { // not a TIFF file: the library knows its own container
				if _, serr := f.Seek(0, io.SeekStart); serr == nil {
					if jpg, perr := imagemeta.PreviewCR3(f); perr == nil && len(jpg) > 0 {
						return writeTmp(WithOrientation(jpg, m.Orientation), ".jpg")
					}
				}
			}
			return "", err
		}
		pv, _ := PickPreview(ps, want)
		if strict && pv.LongSide() < want {
			return "", ErrNoPreview
		}
		jpg, err := ReadPreview(ra, pv)
		if err != nil {
			return "", err
		}
		return writeTmp(WithOrientation(jpg, m.Orientation), ".jpg")
	}
	want := ThumbHeight
	if v.Large {
		want = LargeSize
	}

	var sources []thumbSource
	original := func() error {
		if lp, ok := drv.(storage.LocalPather); ok {
			full, err := lp.LocalPath(p)
			if err != nil {
				return err
			}
			sources = append(sources, thumbSource{path: full})
			return nil
		}
		// A driver without local files: hand the tool a temporary copy.
		tf, err := tmpFile(ext)
		if err != nil {
			return err
		}
		_, cerr := f.Seek(0, io.SeekStart)
		if cerr == nil {
			_, cerr = io.Copy(tf, f)
		}
		if err := tf.Close(); cerr == nil {
			cerr = err
		}
		if cerr != nil {
			return cerr
		}
		sources = append(sources, thumbSource{path: tf.Name()})
		return nil
	}
	switch {
	case kind != domain.MediaImage:
		if err := original(); err != nil {
			return domain.ThumbFailed, "read: " + firstLine(err.Error()), false
		}
	case rawExts[ext]:
		src, err := preview(want, false)
		if err != nil {
			if errors.Is(err, ErrNoPreview) {
				return domain.ThumbUnsupported, "format: no embedded preview in this raw file", false
			}
			return domain.ThumbFailed, "preview: " + firstLine(err.Error()), false
		}
		sources = append(sources, thumbSource{path: src, preview: true})
	case ext == ".heic" || ext == ".heif":
		var pre string
		if !v.Large {
			pre, _ = preview(want, true)
		}
		if pre != "" {
			sources = append(sources, thumbSource{path: pre, preview: true})
		}
		if err := original(); err != nil {
			return domain.ThumbFailed, "read: " + firstLine(err.Error()), false
		}
		if pre == "" {
			if last, err := preview(0, false); err == nil { // whatever is embedded, if libvips cannot decode the file
				sources = append(sources, thumbSource{path: last, preview: true})
			}
		}
	default:
		if err := original(); err != nil {
			return domain.ThumbFailed, "read: " + firstLine(err.Error()), false
		}
	}

	dst, err := s.cache.tempPathFor(key, v)
	if err != nil {
		return domain.ThumbFailed, firstLine(err.Error()), false
	}
	defer os.Remove(dst) // no-op after the rename
	m.Rotation = v.Rotation
	w, h := m.DisplaySize()
	for i, src := range sources {
		err = tn.Thumbnail(ctx, ThumbRequest{
			Kind: kind, Mime: m.Mime, Src: src.path, Dst: dst, Width: w, Height: h, DurationMs: m.DurationMs,
			Large: v.Large, Rotation: v.Rotation,
		})
		if err == nil {
			if rerr := os.Rename(dst, s.cache.PathFor(key, v)); rerr != nil {
				return domain.ThumbFailed, "cache: " + firstLine(rerr.Error()), false
			}
			return domain.ThumbDone, "", src.preview
		}
		if ctx.Err() != nil || errors.Is(err, ErrNoTool) || i == len(sources)-1 {
			break
		}
		log.Debug("media: thumbnail source failed, trying the next", "err", err)
	}
	switch {
	case ctx.Err() != nil:
		return domain.ThumbPending, "", false
	case errors.Is(err, ErrNoTool):
		return domain.ThumbUnsupported, firstLine(err.Error()), false
	case kind == domain.MediaImage && (ext == ".heic" || ext == ".heif" || ext == ".avif"):
		// libvips needs libheif for these: without it the format simply is not supported here.
		log.Info("media: cannot decode HEIF/AVIF", "err", err)
		return domain.ThumbUnsupported, "format: " + firstLine(err.Error()), false
	default:
		log.Info("media: thumbnail failed", "err", err)
		return domain.ThumbFailed, firstLine(err.Error()), false
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}
