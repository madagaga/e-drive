package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // driver "sqlite"

	"e-drive/internal/domain"
)

// DBCopyLayout is the time layout of the name of a database copy (UTC): 2026-12-08T020000Z.
const DBCopyLayout = "2006-01-02T150405Z"

const tmpSuffix = ".tmp"

// DBCopy is one set of consistent copies of the databases: system.db and <space id>.db.
type DBCopy struct {
	Name  string
	At    time.Time
	Size  int64
	Files []string // file names, system.db first
}

func dbCopiesDir(stateDir string) string { return filepath.Join(stateDir, "backups", "db") }

// ListDBCopies returns the copies in a state directory, newest first. Unfinished copies (.tmp) are ignored.
func ListDBCopies(stateDir string) ([]DBCopy, error) {
	des, err := os.ReadDir(dbCopiesDir(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list database copies: %w", err)
	}
	var out []DBCopy
	for _, de := range des {
		at, err := time.Parse(DBCopyLayout, de.Name())
		if err != nil || !de.IsDir() {
			continue
		}
		c := DBCopy{Name: de.Name(), At: at}
		files, _ := os.ReadDir(filepath.Join(dbCopiesDir(stateDir), de.Name()))
		for _, f := range files {
			if fi, err := f.Info(); err == nil && fi.Mode().IsRegular() && strings.HasSuffix(f.Name(), ".db") {
				c.Files = append(c.Files, f.Name())
				c.Size += fi.Size()
			}
		}
		sort.Slice(c.Files, func(i, j int) bool {
			if (c.Files[i] == "system.db") != (c.Files[j] == "system.db") {
				return c.Files[i] == "system.db"
			}
			return c.Files[i] < c.Files[j]
		})
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// vacuumInto writes a consistent copy of the database src to dst. VACUUM INTO reads inside one transaction: in
// WAL mode the writers of the server go on meanwhile and the copy shows the state at its start.
func vacuumInto(ctx context.Context, src, dst string) error {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(30000)")
	db, err := sql.Open("sqlite", src+"?"+q.Encode())
	if err != nil {
		return fmt.Errorf("open %s: %w", filepath.Base(src), err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, dst); err != nil {
		return fmt.Errorf("copy %s: %w", filepath.Base(src), err)
	}
	return nil
}

// copyDatabases makes a new copy of the system database and of every space database. A space that is offline, or
// whose database does not exist yet, is skipped. The copy is written to a temporary folder that is renamed when it
// is complete, then the oldest copies beyond keep are removed.
func (s *Service) copyDatabases(ctx context.Context, keep int, phase func(string)) (DBCopy, []string, error) {
	spaces, err := s.cfg.Spaces.List(ctx)
	if err != nil {
		return DBCopy{}, nil, fmt.Errorf("list spaces: %w", err)
	}
	base := dbCopiesDir(s.cfg.StateDir)
	if err := os.MkdirAll(base, 0o750); err != nil {
		return DBCopy{}, nil, fmt.Errorf("create copies folder: %w", err)
	}
	s.cleanTemp(base)
	name := s.cfg.Now().UTC().Format(DBCopyLayout)
	tmp := filepath.Join(base, name+tmpSuffix)
	if err := os.Mkdir(tmp, 0o750); err != nil {
		return DBCopy{}, nil, fmt.Errorf("create copy folder: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(tmp)
		}
	}()
	var skipped []string
	if phase != nil {
		phase("system")
	}
	if err := vacuumInto(ctx, filepath.Join(s.cfg.StateDir, "system.db"), filepath.Join(tmp, "system.db")); err != nil {
		return DBCopy{}, nil, err
	}
	for _, sp := range spaces {
		if err := ValidateID(sp.ID); err != nil {
			continue
		}
		if sp.Status == domain.SpaceOffline {
			skipped = append(skipped, fmt.Sprintf("space %q is offline", sp.Name))
			continue
		}
		if _, err := os.Stat(sp.DBPath); err != nil {
			skipped = append(skipped, fmt.Sprintf("space %q has no database yet", sp.Name))
			continue
		}
		if phase != nil {
			phase(sp.Name)
		}
		if err := vacuumInto(ctx, sp.DBPath, filepath.Join(tmp, sp.ID+".db")); err != nil {
			return DBCopy{}, nil, err
		}
	}
	if err := os.Rename(tmp, filepath.Join(base, name)); err != nil {
		return DBCopy{}, nil, fmt.Errorf("finish copy: %w", err)
	}
	ok = true
	s.pruneDBCopies(keep)
	copies, _ := ListDBCopies(s.cfg.StateDir)
	for _, c := range copies {
		if c.Name == name {
			return c, skipped, nil
		}
	}
	return DBCopy{Name: name}, skipped, nil
}

// cleanTemp removes the leftovers of copies that did not finish (a crash).
func (s *Service) cleanTemp(base string) {
	des, _ := os.ReadDir(base)
	for _, de := range des {
		if strings.HasSuffix(de.Name(), tmpSuffix) {
			_ = os.RemoveAll(filepath.Join(base, de.Name()))
		}
	}
}

func (s *Service) pruneDBCopies(keep int) {
	copies, err := ListDBCopies(s.cfg.StateDir)
	if err != nil {
		return
	}
	for i := keep; i < len(copies); i++ {
		if err := os.RemoveAll(filepath.Join(dbCopiesDir(s.cfg.StateDir), copies[i].Name)); err != nil {
			s.cfg.Log.Warn("cannot remove an old database copy", "copy", copies[i].Name, "err", err)
		}
	}
}
