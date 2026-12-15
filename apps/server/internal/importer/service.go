// Package importer brings files from outside e-drive into a space: archives, folders and plain files of an import
// folder (where the host mounts its drives), or files downloaded from a public address. A Google Takeout (Google
// Photos with its JSON sidecars, Google Drive) is recognized by its layout and gets its own treatment; anything else
// keeps its folders. Archives are read without being extracted to disk, every file enters the spaces through their
// normal write path, and a job can be simulated, cancelled and resumed.
//
// Google Drive over OAuth (mode A) is not implemented: ArchiveSource is the extension point a connector would fill.
package importer

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/sysinfo"
)

// ErrBusy matches domain.ErrConflict: an import is already running.
var ErrBusy = fmt.Errorf("an import is already running: %w", domain.ErrConflict)

// ErrDriveUnavailable matches domain.ErrInvalid: the Google Drive connector needs an OAuth client of your own.
var ErrDriveUnavailable = fmt.Errorf("importing from Google Drive needs an OAuth client of your own and is not available yet: %w", domain.ErrInvalid)

// keepJobs is how many jobs the history keeps.
const keepJobs = 20

// Stored is a file that entered a space.
type Stored struct {
	NodeUUID string
	Path     string
}

// Existing is a file of a space that may hold the same content as an incoming one.
type Existing struct {
	NodeUUID string
	Path     string
}

// Spaces is what the importer needs from the spaces; the writes go through their normal write path.
type Spaces interface {
	// Check fails unless the space exists and, when write is set, accepts new files. It returns the name.
	Check(ctx context.Context, spaceID string, write bool) (name string, err error)
	// FreeBytes is the free space of the disk of the space, -1 when unknown.
	FreeBytes(ctx context.Context, spaceID string) (int64, error)
	// EnsureDir creates the folder chain rel (slash-separated, relative to the root of the space) when missing.
	EnsureDir(ctx context.Context, spaceID, rel string) error
	// Ingest moves the file at src into folder under a free name and gives it the modification time mod (zero: keep).
	Ingest(ctx context.Context, spaceID, folder, name, src string, mod time.Time) (Stored, error)
	// FilesOfSize lists files of a space that have exactly that size.
	FilesOfSize(ctx context.Context, spaceID string, size int64) ([]Existing, error)
	// HashFile returns the hex BLAKE3 of a file of a space.
	HashFile(ctx context.Context, spaceID, path string, size int64) (string, error)
	// SetSidecar stores the metadata of a file in the database of its space.
	SetSidecar(ctx context.Context, spaceID string, sc domain.Sidecar) error
}

// Albums creates and fills the virtual albums.
type Albums interface {
	ByName(ctx context.Context, name string) (domain.Album, bool, error)
	Create(ctx context.Context, name string, items []domain.NodeRef) (domain.Album, error)
	Add(ctx context.Context, id string, refs []domain.NodeRef) (int, error)
}

// Config groups the dependencies of Service.
type Config struct {
	Store  domain.ImportStore
	Spaces Spaces
	Albums Albums
	Audit  *audit.Log
	// Notify, when set, is told when a job finishes (done, failed or canceled).
	Notify domain.Notifier
	// StateDir holds the temporary files: <state>/tmp/import.
	StateDir string
	// ImportDir is the import folder (EDRIVE_IMPORT_DIR), "" when there is none.
	ImportDir string
	// AllowHTTP accepts http addresses for the downloads (https only by default).
	AllowHTTP bool
	// MaxDownload bounds one downloaded archive (DefaultMaxDownload when zero).
	MaxDownload int64
	// MaxUpload bounds one uploaded zip archive (DefaultMaxUpload when zero).
	MaxUpload int64
	// Limits bound the content of an archive (DefaultLimits when zero).
	Limits Limits
	// Resolver and Policy decide which addresses a download may reach (the system resolver and PublicOnly when nil);
	// tests replace them.
	Resolver Resolver
	Policy   func(netip.Addr) error
	// Free measures the free space of a folder (sysinfo.DiskUsage when nil).
	Free func(dir string) (int64, error)
	// Stall is how long a download may receive nothing before it is given up (a minute when zero).
	Stall time.Duration
	Now   func() time.Time
	Log   *slog.Logger
}

// Service runs the imports. It is safe for concurrent use.
type Service struct {
	cfg Config
	dl  *Downloader

	mu  sync.Mutex
	cur *activity

	base context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup
}

type activity struct {
	cancel   context.CancelFunc
	canceled bool
	p        Progress
	// uses is the set of uploaded archives the job reads.
	uses map[string]bool
}

// New builds a Service. It marks the jobs a stopped server left running as interrupted.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.MaxDownload <= 0 {
		cfg.MaxDownload = DefaultMaxDownload
	}
	if cfg.MaxUpload <= 0 {
		cfg.MaxUpload = DefaultMaxUpload
	}
	if cfg.Limits == (Limits{}) {
		cfg.Limits = DefaultLimits
	}
	if cfg.Resolver == nil {
		cfg.Resolver = net.DefaultResolver
	}
	if cfg.Policy == nil {
		cfg.Policy = PublicOnly
	}
	if cfg.Free == nil {
		cfg.Free = func(dir string) (int64, error) {
			d, err := sysinfo.DiskUsage(dir)
			return int64(d.Free), err
		}
	}
	if cfg.Stall <= 0 {
		cfg.Stall = time.Minute
	}
	base, stop := context.WithCancel(context.Background())
	s := &Service{cfg: cfg, base: base, stop: stop}
	s.dl = &Downloader{
		client: newClient(cfg.Resolver, cfg.Policy, cfg.AllowHTTP), dir: filepath.Join(cfg.StateDir, "tmp", "import", "downloads"),
		maxBytes: cfg.MaxDownload, allowHTTP: cfg.AllowHTTP, free: cfg.Free, stall: cfg.Stall,
	}
	s.sweepExtracted()
	s.pruneUploads()
	if n, err := cfg.Store.InterruptImportJobs(context.Background()); err != nil {
		cfg.Log.Warn("cannot mark the interrupted imports", "err", err)
	} else if n > 0 {
		cfg.Log.Warn("imports were interrupted by a restart: resume them from Settings", "count", n)
	}
	return s
}

// Close cancels the running job (it stays resumable) and waits for it.
func (s *Service) Close() {
	s.stop()
	s.wg.Wait()
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---- Public API -------------------------------------------------------------------------------

// Settings describes what the import is configured to do, for the Import tab.
type Settings struct {
	ImportDir string
	// Writable is true when e-drive can write in the import folder, which archives need to be deleted after an import.
	Writable    bool
	AllowHTTP   bool
	MaxDownload int64
	// MaxUpload is the largest zip archive that may be uploaded.
	MaxUpload int64
	// DriveAvailable is false: the Google Drive connector is not implemented.
	DriveAvailable bool
}

// Settings returns the configuration of the importer.
func (s *Service) Settings() Settings {
	return Settings{
		ImportDir: s.cfg.ImportDir, Writable: s.cfg.ImportDir != "" && dirWritable(s.cfg.ImportDir),
		AllowHTTP: s.cfg.AllowHTTP, MaxDownload: s.cfg.MaxDownload, MaxUpload: s.cfg.MaxUpload,
	}
}

// Running returns the progress of the running job, nil when idle.
func (s *Service) Running() *Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return nil
	}
	p := s.cur.p
	return &p
}

// Cancel stops the running job; it reports whether there was one. The job keeps what it did and can be resumed.
func (s *Service) Cancel() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return false
	}
	s.cur.canceled = true
	s.cur.cancel()
	return true
}

// List lists the archives, folders and files of a folder of the import folder.
func (s *Service) List(root, rel string) (Listing, error) {
	dir, err := s.rootDir(root)
	if err != nil {
		return Listing{}, err
	}
	return listFolder(dir, root, rel)
}

func (s *Service) rootDir(root string) (string, error) {
	if root != "" && root != RootImport {
		return "", fmt.Errorf("root must be %q: %w", RootImport, domain.ErrInvalid)
	}
	if s.cfg.ImportDir == "" {
		return "", fmt.Errorf("no import folder is configured (EDRIVE_IMPORT_DIR): %w", domain.ErrNotFound)
	}
	return s.cfg.ImportDir, nil
}

// JobView is a job with its report.
type JobView struct {
	Job    domain.ImportJob
	Source SourceSpec
	Rules  Rules
	Report *Report
}

func (s *Service) view(j domain.ImportJob) JobView {
	v := JobView{Job: j}
	_ = json.Unmarshal([]byte(j.Source), &v.Source)
	_ = json.Unmarshal([]byte(j.Rules), &v.Rules)
	if j.Report != "" {
		var r Report
		if json.Unmarshal([]byte(j.Report), &r) == nil {
			v.Report = &r
		}
	}
	return v
}

// Jobs returns the history, newest first.
func (s *Service) Jobs(ctx context.Context) ([]JobView, error) {
	jobs, err := s.cfg.Store.ListImportJobs(ctx, keepJobs)
	if err != nil {
		return nil, err
	}
	out := make([]JobView, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, s.view(j))
	}
	return out, nil
}

// Job returns one job.
func (s *Service) Job(ctx context.Context, id string) (JobView, error) {
	j, err := s.cfg.Store.GetImportJob(ctx, id)
	if err != nil {
		return JobView{}, err
	}
	return s.view(j), nil
}

// Delete removes a finished job from the history.
func (s *Service) Delete(ctx context.Context, id string) error {
	if p := s.Running(); p != nil && p.JobID == id {
		return fmt.Errorf("the import is running: %w", domain.ErrConflict)
	}
	return s.cfg.Store.DeleteImportJob(ctx, id)
}

// validate checks a request and returns the stored forms of its source and rules.
func (s *Service) validate(ctx context.Context, req *Request) error {
	if err := req.Rules.normalize(); err != nil {
		return err
	}
	for _, sp := range []struct {
		id   string
		what string
	}{{req.Rules.PhotosSpace, "Google Photos"}, {req.Rules.DriveSpace, "Google Drive"}} {
		if sp.id == "" {
			continue
		}
		if _, err := s.cfg.Spaces.Check(ctx, sp.id, !req.DryRun); err != nil {
			return fmt.Errorf("destination of %s: %w", sp.what, err)
		}
	}
	src := &req.Source
	switch src.Kind {
	case domain.ImportModeDrive:
		return ErrDriveUnavailable
	case domain.ImportModeFolder:
		if len(src.Paths) == 0 || len(src.Paths) > maxSources {
			return fmt.Errorf("choose between 1 and %d files, folders or archives: %w", maxSources, domain.ErrInvalid)
		}
		dir, err := s.rootDir(src.Root)
		if err != nil {
			return err
		}
		src.Root = RootImport
		archiveDirs := map[string]bool{} // the folders that hold the chosen archives
		for _, p := range src.Paths {
			full, err := resolveUnder(dir, p)
			if err != nil {
				return err
			}
			fi, err := os.Stat(full)
			if err != nil {
				return fmt.Errorf("%q: %w", p, domain.ErrNotFound)
			}
			switch {
			case fi.IsDir():
			case !fi.Mode().IsRegular():
				return fmt.Errorf("%q is not a file or a folder: %w", p, domain.ErrInvalid)
			case IsArchiveName(fi.Name()):
				archiveDirs[filepath.Dir(full)] = true
			}
		}
		if req.Rules.DeleteArchives {
			if len(archiveDirs) == 0 {
				return fmt.Errorf("none of the chosen items is an archive that can be deleted: %w", domain.ErrInvalid)
			}
			for d := range archiveDirs {
				if !dirWritable(d) {
					return fmt.Errorf("the import folder is read-only: the archives cannot be deleted: %w", domain.ErrInvalid)
				}
			}
		}
		src.URLs, src.Uploads = nil, nil
	case domain.ImportModeURL:
		if len(src.URLs) == 0 || len(src.URLs) > maxSources {
			return fmt.Errorf("give between 1 and %d addresses: %w", maxSources, domain.ErrInvalid)
		}
		for _, u := range src.URLs {
			if _, err := ValidateURL(u, s.cfg.AllowHTTP); err != nil {
				return err
			}
		}
		if req.Rules.DeleteArchives {
			return fmt.Errorf("downloaded files are removed by e-drive itself: %w", domain.ErrInvalid)
		}
		src.Root, src.Paths, src.Uploads = "", nil, nil
	case domain.ImportModeUpload:
		if len(src.Uploads) == 0 || len(src.Uploads) > maxSources {
			return fmt.Errorf("choose between 1 and %d uploaded archives: %w", maxSources, domain.ErrInvalid)
		}
		for _, id := range src.Uploads {
			dir, err := s.uploadPath(id)
			if err != nil {
				return err
			}
			if _, err := readUploadMeta(dir); err != nil {
				return fmt.Errorf("an uploaded archive is gone (upload it again): %w", domain.ErrNotFound)
			}
		}
		if req.Rules.DeleteArchives {
			return fmt.Errorf("uploaded archives are removed by e-drive itself: %w", domain.ErrInvalid)
		}
		src.Root, src.Paths, src.URLs = "", nil, nil
	default:
		return fmt.Errorf("mode must be %q, %q or %q: %w", domain.ImportModeFolder, domain.ImportModeURL, domain.ImportModeUpload, domain.ErrInvalid)
	}
	return nil
}

// Start starts a job in the background (a simulation when req.DryRun is set).
func (s *Service) Start(ctx context.Context, req Request) (domain.ImportJob, error) {
	if err := s.validate(ctx, &req); err != nil {
		return domain.ImportJob{}, err
	}
	src, _ := json.Marshal(req.Source)
	rules, _ := json.Marshal(req.Rules)
	now := s.cfg.Now().UTC()
	j := domain.ImportJob{
		ID: newID(), Mode: req.Source.Kind, DryRun: req.DryRun, Source: string(src), Rules: string(rules),
		Status: domain.ImportRunning, CreatedAt: now, StartedAt: now,
	}
	rctx, act, err := s.begin(j)
	if err != nil {
		return domain.ImportJob{}, err
	}
	if err := s.cfg.Store.CreateImportJob(ctx, j); err != nil {
		s.end(act)
		return domain.ImportJob{}, err
	}
	s.launch(rctx, act, j, req, false)
	return j, nil
}

// Resume continues an interrupted, cancelled or failed job where it stopped.
func (s *Service) Resume(ctx context.Context, id string) (domain.ImportJob, error) {
	j, err := s.cfg.Store.GetImportJob(ctx, id)
	if err != nil {
		return domain.ImportJob{}, err
	}
	if j.DryRun {
		return domain.ImportJob{}, fmt.Errorf("a simulation is run again, not resumed: %w", domain.ErrConflict)
	}
	switch j.Status {
	case domain.ImportInterrupted, domain.ImportCanceled, domain.ImportFailed:
	default:
		return domain.ImportJob{}, fmt.Errorf("the import is %s: %w", j.Status, domain.ErrConflict)
	}
	v := s.view(j)
	req := Request{Source: v.Source, Rules: v.Rules}
	if req.Rules.DeleteArchives && v.Source.Kind == domain.ImportModeFolder && !dirWritable(s.cfg.ImportDir) {
		req.Rules.DeleteArchives = false // the import folder became read-only: the archives stay
	}
	if err := s.validate(ctx, &req); err != nil {
		return domain.ImportJob{}, err
	}
	j.Status, j.Error, j.Report, j.FinishedAt = domain.ImportRunning, "", "", time.Time{}
	rctx, act, err := s.begin(j)
	if err != nil {
		return domain.ImportJob{}, err
	}
	if err := s.cfg.Store.UpdateImportJob(ctx, j); err != nil {
		s.end(act)
		return domain.ImportJob{}, err
	}
	s.launch(rctx, act, j, req, true)
	return j, nil
}

func (s *Service) begin(j domain.ImportJob) (context.Context, *activity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != nil {
		return nil, nil, ErrBusy
	}
	ctx, cancel := context.WithCancel(s.base)
	a := &activity{cancel: cancel, uses: map[string]bool{}, p: Progress{JobID: j.ID, DryRun: j.DryRun, Phase: "Starting", StartedAt: s.cfg.Now()}}
	var src SourceSpec
	if json.Unmarshal([]byte(j.Source), &src) == nil {
		for _, id := range src.Uploads {
			a.uses[id] = true
		}
	}
	s.cur = a
	return ctx, a, nil
}

func (s *Service) end(a *activity) {
	s.mu.Lock()
	if s.cur == a {
		s.cur = nil
	}
	s.mu.Unlock()
	a.cancel()
}

func (s *Service) report(a *activity, f func(p *Progress)) {
	s.mu.Lock()
	f(&a.p)
	s.mu.Unlock()
}

func (s *Service) launch(ctx context.Context, a *activity, j domain.ImportJob, req Request, resumed bool) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.end(a)
		s.runJob(ctx, a, j, req, resumed)
	}()
}

// ---- Alerts -----------------------------------------------------------------------------------

// Alert is a condition of the import that needs the owner's attention.
type Alert struct {
	ID       string
	Severity string
	Message  string
	// Code and Params make the message translatable; Message is the English fallback.
	Code   string
	Params map[string]any
}

// Alerts reports an import that was interrupted (and can be resumed) or that failed.
func (s *Service) Alerts(ctx context.Context) []Alert {
	jobs, err := s.cfg.Store.ListImportJobs(ctx, 5)
	if err != nil {
		return nil
	}
	for _, j := range jobs {
		if j.DryRun || j.Status == domain.ImportRunning {
			continue
		}
		switch j.Status {
		case domain.ImportInterrupted:
			return []Alert{{ID: "import.interrupted", Severity: "warning", Code: "import.interrupted", Message: "An import was interrupted. Resume it from the Import tab."}}
		case domain.ImportFailed:
			return []Alert{{ID: "import.failed", Severity: "warning", Code: "import.failed", Params: map[string]any{"error": shorten(j.Error, 160)}, Message: "The last import failed: " + shorten(j.Error, 160)}}
		}
		return nil // the newest finished real job decides
	}
	return nil
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

var errTooManyErrors = withCode(errors.New("too many consecutive errors: the destination may be unavailable"), CodeTooManyErrors, nil)
