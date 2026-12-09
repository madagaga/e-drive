package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/sysinfo"
)

func TestDBCopyIsConsistentWhileWriting(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a.txt": "a"})

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // the server keeps writing
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			if err := e.store.SetSetting(ctx, fmt.Sprintf("k%d", i%50), strings.Repeat("x", 200)); err != nil {
				t.Errorf("write: %v", err)
				return
			}
		}
	}()
	defer func() { close(stop); wg.Wait() }()

	for i := 0; i < 3; i++ {
		e.advance(time.Minute)
		run, err := e.svc.RunDBCopy(ctx, "test")
		if err != nil || run.Result != domain.BackupOK {
			t.Fatalf("copy %d: %+v %v", i, run, err)
		}
		dir := filepath.Join(dbCopiesDir(e.state), run.Snapshot)
		for _, f := range []string{"system.db", "s1.db"} {
			if err := CheckIntegrity(ctx, filepath.Join(dir, f)); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
		}
	}
	copies, err := ListDBCopies(e.state)
	if err != nil || len(copies) != 3 {
		t.Fatalf("copies = %v %v", copies, err)
	}
	if len(copies[0].Files) != 2 || copies[0].Files[0] != "system.db" || copies[0].Size == 0 {
		t.Errorf("newest copy = %+v", copies[0])
	}
	// no temporary folder is left
	des, _ := os.ReadDir(dbCopiesDir(e.state))
	for _, de := range des {
		if strings.HasSuffix(de.Name(), tmpSuffix) {
			t.Errorf("leftover %s", de.Name())
		}
	}
}

func TestDBCopyRetentionAndOfflineSpaces(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", nil)
	off := e.addSpace("s2", "Offline", nil)
	e.spaces.list[1].Status = domain.SpaceOffline
	_ = off
	c := DefaultConfig()
	c.DBCopies = 2
	if _, err := e.svc.SetConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	var last domain.BackupRun
	for i := 0; i < 4; i++ {
		e.advance(24 * time.Hour)
		var err error
		if last, err = e.svc.RunDBCopy(ctx, "test"); err != nil || last.Result != domain.BackupOK {
			t.Fatalf("%+v %v", last, err)
		}
	}
	copies, _ := ListDBCopies(e.state)
	if len(copies) != 2 {
		t.Fatalf("kept %d copies, want 2", len(copies))
	}
	if copies[0].Name != last.Snapshot {
		t.Errorf("newest = %s, want %s", copies[0].Name, last.Snapshot)
	}
	if !strings.Contains(last.Error, "offline") {
		t.Errorf("the skipped space is not reported: %q", last.Error)
	}
	for _, f := range copies[0].Files {
		if f == "s2.db" {
			t.Error("the offline space was copied")
		}
	}
}

func TestOneOperationAtATime(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, _, err := e.svc.begin(ctx, domain.BackupKindDB, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RunDBCopy(ctx, "y"); !errors.Is(err, ErrBusy) || !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second copy: %v", err)
	}
	if e.svc.Running() == nil || !e.svc.Cancel() {
		t.Error("the running operation is not visible or cannot be canceled")
	}
}

func TestBackupToLocalDestination(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a.txt": "alpha", "dir/b.txt": "beta"})
	e.addSpace("s2", "Docs", map[string]string{"c.txt": "gamma"})
	e.enableLocal(func(c *Config) { c.ExcludedSpaces = []string{"s2"} })
	// state files: a cache and a private key must not be copied
	for p, c := range map[string]string{"cache/thumbs/x.webp": "t", "backup/ssh/id_ed25519": "SECRET", "spaces-data/s1/trash/f": "trashed", "tmp/uploads/u": "u"} {
		fp := filepath.Join(e.state, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(fp), 0o755)
		_ = os.WriteFile(fp, []byte(c), 0o644)
	}

	run, err := e.svc.RunBackup(ctx, "test")
	if err != nil {
		t.Fatal(err)
	}
	if run.Result != domain.BackupOK || run.Snapshot != "2026-12-08T030000" || run.Bytes != 1000*3 {
		t.Fatalf("run = %+v", run)
	}
	names := e.snapshotNames()
	if len(names) != 1 || names[0] != "2026-12-08T030000" {
		t.Fatalf("snapshots = %v (a .partial must have been renamed)", names)
	}
	latest, _ := os.ReadFile(filepath.Join(e.instanceRoot(), "latest"))
	if strings.TrimSpace(string(latest)) != "2026-12-08T030000" {
		t.Errorf("latest = %q", latest)
	}
	snap := filepath.Join(e.instanceRoot(), "snapshots", names[0])
	mustRead := func(rel, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(snap, filepath.FromSlash(rel)))
		if err != nil || string(b) != want {
			t.Errorf("%s = %q, %v; want %q", rel, b, err, want)
		}
	}
	mustRead("spaces/s1/dir/b.txt", "beta")
	if _, err := os.Stat(filepath.Join(snap, "spaces", "s2")); err == nil {
		t.Error("the excluded space was backed up")
	}
	mustRead("state/spaces-data/s1/trash/f", "trashed")
	if err := CheckIntegrity(ctx, filepath.Join(snap, "db", "system.db")); err != nil {
		t.Errorf("database copy in the snapshot: %v", err)
	}
	// the state job carries the exclusions, the databases and spaces do not
	var stateJob []string
	for _, c := range e.run.rsyncCalls() {
		if strings.Contains(strings.Join(c, " "), "/state/") || strings.HasSuffix(c[len(c)-1], "/state/") {
			stateJob = c
		}
	}
	if stateJob == nil || !strings.Contains(strings.Join(stateJob, " "), "--exclude=/backup/") || !strings.Contains(strings.Join(stateJob, " "), "--exclude=/spaces/*.db") {
		t.Errorf("state job = %v", stateJob)
	}

	// second run: --link-dest points to the previous snapshot
	e.advance(24 * time.Hour)
	e.run.mu.Lock()
	e.run.calls = nil
	e.run.mu.Unlock()
	run, err = e.svc.RunBackup(ctx, "test")
	if err != nil || run.Result != domain.BackupOK {
		t.Fatalf("second run = %+v %v", run, err)
	}
	for _, c := range e.run.rsyncCalls() {
		if !strings.Contains(strings.Join(c, " "), "--link-dest="+filepath.ToSlash(filepath.Join(e.instanceRoot(), "snapshots", "2026-12-08T030000"))) {
			t.Errorf("no link-dest in %v", c)
		}
	}
	if got := e.snapshotNames(); len(got) != 2 {
		t.Errorf("snapshots = %v", got)
	}
	// the run is recorded and listed
	runs, _ := e.store.ListBackupRuns(ctx, domain.BackupKindRsync, 10)
	if len(runs) != 2 || runs[0].Snapshot != "2026-12-09T030000" {
		t.Errorf("runs = %+v", runs)
	}
	list, err := e.svc.Snapshots(ctx)
	if err != nil || len(list) != 2 || !list[0].Latest || list[0].Name != "2026-12-09T030000" || list[1].Latest {
		t.Errorf("snapshots = %+v %v", list, err)
	}
}

func TestFailedBackupKeepsOldSnapshotsAndRaisesAnAlert(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a.txt": "alpha"})
	e.enableLocal(func(c *Config) { c.KeepDaily = 2; c.KeepWeekly = 0; c.KeepMonthly = 0 })
	for i := 0; i < 2; i++ {
		if run, err := e.svc.RunBackup(ctx, "test"); err != nil || run.Result != domain.BackupOK {
			t.Fatalf("%+v %v", run, err)
		}
		e.advance(24 * time.Hour)
	}
	if got := e.snapshotNames(); len(got) != 2 {
		t.Fatalf("snapshots = %v", got)
	}
	if a := e.svc.Alerts(ctx); len(a) != 0 {
		t.Fatalf("alerts after success: %v", a)
	}
	e.run.fail = func(name string, args []string) error {
		if strings.Contains(strings.Join(args, " "), "spaces/s1") {
			return errors.New("exit status 12")
		}
		return nil
	}
	run, err := e.svc.RunBackup(ctx, "test")
	if err != nil || run.Result != domain.BackupError || run.Error == "" {
		t.Fatalf("failing run = %+v %v", run, err)
	}
	// nothing was pruned and the unfinished snapshot is gone
	got := e.snapshotNames()
	if len(got) != 2 {
		t.Errorf("snapshots after a failure = %v", got)
	}
	for _, n := range got {
		if strings.HasSuffix(n, partialSuffix) {
			t.Errorf("partial left: %s", n)
		}
	}
	alerts := e.svc.Alerts(ctx)
	if len(alerts) != 1 || alerts[0].ID != "backup.failed" || alerts[0].Severity != "critical" {
		t.Errorf("alerts = %+v", alerts)
	}
	// a success clears it, and the retention then applies (2 daily kept)
	e.run.fail = nil
	e.advance(24 * time.Hour)
	if run, _ := e.svc.RunBackup(ctx, "test"); run.Result != domain.BackupOK {
		t.Fatalf("recovery run = %+v", run)
	}
	if got := e.snapshotNames(); len(got) != 2 {
		t.Errorf("after pruning: %v", got)
	}
	if a := e.svc.Alerts(ctx); len(a) != 0 {
		t.Errorf("alerts after recovery: %v", a)
	}
}

func TestStaleBackupAlert(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", nil)
	if a := e.svc.Alerts(ctx); len(a) != 0 {
		t.Fatalf("alerts while disabled: %v", a)
	}
	e.enableLocal(nil)
	e.advance(47 * time.Hour)
	if a := e.svc.Alerts(ctx); len(a) != 0 {
		t.Fatalf("alerts after 47h: %v", a)
	}
	e.advance(2 * time.Hour)
	a := e.svc.Alerts(ctx)
	if len(a) != 1 || a[0].ID != "backup.stale" {
		t.Fatalf("alerts after 49h: %v", a)
	}
}

func TestOfflineSpaceIsSkippedWithAWarning(t *testing.T) {
	e := newEnv(t)
	e.addSpace("s1", "Photos", map[string]string{"a": "a"})
	sp := e.addSpace("s2", "Away", map[string]string{"b": "b"})
	e.spaces.list[1].Status = domain.SpaceOffline
	_ = os.RemoveAll(sp.Root)
	e.enableLocal(nil)
	run, err := e.svc.RunBackup(context.Background(), "test")
	if err != nil || run.Result != domain.BackupOK || !strings.Contains(run.Error, "Away") {
		t.Fatalf("run = %+v %v", run, err)
	}
}

func TestBackupCanceled(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a": "a"})
	e.enableLocal(nil)
	e.run.fail = func(name string, args []string) error {
		e.svc.Cancel()
		return context.Canceled
	}
	run, err := e.svc.RunBackup(ctx, "test")
	if err != nil || run.Result != domain.BackupCanceled {
		t.Fatalf("run = %+v %v", run, err)
	}
	if got := e.snapshotNames(); len(got) != 0 {
		t.Errorf("snapshots = %v", got)
	}
	// a canceled run does not count as the failure of the day
	if a := e.svc.Alerts(ctx); len(a) != 0 {
		t.Errorf("alerts = %v", a)
	}
}

func TestScheduleRunsDueBackupsOnce(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a": "a"})
	e.enableLocal(func(c *Config) { c.Hour = 3 })
	e.advance(-time.Hour) // 02:00: the copy is due (02:00 slot), the backup (03:00) is not
	e.svc.tick(ctx)
	e.svc.wg.Wait()
	if runs, _ := e.store.ListBackupRuns(ctx, domain.BackupKindDB, 5); len(runs) != 1 {
		t.Fatalf("db runs = %d", len(runs))
	}
	if runs, _ := e.store.ListBackupRuns(ctx, domain.BackupKindRsync, 5); len(runs) != 0 {
		t.Fatalf("backup ran too early: %d", len(runs))
	}
	e.svc.tick(ctx) // nothing more is due for the copy
	e.svc.wg.Wait()
	if runs, _ := e.store.ListBackupRuns(ctx, domain.BackupKindDB, 5); len(runs) != 1 {
		t.Fatalf("db copy repeated: %d", len(runs))
	}
	e.advance(time.Hour + time.Minute) // 03:01
	e.svc.tick(ctx)
	e.svc.wg.Wait()
	e.svc.tick(ctx)
	e.svc.wg.Wait()
	if runs, _ := e.store.ListBackupRuns(ctx, domain.BackupKindRsync, 5); len(runs) != 1 || runs[0].Result != domain.BackupOK {
		t.Fatalf("backup runs = %+v", runs)
	}
}

func TestSetConfigNeedsTools(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := DefaultConfig()
	c.Enabled, c.Dest, c.Path = true, DestLocal, e.dest
	e.svc.cfg.Tools = &sysinfo.ToolDetector{Lookup: func(name string) (string, error) { return "", errors.New("missing") }}
	if _, err := e.svc.SetConfig(ctx, c); !errors.Is(err, domain.ErrConflict) || !strings.Contains(err.Error(), "rsync") {
		t.Errorf("enabling without rsync: %v", err)
	}
	c.Enabled = false
	if _, err := e.svc.SetConfig(ctx, c); err != nil {
		t.Errorf("saving a disabled config: %v", err)
	}
	// ssh needs an accepted host key
	e.svc.cfg.Tools = &sysinfo.ToolDetector{
		Lookup:  func(name string) (string, error) { return "/bin/" + name, nil },
		Version: func(context.Context, string, []string, bool) string { return "1" },
	}
	c = DefaultConfig()
	c.Enabled, c.Dest, c.Host, c.User, c.Path = true, DestSSH, "nas.local", "bk", "/srv/b"
	if _, err := e.svc.SetConfig(ctx, c); !errors.Is(err, domain.ErrConflict) || !strings.Contains(err.Error(), "host key") {
		t.Errorf("enabling ssh without an accepted key: %v", err)
	}
	if err := writeKnownHost(e.svc, "nas.local", 22); err != nil {
		t.Fatal(err)
	}
	ch, err := e.svc.SetConfig(ctx, c)
	if err != nil || !ch.New.Enabled || ch.New.EnabledAt.IsZero() {
		t.Errorf("enabling ssh: %+v %v", ch, err)
	}
	loaded, _ := e.svc.LoadConfig(ctx)
	if loaded.Host != "nas.local" || loaded.KeepDaily != DefaultDaily {
		t.Errorf("loaded = %+v", loaded)
	}
}

func TestRestoreFromLocalSnapshot(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a.txt": "alpha", "dir/b.txt": "beta", "dir/sub/c.txt": "gamma"})
	e.enableLocal(nil)
	if run, _ := e.svc.RunBackup(ctx, "test"); run.Result != domain.BackupOK {
		t.Fatalf("%+v", run)
	}
	snap := "2026-12-08T030000"

	spaces, err := e.svc.SnapshotSpaces(ctx, snap)
	if err != nil || len(spaces) != 1 || spaces[0].ID != "s1" || spaces[0].Name != "Photos" {
		t.Fatalf("spaces = %+v %v", spaces, err)
	}
	entries, err := e.svc.Browse(ctx, snap, "s1", "")
	if err != nil || len(entries) != 2 || !entries[0].Dir || entries[0].Name != "dir" || entries[1].Name != "a.txt" {
		t.Fatalf("browse = %+v %v", entries, err)
	}

	res, err := e.svc.Restore(ctx, snap, "s1", "dir")
	if err != nil || res.Files != 2 || res.Folder != "Restored 2026-12-08" {
		t.Fatalf("restore = %+v %v", res, err)
	}
	for p, want := range map[string]string{
		"s1:Restored 2026-12-08/dir/b.txt": "beta", "s1:Restored 2026-12-08/dir/sub/c.txt": "gamma",
	} {
		if e.writer.files[p] != want {
			t.Errorf("%s = %q, want %q (files: %v)", p, e.writer.files[p], want, e.writer.files)
		}
	}
	// a single file, into the same folder (which already exists)
	if res, err = e.svc.Restore(ctx, snap, "s1", "a.txt"); err != nil || res.Files != 1 {
		t.Fatalf("restore file = %+v %v", res, err)
	}
	if e.writer.files["s1:Restored 2026-12-08/a.txt"] != "alpha" {
		t.Errorf("files: %v", e.writer.files)
	}
	// the snapshot itself is untouched
	if b, _ := os.ReadFile(filepath.Join(e.instanceRoot(), "snapshots", snap, "spaces", "s1", "a.txt")); string(b) != "alpha" {
		t.Error("the snapshot changed")
	}

	// refused: traversal, unknown snapshot, read-only space, missing item
	for _, bad := range []struct{ snap, space, path string }{
		{snap, "s1", "../../../etc"}, {snap, "../s1", ""}, {"nope", "s1", ""}, {snap, "s1", "dir/../.."},
	} {
		if _, err := e.svc.Restore(ctx, bad.snap, bad.space, bad.path); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if _, err := e.svc.Restore(ctx, snap, "s1", "missing.txt"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing item: %v", err)
	}
	e.spaces.list[0].ReadOnly = true
	if _, err := e.svc.Restore(ctx, snap, "s1", "a.txt"); !errors.Is(err, domain.ErrReadOnly) {
		t.Errorf("read-only space: %v", err)
	}
}

func TestRestoreDoesNotFollowSymlinks(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.addSpace("s1", "Photos", map[string]string{"a.txt": "alpha"})
	e.enableLocal(nil)
	if run, _ := e.svc.RunBackup(ctx, "test"); run.Result != domain.BackupOK {
		t.Fatalf("%+v", run)
	}
	snap := "2026-12-08T030000"
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644)
	link := filepath.Join(e.instanceRoot(), "snapshots", snap, "spaces", "s1", "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	entries, err := e.svc.Browse(ctx, snap, "s1", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range entries {
		if en.Name == "escape" {
			t.Error("a symlink is listed")
		}
	}
	if _, err := e.svc.Browse(ctx, snap, "s1", "escape"); err == nil {
		t.Error("browsing through a symlink out of the backup succeeded")
	}
	if _, err := e.svc.Restore(ctx, snap, "s1", "escape/secret.txt"); err == nil {
		t.Error("restoring through a symlink out of the backup succeeded")
	}
	res, err := e.svc.Restore(ctx, snap, "s1", "")
	if err != nil || res.Skipped != 1 || res.Files != 1 {
		t.Errorf("whole space = %+v %v", res, err)
	}
	for p := range e.writer.files {
		if strings.Contains(p, "secret") {
			t.Errorf("the target of a link was restored: %s", p)
		}
	}
}

func TestRemoteCommandsAreQuotedAndConfined(t *testing.T) {
	run := &fakeRunner{}
	d := sshDest{
		cfg:  Config{Dest: DestSSH, User: "bk", Host: "nas", Port: 22, Path: "/srv/b"},
		root: "/srv/b/edrive-1234", keyFile: "/k", knownHosts: "/kh", run: run, tmpDir: t.TempDir(),
	}
	ctx := context.Background()
	if err := d.Rename(ctx, "snapshots/2026-12-08T030000.partial", "snapshots/2026-12-08T030000"); err != nil {
		t.Fatal(err)
	}
	if err := d.RemoveSnapshot(ctx, "2026-12-01T030000"); err != nil {
		t.Fatal(err)
	}
	last := func() string { c := run.calls[len(run.calls)-1]; return c[len(c)-1] }
	if got := last(); got != "rm -rf -- '/srv/b/edrive-1234/snapshots/2026-12-01T030000'" {
		t.Errorf("rm command = %s", got)
	}
	n := len(run.calls)
	for _, bad := range []string{"../..", "2026-12-01T030000/../../x", "x; rm -rf /", "", "2026-12-01T030000.partial/..", "$(id)"} {
		if err := d.RemoveSnapshot(ctx, bad); err == nil {
			t.Errorf("RemoveSnapshot(%q) accepted", bad)
		}
	}
	for _, bad := range [][2]string{{"a;b", "snapshots/x"}, {"snapshots/a", "snapshots/b c"}, {"../x", "y"}, {"a", "$(id)"}} {
		if err := d.Rename(ctx, bad[0], bad[1]); err == nil {
			t.Errorf("Rename(%q, %q) accepted", bad[0], bad[1])
		}
	}
	if len(run.calls) != n {
		t.Errorf("a refused command was run: %v", run.calls[n:])
	}
	// the local destination refuses the same
	l := localDest{root: t.TempDir()}
	if err := l.RemoveSnapshot(ctx, "../.."); err == nil {
		t.Error("local RemoveSnapshot accepted a traversal")
	}
}

func TestSnapshotsOfAMissingDestination(t *testing.T) {
	e := newEnv(t)
	if _, err := e.svc.Snapshots(context.Background()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("no destination: %v", err)
	}
	e.enableLocal(nil)
	list, err := e.svc.Snapshots(context.Background())
	if err != nil || len(list) != 0 {
		t.Errorf("empty destination: %v %v", list, err)
	}
}
