// Package backup makes e-drive's own state safe to back up: a nightly consistent copy of its
// databases, and an optional integrated backup by rsync into dated snapshots on another disk or machine.
// It never writes into the spaces; restoring a file goes through the space service.
package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"e-drive/internal/audit"
	"e-drive/internal/domain"
	"e-drive/internal/sysinfo"
)

var errMismatch = fmt.Errorf("fingerprint mismatch: %w", domain.ErrConflict)

// ErrBusy matches domain.ErrConflict: a backup operation is already running.
var ErrBusy = fmt.Errorf("a backup is already running: %w", domain.ErrConflict)

// SpaceLister provides the spaces (the space service).
type SpaceLister interface {
	List(ctx context.Context) ([]domain.Space, error)
}

// SpaceWriter writes into a space through its normal write path, so that the index stays consistent.
type SpaceWriter interface {
	// Mkdir creates a folder; an existing one is domain.ErrConflict.
	Mkdir(ctx context.Context, spaceID, parent, name string) error
	// Ingest moves the file at srcPath into the space under a free name (it never overwrites).
	Ingest(ctx context.Context, spaceID, parent, filename, srcPath string) error
}

// Deps groups the dependencies of Service.
type Deps struct {
	Store      domain.BackupStore
	Settings   domain.SettingsStore
	Spaces     SpaceLister
	Writer     SpaceWriter
	InstanceID func(ctx context.Context) (string, error)
	StateDir   string
	Tools      *sysinfo.ToolDetector
	Audit      *audit.Log
	// Notify, when set, is told when a run fails, and when the next one succeeds after a failure.
	Notify domain.Notifier
	// Runner runs rsync and ssh (the real programs when nil).
	Runner Runner
	Now    func() time.Time
	Log    *slog.Logger
	// Tick is how often the schedule is looked at (a minute when zero).
	Tick time.Duration
}

// Service runs the backups. It is safe for concurrent use.
type Service struct {
	cfg Deps

	cfgMu, keyMu sync.Mutex

	mu  sync.Mutex
	cur *activity

	base context.Context
	stop context.CancelFunc
	wg   sync.WaitGroup
}

// activity is the operation in progress (there is at most one).
type activity struct {
	kind    string
	trigger string
	started time.Time
	cancel  context.CancelFunc
	phase   string
	item    string
	bytes   int64
}

// Progress is what a running backup reports.
type Progress struct {
	Kind      string
	Phase     string
	Item      string
	Bytes     int64
	StartedAt time.Time
}

// New builds a Service. Run starts its schedule.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Tools == nil {
		d.Tools = &sysinfo.ToolDetector{}
	}
	if d.Runner == nil {
		d.Runner = execRunner{}
	}
	if d.Tick <= 0 {
		d.Tick = time.Minute
	}
	if d.InstanceID == nil {
		d.InstanceID = func(context.Context) (string, error) { return "", nil }
	}
	base, stop := context.WithCancel(context.Background())
	return &Service{cfg: d, base: base, stop: stop}
}

// Close cancels the running operation and waits for it.
func (s *Service) Close() {
	s.stop()
	s.wg.Wait()
}

// begin registers an operation, refusing when another one is running. The returned context ends when the
// operation is canceled, when the service is closed or when parent ends.
func (s *Service) begin(parent context.Context, kind, trigger string) (context.Context, *activity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != nil {
		return nil, nil, ErrBusy
	}
	ctx, cancel := context.WithCancel(s.base)
	if parent != nil {
		stop := context.AfterFunc(parent, cancel)
		prev := cancel
		cancel = func() { stop(); prev() }
	}
	a := &activity{kind: kind, trigger: trigger, started: s.cfg.Now(), cancel: cancel, phase: "Starting"}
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

func (s *Service) report(a *activity, phase, item string, bytes int64) {
	s.mu.Lock()
	if phase != "" {
		a.phase = phase
	}
	a.item = item
	if bytes >= 0 {
		a.bytes = bytes
	}
	s.mu.Unlock()
}

// Cancel stops the running operation; it reports whether there was one.
func (s *Service) Cancel() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return false
	}
	s.cur.cancel()
	return true
}

// Running returns the progress of the running operation, nil when idle.
func (s *Service) Running() *Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		return nil
	}
	return &Progress{Kind: s.cur.kind, Phase: s.cur.phase, Item: s.cur.item, Bytes: s.cur.bytes, StartedAt: s.cur.started}
}

// record stores the run, trims the history and writes the audit event.
func (s *Service) record(ctx context.Context, a *activity, run domain.BackupRun) domain.BackupRun {
	run.Kind, run.StartedAt, run.FinishedAt = a.kind, a.started.UTC(), s.cfg.Now().UTC()
	ctx = context.WithoutCancel(ctx)
	failedBefore := s.lastRunFailed(ctx, a.kind)
	id, err := s.cfg.Store.AddBackupRun(ctx, run)
	if err != nil {
		s.cfg.Log.Error("cannot record the backup run", "err", err)
	}
	run.ID = id
	if err := s.cfg.Store.PurgeBackupRuns(ctx, keepRuns); err != nil {
		s.cfg.Log.Warn("cannot trim the backup history", "err", err)
	}
	result := domain.ResultOK
	if run.Result != domain.BackupOK {
		result = domain.ResultError
	}
	s.cfg.Audit.Record(ctx, audit.Event{
		Actor: domain.ActorSystem, Action: "backup.run", Result: result,
		Details: map[string]any{
			"kind": run.Kind, "outcome": run.Result, "trigger": a.trigger, "snapshot": run.Snapshot, "bytes": run.Bytes,
			"seconds": int64(run.FinishedAt.Sub(run.StartedAt).Seconds()), "error": run.Error,
		},
	})
	s.notify(ctx, run, failedBefore)
	level := slog.LevelInfo
	if run.Result == domain.BackupError {
		level = slog.LevelError
	}
	s.cfg.Log.Log(ctx, level, "backup run finished", "kind", run.Kind, "result", run.Result, "snapshot", run.Snapshot, "bytes", run.Bytes, "error", run.Error)
	return run
}

func resultOf(ctx context.Context, err error) string {
	switch {
	case err == nil:
		return domain.BackupOK
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		return domain.BackupCanceled
	}
	return domain.BackupError
}

// Prefixes (and the whole text) of the notes that the service itself writes in BackupRun.Error; ErrorCode recognises them.
const (
	noteCanceled = "canceled"
	noteWarnings = "warnings: "
	noteSkipped  = "skipped: "
)

// ErrorCode gives the stable code and parameters of the text of BackupRun.Error when the service wrote it itself (a
// cancellation, warnings, skipped files): "canceled", "warnings" and "skipped" (param details). It returns "" for the
// error of a failed run, which stays free text (the message of the failing tool).
func ErrorCode(text string) (code string, params map[string]any) {
	if text == noteCanceled {
		return "canceled", map[string]any{}
	}
	if d, ok := strings.CutPrefix(text, noteWarnings); ok {
		return "warnings", map[string]any{"details": d}
	}
	if d, ok := strings.CutPrefix(text, noteSkipped); ok {
		return "skipped", map[string]any{"details": d}
	}
	return "", nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ---- Database copies --------------------------------------------------------------------------

// RunDBCopy makes a copy of the databases now and waits for it. It fails with ErrBusy while another backup
// operation runs.
func (s *Service) RunDBCopy(ctx context.Context, trigger string) (domain.BackupRun, error) {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return domain.BackupRun{}, err
	}
	rctx, act, err := s.begin(ctx, domain.BackupKindDB, trigger)
	if err != nil {
		return domain.BackupRun{}, err
	}
	defer s.end(act)
	s.report(act, "Copying databases", "", 0)
	c, skipped, err := s.copyDatabases(rctx, cfg.DBCopies, func(item string) { s.report(act, "", item, -1) })
	run := domain.BackupRun{Result: resultOf(rctx, err), Snapshot: c.Name, Bytes: c.Size, Error: errText(err)}
	if err == nil && len(skipped) > 0 {
		run.Error = noteSkipped + joinMax(skipped, 3)
	}
	return s.record(rctx, act, run), nil
}

// StartDBCopy starts a copy in the background.
func (s *Service) StartDBCopy(trigger string) error {
	cfg, err := s.LoadConfig(s.base)
	if err != nil {
		return err
	}
	rctx, act, err := s.begin(nil, domain.BackupKindDB, trigger)
	if err != nil {
		return err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.end(act)
		s.report(act, "Copying databases", "", 0)
		c, skipped, err := s.copyDatabases(rctx, cfg.DBCopies, func(item string) { s.report(act, "", item, -1) })
		run := domain.BackupRun{Result: resultOf(rctx, err), Snapshot: c.Name, Bytes: c.Size, Error: errText(err)}
		if err == nil && len(skipped) > 0 {
			run.Error = noteSkipped + joinMax(skipped, 3)
		}
		s.record(rctx, act, run)
	}()
	return nil
}

func joinMax(list []string, n int) string {
	out := ""
	for i, x := range list {
		if i == n {
			return out + fmt.Sprintf(" and %d more", len(list)-n)
		}
		if i > 0 {
			out += "; "
		}
		out += x
	}
	return out
}

// ---- Schedule ---------------------------------------------------------------------------------

// Run looks at the schedule until ctx ends: the nightly copy of the databases, and the daily backup when it is
// enabled. A run that was missed (the server was off) starts when the server is back; a failed one is not retried
// before the next day.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(s.cfg.Tick)
	defer t.Stop()
	s.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			s.Close()
			return
		case <-t.C:
			s.tick(ctx)
		}
	}
}

func slotOf(now time.Time, hour int) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
}

// due reports whether a run of kind should start: today's slot has passed and no run (other than a canceled one)
// started since.
func (s *Service) due(ctx context.Context, kind string, now time.Time, hour int) bool {
	slot := slotOf(now, hour)
	if now.Before(slot) {
		return false
	}
	runs, err := s.cfg.Store.ListBackupRuns(ctx, kind, 5)
	if err != nil {
		return false
	}
	for _, r := range runs {
		if r.Result == domain.BackupCanceled {
			continue
		}
		return r.StartedAt.Before(slot)
	}
	return true
}

func (s *Service) tick(ctx context.Context) {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		s.cfg.Log.Warn("backup schedule: cannot read the configuration", "err", err)
		return
	}
	now := s.cfg.Now().In(time.Local)
	if s.due(ctx, domain.BackupKindDB, now, dbCopyHour) {
		if err := s.StartDBCopy("schedule"); err != nil && !errors.Is(err, ErrBusy) {
			s.cfg.Log.Warn("scheduled database copy not started", "err", err)
		}
		return // one operation at a time: the backup waits for the next tick
	}
	if cfg.Enabled && s.due(ctx, domain.BackupKindRsync, now, cfg.Hour) {
		if err := s.StartBackup("schedule"); err != nil && !errors.Is(err, ErrBusy) {
			s.cfg.Log.Warn("scheduled backup not started", "err", err)
		}
	}
}

// NextRun is the time of the next daily backup, zero when the backup is off.
func nextRun(now time.Time, hour int) time.Time {
	slot := slotOf(now, hour)
	if !slot.After(now) {
		slot = slotOf(now.AddDate(0, 0, 1), hour)
	}
	return slot
}

// ---- Status -----------------------------------------------------------------------------------

// Status is the overview shown by the Backup tab.
type Status struct {
	Config     Config
	Running    *Progress
	LastRun    *domain.BackupRun // integrated backup
	LastDBRun  *domain.BackupRun
	NextRun    *time.Time // nil when the integrated backup is off
	NextDBCopy time.Time
	DBCopies   []DBCopy
	Rsync, SSH sysinfo.Tool
	PublicKey  string
	HostKnown  bool
}

// Status gathers the overview.
func (s *Service) Status(ctx context.Context) (Status, error) {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return Status{}, err
	}
	st := Status{Config: cfg, Running: s.Running()}
	for _, t := range s.cfg.Tools.Optional(ctx) {
		switch t.Name {
		case "rsync":
			st.Rsync = t
		case "ssh":
			st.SSH = t
		}
	}
	if runs, err := s.cfg.Store.ListBackupRuns(ctx, domain.BackupKindRsync, 1); err == nil && len(runs) > 0 {
		st.LastRun = &runs[0]
	}
	if runs, err := s.cfg.Store.ListBackupRuns(ctx, domain.BackupKindDB, 1); err == nil && len(runs) > 0 {
		st.LastDBRun = &runs[0]
	}
	now := s.cfg.Now().In(time.Local)
	st.NextDBCopy = nextRun(now, dbCopyHour)
	if cfg.Enabled {
		n := nextRun(now, cfg.Hour)
		st.NextRun = &n
	}
	if st.DBCopies, err = ListDBCopies(s.cfg.StateDir); err != nil {
		return Status{}, err
	}
	if st.PublicKey, err = s.PublicKey(); err != nil {
		return Status{}, err
	}
	st.HostKnown = cfg.Dest == DestSSH && s.hostKeyState(cfg.Host, cfg.Port) == HostTrusted
	return st, nil
}

// Alert is a condition of the backup that needs the owner's attention.
type Alert struct {
	ID       string
	Severity string // "warning" or "critical"
	Message  string
	// Code and Params make the message translatable; Message is the English fallback.
	Code   string
	Params map[string]any
}

// Alerts reports a failed backup, or none that succeeded for more than 48 hours, while the backup is enabled,
// and a failed copy of the databases.
func (s *Service) Alerts(ctx context.Context) []Alert {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return nil
	}
	var out []Alert
	last := func(kind string) (latest, lastOK *domain.BackupRun) {
		runs, err := s.cfg.Store.ListBackupRuns(ctx, kind, 20)
		if err != nil {
			return nil, nil
		}
		for i := range runs {
			if runs[i].Result == domain.BackupCanceled {
				continue
			}
			if latest == nil {
				latest = &runs[i]
			}
			if runs[i].Result == domain.BackupOK && lastOK == nil {
				lastOK = &runs[i]
			}
		}
		return latest, lastOK
	}
	if cfg.Enabled {
		latest, ok := last(domain.BackupKindRsync)
		ref := cfg.EnabledAt
		if ok != nil {
			ref = ok.FinishedAt
		}
		switch {
		case latest != nil && latest.Result == domain.BackupError:
			out = append(out, Alert{ID: "backup.failed", Severity: "critical", Code: "backup.failed", Params: map[string]any{"error": shorten(latest.Error, 160)}, Message: "The last backup failed: " + shorten(latest.Error, 160)})
		case !ref.IsZero() && s.cfg.Now().Sub(ref) > staleAfter:
			out = append(out, Alert{ID: "backup.stale", Severity: "warning",
				Code: "backup.stale", Params: map[string]any{"count": int(s.cfg.Now().Sub(ref).Hours())},
				Message: fmt.Sprintf("No backup has succeeded for %d hours.", int(s.cfg.Now().Sub(ref).Hours()))})
		}
	}
	if latest, _ := last(domain.BackupKindDB); latest != nil && latest.Result == domain.BackupError {
		out = append(out, Alert{ID: "backup.db", Severity: "warning", Code: "backup.db", Params: map[string]any{"error": shorten(latest.Error, 160)}, Message: "The last copy of the databases failed: " + shorten(latest.Error, 160)})
	}
	return out
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "â€¦"
}

// ---- Destination ------------------------------------------------------------------------------

func (s *Service) destination(ctx context.Context, cfg Config) (destination, error) {
	id, err := s.cfg.InstanceID(ctx)
	if err != nil {
		return nil, fmt.Errorf("instance id: %w", err)
	}
	dir := instanceDir(id)
	switch cfg.Dest {
	case DestLocal:
		return localDest{root: filepath.Join(cfg.Path, dir)}, nil
	case DestSSH:
		return sshDest{
			cfg: cfg, root: path.Join(cfg.Path, dir), keyFile: s.keyFile(), knownHosts: s.knownHosts(), run: s.cfg.Runner,
			tmpDir: filepath.Join(s.cfg.StateDir, "tmp", "backup"),
		}, nil
	}
	return nil, invalid("no destination is configured")
}

// TestResult is the outcome of TestConnection.
type TestResult struct {
	OK      bool
	Message string
	// Code and Params let a client translate Message.
	Code   string
	Params map[string]any
	// HostKey is set for SSH when the host answered: the owner must accept an unknown key explicitly.
	HostKey *HostKey
}

// testError is a failure of Dest.Check that has a text of its own.
type testError struct {
	code string
	err  error
}

func (e *testError) Error() string { return e.err.Error() }
func (e *testError) Unwrap() error { return e.err }

// testFailed is the result of a check that failed.
func testFailed(code string, err error) TestResult {
	var te *testError
	if errors.As(err, &te) {
		code = te.code
	}
	return TestResult{Message: err.Error(), Code: code, Params: map[string]any{"error": err.Error()}}
}

// TestConnection checks a destination (not necessarily the saved one): a local folder is created and written to;
// for SSH the key of the host is read and, once accepted, a command is run on it.
func (s *Service) TestConnection(ctx context.Context, cfg Config) (TestResult, error) {
	cfg.Enabled = false
	if err := cfg.Validate(); err != nil {
		return TestResult{}, err
	}
	if cfg.Dest == "" {
		return TestResult{}, invalid("choose where to back up to")
	}
	tools := map[string]bool{}
	for _, t := range s.cfg.Tools.Optional(ctx) {
		tools[t.Name] = t.Found
	}
	if !tools["rsync"] {
		return TestResult{Code: "rsync.missing", Message: "rsync is not installed on this machine."}, nil
	}
	if cfg.Dest == DestLocal {
		d, err := s.destination(ctx, cfg)
		if err != nil {
			return TestResult{}, err
		}
		if err := d.Check(ctx); err != nil {
			return testFailed("folder.failed", err), nil
		}
		return TestResult{OK: true, Code: "folder.ok", Message: "The folder can be written to."}, nil
	}
	if !tools["ssh"] {
		return TestResult{Code: "ssh.missing", Message: "ssh is not installed on this machine."}, nil
	}
	if _, err := s.EnsureKey(ctx); err != nil {
		return TestResult{}, err
	}
	hk, err := s.ScanHostKey(ctx, cfg.Host, cfg.Port)
	if err != nil {
		return testFailed("host.unreachable", err), nil
	}
	switch hk.State {
	case HostUnknown:
		return TestResult{HostKey: &hk, Code: "host.unknown", Message: "Check that this fingerprint is the one of your machine, then accept it."}, nil
	case HostChanged:
		return TestResult{HostKey: &hk, Code: "host.changed", Message: "The key of this host is not the one you accepted before. Someone may be intercepting the connection, or the host was reinstalled: accept the new fingerprint only if you expect it."}, nil
	}
	d, err := s.destination(ctx, cfg)
	if err != nil {
		return TestResult{}, err
	}
	if err := d.Check(ctx); err != nil {
		res := testFailed("ssh.failed", err)
		res.HostKey = &hk
		return res, nil
	}
	return TestResult{OK: true, HostKey: &hk, Code: "ssh.ok", Message: "Connected. The folder can be written to."}, nil
}

// lastRunFailed reports whether the latest recorded run of a kind ended in an error.
func (s *Service) lastRunFailed(ctx context.Context, kind string) bool {
	runs, err := s.cfg.Store.ListBackupRuns(ctx, kind, 1)
	return err == nil && len(runs) > 0 && runs[0].Result == domain.BackupError
}

// notify tells the notification center about a failed run, and about the first success after a failure. A canceled
// run says nothing.
func (s *Service) notify(ctx context.Context, run domain.BackupRun, failedBefore bool) {
	if s.cfg.Notify == nil {
		return
	}
	what := "Backup"
	if run.Kind == domain.BackupKindDB {
		what = "Database copy"
	}
	n := domain.Notification{Kind: "backup." + run.Kind, Link: "/settings/backup", Severity: domain.SeverityInfo}
	switch {
	case run.Result == domain.BackupError:
		n.Kind += ".failed"
		n.Code, n.Params = n.Kind, map[string]any{"error": run.Error}
		n.Title, n.Severity, n.Body = what+" failed", domain.SeverityError, run.Error
		n.DedupKey = n.Kind // a run that keeps failing updates one notification
	case run.Result == domain.BackupOK && failedBefore:
		n.Kind += ".recovered"
		n.Code = n.Kind
		n.Title, n.Body = what+" works again", "The last run succeeded after a failure."
	default:
		return
	}
	s.cfg.Notify(ctx, n)
}
