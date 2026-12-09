package backup

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

// TestRealRsyncLocalDestination runs the whole backup with the real rsync (skipped when it is not installed, as on
// a Windows development machine): snapshots, hard links between them, retention and restore.
func TestRealRsyncLocalDestination(t *testing.T) {
	if _, err := exec.LookPath("rsync"); err != nil {
		t.Skip("rsync is not in the PATH")
	}
	e := newEnv(t)
	e.svc.cfg.Runner = execRunner{}
	e.svc.cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	sp := e.addSpace("s1", "Photos", map[string]string{"a.txt": "alpha", "big.bin": strings.Repeat("z", 100_000)})
	e.enableLocal(func(c *Config) { c.KeepDaily = 2; c.KeepWeekly = 0; c.KeepMonthly = 0 })

	for i := 0; i < 3; i++ {
		run, err := e.svc.RunBackup(ctx, "test")
		if err != nil || run.Result != domain.BackupOK {
			t.Fatalf("run %d: %+v %v", i, run, err)
		}
		e.advance(24 * 3600 * 1e9)
	}
	names := e.snapshotNames()
	if len(names) != 2 {
		t.Fatalf("snapshots = %v, want 2 after retention", names)
	}
	// unchanged files are hard links between the snapshots
	a := filepath.Join(e.instanceRoot(), "snapshots", names[0], "spaces", "s1", "big.bin")
	b := filepath.Join(e.instanceRoot(), "snapshots", names[1], "spaces", "s1", "big.bin")
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	if err1 != nil || err2 != nil || !os.SameFile(fa, fb) {
		t.Errorf("big.bin is not shared between snapshots: %v %v", err1, err2)
	}
	res, err := e.svc.Restore(ctx, names[1], "s1", "a.txt")
	if err != nil || res.Files != 1 || e.writer.files["s1:Restored "+names[1][:10]+"/a.txt"] != "alpha" {
		t.Errorf("restore = %+v %v %v", res, err, e.writer.files)
	}
	_ = sp
}
