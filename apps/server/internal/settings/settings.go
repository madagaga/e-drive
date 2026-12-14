// Package settings holds the instance settings that can be edited while the server runs.
//
// Precedence of a value: the environment variable, when set, wins and locks the setting; else the value stored in
// the system database; else the default. Changes apply at once: the services read the effective value through
// the getters of Service every time they need it, they never keep a copy.
package settings

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"e-drive/internal/domain"
)

// Keys of the editable settings.
const (
	KeyMaxUploadSize   = "max_upload_size"
	KeyMiniScan        = "miniscan"
	KeyScanInterval    = "scan_interval"
	KeyScanStableAfter = "scan_stable_after"
	KeyLinkMaxDays     = "link_max_days"
	KeyAuditRetention  = "audit_retention"
	KeyUpdateCheck     = "update_check"
	// KeySimilarThreshold is the similarity, in percent, from which two pictures are grouped as similar.
	KeySimilarThreshold = "similar_threshold"
)

// Kinds of values, which tell the client how to present them.
const (
	KindBytes   = "bytes"   // integer number of bytes
	KindSeconds = "seconds" // integer number of seconds
	KindDays    = "days"    // integer number of days
	KindBool    = "bool"    // "true" or "false"
	KindPercent = "percent" // integer percentage
)

// Sources of an effective value.
const (
	SourceEnv     = "env"
	SourceStored  = "stored"
	SourceDefault = "default"
)

// Absolute bounds of the values.
const (
	MinUploadSize int64 = 1 << 20 // 1 MiB
	MaxUploadSize int64 = 1 << 50 // 1 PiB
	maxInterval         = 365 * 24 * 3600
	minInterval         = 60
	maxStable           = 3600
	maxRetention        = 10 * 365 * 24 * 3600
	minRetention        = 24 * 3600
)

// Errors, all matching a domain error so that the HTTP layer maps them to a status.
var (
	// ErrUnknownKey matches domain.ErrNotFound.
	ErrUnknownKey = fmt.Errorf("unknown setting: %w", domain.ErrNotFound)
	// ErrLocked matches domain.ErrConflict: an environment variable sets the value.
	ErrLocked = fmt.Errorf("setting is set by an environment variable: %w", domain.ErrConflict)
)

// Values are the effective settings, as the services consume them.
type Values struct {
	MaxUploadSize   int64
	MiniScan        bool
	ScanInterval    time.Duration
	ScanStableAfter time.Duration
	LinkMaxDays     int
	AuditRetention  time.Duration
	UpdateCheck     bool
	// SimilarThreshold is the default similarity threshold in percent (DefaultSimilarThreshold when 0).
	SimilarThreshold int
}

// DefaultSimilarThreshold is the similarity that domain.DefaultSimilarDistance stands for.
var DefaultSimilarThreshold = domain.SimilarityPercent(domain.DefaultSimilarDistance)

// maxSimilarThreshold is the highest threshold offered (above it only near-identical files match).
const maxSimilarThreshold = 98

// def describes one setting.
type def struct {
	key, env, label, desc, kind string
	min, max                    int64 // bounds of the integer value (unused for bool)
	// zeroOK says that 0 is accepted although it is under min (0 = disabled / forever).
	zeroOK bool
}

var defs = []def{
	{key: KeyMaxUploadSize, env: "EDRIVE_MAX_UPLOAD_SIZE", kind: KindBytes, min: MinUploadSize, max: MaxUploadSize,
		label: "Maximum upload size", desc: "Largest file the web and mobile uploads accept."},
	{key: KeyMiniScan, env: "EDRIVE_MINISCAN", kind: KindBool,
		label: "Refresh folders when opened", desc: "Reconcile a folder with the disk each time it is opened (the mini-scan)."},
	{key: KeyScanInterval, env: "EDRIVE_SCAN_INTERVAL", kind: KindSeconds, min: minInterval, max: maxInterval, zeroOK: true,
		label: "Scan interval of new spaces", desc: "How often a space created from now on is scanned in full; 0 disables the periodic scan. Existing spaces keep their own interval."},
	{key: KeyScanStableAfter, env: "EDRIVE_SCAN_STABLE_AFTER", kind: KindSeconds, min: 0, max: maxStable,
		label: "Wait before indexing a file", desc: "Scans skip files modified more recently than this, so that files still being written are not indexed half done; 0 turns it off."},
	{key: KeyLinkMaxDays, env: "EDRIVE_LINK_MAX_DAYS", kind: KindDays, min: 1, max: 3650,
		label: "Longest link validity", desc: "A public link cannot be valid for more than this many days."},
	{key: KeyAuditRetention, env: "EDRIVE_AUDIT_RETENTION", kind: KindSeconds, min: minRetention, max: maxRetention, zeroOK: true,
		label: "Activity retention", desc: "How long activity events are kept; 0 keeps them forever."},
	{key: KeySimilarThreshold, kind: KindPercent, min: int64(domain.MinSimilarPercent), max: maxSimilarThreshold,
		label: "Similarity of similar pictures", desc: "How alike two pictures must be to be listed together as similar in Duplicates. A higher value finds fewer, closer pictures; a lower one groups more loosely. Changing it recomputes the similar groups; exact copies are not affected."},
	{key: KeyUpdateCheck, env: "EDRIVE_UPDATE_CHECK", kind: KindBool,
		label: "Check for updates", desc: "Ask GitHub once a day whether a new release exists. Only the request itself is sent. The Check now button works either way."},
}

func find(key string) (def, bool) {
	for _, d := range defs {
		if d.key == key {
			return d, true
		}
	}
	return def{}, false
}

// Config groups the dependencies of Service.
type Config struct {
	Store domain.SettingsStore
	// Defaults are the values used when neither the environment nor the database sets one. When the environment
	// sets a value they hold it (config.Load parsed it).
	Defaults Values
	// EnvSet names the environment variables that were set (config.Config.EnvSet); their settings are locked.
	EnvSet map[string]bool
	Log    *slog.Logger
}

// Service resolves and edits the settings. It is safe for concurrent use.
type Service struct {
	cfg Config

	mu       sync.RWMutex
	stored   map[string]string // validated stored values, by key
	onChange []func(Change)
}

// New loads the stored values. A stored value that no longer validates (edited by hand, bounds changed) is
// ignored with a warning rather than refusing to start.
func New(ctx context.Context, cfg Config) (*Service, error) {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	if cfg.Defaults.LinkMaxDays <= 0 { // an unset configuration gets the usual 90 days
		cfg.Defaults.LinkMaxDays = 90
	}
	if cfg.Defaults.SimilarThreshold <= 0 {
		cfg.Defaults.SimilarThreshold = DefaultSimilarThreshold
	}
	s := &Service{cfg: cfg, stored: map[string]string{}}
	if cfg.Store == nil {
		return s, nil
	}
	all, err := cfg.Store.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	for k, v := range all {
		d, ok := find(k)
		if !ok {
			continue
		}
		if _, err := d.parse(v); err != nil {
			cfg.Log.Warn("ignoring invalid stored setting", "key", k, "err", err)
			continue
		}
		s.stored[k] = v
	}
	return s, nil
}

func (d def) locked(env map[string]bool) bool { return env[d.env] }

// parse validates a value and returns it normalized (integers in canonical form, bools as "true" or "false").
func (d def) parse(v string) (string, error) {
	if d.kind == KindBool {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return "", fmt.Errorf("%s must be true or false: %w", d.key, domain.ErrInvalid)
		}
		return strconv.FormatBool(b), nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return "", fmt.Errorf("%s must be a whole number: %w", d.key, domain.ErrInvalid)
	}
	if n == 0 && d.zeroOK || n >= d.min && n <= d.max {
		return strconv.FormatInt(n, 10), nil
	}
	if d.zeroOK {
		return "", fmt.Errorf("%s must be 0 or between %d and %d: %w", d.key, d.min, d.max, domain.ErrInvalid)
	}
	return "", fmt.Errorf("%s must be between %d and %d: %w", d.key, d.min, d.max, domain.ErrInvalid)
}

// defaultOf returns the default of a setting in its string form.
func (s *Service) defaultOf(d def) string {
	v := s.cfg.Defaults
	switch d.key {
	case KeyMaxUploadSize:
		return strconv.FormatInt(v.MaxUploadSize, 10)
	case KeyMiniScan:
		return strconv.FormatBool(v.MiniScan)
	case KeyScanInterval:
		return strconv.FormatInt(int64(v.ScanInterval/time.Second), 10)
	case KeyScanStableAfter:
		return strconv.FormatInt(int64(v.ScanStableAfter/time.Second), 10)
	case KeyLinkMaxDays:
		return strconv.Itoa(v.LinkMaxDays)
	case KeyAuditRetention:
		return strconv.FormatInt(int64(v.AuditRetention/time.Second), 10)
	case KeyUpdateCheck:
		return strconv.FormatBool(v.UpdateCheck)
	case KeySimilarThreshold:
		return strconv.Itoa(v.SimilarThreshold)
	}
	return ""
}

// effective returns the value and where it comes from.
func (s *Service) effective(d def) (value, source string) {
	if d.locked(s.cfg.EnvSet) {
		return s.defaultOf(d), SourceEnv
	}
	s.mu.RLock()
	v, ok := s.stored[d.key]
	s.mu.RUnlock()
	if ok {
		return v, SourceStored
	}
	return s.defaultOf(d), SourceDefault
}

func (s *Service) intOf(key string) int64 {
	d, _ := find(key)
	v, _ := s.effective(d)
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

// MaxUploadSize is the largest accepted upload, in bytes.
func (s *Service) MaxUploadSize() int64 { return s.intOf(KeyMaxUploadSize) }

// MiniScan reports whether a folder is reconciled with the disk when it is opened.
func (s *Service) MiniScan() bool {
	d, _ := find(KeyMiniScan)
	v, _ := s.effective(d)
	return v == "true"
}

// UpdateCheck reports whether the daily check for new releases is on.
func (s *Service) UpdateCheck() bool {
	d, _ := find(KeyUpdateCheck)
	v, _ := s.effective(d)
	return v == "true"
}

// ScanInterval is the periodic scan interval given to new spaces (0 = disabled).
func (s *Service) ScanInterval() time.Duration {
	return time.Duration(s.intOf(KeyScanInterval)) * time.Second
}

// ScanStableAfter is how old a file must be for a scan to index it (0 = off).
func (s *Service) ScanStableAfter() time.Duration {
	return time.Duration(s.intOf(KeyScanStableAfter)) * time.Second
}

// SimilarDistance is the largest Hamming distance of two pictures grouped as similar (from the threshold).
func (s *Service) SimilarDistance() int {
	return domain.SimilarDistanceForPercent(int(s.intOf(KeySimilarThreshold)))
}

// OnChange registers f, called after Set changed the effective value of a setting (not for a no-op).
func (s *Service) OnChange(f func(Change)) {
	s.mu.Lock()
	s.onChange = append(s.onChange, f)
	s.mu.Unlock()
}

func (s *Service) changed(ch Change) {
	if ch.Old == ch.New {
		return
	}
	s.mu.RLock()
	fs := append([]func(Change){}, s.onChange...)
	s.mu.RUnlock()
	for _, f := range fs {
		f(ch)
	}
}

// LinkMaxDays is the longest validity of a public link, in days.
func (s *Service) LinkMaxDays() int { return int(s.intOf(KeyLinkMaxDays)) }

// AuditRetention is how long audit events are kept (0 = forever).
func (s *Service) AuditRetention() time.Duration {
	return time.Duration(s.intOf(KeyAuditRetention)) * time.Second
}

// Param is one setting as the settings page shows it. Numbers are strings in the unit of Kind.
type Param struct {
	Key         string
	Env         string // name of the environment variable that sets (and locks) it
	Label       string
	Description string
	Kind        string
	Value       string // effective value
	Default     string
	Source      string // SourceEnv, SourceStored or SourceDefault
	Locked      bool   // the environment sets it: it cannot be edited here
	Min, Max    string // bounds ("" for a bool)
	ZeroOK      bool   // 0 is accepted although it is under Min
}

// List returns the editable settings with their effective values.
func (s *Service) List() []Param {
	out := make([]Param, 0, len(defs))
	for _, d := range defs {
		v, src := s.effective(d)
		p := Param{
			Key: d.key, Env: d.env, Label: d.label, Description: d.desc, Kind: d.kind, Value: v, Default: s.defaultOf(d),
			Source: src, Locked: src == SourceEnv, ZeroOK: d.zeroOK,
		}
		if d.kind != KindBool {
			p.Min, p.Max = strconv.FormatInt(d.min, 10), strconv.FormatInt(d.max, 10)
		}
		out = append(out, p)
	}
	return out
}

// Change is the outcome of Set: the effective value before and after.
type Change struct {
	Key      string
	Old, New string
}

// Set stores a new value, or reverts to the default when value is empty. It refuses an unknown key
// (ErrUnknownKey), a locked one (ErrLocked) and a value out of bounds (domain.ErrInvalid). The new value is
// effective when Set returns.
func (s *Service) Set(ctx context.Context, key, value string) (Change, error) {
	d, ok := find(key)
	if !ok {
		return Change{}, fmt.Errorf("%q: %w", key, ErrUnknownKey)
	}
	if d.locked(s.cfg.EnvSet) {
		return Change{}, fmt.Errorf("%s (%s): %w", key, d.env, ErrLocked)
	}
	old, _ := s.effective(d)
	if value == "" {
		if s.cfg.Store != nil {
			if err := s.cfg.Store.DeleteSetting(ctx, key); err != nil {
				return Change{}, err
			}
		}
		s.mu.Lock()
		delete(s.stored, key)
		s.mu.Unlock()
		nv, _ := s.effective(d)
		ch := Change{Key: key, Old: old, New: nv}
		s.changed(ch)
		return ch, nil
	}
	norm, err := d.parse(value)
	if err != nil {
		return Change{}, err
	}
	if s.cfg.Store != nil {
		if err := s.cfg.Store.SetSetting(ctx, key, norm); err != nil {
			return Change{}, err
		}
	}
	s.mu.Lock()
	s.stored[key] = norm
	s.mu.Unlock()
	ch := Change{Key: key, Old: old, New: norm}
	s.changed(ch)
	return ch, nil
}
