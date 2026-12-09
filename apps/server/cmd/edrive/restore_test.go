package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/app"
	"e-drive/internal/config"
)

func TestRestoreCommand(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	cfg := config.Config{StateDir: filepath.Join(base, "state"), DataDir: filepath.Join(base, "data"), Listen: ":0", MaxUploadSize: 1}
	core, err := app.Open(ctx, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := core.Store.SetSetting(ctx, "marker", "before"); err != nil {
		t.Fatal(err)
	}
	run, err := core.Backup.RunDBCopy(ctx, "test")
	if err != nil || run.Result != "ok" {
		t.Fatalf("copy: %+v %v", run, err)
	}
	if err := core.Store.SetSetting(ctx, "marker", "after"); err != nil {
		t.Fatal(err)
	}

	do := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := restoreCommand(ctx, cfg.StateDir, args, &out, &errOut)
		return code, out.String(), errOut.String()
	}

	if code, out, _ := do("list"); code != 0 || !strings.Contains(out, run.Snapshot) || !strings.Contains(out, "system.db") {
		t.Errorf("list: %d %q", code, out)
	}
	// without --yes: a warning, nothing changes
	if code, _, errOut := do("system", run.Snapshot); code != 2 || !strings.Contains(errOut, "WARNING") {
		t.Errorf("without --yes: %d %q", code, errOut)
	}
	if code, _, _ := do(); code != 2 {
		t.Errorf("no argument: %d", code)
	}
	if code, _, _ := do("bogus"); code != 2 {
		t.Errorf("unknown subcommand: %d", code)
	}
	// the server (core) is still up: refused
	if code, _, errOut := do("system", run.Snapshot, "--yes"); code != 1 || !strings.Contains(errOut, "stop the server") {
		t.Errorf("while running: %d %q", code, errOut)
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := do("--yes", "system", run.Snapshot)
	if code != 0 || !strings.Contains(out, "before-restore") {
		t.Fatalf("restore: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(cfg.StateDir, "system.db.before-restore")); err != nil {
		t.Error(err)
	}
	core2, err := app.Open(ctx, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer core2.Close()
	all, _ := core2.Store.ListSettings(ctx)
	if all["marker"] != "before" {
		t.Errorf("marker = %q", all["marker"])
	}
	if code, _, _ := do("system", "not-a-copy", "--yes"); code != 1 {
		t.Errorf("bad copy name: %d", code)
	}
}
