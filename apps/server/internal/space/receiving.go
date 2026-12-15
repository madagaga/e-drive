package space

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"e-drive/internal/domain"
	"e-drive/internal/scan"
	"e-drive/internal/storage"
	"e-drive/internal/sysinfo"
)

// The receiving folder ("To sort") is an opt-in feature, off by default. When it is on, the instance has exactly one
// such folder, somewhere in a space (a folder, or the root of a dedicated space). It receives what has no other
// destination (the uploads of a phone that names none) and whatever the user drops there to deal with later; the
// inbox, with its suggestions, applies to that folder and nothing else. See inbox.go.
//
// The setting lives in the system database (table settings, one JSON value). Turning the feature off keeps the
// location, so that turning it on again is one click, and touches nothing on disk: the folder is an ordinary
// folder again.

const receivingKey = domain.SettingReceivingFolder

// ReceivingConfig is the stored setting.
type ReceivingConfig struct {
	Enabled bool   `json:"enabled"`
	SpaceID string `json:"space_id"`
	// Path is the logical path of the folder in the space ("" is the root of the space).
	Path string `json:"path"`
	// IncludeSubfolders makes the subfolders of the folder part of the inbox: each is proposed as one unit, which
	// can be expanded. Without it only the loose files of the folder are sorted.
	IncludeSubfolders bool `json:"include_subfolders"`
}

// Why the receiving folder cannot take uploads right now (ReceivingInfo.Problem).
const (
	ReceivingProblemOffline  = "offline"   // its space is offline, suspended or gone
	ReceivingProblemReadOnly = "read_only" // its space refuses changes
)

// ProposedSpace is the space offered when the feature is enabled: writable, online, with the most free room.
type ProposedSpace struct {
	ID        string
	Name      string
	FreeBytes int64
}

// ReceivingInfo is the setting with what the user needs to see about it.
type ReceivingInfo struct {
	ReceivingConfig
	SpaceName string // "" when the space is gone
	// Problem is why uploads would be refused now ("" when none or when the feature is off).
	Problem string
	// Pending is the number of entries waiting to be sorted (0 when the feature is off or the space unreadable).
	Pending int
	// Proposed is the space to offer when the user turns the feature on; nil when no space qualifies.
	Proposed *ProposedSpace
}

func (s *Service) receivingStore() (domain.SettingsStore, error) {
	if s.cfg.Settings == nil {
		return nil, fmt.Errorf("the receiving folder is not available: %w", domain.ErrInvalid)
	}
	return s.cfg.Settings, nil
}

// receivingConfig reads the stored setting (the zero value, disabled, when none was ever saved).
func (s *Service) receivingConfig(ctx context.Context) (ReceivingConfig, error) {
	var cfg ReceivingConfig
	store, err := s.receivingStore()
	if err != nil {
		return cfg, nil // a service without settings has no receiving folder
	}
	all, err := store.ListSettings(ctx)
	if err != nil {
		return cfg, err
	}
	if v, ok := all[receivingKey]; ok {
		if err := json.Unmarshal([]byte(v), &cfg); err != nil {
			s.cfg.Log.Warn("ignoring an unreadable receiving folder setting", "err", err)
			return ReceivingConfig{}, nil
		}
	}
	return cfg, nil
}

// ReceivingFolder returns the setting and its state.
func (s *Service) ReceivingFolder(ctx context.Context) (ReceivingInfo, error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return ReceivingInfo{}, err
	}
	info := ReceivingInfo{ReceivingConfig: cfg}
	if cfg.SpaceID != "" {
		if sp, err := s.cfg.Spaces.GetSpace(ctx, cfg.SpaceID); err == nil {
			info.SpaceName = sp.Name
			if cfg.Enabled {
				info.Problem = s.receivingProblem(ctx, sp)
			}
		} else if cfg.Enabled && errors.Is(err, domain.ErrNotFound) {
			info.Problem = ReceivingProblemOffline
		} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return ReceivingInfo{}, err
		}
	}
	if cfg.Enabled && info.Problem == "" {
		if n, err := s.InboxCount(ctx); err == nil {
			info.Pending = n
		}
	}
	info.Proposed = s.proposeSpace(ctx)
	return info, nil
}

func (s *Service) receivingProblem(ctx context.Context, sp domain.Space) string {
	sp = s.withMount(ctx, sp)
	switch {
	case sp.Status != domain.SpaceActive:
		return ReceivingProblemOffline
	case sp.IsReadOnly():
		return ReceivingProblemReadOnly
	}
	return ""
}

// proposeSpace picks the writable, online space with the most free room.
func (s *Service) proposeSpace(ctx context.Context) *ProposedSpace {
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil
	}
	var best *ProposedSpace
	for _, sp := range spaces {
		if s.receivingProblem(ctx, sp) != "" {
			continue
		}
		d, err := sysinfo.DiskUsage(sp.Root)
		if err != nil {
			continue
		}
		if best == nil || int64(d.Free) > best.FreeBytes {
			best = &ProposedSpace{ID: sp.ID, Name: sp.Name, FreeBytes: int64(d.Free)}
		}
	}
	return best
}

// SetReceivingFolder turns the feature on at the given place or off. Turning it on checks the space (online,
// writable) and creates the folder when it does not exist; the root of a space is accepted. Turning it off keeps the
// place and changes nothing on disk. The returned info is the new state.
func (s *Service) SetReceivingFolder(ctx context.Context, req ReceivingConfig) (ReceivingInfo, error) {
	store, err := s.receivingStore()
	if err != nil {
		return ReceivingInfo{}, err
	}
	cur, err := s.receivingConfig(ctx)
	if err != nil {
		return ReceivingInfo{}, err
	}
	next := cur
	next.IncludeSubfolders = req.IncludeSubfolders
	if req.Enabled {
		p, err := NormalizePath(req.Path)
		if err != nil {
			return ReceivingInfo{}, err
		}
		if reserved(p) {
			return ReceivingInfo{}, fmt.Errorf("the %s folder is reserved: %w", scan.VaultDir, domain.ErrInvalid)
		}
		if req.SpaceID == "" {
			return ReceivingInfo{}, fmt.Errorf("space_id is required: %w", domain.ErrInvalid)
		}
		if err := s.ensureFolder(ctx, req.SpaceID, p); err != nil {
			return ReceivingInfo{}, err
		}
		next.Enabled, next.SpaceID, next.Path = true, req.SpaceID, p
	} else {
		next.Enabled = false
	}
	b, err := json.Marshal(next)
	if err != nil {
		return ReceivingInfo{}, err
	}
	if err := store.SetSetting(ctx, receivingKey, string(b)); err != nil {
		return ReceivingInfo{}, err
	}
	s.cfg.Log.Info("receiving folder setting changed", "enabled", next.Enabled, "space_id", next.SpaceID, "path", next.Path)
	return s.ReceivingFolder(ctx)
}

// ensureFolder checks that the space takes changes and that the folder at p exists in it, creating the missing
// folders of the path. A file in the way is domain.ErrInvalid.
func (s *Service) ensureFolder(ctx context.Context, spaceID, p string) error {
	_, drv, _, err := s.openWritable(ctx, spaceID)
	if err != nil {
		return err
	}
	obj, err := drv.Stat(ctx, p)
	switch {
	case err == nil && !obj.IsDir:
		return fmt.Errorf("%q is a file, not a folder: %w", p, domain.ErrInvalid)
	case err == nil:
		return nil
	case !storage.IsNotFound(err):
		return err
	}
	parent := ""
	for _, seg := range strings.Split(p, "/") {
		if _, err := s.Mkdir(ctx, spaceID, parent, seg, false); err != nil && (!errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrCaseCollision)) {
			return err
		}
		parent = path.Join(parent, seg)
	}
	return nil
}

// ReceivingTarget returns where an upload that names no destination goes: the receiving folder. It fails with
// domain.ErrReceivingDisabled when the feature is off, domain.ErrReceivingOffline when the space cannot be reached
// (nothing is written, the client keeps the file and retries) and domain.ErrReadOnly when it refuses changes. The
// folder is created again when someone deleted it.
func (s *Service) ReceivingTarget(ctx context.Context) (spaceID, folder string, err error) {
	cfg, err := s.receivingConfig(ctx)
	if err != nil {
		return "", "", err
	}
	if !cfg.Enabled {
		return "", "", domain.ErrReceivingDisabled
	}
	if err := s.ensureFolder(ctx, cfg.SpaceID, cfg.Path); err != nil {
		if errors.Is(err, domain.ErrOffline) || errors.Is(err, domain.ErrNotFound) {
			return "", "", fmt.Errorf("%w: %w", domain.ErrReceivingOffline, err)
		}
		return "", "", err
	}
	return cfg.SpaceID, cfg.Path, nil
}
