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
	"time"

	"e-drive/internal/app"
	"e-drive/internal/auth"
	"e-drive/internal/config"
)

func TestCLIScanAndSpaces(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	data := filepath.Join(base, "data")
	root := filepath.Join(data, "hd1")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{StateDir: filepath.Join(base, "state"), DataDir: data, Listen: ":0", MaxUploadSize: 1}
	core, err := app.Open(ctx, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	sp, err := core.Spaces.Create(ctx, "hd1", root)
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := cliScan(ctx, core, &out, "hd1", false, false); err != nil { // by name
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "added=1") {
		t.Fatalf("scan output: %q", out.String())
	}
	out.Reset()
	if err := cliScan(ctx, core, &out, sp.ID, false, false); err != nil { // by id
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "unchanged=1") {
		t.Fatalf("rescan output: %q", out.String())
	}
	if err := cliScan(ctx, core, &out, "nope", false, false); err == nil {
		t.Fatal("unknown space must fail")
	}
	out.Reset()
	if err := cliSpaces(ctx, core, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), sp.ID) || !strings.Contains(out.String(), "hd1") {
		t.Fatalf("spaces output: %q", out.String())
	}
}

func TestCLIScanTargetsAPath(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	data := filepath.Join(base, "data")
	root := filepath.Join(data, "hd1")
	for _, f := range []string{"Docs/a.txt", "Docs/Bills/b.txt", "top.txt"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Config{StateDir: filepath.Join(base, "state"), DataDir: data, Listen: ":0", MaxUploadSize: 1}
	core, err := app.Open(ctx, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if _, err := core.Spaces.Create(ctx, "hd1", root); err != nil {
		t.Fatal(err)
	}
	scan := func(target string, recursive bool) string {
		t.Helper()
		var out bytes.Buffer
		if err := cliScan(ctx, core, &out, target, recursive, false); err != nil {
			t.Fatalf("scan %s: %v", target, err)
		}
		return out.String()
	}
	if out := scan("hd1:/Docs", false); !strings.Contains(out, "added=2") || strings.Contains(out, "(recursive)") { // a.txt + Bills
		t.Fatalf("shallow: %q", out)
	}
	if out := scan("hd1:/Docs/Bills", true); !strings.Contains(out, "added=1") || !strings.Contains(out, "(recursive)") {
		t.Fatalf("recursive: %q", out)
	}
	if out := scan("hd1", false); !strings.Contains(out, "(recursive)") || !strings.Contains(out, "added=1") { // whole space: top.txt, Docs known
		t.Fatalf("whole space: %q", out)
	}
	if err := cliScan(ctx, core, io.Discard, "hd1:/Nope", true, false); err == nil {
		t.Fatal("unknown path must fail")
	}
}

func TestCLIAuthReset(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	cfg := config.Config{StateDir: filepath.Join(base, "state"), DataDir: filepath.Join(base, "data"), Listen: ":0", MaxUploadSize: 1}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	core, err := app.Open(ctx, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)),
		app.WithAuthParams(auth.Params{Memory: 64, Time: 1, Parallelism: 1}))
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()

	ci := auth.ClientInfo{IP: "127.0.0.1"}
	tok, _, _ := core.Auth.EnsureSetupToken(ctx)
	st, err := core.Auth.StartSetup(ctx, ci, tok, "a long enough password")
	if err != nil {
		t.Fatal(err)
	}
	code, _ := auth.TOTPCode(st.TOTPSecret, time.Now())
	res, err := core.Auth.FinishSetup(ctx, ci, st.SetupID, code)
	if err != nil {
		t.Fatal(err)
	}
	if need, _ := core.Auth.SetupRequired(ctx); need {
		t.Fatal("account not created")
	}

	var out bytes.Buffer
	if err := cliAuthReset(ctx, core, &out); err != nil {
		t.Fatal(err)
	}
	if need, _ := core.Auth.SetupRequired(ctx); !need {
		t.Fatal("account still exists")
	}
	if _, err := core.Auth.Authenticate(ctx, res.Token); err == nil {
		t.Fatal("session survived the reset")
	}
	if run([]string{"auth", "reset"}) != 2 { // --yes is mandatory
		t.Fatal("reset without --yes must be refused")
	}
}
