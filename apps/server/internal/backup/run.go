package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// stateExcludes are left out of the copy of the state directory: caches and temporary files can be rebuilt, the
// databases are copied consistently by copyDatabases (a live file is not), the history of copies would be copied
// again each time, and the private key of the backup must not be stored on the machine it opens.
var stateExcludes = []string{
	"/tmp/", "/cache/", "/backups/", "/backup/",
	"/system.db", "/system.db-wal", "/system.db-shm",
	"/spaces/*.db", "/spaces/*.db-wal", "/spaces/*.db-shm",
}

// StartBackup starts the integrated backup in the background.
func (s *Service) StartBackup(trigger string) error {
	cfg, err := s.LoadConfig(s.base)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return fmt.Errorf("the backup is turned off: %w", domain.ErrConflict)
	}
	ctx, act, err := s.begin(nil, domain.BackupKindRsync, trigger)
	if err != nil {
		return err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.end(act)
		s.execute(ctx, act, cfg)
	}()
	return nil
}

// RunBackup runs the integrated backup now and waits for it (the scheduled and manual runs use StartBackup).
func (s *Service) RunBackup(ctx context.Context, trigger string) (domain.BackupRun, error) {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return domain.BackupRun{}, err
	}
	if !cfg.Enabled {
		return domain.BackupRun{}, fmt.Errorf("the backup is turned off: %w", domain.ErrConflict)
	}
	rctx, act, err := s.begin(ctx, domain.BackupKindRsync, trigger)
	if err != nil {
		return domain.BackupRun{}, err
	}
	defer s.end(act)
	return s.execute(rctx, act, cfg), nil
}

func (s *Service) execute(ctx context.Context, act *activity, cfg Config) domain.BackupRun {
	b, err := s.doBackup(ctx, act, cfg)
	run := domain.BackupRun{Result: resultOf(ctx, err), Snapshot: b.snapshot, Bytes: b.bytes, Error: errText(err)}
	if err == nil && len(b.warnings) > 0 {
		run.Error = noteWarnings + joinMax(b.warnings, 3)
	}
	if run.Result == domain.BackupCanceled {
		run.Error = noteCanceled
	}
	return s.record(ctx, act, run)
}

type backupOutcome struct {
	snapshot string
	bytes    int64
	warnings []string
}

func (s *Service) doBackup(ctx context.Context, act *activity, cfg Config) (out backupOutcome, err error) {
	// 1. A fresh consistent copy of the databases.
	s.report(act, "Copying databases", "", 0)
	copyInfo, skipped, err := s.copyDatabases(ctx, cfg.DBCopies, func(item string) { s.report(act, "", item, -1) })
	if err != nil {
		return out, fmt.Errorf("copy the databases: %w", err)
	}
	out.warnings = append(out.warnings, skipped...)

	// 2. The destination and the previous snapshot.
	s.report(act, "Checking the destination", "", -1)
	dest, err := s.destination(ctx, cfg)
	if err != nil {
		return out, err
	}
	if err := dest.Check(ctx); err != nil {
		return out, fmt.Errorf("destination: %w", err)
	}
	names, err := completeSnapshots(ctx, dest)
	if err != nil {
		return out, err
	}
	prev, err := dest.ReadFile(ctx, "latest")
	if err != nil {
		return out, fmt.Errorf("read the latest marker: %w", err)
	}
	if !contains(names, prev) {
		prev = ""
		if len(names) > 0 {
			prev = names[len(names)-1]
		}
	}
	name := SnapshotName(s.cfg.Now())
	if contains(names, name) {
		return out, fmt.Errorf("snapshot %s already exists: %w", name, domain.ErrConflict)
	}
	partial := "snapshots/" + name + partialSuffix

	// 3. What to copy.
	type source struct {
		label, src, sub string
		excludes        []string
	}
	sources := []source{
		{label: "Databases", src: filepath.Join(dbCopiesDir(s.cfg.StateDir), copyInfo.Name), sub: "db"},
		{label: "State", src: s.cfg.StateDir, sub: "state", excludes: stateExcludes},
	}
	spaces, err := s.cfg.Spaces.List(ctx)
	if err != nil {
		return out, fmt.Errorf("list spaces: %w", err)
	}
	for _, sp := range spaces {
		if !cfg.SpaceIncluded(sp.ID) || ValidateID(sp.ID) != nil {
			continue
		}
		if fi, err := os.Stat(sp.Root); sp.Status == domain.SpaceOffline || err != nil || !fi.IsDir() {
			out.warnings = append(out.warnings, fmt.Sprintf("space %q is offline and was not backed up", sp.Name))
			continue
		}
		sources = append(sources, source{label: "Space " + sp.Name, src: sp.Root, sub: "spaces/" + sp.ID})
	}

	// 4. Copy into the partial snapshot, hard-linking what did not change.
	var transferred int64
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		s.report(act, "Copying", src.label, transferred)
		job := rsyncJob{
			src: filepath.ToSlash(src.src) + "/", dst: dest.Target(partial+"/"+src.sub) + "/", rsh: dest.RSH(), excludes: src.excludes,
		}
		if prev != "" {
			job.linkDest = dest.Abs("snapshots/" + prev + "/" + src.sub)
		}
		var jobTotal int64
		stderr, err := s.cfg.Runner.Run(ctx, "rsync", job.args(), func(line string) {
			if n, ok := parseProgress(line); ok {
				s.report(act, "", src.label, transferred+n)
			} else if n, ok := parseTransferred(line); ok {
				jobTotal = n
			}
		})
		transferred += jobTotal
		if err != nil {
			if exitCode(err) == 24 {
				out.warnings = append(out.warnings, fmt.Sprintf("%s: some files changed while they were copied", src.label))
				continue
			}
			s.discardPartial(ctx, dest, name)
			return out, fmt.Errorf("copy %s: %w: %s", src.label, err, stderr)
		}
	}
	out.bytes = transferred

	// 5. Publish the snapshot.
	s.report(act, "Finishing", "", transferred)
	if err := dest.Rename(ctx, partial, "snapshots/"+name); err != nil {
		return out, fmt.Errorf("finish the snapshot: %w", err)
	}
	out.snapshot = name
	if err := dest.WriteFile(ctx, "latest", name+"\n"); err != nil {
		out.warnings = append(out.warnings, "the latest marker was not updated: "+err.Error())
	}

	// 6. Retention, only now that the run succeeded.
	s.report(act, "Removing old snapshots", "", -1)
	if err := s.prune(ctx, dest, cfg.Policy(), name); err != nil {
		out.warnings = append(out.warnings, "old snapshots were not all removed: "+err.Error())
	}
	return out, nil
}

// discardPartial removes the unfinished snapshot of a failed run, whatever the state of ctx.
func (s *Service) discardPartial(ctx context.Context, dest destination, name string) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	if err := dest.RemoveSnapshot(rctx, name+partialSuffix); err != nil {
		s.cfg.Log.Warn("cannot remove the unfinished snapshot", "snapshot", name, "err", err)
	}
}

// prune applies the retention to the complete snapshots and removes the leftovers of failed runs.
func (s *Service) prune(ctx context.Context, dest destination, p Policy, current string) error {
	names, err := completeSnapshots(ctx, dest)
	if err != nil {
		return err
	}
	_, drop := p.Select(names)
	var errs []string
	for _, n := range drop {
		if n == current {
			continue
		}
		if err := dest.RemoveSnapshot(ctx, n); err != nil {
			errs = append(errs, err.Error())
		}
	}
	entries, err := dest.ListDir(ctx, "snapshots")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Dir && strings.HasSuffix(e.Name, partialSuffix) && IsSnapshotName(strings.TrimSuffix(e.Name, partialSuffix)) {
			if err := dest.RemoveSnapshot(ctx, e.Name); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", errs[0])
	}
	return nil
}

// completeSnapshots lists the finished snapshots, oldest first.
func completeSnapshots(ctx context.Context, dest destination) ([]string, error) {
	entries, err := dest.ListDir(ctx, "snapshots")
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.Dir && IsSnapshotName(e.Name) {
			names = append(names, e.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
