package space

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Mount is a folder at the top of the data directory that can be adopted as a space.
type Mount struct {
	Name    string // folder name, usable as the root when creating a space
	Path    string // absolute path as seen by the server
	SpaceID string // space already using it, empty if free
}

// Mounts lists the folders (or links to folders) directly under the data directory.
func (s *Service) Mounts(ctx context.Context) ([]Mount, error) {
	entries, err := os.ReadDir(s.cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("read data dir: %w", err)
	}
	spaces, err := s.cfg.Spaces.ListSpaces(ctx)
	if err != nil {
		return nil, fmt.Errorf("list spaces: %w", err)
	}
	absData, err := filepath.Abs(s.cfg.DataDir)
	if err != nil {
		return nil, err
	}
	out := []Mount{}
	for _, e := range entries {
		p := filepath.Join(absData, e.Name())
		fi, err := os.Stat(p) // follows links: a junction or symlink to a folder counts
		if err != nil || !fi.IsDir() {
			continue
		}
		m := Mount{Name: e.Name(), Path: p}
		if real, err := resolveDir(p); err == nil {
			for _, sp := range spaces {
				if sp.Root == real || isWithin(sp.Root, real) || isWithin(real, sp.Root) {
					m.SpaceID = sp.ID
					break
				}
			}
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
