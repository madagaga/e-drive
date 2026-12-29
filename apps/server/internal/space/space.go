// Package space holds the use cases around spaces: creation (adoption of an
// existing folder), browsing the index, scanning, downloading and ingesting
// uploaded files. It depends on domain interfaces and the storage contract only.
package space

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
	"e-drive/internal/sysinfo"
)

const maxNameLen = 255

// Config groups the service dependencies.
type Config struct {
	Spaces   domain.SpaceStore
	Nodes    domain.NodeStores
	Drivers  storage.Factory
	StateDir string // <state>/spaces/<id>.db lives here
	DataDir  string // space roots must be inside it
	Log      *slog.Logger
	// Notify, when set, is told when a space goes offline or comes back online.
	Notify domain.Notifier

	// MiniScan enables the reconciliation of a folder with the disk when it is browsed.
	MiniScan bool
	// ScanInterval is the periodic scan interval given to new spaces (0 = disabled).
	ScanInterval time.Duration
	// StableAfter makes scans skip files modified more recently than this.
	StableAfter time.Duration
	// Live, when set, supplies MiniScan, ScanInterval and StableAfter at the time they are used (they can change
	// while the server runs); the three fields above are then ignored.
	Live LiveSettings
	// Now is the clock (time.Now when nil); scans and the scheduler use it.
	Now func() time.Time
	// SchedulerTick is how often the scheduler looks for due spaces (default 1 minute).
	SchedulerTick time.Duration
	// Rename moves a file or folder into the trash (os.Rename when nil); tests
	// replace it to simulate a cross-volume move (ErrCrossDevice).
	Rename func(oldpath, newpath string) error
	// MediaKick, when set, is called with a space id after its media rows changed
	// (new or modified images and videos): it wakes the thumbnail workers.
	MediaKick func(spaceID string)
	// TextKick, when set, is called with a space id after a scan or an upload changed its index
	// (whether or not media changed): it wakes the document text extraction, which looks for
	// new and changed documents itself.
	TextKick func(spaceID string)
	// DedupKick, when set, is called with a space id after a scan or an upload changed its index: it asks the
	// duplicates service to refresh its groups (debounced there).
	DedupKick func(spaceID string)
	// HashKick, when set, is called with a space id after a scan or an upload changed its index: it wakes the
	// content hash worker, which hashes the files that have no fresh hash.
	HashKick func(spaceID string)
	// Moves persists the jobs that move entries to another space (see crossmove.go); Rehome repoints the
	// references of the system database (albums, links, ...) at the nodes that changed space. Both are required
	// for moves between spaces and refused with domain.ErrInvalid when nil.
	Moves  domain.MoveJobStore
	Rehome domain.Rehomer
	// Settings stores the setting of the receiving folder (see receiving.go); without it the feature is unavailable.
	Settings domain.SettingsStore
	// Remover deletes the system database rows of a removed space (see remove.go); without it removal is unavailable.
	Remover domain.SpaceRemover
	// Disk measures a filesystem for Capacities (sysinfo.DiskUsage when nil); tests replace it.
	Disk func(path string) (sysinfo.Disk, error)
}

// LiveSettings are the scan settings that can change while the server runs.
type LiveSettings interface {
	MiniScan() bool
	ScanInterval() time.Duration
	ScanStableAfter() time.Duration
}

func (s *Service) miniScan() bool {
	if s.cfg.Live != nil {
		return s.cfg.Live.MiniScan()
	}
	return s.cfg.MiniScan
}

func (s *Service) defaultScanInterval() time.Duration {
	if s.cfg.Live != nil {
		return s.cfg.Live.ScanInterval()
	}
	return s.cfg.ScanInterval
}

func (s *Service) stableAfter() time.Duration {
	if s.cfg.Live != nil {
		return s.cfg.Live.ScanStableAfter()
	}
	return s.cfg.StableAfter
}

// Service implements the space use cases.
type Service struct {
	cfg     Config
	scanner *scan.Scanner

	mu     sync.Mutex
	states map[string]*scanState // in-memory scan state by space id

	// trashMu serializes restore, purge and empty: they touch the same trash
	// folders (taken after the per-space mutation lock, never before).
	trashMu sync.Mutex

	// moves runs the jobs that move entries to another space.
	moves moveRegistry

	// capacity remembers the disk figures and keeps one measure per space in flight.
	capacity capacityCache
}

// New builds a Service.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Rename == nil {
		cfg.Rename = os.Rename
	}
	if cfg.Disk == nil {
		cfg.Disk = sysinfo.DiskUsage
	}
	return &Service{
		cfg:     cfg,
		scanner: &scan.Scanner{Spaces: cfg.Spaces, Log: cfg.Log, Notify: cfg.Notify},
		states:  map[string]*scanState{},
	}
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func resolveDir(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// containsDir reports whether root is dir or one of its ancestors, comparing file identities
// so that links Go does not resolve (Windows junctions) are caught too.
func containsDir(root, dir string) bool {
	rfi, err := os.Stat(root)
	if err != nil {
		return false
	}
	for p := dir; ; {
		if fi, err := os.Stat(p); err == nil && os.SameFile(rfi, fi) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}

func isWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// Create registers an existing folder as a space ("adoption": nothing is
// moved or written in it). The folder must exist and be strictly inside the
// data directory. The index is empty until the first scan.
func (s *Service) Create(ctx context.Context, name, root string) (domain.Space, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsFunc(name, unicode.IsControl) {
		return domain.Space{}, fmt.Errorf("space name must be 1-100 printable characters: %w", domain.ErrInvalid)
	}
	if strings.TrimSpace(root) == "" {
		return domain.Space{}, fmt.Errorf("root is required: %w", domain.ErrInvalid)
	}
	dataDir, err := resolveDir(s.cfg.DataDir)
	if err != nil {
		return domain.Space{}, fmt.Errorf("resolve data dir: %w", err)
	}
	// A relative root is a mount name inside the data directory.
	if !filepath.IsAbs(root) {
		root = filepath.Join(s.cfg.DataDir, root)
	}
	realRoot, err := resolveDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.Space{}, fmt.Errorf("root %q does not exist: %w", root, domain.ErrNotFound)
		}
		return domain.Space{}, fmt.Errorf("resolve root: %w", err)
	}
	// The root must be inside the data directory, either as a real folder or as a link placed
	// there by the operator (symlink, Windows junction) to a folder elsewhere.
	absData, err := filepath.Abs(s.cfg.DataDir)
	if err != nil {
		return domain.Space{}, fmt.Errorf("resolve data dir: %w", err)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return domain.Space{}, fmt.Errorf("resolve root: %w", err)
	}
	insideReal := realRoot != dataDir && isWithin(dataDir, realRoot)
	insideLink := absRoot != absData && isWithin(absData, absRoot) && realRoot != dataDir && !isWithin(realRoot, dataDir)
	if !insideReal && !insideLink || containsDir(root, dataDir) {
		return domain.Space{}, fmt.Errorf("root must be a folder inside the data directory: %w", domain.ErrInvalid)
	}
	if fi, err := os.Stat(realRoot); err != nil || !fi.IsDir() {
		return domain.Space{}, fmt.Errorf("root is not a directory: %w", domain.ErrInvalid)
	}
	existing, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return domain.Space{}, fmt.Errorf("list spaces: %w", err)
	}
	for _, e := range existing {
		if isWithin(e.Root, realRoot) || isWithin(realRoot, e.Root) {
			return domain.Space{}, fmt.Errorf("root overlaps space %q: %w", e.Name, domain.ErrConflict)
		}
	}
	id, err := newID()
	if err != nil {
		return domain.Space{}, err
	}
	sp := domain.Space{
		ID: id, Name: name, Driver: domain.DriverLocal, Root: realRoot, Layout: domain.LayoutNative,
		Status: domain.SpaceActive, DBPath: filepath.Join(s.cfg.StateDir, "spaces", id+".db"),
		CreatedAt: time.Now().UTC(), ScanInterval: s.defaultScanInterval(),
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		return domain.Space{}, fmt.Errorf("open storage: %w", err)
	}
	if sp.FsID, err = drv.FSID(ctx); err != nil {
		return domain.Space{}, fmt.Errorf("read filesystem id: %w", err)
	}
	sp.MountReadOnly = storage.DetectReadOnly(ctx, drv)
	if err := s.cfg.Spaces.CreateSpace(ctx, sp); err != nil {
		return domain.Space{}, err
	}
	if _, err := s.cfg.Nodes.For(ctx, sp); err != nil { // creates and migrates the space db
		return domain.Space{}, err
	}
	s.cfg.Log.Info("space created", "space_id", sp.ID, "name", sp.Name, "root", sp.Root)
	return sp, nil
}

// withMount fills the run-time MountReadOnly flag of a space by asking its driver
// (nothing is written). It is derived each time, so a disk remounted read-only or
// read-write is picked up at once. An unreachable root counts as writable: the
// space is offline then, which is reported separately.
func (s *Service) withMount(ctx context.Context, sp domain.Space) domain.Space {
	if drv, err := s.cfg.Drivers(sp); err == nil {
		sp.MountReadOnly = storage.DetectReadOnly(ctx, drv)
	}
	return sp
}

// List returns all spaces.
func (s *Service) List(ctx context.Context) ([]domain.Space, error) {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, err
	}
	for i := range spaces {
		spaces[i] = s.withMount(ctx, spaces[i])
	}
	return spaces, nil
}

// Get returns a space by id.
func (s *Service) Get(ctx context.Context, id string) (domain.Space, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return sp, err
	}
	return s.withMount(ctx, sp), nil
}

// Resolve finds a space by id, then by name.
func (s *Service) Resolve(ctx context.Context, idOrName string) (domain.Space, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, idOrName)
	if err == nil {
		return sp, nil
	}
	if !isNotFound(err) {
		return domain.Space{}, err
	}
	return s.cfg.Spaces.GetSpaceByName(ctx, idOrName)
}

func isNotFound(err error) bool { return storage.IsNotFound(err) }

// NormalizePath converts an API path ("/a/b", "a/b", "") to the logical form
// used by drivers ("a/b", "" for the root). ".." and NUL are rejected.
func NormalizePath(p string) (string, error) {
	if strings.ContainsRune(p, 0) || strings.Contains(p, `\`) {
		return "", fmt.Errorf("invalid path %q: %w", p, domain.ErrInvalid)
	}
	for _, el := range strings.Split(p, "/") {
		if el == ".." {
			return "", fmt.Errorf("invalid path %q: %w", p, domain.ErrInvalid)
		}
	}
	c := strings.TrimPrefix(path.Clean("/"+p), "/")
	return c, nil
}

func (s *Service) open(ctx context.Context, id string) (domain.Space, storage.Driver, domain.NodeStore, error) {
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return sp, nil, nil, err
	}
	drv, err := s.cfg.Drivers(sp)
	if err != nil {
		if storage.IsNotFound(err) { // the root is gone: unmounted disk
			return sp, nil, nil, s.scanner.MarkOffline(ctx, sp, fmt.Sprintf("root of space %s is missing", id))
		}
		return sp, nil, nil, fmt.Errorf("open storage of space %s: %w", id, err)
	}
	sp.MountReadOnly = storage.DetectReadOnly(ctx, drv)
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return sp, nil, nil, err
	}
	return sp, drv, ns, nil
}

// ListNodes lists the indexed children of the folder at p, without looking at
// the disk (see Browse).
func (s *Service) ListNodes(ctx context.Context, id, p string) ([]domain.Node, error) {
	nodes, _, _, _, err := s.listNodes(ctx, id, p, false, true)
	return nodes, err
}

// listNodes also returns the store and the folder node (for the favourites of the listing), and the uuids of the
// hidden nodes it kept. Nodes flagged as hidden are left out unless includeFlagged is set; dotfiles (a name that
// starts with ".", derived from the name, never stored) are left out unless includeDot is set.
func (s *Service) listNodes(ctx context.Context, id, p string, includeFlagged, includeDot bool) ([]domain.Node, map[string]bool, domain.NodeStore, domain.Node, error) {
	logical, err := NormalizePath(p)
	if err != nil {
		return nil, nil, nil, domain.Node{}, err
	}
	if reserved(logical) {
		return nil, nil, nil, domain.Node{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
	}
	sp, err := s.cfg.Spaces.GetSpace(ctx, id)
	if err != nil {
		return nil, nil, nil, domain.Node{}, err
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		return nil, nil, nil, domain.Node{}, err
	}
	cur, err := scan.Lookup(ctx, ns, logical)
	if err != nil {
		return nil, nil, nil, domain.Node{}, err
	}
	if cur.Kind != domain.KindFolder {
		return nil, nil, nil, domain.Node{}, fmt.Errorf("%q is not a folder: %w", p, domain.ErrInvalid)
	}
	nodes, masked, err := ns.ListVisibleChildren(ctx, cur.ID, includeFlagged) // flagged nodes are hidden from the drive
	if err != nil {
		return nil, nil, nil, domain.Node{}, err
	}
	hidden := masked
	if !includeDot {
		kept := nodes[:0]
		for _, n := range nodes {
			if !domain.IsDotName(n.Name) {
				kept = append(kept, n)
			}
		}
		nodes = kept
	} else if includeFlagged {
		for _, n := range nodes {
			if domain.IsDotName(n.Name) {
				if hidden == nil {
					hidden = map[string]bool{}
				}
				hidden[n.UUID] = true
			}
		}
	}
	return nodes, hidden, ns, cur, nil
}

// SetFavorite marks the node with that uuid as a favourite of the space. Favourites
// are index metadata, so this works whatever the state of the space (read-only,
// offline). domain.ErrNotFound if the node is unknown (or tombstoned).
func (s *Service) SetFavorite(ctx context.Context, id, nodeID string) error {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return err
	}
	return ns.SetFavorite(ctx, nodeID, s.cfg.Now())
}

// UnsetFavorite removes the favourite mark (idempotent).
func (s *Service) UnsetFavorite(ctx context.Context, id, nodeID string) error {
	_, ns, err := s.trashStore(ctx, id)
	if err != nil {
		return err
	}
	return ns.UnsetFavorite(ctx, nodeID)
}

// OpenFile opens the file at p for download. The disk is the truth, so the
// index is not consulted.
func (s *Service) OpenFile(ctx context.Context, id, p string) (domain.FileContent, error) {
	logical, err := NormalizePath(p)
	if err != nil {
		return domain.FileContent{}, err
	}
	if logical == "" {
		return domain.FileContent{}, fmt.Errorf("path is required: %w", domain.ErrInvalid)
	}
	if reserved(logical) {
		return domain.FileContent{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
	}
	_, drv, _, err := s.open(ctx, id)
	if err != nil {
		return domain.FileContent{}, err
	}
	f, obj, err := drv.Open(ctx, logical)
	if err != nil {
		return domain.FileContent{}, err
	}
	return domain.FileContent{Name: obj.Name, Size: obj.Size, ModTime: obj.ModTime, Content: f}, nil
}

// ValidateFilename checks a user-supplied file name.
func ValidateFilename(name string) error {
	bad := func(why string) error {
		return fmt.Errorf("invalid file name %q: %s: %w", name, why, domain.ErrInvalid)
	}
	switch {
	case name == "" || name == "." || name == "..":
		return bad("empty or reserved")
	case len(name) > maxNameLen:
		return bad("too long")
	case !utf8.ValidString(name):
		return bad("not valid UTF-8")
	case strings.ContainsAny(name, `/\`):
		return bad("contains a path separator")
	case strings.ContainsFunc(name, unicode.IsControl):
		return bad("contains control characters")
	case name == scan.VaultDir || strings.HasPrefix(name, storage.TempPrefix):
		return bad("reserved name")
	case strings.HasSuffix(name, ".") || strings.HasSuffix(name, " "):
		return bad("ends with a dot or a space")
	case isWindowsReservedName(name):
		return bad("reserved on Windows")
	}
	return nil
}

// isWindowsReservedName reports whether name is a DOS device name (CON, NUL, COM1...), with or without an
// extension ("con.txt"). Such files cannot be used on Windows or in a share exported to it.
func isWindowsReservedName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	switch strings.ToUpper(strings.TrimRight(base, " ")) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

// openWritable opens a space and verifies that it accepts changes: not
// read-only, active (not offline or suspended).
func (s *Service) openWritable(ctx context.Context, id string) (domain.Space, storage.Driver, domain.NodeStore, error) {
	sp, drv, ns, err := s.open(ctx, id)
	if err != nil {
		return sp, nil, nil, err
	}
	switch sp.ReadOnlyReason() {
	case domain.ReadOnlyMount:
		return sp, nil, nil, fmt.Errorf("space %s: this disk is mounted read-only: %w", id, domain.ErrReadOnly)
	case domain.ReadOnlyUser:
		return sp, nil, nil, fmt.Errorf("space %s is marked read-only: %w", id, domain.ErrReadOnly)
	}
	if sp.Status == domain.SpaceOffline {
		return sp, nil, nil, fmt.Errorf("space %s is offline: %w", id, domain.ErrOffline)
	}
	if sp.Status != domain.SpaceActive {
		return sp, nil, nil, fmt.Errorf("space %s is %s: %w", id, sp.Status, domain.ErrConflict)
	}
	return sp, drv, ns, nil
}

// checkWritable verifies that a space accepts new files in the parent folder.
func (s *Service) checkWritable(ctx context.Context, id, parent string) (domain.Space, storage.Driver, domain.NodeStore, error) {
	sp, drv, ns, err := s.openWritable(ctx, id)
	if err != nil {
		return sp, nil, nil, err
	}
	obj, err := drv.Stat(ctx, parent)
	if err != nil {
		return sp, nil, nil, fmt.Errorf("parent folder %q: %w", parent, err)
	}
	if !obj.IsDir {
		return sp, nil, nil, fmt.Errorf("parent %q is not a folder: %w", parent, domain.ErrInvalid)
	}
	return sp, drv, ns, nil
}

// ValidateUpload checks, before any data is received, that a file can be
// ingested into the given space and folder. Unless allowCaseCollision is set,
// a name that differs from an existing sibling only by case or Unicode
// normalization is refused with domain.ErrCaseCollision.
func (s *Service) ValidateUpload(ctx context.Context, id, parentPath, filename string, allowCaseCollision bool) error {
	return s.ValidateUploadOnConflict(ctx, id, parentPath, filename, allowCaseCollision, OnConflictRename)
}

// ValidateUploadOnConflict is ValidateUpload for a given on_conflict mode: with
// OnConflictReplace, an existing folder of that name is a conflict (only a
// file can be replaced).
func (s *Service) ValidateUploadOnConflict(ctx context.Context, id, parentPath, filename string, allowCaseCollision bool, onConflict string) error {
	if _, err := ParseOnConflict(onConflict); err != nil {
		return err
	}
	filename = NormalizeName(filename)
	if err := ValidateFilename(filename); err != nil {
		return err
	}
	parent, err := NormalizePath(parentPath)
	if err != nil {
		return err
	}
	_, drv, _, err := s.checkWritable(ctx, id, parent)
	if err != nil {
		return err
	}
	if onConflict == OnConflictReplace {
		if obj, err := drv.Stat(ctx, path.Join(parent, filename)); err == nil && obj.IsDir {
			return fmt.Errorf("%q is a folder and cannot be replaced: %w", filename, domain.ErrConflict)
		}
	}
	if allowCaseCollision {
		return nil
	}
	return checkCaseCollision(ctx, drv, parent, filename)
}

// IngestRequest describes a completed upload to move into a space.
type IngestRequest struct {
	SpaceID    string
	ParentPath string
	Filename   string
	SrcPath    string // OS path of the completed temporary file (consumed on success)
	// AllowCaseCollision accepts a name that differs from an existing sibling only by case.
	AllowCaseCollision bool
	// OnConflict is OnConflictRename (default) or OnConflictReplace.
	OnConflict string
	// ModTime, when not zero, becomes the modification time of the stored file (an import keeps the dates of the
	// source). Only honoured by drivers whose files are plain local files, and when OnConflict is the default.
	ModTime time.Time
	// ContentHash, when it has 32 bytes, is the BLAKE3 of the file, computed while it was received: it is recorded
	// with the node so that the file is not read again to be hashed.
	ContentHash []byte
}

// IngestResult is the outcome of Ingest.
type IngestResult struct {
	Path string // final logical path (may differ from the requested name after a collision)
	Node domain.Node
}

func suffixed(name string, n int) string {
	if n == 0 {
		return name
	}
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" { // dotfile such as ".bashrc"
		base, ext = name, ""
	}
	return fmt.Sprintf("%s (%d)%s", base, n, ext)
}

// Ingest atomically places a completed upload into the space (exact name
// collisions get a " (1)", " (2)" suffix before the extension) and upserts its
// node. The name is stored in NFC; a case-insensitive collision is refused
// unless req.AllowCaseCollision is set.
func (s *Service) Ingest(ctx context.Context, req IngestRequest) (IngestResult, error) {
	req.Filename = NormalizeName(req.Filename)
	if err := ValidateFilename(req.Filename); err != nil {
		return IngestResult{}, err
	}
	parent, err := NormalizePath(req.ParentPath)
	if err != nil {
		return IngestResult{}, err
	}
	mode, err := ParseOnConflict(req.OnConflict)
	if err != nil {
		return IngestResult{}, err
	}
	if mode == OnConflictReplace {
		return s.replace(ctx, req, parent)
	}
	sp, drv, ns, err := s.checkWritable(ctx, req.SpaceID, parent)
	if err != nil {
		return IngestResult{}, err
	}
	if !req.AllowCaseCollision {
		if err := checkCaseCollision(ctx, drv, parent, req.Filename); err != nil {
			return IngestResult{}, err
		}
	}
	var obj storage.Object
	for i := 0; ; i++ {
		if i > 10000 {
			return IngestResult{}, fmt.Errorf("no free name for %q: %w", req.Filename, domain.ErrConflict)
		}
		obj, err = drv.Import(ctx, path.Join(parent, suffixed(req.Filename, i)), req.SrcPath)
		if err == nil {
			break
		}
		if !isConflict(err) {
			return IngestResult{}, fmt.Errorf("store upload: %w", err)
		}
	}
	if !req.ModTime.IsZero() {
		if lp, ok := drv.(storage.LocalPather); ok {
			if abs, err := lp.LocalPath(obj.Path); err == nil && os.Chtimes(abs, req.ModTime, req.ModTime) == nil {
				if o, err := drv.Stat(ctx, obj.Path); err == nil {
					obj = o
				}
			}
		}
	}
	return s.indexIngested(ctx, sp, drv, ns, parent, obj, req.ContentHash), nil
}

func isConflict(err error) bool {
	return errors.Is(err, domain.ErrConflict)
}

// Mkdir creates the folder name inside parentPath and indexes it. The name is
// stored in NFC; a case-insensitive collision is refused with
// domain.ErrCaseCollision unless allowCaseCollision is set.
func (s *Service) Mkdir(ctx context.Context, id, parentPath, name string, allowCaseCollision bool) (domain.Node, error) {
	name = NormalizeName(name)
	if err := ValidateFilename(name); err != nil {
		return domain.Node{}, err
	}
	parent, err := NormalizePath(parentPath)
	if err != nil {
		return domain.Node{}, err
	}
	_, drv, ns, err := s.checkWritable(ctx, id, parent)
	if err != nil {
		return domain.Node{}, err
	}
	if !allowCaseCollision {
		if err := checkCaseCollision(ctx, drv, parent, name); err != nil {
			return domain.Node{}, err
		}
	}
	p := path.Join(parent, name)
	if err := drv.Mkdir(ctx, p); err != nil {
		return domain.Node{}, fmt.Errorf("create folder: %w", err)
	}
	obj, err := drv.Stat(ctx, p)
	if err != nil {
		return domain.Node{}, err
	}
	parentNode, err := scan.EnsureDir(ctx, ns, drv, parent)
	if err != nil {
		return domain.Node{}, fmt.Errorf("index folder: %w", err)
	}
	n, _, err := ns.Upsert(ctx, domain.Node{
		ParentID: &parentNode.ID, Kind: domain.KindFolder, Name: obj.Name, Mtime: obj.ModTime, FileID: obj.FileID,
	})
	return n, err
}
