package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"e-drive/internal/domain"
)

// settingsKey is the row of the settings table that holds the backup configuration (one JSON document).
const settingsKey = "backup.config"

// Destination types.
const (
	DestLocal = "local"
	DestSSH   = "ssh"
)

// Bounds of the numeric settings.
const (
	MinCopies, MaxCopies = 1, 60
	MaxDaily, MaxWeekly  = 60, 52
	MaxMonthly           = 60
	DefaultCopies        = 7
	DefaultDaily         = 7
	DefaultWeekly        = 4
	DefaultMonthly       = 6
	DefaultHour          = 3
	DefaultSSHPort       = 22
	dbCopyHour           = 2 // the nightly copy of the databases, local time
	staleAfter           = 48 * time.Hour
	keepRuns             = 100
)

// Config is the editable backup configuration. The zero value is not valid; use DefaultConfig.
type Config struct {
	// Enabled turns the integrated rsync backup on. The database copies do not depend on it.
	Enabled   bool      `json:"enabled"`
	EnabledAt time.Time `json:"enabled_at"`
	Dest      string    `json:"dest"` // DestLocal or DestSSH; "" until configured
	Path      string    `json:"path"` // directory of the destination (on the remote machine for SSH)
	Host      string    `json:"host"`
	User      string    `json:"user"`
	Port      int       `json:"port"`
	// ExcludedSpaces are the ids of the spaces that are not backed up; a space created later is included.
	ExcludedSpaces []string `json:"excluded_spaces"`
	// Hour is the hour of the day (local time) at which the daily backup starts.
	Hour        int `json:"hour"`
	KeepDaily   int `json:"keep_daily"`
	KeepWeekly  int `json:"keep_weekly"`
	KeepMonthly int `json:"keep_monthly"`
	// DBCopies is how many nightly copies of the databases are kept.
	DBCopies int `json:"db_copies"`
}

// DefaultConfig is the configuration of a fresh instance: nothing enabled, 7 copies, 7 daily / 4 weekly / 6 monthly
// snapshots at 03:00.
func DefaultConfig() Config {
	return Config{
		Port: DefaultSSHPort, Hour: DefaultHour, KeepDaily: DefaultDaily, KeepWeekly: DefaultWeekly,
		KeepMonthly: DefaultMonthly, DBCopies: DefaultCopies, ExcludedSpaces: []string{},
	}
}

// Policy is the retention of the configuration.
func (c Config) Policy() Policy { return Policy{c.KeepDaily, c.KeepWeekly, c.KeepMonthly} }

// SpaceIncluded reports whether the space is part of the backup.
func (c Config) SpaceIncluded(id string) bool { return !slices.Contains(c.ExcludedSpaces, id) }

func bound(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return invalid("%s must be between %d and %d", name, lo, hi)
	}
	return nil
}

// Validate checks the bounds and the destination. A destination is required, and complete, only when the backup
// is enabled; a partly filled one that is typed in is still checked.
func (c *Config) Validate() error {
	if err := bound("hour", c.Hour, 0, 23); err != nil {
		return err
	}
	if err := bound("daily snapshots", c.KeepDaily, 1, MaxDaily); err != nil {
		return err
	}
	if err := bound("weekly snapshots", c.KeepWeekly, 0, MaxWeekly); err != nil {
		return err
	}
	if err := bound("monthly snapshots", c.KeepMonthly, 0, MaxMonthly); err != nil {
		return err
	}
	if err := bound("database copies", c.DBCopies, MinCopies, MaxCopies); err != nil {
		return err
	}
	for _, id := range c.ExcludedSpaces {
		if err := ValidateID(id); err != nil {
			return err
		}
	}
	switch c.Dest {
	case "":
		if c.Enabled {
			return invalid("choose where to back up to")
		}
		return nil
	case DestLocal:
		p, err := ValidateLocalPath(c.Path)
		if err != nil {
			return err
		}
		c.Path = p
	case DestSSH:
		if err := ValidateHost(c.Host); err != nil {
			return err
		}
		if err := ValidateUser(c.User); err != nil {
			return err
		}
		if err := bound("port", c.Port, 1, 65535); err != nil {
			return err
		}
		p, err := ValidateRemotePath(c.Path)
		if err != nil {
			return err
		}
		c.Path = p
	default:
		return invalid("unknown destination type %q", c.Dest)
	}
	return nil
}

// LoadConfig reads the configuration; a missing or unreadable one gives the defaults.
func (s *Service) LoadConfig(ctx context.Context) (Config, error) {
	cfg := DefaultConfig()
	all, err := s.cfg.Settings.ListSettings(ctx)
	if err != nil {
		return cfg, fmt.Errorf("load backup config: %w", err)
	}
	raw, ok := all[settingsKey]
	if !ok {
		return cfg, nil
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		s.cfg.Log.Warn("ignoring unreadable backup configuration", "err", err)
		return DefaultConfig(), nil
	}
	if cfg.ExcludedSpaces == nil {
		cfg.ExcludedSpaces = []string{}
	}
	if err := cfg.Validate(); err != nil { // edited by hand: do not run a backup from a doubtful destination
		s.cfg.Log.Warn("stored backup configuration is invalid, backup disabled", "err", err)
		cfg.Enabled = false
	}
	return cfg, nil
}

func (s *Service) saveConfig(ctx context.Context, cfg Config) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.cfg.Settings.SetSetting(ctx, settingsKey, string(b))
}

// Change is the outcome of SetConfig.
type Change struct{ Old, New Config }

// SetConfig validates and stores a new configuration. Enabling needs rsync (and ssh for a remote destination)
// and, for SSH, an accepted host key.
func (s *Service) SetConfig(ctx context.Context, next Config) (Change, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	old, err := s.LoadConfig(ctx)
	if err != nil {
		return Change{}, err
	}
	next.EnabledAt = old.EnabledAt
	if next.ExcludedSpaces == nil {
		next.ExcludedSpaces = []string{}
	}
	if err := next.Validate(); err != nil {
		return Change{}, err
	}
	if next.Enabled {
		if err := s.checkCanEnable(ctx, next); err != nil {
			return Change{}, err
		}
		if !old.Enabled {
			next.EnabledAt = s.cfg.Now().UTC()
		}
	}
	if err := s.saveConfig(ctx, next); err != nil {
		return Change{}, err
	}
	return Change{Old: old, New: next}, nil
}

func (s *Service) checkCanEnable(ctx context.Context, c Config) error {
	tools := map[string]bool{}
	for _, t := range s.cfg.Tools.Optional(ctx) {
		tools[t.Name] = t.Found
	}
	if !tools["rsync"] {
		return fmt.Errorf("rsync is not installed on this machine: %w", domain.ErrConflict)
	}
	if c.Dest != DestSSH {
		return nil
	}
	if !tools["ssh"] {
		return fmt.Errorf("ssh is not installed on this machine: %w", domain.ErrConflict)
	}
	if s.hostKeyState(c.Host, c.Port) != HostTrusted {
		return fmt.Errorf("test the connection and accept the host key of %s first: %w", c.Host, domain.ErrConflict)
	}
	return nil
}
