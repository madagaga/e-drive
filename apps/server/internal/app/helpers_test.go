package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"e-drive/internal/config"
	"e-drive/internal/domain"
)

type env struct {
	state, data string
	cfg         config.Config
}

func newEnv(t *testing.T) env {
	t.Helper()
	root := t.TempDir()
	e := env{state: filepath.Join(root, "state"), data: filepath.Join(root, "data")}
	if err := os.MkdirAll(e.data, 0o755); err != nil {
		t.Fatal(err)
	}
	e.cfg = config.Config{
		StateDir: e.state, DataDir: e.data, Listen: "127.0.0.1:0", MaxUploadSize: config.DefaultMaxUploadSize,
	}
	return e
}

func (e env) open(t *testing.T) *Core {
	t.Helper()
	core, err := Open(context.Background(), e.cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return core
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// snapshot returns "path kind size" lines for the whole indexed tree.
func snapshot(t *testing.T, core *Core, spaceID string) []string {
	t.Helper()
	var out []string
	var rec func(dir string)
	rec = func(dir string) {
		nodes, err := core.Spaces.ListNodes(context.Background(), spaceID, dir)
		if err != nil {
			t.Fatalf("ListNodes(%q): %v", dir, err)
		}
		for _, n := range nodes {
			p := dir + "/" + n.Name
			out = append(out, p+" "+n.Kind+" "+itoa(n.Size))
			if n.Kind == domain.KindFolder {
				rec(p)
			}
		}
	}
	rec("")
	sort.Strings(out)
	return out
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func bump(t *testing.T, root, rel string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
}
