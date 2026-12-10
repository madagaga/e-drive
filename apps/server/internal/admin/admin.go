// Package admin gathers the diagnostics of the settings page: the state of each space, the disk and
// state usage, the system facts and the background workers, and the alerts derived from them. It reads; the
// only thing it changes is the thumbnail cache, which is safe to empty.
package admin

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"

	"e-drive/internal/dedup"
	"e-drive/internal/doctext"
	"e-drive/internal/domain"
	"e-drive/internal/media"
	"e-drive/internal/sysinfo"
)

// DiskAlertPercent is the fill level of a filesystem above which an alert is raised.
const DiskAlertPercent = 90

// Alert severities.
const (
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// SpaceSource provides the spaces and their scan state (the space service).
type SpaceSource interface {
	List(ctx context.Context) ([]domain.Space, error)
	ScanStatus(ctx context.Context, id string) (domain.ScanStatus, error)
}

// MediaWorker is the thumbnail service.
type MediaWorker interface {
	Status() media.Status
	ClearCache() (files int, bytes int64, err error)
	CollectGarbage(ctx context.Context) (media.GCReport, error)
}

// TextWorker is the document text service.
type TextWorker interface{ Status() doctext.Status }

// DedupWorker is the duplicates service.
type DedupWorker interface{ Summary() dedup.Summary }

// StartupSetting is a value fixed at start (environment only), shown read-only.
type StartupSetting struct {
	Key, Env, Label, Value string
}

// Config groups the dependencies.
type Config struct {
	Spaces   SpaceSource
	Nodes    domain.NodeStores
	StateDir string
	Media    MediaWorker
	Text     TextWorker
	Dedup    DedupWorker
	Tools    *sysinfo.ToolDetector
	Startup  []StartupSetting
	Started  time.Time
	Now      func() time.Time
	// Disk measures a filesystem (sysinfo.DiskUsage when nil); tests replace it.
	Disk func(path string) (sysinfo.Disk, error)
	// Extra provides the alerts of other services (the backup).
	Extra func(ctx context.Context) []Alert
	Log   *slog.Logger
}

// Service computes the reports. It is safe for concurrent use.
type Service struct {
	cfg   Config
	state *sysinfo.StateMeter

	usageMu    sync.Mutex
	usageCache map[string]cachedUsage // space id -> last index sums
}

type cachedUsage struct {
	usage domain.SpaceUsage
	at    time.Time
}

// usageTTL is how long the index sums of a space are reused (the gauge polls often).
const usageTTL = 30 * time.Second

// New builds a Service.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Disk == nil {
		cfg.Disk = sysinfo.DiskUsage
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Tools == nil {
		cfg.Tools = &sysinfo.ToolDetector{}
	}
	if cfg.Started.IsZero() {
		cfg.Started = cfg.Now()
	}
	return &Service{cfg: cfg, state: sysinfo.NewStateMeter(cfg.StateDir, cfg.Now), usageCache: map[string]cachedUsage{}}
}

// Startup returns the values fixed at start.
func (s *Service) Startup() []StartupSetting { return s.cfg.Startup }

// SpaceDiag is the diagnostic of one space.
type SpaceDiag struct {
	Space domain.Space
	// Mounted is true when the root of the space exists on disk.
	Mounted bool
	// Items is the number of indexed entries, -1 when it could not be read.
	Items int
	Scan  domain.ScanStatus
}

// Spaces returns the diagnostic of every space.
func (s *Service) Spaces(ctx context.Context) ([]SpaceDiag, error) {
	spaces, err := s.cfg.Spaces.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list spaces: %w", err)
	}
	out := make([]SpaceDiag, 0, len(spaces))
	for _, sp := range spaces {
		d := SpaceDiag{Space: sp, Items: -1}
		if fi, err := os.Stat(sp.Root); err == nil && fi.IsDir() {
			d.Mounted = true
		}
		if sp.Status == domain.SpaceActive && d.Mounted {
			if ns, err := s.cfg.Nodes.For(ctx, sp); err == nil {
				if n, err := ns.CountNodes(ctx); err == nil {
					d.Items = n
				}
			}
		}
		if st, err := s.cfg.Spaces.ScanStatus(ctx, sp.ID); err == nil {
			d.Scan = st
		}
		out = append(out, d)
	}
	return out, nil
}

// SpaceDisk is the storage seen from one space: what its index holds, and the filesystem it lives on.
type SpaceDisk struct {
	SpaceID, SpaceName, Root string
	// Usage is what the index holds (files, versions, trash); meaningful when UsageKnown.
	Usage      domain.SpaceUsage
	UsageKnown bool
	// Disk is the filesystem of the space; meaningful when Err is empty.
	Disk sysinfo.Disk
	// Err is why the filesystem is unknown (the root is missing, the disk is unmounted); "" otherwise.
	Err string
	// Shared is true when another space is on the same filesystem (the disk figures are then the same for both).
	Shared bool
}

// StorageReport is the answer of Storage.
type StorageReport struct {
	Spaces []SpaceDisk
	// UsedBytes sums what the indexes of the spaces hold; the figure is a du-like estimate, not the disk fill.
	UsedBytes uint64
	// FreeBytes sums the free space of the distinct filesystems that could be measured.
	FreeBytes uint64
	// TotalBytes sums the size of those distinct filesystems (secondary information).
	TotalBytes uint64
	State      sysinfo.StateUsage
	StateDisk  *sysinfo.Disk
}

// fsKey identifies the filesystem of a space: the identity recorded at creation, else the root itself.
func fsKey(sp domain.Space) string {
	if sp.FsID != "" {
		return "fs:" + sp.FsID
	}
	return "root:" + sp.Root
}

// spaceUsage returns the index sums of a space, cached for usageTTL.
func (s *Service) spaceUsage(ctx context.Context, sp domain.Space) (domain.SpaceUsage, bool) {
	if s.cfg.Nodes == nil {
		return domain.SpaceUsage{}, false
	}
	now := s.cfg.Now()
	s.usageMu.Lock()
	c, ok := s.usageCache[sp.ID]
	s.usageMu.Unlock()
	if ok && now.Sub(c.at) < usageTTL {
		return c.usage, true
	}
	ns, err := s.cfg.Nodes.For(ctx, sp)
	if err != nil {
		s.cfg.Log.Debug("space index unavailable", "space_id", sp.ID, "err", err)
		return domain.SpaceUsage{}, false
	}
	u, err := ns.Usage(ctx)
	if err != nil {
		s.cfg.Log.Debug("space usage unavailable", "space_id", sp.ID, "err", err)
		return domain.SpaceUsage{}, false
	}
	s.usageMu.Lock()
	s.usageCache[sp.ID] = cachedUsage{usage: u, at: now}
	s.usageMu.Unlock()
	return u, true
}

// Storage reports what each space holds (from its index, without walking the disk), the free space of the
// filesystems and, when withState is set, the state directory (cached for a minute; the sidebar gauge only
// needs the first two).
func (s *Service) Storage(ctx context.Context, withState bool) (StorageReport, error) {
	spaces, err := s.cfg.Spaces.List(ctx)
	if err != nil {
		return StorageReport{}, fmt.Errorf("list spaces: %w", err)
	}
	var rep StorageReport
	seen := map[string]int{} // filesystem key -> index of its first space
	for _, sp := range spaces {
		sd := SpaceDisk{SpaceID: sp.ID, SpaceName: sp.Name, Root: sp.Root}
		sd.Usage, sd.UsageKnown = s.spaceUsage(ctx, sp)
		if sd.UsageKnown {
			rep.UsedBytes += uint64(max(sd.Usage.Total(), 0))
		}
		disk, derr := s.cfg.Disk(sp.Root)
		if derr != nil {
			sd.Err = "the disk is not reachable"
			s.cfg.Log.Debug("disk usage unavailable", "space_id", sp.ID, "err", derr)
		} else {
			sd.Disk = disk
			k := fsKey(sp)
			if first, ok := seen[k]; ok {
				sd.Shared = true
				rep.Spaces[first].Shared = true
			} else {
				seen[k] = len(rep.Spaces)
				rep.TotalBytes += disk.Total
				rep.FreeBytes += min(disk.Free, disk.Total)
			}
		}
		rep.Spaces = append(rep.Spaces, sd)
	}
	if withState {
		rep.State = s.state.Usage(ctx)
	}
	if d, err := s.cfg.Disk(s.cfg.StateDir); err == nil {
		rep.StateDisk = &d
	}
	return rep, nil
}

// ClearThumbnails empties the thumbnail cache.
func (s *Service) ClearThumbnails(ctx context.Context) (files int, bytes int64, err error) {
	if s.cfg.Media == nil {
		return 0, 0, nil
	}
	files, bytes, err = s.cfg.Media.ClearCache()
	s.state.Invalidate()
	if err != nil {
		return files, bytes, fmt.Errorf("clear thumbnail cache: %w", err)
	}
	return files, bytes, nil
}

// CleanupThumbnails deletes the cached thumbnails that no file of any space needs any more.
func (s *Service) CleanupThumbnails(ctx context.Context) (media.GCReport, error) {
	if s.cfg.Media == nil {
		return media.GCReport{}, nil
	}
	rep, err := s.cfg.Media.CollectGarbage(ctx)
	s.state.Invalidate()
	if err != nil {
		return rep, fmt.Errorf("clean up thumbnail cache: %w", err)
	}
	return rep, nil
}

// Alert is a condition that needs the owner's attention.
type Alert struct {
	// ID is stable for a given condition ("tool.ffmpeg", "disk.<space>", "space.<id>").
	ID       string
	Severity string
	Message  string
	// Code is the stable, translatable identifier of the message ("tool.missing") and Params its values; Message is
	// the English fallback.
	Code   string
	Params map[string]any
	// Tab is the settings tab that explains it.
	Tab string
}

// Worker is the state of one background activity.
type Worker struct {
	ID, Label       string
	Queued, Running int
	Failed          int
	LastError       string
}

// SystemReport is the answer of System.
type SystemReport struct {
	Started   time.Time
	Uptime    time.Duration
	GoVersion string
	OS, Arch  string
	CPUs      int
	Tools     []sysinfo.Tool
	Workers   []Worker
	Alerts    []Alert
}

// System reports the installation, the tools, the workers and the alerts.
func (s *Service) System(ctx context.Context) (SystemReport, error) {
	now := s.cfg.Now()
	rep := SystemReport{
		Started: s.cfg.Started, Uptime: now.Sub(s.cfg.Started).Truncate(time.Second), GoVersion: runtime.Version(),
		OS: runtime.GOOS, Arch: runtime.GOARCH, CPUs: runtime.NumCPU(), Tools: s.cfg.Tools.Tools(ctx),
	}
	diags, err := s.Spaces(ctx)
	if err != nil {
		return SystemReport{}, err
	}
	if s.cfg.Media != nil {
		st := s.cfg.Media.Status()
		rep.Workers = append(rep.Workers, Worker{ID: "thumbnails", Label: "Thumbnails", Queued: st.Queued, Running: st.Running, Failed: st.Failed, LastError: st.LastError})
	}
	if s.cfg.Text != nil {
		st := s.cfg.Text.Status()
		w := Worker{ID: "documents", Label: "Document text", Failed: st.Failed, LastError: st.LastError}
		if st.Working {
			w.Running = 1
		}
		rep.Workers = append(rep.Workers, w)
	}
	if s.cfg.Dedup != nil {
		sum := s.cfg.Dedup.Summary()
		w := Worker{ID: "duplicates", Label: "Duplicates", Queued: sum.PendingFingerprints}
		if sum.Working {
			w.Running = 1
		}
		rep.Workers = append(rep.Workers, w)
	}
	scans := Worker{ID: "scans", Label: "Scans"}
	for _, d := range diags {
		if d.Scan.Running {
			scans.Running++
		}
		if d.Scan.LastError != "" {
			scans.Failed++
			scans.LastError = d.Scan.LastError
		}
	}
	rep.Workers = append(rep.Workers, scans)
	rep.Alerts = s.alerts(ctx, rep.Tools, diags)
	return rep, nil
}

// Alerts returns the current alerts: a missing tool, a nearly full disk, a space that is not available.
func (s *Service) Alerts(ctx context.Context) ([]Alert, error) {
	diags, err := s.Spaces(ctx)
	if err != nil {
		return nil, err
	}
	return s.alerts(ctx, s.cfg.Tools.Tools(ctx), diags), nil
}

func (s *Service) alerts(ctx context.Context, tools []sysinfo.Tool, diags []SpaceDiag) []Alert {
	var out []Alert
	if s.cfg.Extra != nil {
		out = append(out, s.cfg.Extra(ctx)...)
	}
	for _, t := range tools {
		if !t.Found {
			out = append(out, Alert{
				ID: "tool." + t.Name, Severity: SeverityWarning, Tab: "system", Code: "tool.missing",
				Params:  map[string]any{"tool": t.Name, "feature": lowerFirst(t.Enables)},
				Message: fmt.Sprintf("%s is not installed. This turns off: %s.", t.Name, lowerFirst(t.Enables)),
			})
		}
	}
	seen := map[string]bool{}
	for _, d := range diags {
		sp := d.Space
		switch {
		case sp.Status == domain.SpaceOffline || !d.Mounted:
			out = append(out, Alert{ID: "space." + sp.ID, Severity: SeverityCritical, Tab: "spaces",
				Code: "space.offline", Params: map[string]any{"space": sp.Name},
				Message: fmt.Sprintf("Space %q is offline: its folder cannot be reached.", sp.Name)})
			continue
		case sp.Status == domain.SpaceSuspended:
			out = append(out, Alert{ID: "space." + sp.ID, Severity: SeverityCritical, Tab: "spaces",
				Code: "space.suspended", Params: map[string]any{"space": sp.Name},
				Message: fmt.Sprintf("Space %q is suspended: many files disappeared and need your confirmation.", sp.Name)})
		}
		k := fsKey(sp)
		if seen[k] {
			continue
		}
		seen[k] = true
		disk, err := s.cfg.Disk(sp.Root)
		if err != nil {
			continue
		}
		if pct := disk.UsedPercent(); pct >= DiskAlertPercent {
			out = append(out, Alert{ID: "disk." + sp.ID, Severity: SeverityWarning, Tab: "storage",
				Code: "disk.full", Params: map[string]any{"space": sp.Name, "percent": int(math.Round(pct))},
				Message: fmt.Sprintf("The disk of space %q is %.0f%% full.", sp.Name, pct)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity == SeverityCritical && out[j].Severity != SeverityCritical })
	return out
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]|0x20) + s[1:]
}
