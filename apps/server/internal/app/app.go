// Package app wires the components together (config, storage, HTTP, front end).
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"e-drive/internal/admin"
	"e-drive/internal/albums"
	"e-drive/internal/audit"
	"e-drive/internal/auth"
	"e-drive/internal/backup"
	"e-drive/internal/browse"
	"e-drive/internal/config"
	"e-drive/internal/contenthash"
	"e-drive/internal/dedup"
	"e-drive/internal/devices"
	"e-drive/internal/doctext"
	"e-drive/internal/domain"
	"e-drive/internal/federation"
	edhttp "e-drive/internal/http"
	"e-drive/internal/importer"
	"e-drive/internal/jobs"
	"e-drive/internal/licenses"
	"e-drive/internal/links"
	"e-drive/internal/media"
	"e-drive/internal/mobileapp"
	"e-drive/internal/notify"
	"e-drive/internal/photos"
	"e-drive/internal/search"
	"e-drive/internal/settings"
	"e-drive/internal/space"
	"e-drive/internal/storage"
	"e-drive/internal/storage/local"
	"e-drive/internal/store/sqlite"
	"e-drive/internal/sysinfo"
	"e-drive/internal/update"
	"e-drive/internal/upload"
	"e-drive/internal/web"
)

const shutdownTimeout = 15 * time.Second

// Core holds the opened stores and the use cases. The CLI uses it without
// starting the HTTP server.
type Core struct {
	Store  *sqlite.Store
	Spaces *space.Service
	Auth   *auth.Service
	// Devices pairs the mobile apps and authenticates their tokens.
	Devices *devices.Service
	Search  search.Searcher
	Photos  photos.Service
	// Browse answers the mobile home screen: statistics per kind, recent folders and files by kind.
	Browse browse.Service
	// lastGC is when the thumbnail cache was last cleaned up (Maintain runs in one goroutine).
	lastGC time.Time
	Media  *media.Service
	Text   *doctext.Service
	Albums *albums.Service
	Dedup  *dedup.Service
	// Hasher keeps the content hash of every file up to date (uploads/check, duplicates).
	Hasher *contenthash.Service
	// Jobs runs the long actions (bulk duplicate decisions, bulk trash operations) in the background.
	Jobs  *jobs.Runner
	Links *links.Service
	Audit *audit.Log
	// Settings are the runtime-editable settings; Admin builds the diagnostics of the settings page.
	Settings *settings.Service
	Admin    *admin.Service
	// Backup makes the consistent copies of the databases and runs the optional rsync backup.
	Backup *backup.Service
	// Import imports a Google Takeout from an import folder or a public address.
	Import *importer.Service
	// Update checks for releases and replaces the binary of an image install.
	Update *update.Service
	// Federation shares files with other e-drive instances (issuer and recipient sides).
	Federation *federation.Service
	// Notify is the in-app notification center fed by the services.
	Notify *notify.Service
	stop   context.CancelFunc // stops Serve gracefully (set by Serve)
	nodes  *sqlite.SpaceDBs
	cfg    config.Config
	log    *slog.Logger
}

type options struct {
	space space.Config
	auth  auth.Config
	media media.Config
	text  doctext.Config
	dedup dedup.Config
	// version is the version of the running binary.
	version string
	// update adjusts the update service (tests point it at a fake release server).
	update func(*update.Config)
}

// WithVersion sets the version of the running binary, shown by the update service.
func WithVersion(v string) Option { return func(o *options) { o.version = v } }

// WithUpdateConfig adjusts the update service (tests inject the release server, the platform and the shutdown).
func WithUpdateConfig(f func(*update.Config)) Option { return func(o *options) { o.update = f } }

// WithDedupConfig adjusts the duplicates service (tests shorten the debounce and lower the minimum size).
func WithDedupConfig(f func(*dedup.Config)) Option { return func(o *options) { f(&o.dedup) } }

// lateTrash gives the duplicates service the space service, which is built after it (the space service needs the
// duplicates kick).
type lateTrash struct{ s *space.Service }

func (l *lateTrash) Trash(ctx context.Context, spaceID, path string) (domain.TrashItem, error) {
	return l.s.Trash(ctx, spaceID, path)
}

// WithPDFExtractor replaces the PDF text extractor (tests inject a fake; by default pdftotext is
// looked up in the PATH when the text service starts).
func WithPDFExtractor(p doctext.PDFExtractor) Option { return func(o *options) { o.text.PDF = p } }

// WithThumbnailer replaces the thumbnail generator (tests inject a fake; by
// default vipsthumbnail and ffmpeg are looked up in the PATH when the media
// service starts).
func WithThumbnailer(t media.Thumbnailer) Option { return func(o *options) { o.media.Thumbnailer = t } }

// WithMediaWorkers sets the number of image workers of the media service.
func WithMediaWorkers(n int) Option { return func(o *options) { o.media.Workers = n } }

// Option customizes Open (tests inject a clock or a storage driver wrapper).
type Option func(*options)

// WithDrivers replaces the storage driver factory.
func WithDrivers(f storage.Factory) Option { return func(o *options) { o.space.Drivers = f } }

// WithClock replaces the clock used by scans and the scheduler.
func WithClock(now func() time.Time) Option { return func(o *options) { o.space.Now = now } }

// WithTrashRename replaces the rename used to move items into the trash (tests simulate a cross-volume move).
func WithTrashRename(f func(oldpath, newpath string) error) Option {
	return func(o *options) { o.space.Rename = f }
}

// WithSchedulerTick sets how often the scheduler looks for due spaces.
func WithSchedulerTick(d time.Duration) Option {
	return func(o *options) { o.space.SchedulerTick = d }
}

// WithAuthClock replaces the clock used by sessions, TOTP and rate limiting.
func WithAuthClock(now func() time.Time) Option { return func(o *options) { o.auth.Now = now } }

// WithAuthParams replaces the initial Argon2id parameters (tests use cheap ones).
func WithAuthParams(p auth.Params) Option { return func(o *options) { o.auth.Params = p } }

// Open creates the state directory, opens system.db (migrating it) and wires
// the space service. Per-space databases are opened lazily and recreated when
// missing.
func Open(ctx context.Context, cfg config.Config, log *slog.Logger, opts ...Option) (*Core, error) {
	if err := os.MkdirAll(cfg.StateDir, 0o750); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	st, err := sqlite.Open(ctx, filepath.Join(cfg.StateDir, "system.db"))
	if err != nil {
		return nil, fmt.Errorf("open system db: %w", err)
	}
	if n, err := st.RelocateSpaceDBs(ctx, cfg.StateDir); err != nil {
		st.Close()
		return nil, fmt.Errorf("relocate space dbs: %w", err)
	} else if n > 0 {
		log.Info("space databases relocated to the state directory", "state_dir", cfg.StateDir, "count", n)
	}
	nodes := sqlite.NewSpaceDBs()
	notifySvc := notify.New(st, log, nil)
	set, err := settings.New(ctx, settings.Config{
		Store: st, Log: log, EnvSet: cfg.EnvSet,
		Defaults: settings.Values{
			MaxUploadSize: cfg.MaxUploadSize, MiniScan: cfg.MiniScan, ScanInterval: cfg.ScanInterval,
			ScanStableAfter: cfg.ScanStableAfter, LinkMaxDays: cfg.LinkMaxDays, AuditRetention: cfg.AuditRetention,
			UpdateCheck: cfg.UpdateCheck,
		},
	})
	if err != nil {
		st.Close()
		return nil, fmt.Errorf("load settings: %w", err)
	}
	o := options{space: space.Config{
		Spaces:   st,
		Nodes:    nodes,
		Drivers:  local.Factory,
		StateDir: cfg.StateDir,
		DataDir:  cfg.DataDir,
		Log:      log,
		Live:     set,
		Notify:   notifySvc.Notify,
		Moves:    st,
		Rehome:   st,
		Settings: st,
		Remover:  st,
	}, auth: auth.Config{Store: st, Log: log, Notify: notifySvc.Notify}}
	for _, opt := range opts {
		opt(&o)
	}
	if o.space.Now != nil {
		notifySvc = notify.New(st, log, o.space.Now)
		o.space.Notify, o.auth.Notify = notifySvc.Notify, notifySvc.Notify
	}
	o.media.Spaces, o.media.Nodes, o.media.Drivers = st, nodes, o.space.Drivers
	o.media.StateDir, o.media.Log, o.media.Now = cfg.StateDir, log, o.space.Now
	// Similar pictures are grouped from the perceptual hashes the thumbnails produce: once a backfill is done,
	// the duplicates are computed again (dedupSvc is built below; Drained only runs after Serve starts).
	var dedupSvc *dedup.Service
	o.media.Drained = func(id string) { dedupSvc.Kick(id) }
	mediaSvc := media.New(o.media)
	o.space.MediaKick = mediaSvc.Kick
	o.text.Spaces, o.text.Nodes, o.text.Drivers = st, nodes, o.space.Drivers
	o.text.StateDir, o.text.Log, o.text.Now = cfg.StateDir, log, o.space.Now
	textSvc := doctext.New(o.text)
	o.space.TextKick = textSvc.Kick
	late := &lateTrash{}
	o.dedup.SimilarDistanceFn = set.SimilarDistance
	o.dedup.Spaces, o.dedup.Nodes, o.dedup.Drivers = st, nodes, o.space.Drivers
	o.dedup.Reviews, o.dedup.Albums, o.dedup.Trash = st, st, late
	o.dedup.Log, o.dedup.Now, o.dedup.Notify = log, o.space.Now, notifySvc.Notify
	// The exact groups are built from the content hashes the hash worker keeps: the duplicates page reports how many
	// files still wait for theirs, and the groups are computed again when the worker is done with a space.
	var hashSvc *contenthash.Service
	o.dedup.Pending = func() int { return hashSvc.Pending() }
	dedupSvc = dedup.New(o.dedup)
	o.space.DedupKick = dedupSvc.Kick
	hashSvc = contenthash.New(contenthash.Config{Spaces: st, Nodes: nodes, Drivers: o.space.Drivers, Log: log, Done: dedupSvc.Kick})
	o.space.HashKick = hashSvc.Kick
	spaceSvc, authSvc := space.New(o.space), auth.New(o.auth)
	late.s = spaceSvc
	set.OnChange(func(ch settings.Change) {
		if ch.Key == settings.KeySimilarThreshold {
			dedupSvc.Recompute()
		}
	})
	hashSvc.SetScanning(func(ctx context.Context, id string) bool {
		st, err := spaceSvc.ScanStatus(ctx, id)
		return err == nil && st.Running
	})
	hashSvc.SetBusy(spaceSvc.Mutating)
	core := &Core{
		Settings: set,
		Text:     textSvc, Dedup: dedupSvc, Hasher: hashSvc,
		Store: st, nodes: nodes, cfg: cfg, log: log, Spaces: spaceSvc, Auth: authSvc, Notify: notifySvc,
		Devices: devices.New(devices.Config{Store: st, Now: o.space.Now, Log: log}),
		Search:  &search.FanOut{Spaces: st, Nodes: nodes, Log: log}, Media: mediaSvc,
		Photos: &photos.FanOut{Spaces: st, Nodes: nodes, Log: log, Albums: st},
		Browse: &browse.FanOut{Spaces: st, Nodes: nodes, Log: log, Inbox: func(ctx context.Context) (browse.Inbox, error) {
			in, err := spaceSvc.ReceivingFolder(ctx)
			return browse.Inbox{Enabled: in.Enabled, SpaceID: in.SpaceID, Path: in.Path, IncludeSubfolders: in.IncludeSubfolders}, err
		}},
		Albums: albums.New(albums.Config{Store: st, Spaces: st, Nodes: nodes, Files: spaceSvc, Log: log, Now: o.space.Now}),
		Audit:  audit.New(st, log, o.space.Now),
		Links: links.New(links.Config{
			Store: st, Spaces: st, Nodes: nodes, Files: spaceSvc, Hasher: authSvc, Log: log, Now: o.space.Now,
			MaxDaysFn: set.LinkMaxDays,
		}),
	}
	core.Jobs = jobs.New(jobs.Config{Store: st, Log: log, Now: o.space.Now})
	core.registerJobs()
	uc := update.Config{
		Version: o.version, ImageVersion: cfg.ImageVersion, StateDir: cfg.StateDir, Override: cfg.BinaryOverride,
		Enabled: set.UpdateCheck, Log: log, Now: o.space.Now, Notify: notifySvc.Notify,
		Shutdown: func() {
			if core.stop != nil {
				core.stop()
			}
		},
	}
	if uc.Version == "" {
		uc.Version = "dev"
	}
	if o.update != nil {
		o.update(&uc)
	}
	core.Update = update.New(uc)
	tools := &sysinfo.ToolDetector{}
	core.Backup = backup.New(backup.Deps{
		Store: st, Settings: st, Spaces: spaceSvc, Writer: spaceWriter{spaceSvc}, StateDir: cfg.StateDir, Tools: tools,
		Audit: core.Audit, Log: log, Now: o.space.Now, Notify: notifySvc.Notify,
		InstanceID: func(ctx context.Context) (string, error) {
			inst, err := st.Instance(ctx)
			return inst.ID, err
		},
	})
	core.Import = importer.New(importer.Config{
		Store: st, Spaces: importSpaces{spaces: spaceSvc, store: st, nodes: nodes, drivers: o.space.Drivers}, Albums: core.Albums,
		Audit: core.Audit, Notify: notifySvc.Notify, StateDir: cfg.StateDir, ImportDir: cfg.ImportDir, AllowHTTP: cfg.ImportAllowHTTP,
		MaxDownload: cfg.ImportMaxDownload, MaxUpload: cfg.ImportMaxDownload, Log: log, Now: o.space.Now,
	})
	core.Federation = federation.New(federation.Config{
		Store: st, Links: st, Spaces: st, Nodes: nodes, Files: spaceSvc, Media: mediaSvc,
		Dest:     fedDest{importSpaces{spaces: spaceSvc, store: st, nodes: nodes, drivers: o.space.Drivers}},
		Profiles: st, Notify: notifySvc.Notify, Audit: core.Audit, Log: log, Now: o.space.Now,
		AllowHTTP: cfg.FederationAllowHTTP, StateDir: cfg.StateDir,
		Instance: func(ctx context.Context) (string, error) {
			inst, err := st.Instance(ctx)
			return inst.ID, err
		},
	})
	core.Admin = admin.New(admin.Config{
		Spaces: spaceSvc, Nodes: nodes, StateDir: cfg.StateDir, Media: mediaSvc, Text: textSvc, Dedup: dedupSvc,
		Startup: startupSettings(cfg), Started: time.Now(), Log: log, Tools: tools,
		Extra: func(ctx context.Context) []admin.Alert {
			var out []admin.Alert
			for _, a := range core.Backup.Alerts(ctx) {
				out = append(out, admin.Alert{ID: a.ID, Severity: a.Severity, Message: a.Message, Code: a.Code, Params: a.Params, Tab: "backup"})
			}
			for _, a := range core.Update.Alerts() {
				out = append(out, admin.Alert{ID: a.ID, Severity: a.Severity, Message: a.Message, Code: a.Code, Params: a.Params, Tab: "system"})
			}
			for _, a := range core.Import.Alerts(ctx) {
				out = append(out, admin.Alert{ID: a.ID, Severity: a.Severity, Message: a.Message, Code: a.Code, Params: a.Params, Tab: "import"})
			}
			return out
		},
	})
	return core, nil
}

// spaceWriter lets the backup restore files through the write path of the space service.
type spaceWriter struct{ s *space.Service }

func (w spaceWriter) Mkdir(ctx context.Context, spaceID, parent, name string) error {
	_, err := w.s.Mkdir(ctx, spaceID, parent, name, false)
	return err
}

func (w spaceWriter) Ingest(ctx context.Context, spaceID, parent, filename, srcPath string) error {
	_, err := w.s.Ingest(ctx, space.IngestRequest{SpaceID: spaceID, ParentPath: parent, Filename: filename, SrcPath: srcPath})
	return err
}

func importDir(d string) string {
	if d == "" {
		return "none"
	}
	return d
}

// startupSettings lists the values that only the environment can set, for the read-only part of the settings page.
func startupSettings(cfg config.Config) []admin.StartupSetting {
	proxies := make([]string, 0, len(cfg.TrustedProxies))
	for _, p := range cfg.TrustedProxies {
		proxies = append(proxies, p.String())
	}
	list := func(s []string) string {
		if len(s) == 0 {
			return "none"
		}
		return strings.Join(s, ", ")
	}
	yesNo := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	return []admin.StartupSetting{
		{Key: "state_dir", Env: "EDRIVE_STATE_DIR", Label: "State directory", Value: cfg.StateDir},
		{Key: "data_dir", Env: "EDRIVE_DATA_DIR", Label: "Data directory", Value: cfg.DataDir},
		{Key: "listen", Env: "EDRIVE_LISTEN", Label: "Listen address", Value: cfg.Listen},
		{Key: "trusted_proxies", Env: "EDRIVE_TRUSTED_PROXIES", Label: "Trusted proxies", Value: list(proxies)},
		{Key: "insecure_cookies", Env: "EDRIVE_INSECURE_COOKIES", Label: "Insecure cookies", Value: yesNo(cfg.InsecureCookies)},
		{Key: "import_dir", Env: "EDRIVE_IMPORT_DIR", Label: "Import folder", Value: importDir(cfg.ImportDir)},
		{Key: "import_allow_http", Env: "EDRIVE_IMPORT_ALLOW_HTTP", Label: "Import from http addresses", Value: yesNo(cfg.ImportAllowHTTP)},
		{Key: "federation_allow_http", Env: "EDRIVE_FEDERATION_ALLOW_HTTP", Label: "Share with e-drives over http", Value: yesNo(cfg.FederationAllowHTTP)},
	}
}

// Maintain purges what has outlived its retention: expired sessions, old audit events, links that ended long
// ago. It runs hourly while the server is up.
func (c *Core) Maintain(ctx context.Context) {
	if err := c.Devices.Cleanup(ctx); err != nil {
		c.log.Warn("device pairing cleanup failed", "err", err)
	}
	if err := c.Auth.Cleanup(ctx); err != nil {
		c.log.Warn("session cleanup failed", "err", err)
	}
	if n, err := c.Audit.Purge(ctx, c.Settings.AuditRetention()); err != nil {
		c.log.Warn("audit purge failed", "err", err)
	} else if n > 0 {
		c.log.Info("audit events purged", "count", n)
	}
	c.Notify.Maintain(ctx)
	c.Jobs.Prune(ctx)
	if err := c.Spaces.PruneMoves(ctx); err != nil {
		c.log.Warn("move job purge failed", "err", err)
	}
	c.collectThumbnailGarbage(ctx)
	if _, err := c.Links.Purge(ctx, time.Now().Add(-linkPurgeAfter)); err != nil {
		c.log.Warn("link purge failed", "err", err)
	}
}

// RunFederation retries the undelivered releases and runs the checks of the issued grants (expiry, inactivity)
// until ctx ends.
func (c *Core) RunFederation(ctx context.Context) {
	c.Federation.SweepUploads(ctx)
	if err := c.Federation.ResumeCopies(ctx); err != nil && ctx.Err() == nil {
		c.log.Warn("resuming the interrupted copies failed", "err", err)
	}
	run := func() {
		if err := c.Federation.PruneNonces(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("federation nonce purge failed", "err", err)
		}
		if err := c.Federation.PruneCopies(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("federation copy purge failed", "err", err)
		}
		if err := c.Federation.RunOutbox(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("federation outbox failed", "err", err)
		}
		if err := c.Federation.CheckGrants(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("federation grant check failed", "err", err)
		}
	}
	run()
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// gcHour is the local hour at which the thumbnail cache is cleaned up, an hour after the nightly database copy.
const gcHour = 3

// collectThumbnailGarbage deletes the thumbnails that no file needs any more, once a night. It is called hourly
// and runs on the first call that falls in gcHour; the work itself is paced and low priority.
func (c *Core) collectThumbnailGarbage(ctx context.Context) {
	now := time.Now()
	if now.Hour() != gcHour || now.Sub(c.lastGC) < 12*time.Hour {
		return
	}
	c.lastGC = now
	rep, err := c.Media.CollectGarbage(ctx)
	switch {
	case errors.Is(err, domain.ErrConflict):
		c.log.Info("thumbnail cleanup skipped", "reason", err)
	case err != nil:
		c.log.Warn("thumbnail cleanup failed", "err", err)
	default:
		c.log.Info("thumbnail cache cleaned up", "scanned", rep.Scanned, "deleted", rep.Files, "bytes", rep.Bytes)
	}
}

// linkPurgeAfter is how long a revoked or expired link stays in the list of links.
const linkPurgeAfter = 90 * 24 * time.Hour

// Close closes all databases.
func (c *Core) Close() error {
	c.Jobs.Close()        // a running job stops and is marked interrupted
	c.Backup.Close()      // a running backup is canceled before the databases close
	c.Spaces.CloseMoves() // running moves between spaces stop (they are resumed at the next start)
	c.Federation.Close()  // running copies stop
	c.Import.Close()      // a running import stops (it can be resumed) before the databases close
	return errors.Join(c.nodes.Close(), c.Store.Close())
}

// Handler builds the full HTTP handler (API, uploads, front end).
func (c *Core) Handler(version string, webHandler nethttp.Handler) (nethttp.Handler, error) {
	uploads, err := upload.New(upload.Config{
		TmpDir:    filepath.Join(c.cfg.StateDir, "tmp", "uploads"),
		MaxSize:   c.cfg.MaxUploadSize,
		MaxSizeFn: c.Settings.MaxUploadSize,
		Ingester:  c.Spaces,
		Log:       c.log,
	})
	if err != nil {
		return nil, fmt.Errorf("init uploads: %w", err)
	}
	return edhttp.NewHandler(edhttp.Deps{
		Version: version, Store: c.Store, Web: webHandler, Logger: c.log,
		Spaces: c.Spaces, Uploads: uploads, Search: c.Search, Media: c.Media, Photos: c.Photos, Browse: c.Browse, Albums: c.Albums, Duplicates: c.Dedup, Jobs: c.Jobs,
		Devices: c.Devices, Content: contentIndex{spaces: c.Store, nodes: c.nodes},
		Auth: c.Auth, TrustedProxies: c.cfg.TrustedProxies, InsecureCookies: c.cfg.InsecureCookies,
		Links: c.Links, Audit: c.Audit, Profiles: c.Store, Settings: c.Settings, Admin: c.Admin, Backup: c.Backup, Import: c.Import, Update: c.Update, Notifications: c.Notify,
		Federation: c.Federation, FederationMaxUpload: c.Settings.MaxUploadSize,
		Licenses: licenses.Text(),
		App:      mobileapp.Load(c.cfg.AppDir, c.log),
	}), nil
}

// Serve starts the server and blocks until ctx is canceled.
func Serve(ctx context.Context, cfg config.Config, version string, log *slog.Logger) error {
	core, err := Open(ctx, cfg, log, WithVersion(version))
	if err != nil {
		return err
	}
	defer core.Close()
	// The update service stops the server through this context (exit code 0: the container restarts it).
	ctx, core.stop = context.WithCancel(ctx)
	defer core.stop()

	inst, err := core.Store.Instance(ctx)
	if err != nil {
		return fmt.Errorf("load instance: %w", err)
	}
	log.Info("instance ready", "instance_id", inst.ID, "version", version)

	if err := core.Jobs.Start(ctx); err != nil {
		return fmt.Errorf("start the job runner: %w", err)
	}
	if err := core.Spaces.ResumeMoves(ctx); err != nil {
		log.Warn("resuming the interrupted moves failed", "err", err)
	}
	// Periodic scans run in-process until shutdown.
	schedCtx, stopSched := context.WithCancel(ctx)
	schedDone := make(chan struct{})
	go func() {
		defer close(schedDone)
		core.Spaces.RunScheduler(schedCtx)
	}()
	defer func() {
		stopSched()
		select {
		case <-schedDone:
		case <-time.After(shutdownTimeout):
			log.Warn("scheduler did not stop in time")
		}
	}()
	// Thumbnails and metadata are produced in the background until shutdown.
	mediaCtx, stopMedia := context.WithCancel(ctx)
	mediaDone := make(chan struct{})
	go func() {
		defer close(mediaDone)
		core.Media.Run(mediaCtx)
	}()
	defer func() {
		stopMedia()
		select {
		case <-mediaDone:
		case <-time.After(shutdownTimeout):
			log.Warn("media workers did not stop in time")
		}
	}()
	// Document text is extracted in the background until shutdown.
	textCtx, stopText := context.WithCancel(ctx)
	textDone := make(chan struct{})
	go func() {
		defer close(textDone)
		core.Text.Run(textCtx)
	}()
	defer func() {
		stopText()
		select {
		case <-textDone:
		case <-time.After(shutdownTimeout):
			log.Warn("document text worker did not stop in time")
		}
	}()
	// The content hash of every file is kept up to date in the background until shutdown.
	hashCtx, stopHash := context.WithCancel(ctx)
	hashDone := make(chan struct{})
	go func() {
		defer close(hashDone)
		core.Hasher.Run(hashCtx)
	}()
	defer func() {
		stopHash()
		select {
		case <-hashDone:
		case <-time.After(shutdownTimeout):
			log.Warn("content hash worker did not stop in time")
		}
	}()
	// Duplicate groups are computed in the background until shutdown.
	dedupCtx, stopDedup := context.WithCancel(ctx)
	dedupDone := make(chan struct{})
	go func() {
		defer close(dedupDone)
		core.Dedup.Run(dedupCtx)
	}()
	defer func() {
		stopDedup()
		select {
		case <-dedupDone:
		case <-time.After(shutdownTimeout):
			log.Warn("duplicates worker did not stop in time")
		}
	}()
	// The nightly database copy and the optional rsync backup run on their schedule until shutdown.
	backupCtx, stopBackup := context.WithCancel(ctx)
	backupDone := make(chan struct{})
	go func() {
		defer close(backupDone)
		core.Backup.Run(backupCtx)
	}()
	defer func() {
		stopBackup()
		select {
		case <-backupDone:
		case <-time.After(shutdownTimeout):
			log.Warn("backup did not stop in time")
		}
	}()
	// The daily check for new releases, and the reset of the start failure counter of an updated binary.
	go core.Update.Run(ctx)
	p := core.Auth.Calibrate(auth.DefaultHashTarget)
	log.Info("password hashing calibrated", "algorithm", "argon2id", "memory_kib", p.Memory, "iterations", p.Time, "parallelism", p.Parallelism)
	if _, required, err := core.Auth.EnsureSetupToken(ctx); err != nil { // logs the one-time token at WARN
		return fmt.Errorf("setup token: %w", err)
	} else if !required {
		log.Info("account configured")
	}
	if cfg.InsecureCookies {
		log.Warn("EDRIVE_INSECURE_COOKIES is set: session cookies are sent without the Secure flag, use only for local development over http")
	}
	go func() { // purge expired sessions, old audit events and ended links
		core.Maintain(ctx)
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				core.Maintain(ctx)
			}
		}
	}()
	go core.RunFederation(ctx)
	mounts, err := DetectMounts(cfg.DataDir)
	if err != nil {
		log.Warn("mount detection failed", "data_dir", cfg.DataDir, "err", err)
	}
	log.Info("mounts detected", "data_dir", cfg.DataDir, "count", len(mounts), "mounts", mounts)

	handler, err := core.Handler(version, web.Handler())
	if err != nil {
		return err
	}
	srv := &nethttp.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// ReadTimeout and WriteTimeout stay 0 on purpose: tus uploads and large downloads can legitimately take
		// far longer than any fixed bound. Slow-header clients are cut by ReadHeaderTimeout, idle keep-alive
		// connections by IdleTimeout.
		IdleTimeout: 120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Listen)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errCh; err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
		return err
	}
	return nil
}

// DetectMounts lists the subdirectories of dataDir (one per space/mount).
func DetectMounts(dataDir string) ([]string, error) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}
