package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"e-drive/internal/config"
	"e-drive/internal/domain"
	"e-drive/internal/search"
)

func newEnvConfig(e env) config.Config {
	return config.Config{StateDir: e.state, DataDir: e.data, Listen: "127.0.0.1:0", MaxUploadSize: config.DefaultMaxUploadSize}
}

func fillFiles(b *testing.B, root string, dirs [][]string, perDir int) {
	b.Helper()
	for _, d := range dirs {
		dir := filepath.Join(append([]string{root}, d...)...)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		for i := 0; i < perDir; i++ {
			if err := os.WriteFile(filepath.Join(dir, "file"+strconv.Itoa(i)+".dat"), []byte("payload "+strconv.Itoa(i)), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkMiniScan1000 opens (browses) a folder of 1 000 unchanged files with
// the mini-scan enabled: one directory listing compared with the index.
func BenchmarkMiniScan1000(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	e := env{state: filepath.Join(dir, "state"), data: filepath.Join(dir, "data")}
	e.cfg = newEnvConfig(e)
	e.cfg.MiniScan = true
	root := filepath.Join(e.data, "hd1")
	fillFiles(b, root, [][]string{{"big"}}, 1000)
	core := e.openWith(b)
	sp, err := core.Spaces.Create(ctx, "hd1", root)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l, err := core.Spaces.Browse(ctx, sp.ID, "big")
		if err != nil || !l.Refreshed || len(l.Nodes) != 1000 {
			b.Fatalf("browse: refreshed=%v nodes=%d err=%v", l.Refreshed, len(l.Nodes), err)
		}
	}
}

// layout20k describes 20 000 files in nested folders: 20 x 20 leaf folders of 50 files.
func layout20k() [][]string {
	var dirs [][]string
	for i := 0; i < 20; i++ {
		for j := 0; j < 20; j++ {
			dirs = append(dirs, []string{fmt.Sprintf("d%02d", i), fmt.Sprintf("sub%02d", j)})
		}
	}
	return dirs
}

// BenchmarkFullScan20000 indexes 20 000 files (+ 420 folders) from scratch.
func BenchmarkFullScan20000(b *testing.B) {
	ctx := context.Background()
	base := b.TempDir()
	data := filepath.Join(base, "data")
	root := filepath.Join(data, "hd1")
	fillFiles(b, root, layout20k(), 50)
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		e := env{state: filepath.Join(base, "state"+strconv.Itoa(i)), data: data}
		e.cfg = newEnvConfig(e)
		core := e.openWith(b)
		sp, err := core.Spaces.Create(ctx, "hd1", root)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		st, err := core.Spaces.Scan(ctx, sp.ID, false)
		b.StopTimer()
		if err != nil || st.Added != 20420 {
			b.Fatalf("scan: %+v, %v", st, err)
		}
		core.Close()
	}
}

// BenchmarkSearch20000 searches the names of a space of 20 420 nodes: a selective
// prefix, a rare full word, and a very common prefix (matches every file).
func BenchmarkSearch20000(b *testing.B) {
	ctx := context.Background()
	base := b.TempDir()
	data := filepath.Join(base, "data")
	root := filepath.Join(data, "hd1")
	fillFiles(b, root, layout20k(), 50)
	e := env{state: filepath.Join(base, "state"), data: data}
	e.cfg = newEnvConfig(e)
	core := e.openWith(b)
	defer core.Close()
	sp, err := core.Spaces.Create(ctx, "hd1", root)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := core.Spaces.Scan(ctx, sp.ID, false); err != nil {
		b.Fatal(err)
	}
	for _, q := range []struct{ name, query string }{
		{"selective", "file49"}, // 400 matches in 20 000
		{"rare", "sub07"},       // the 20 folders named sub07
		{"common", "file"},      // every file
		{"two_words", "file1 dat"},
	} {
		b.Run(q.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				res, err := core.Search.Search(ctx, search.Request{Query: q.query, Limit: 50})
				if err != nil || len(res.Hits) == 0 {
					b.Fatalf("search %q: %d hits, %v", q.query, len(res.Hits), err)
				}
			}
		})
	}
}

// BenchmarkFullRescan20000rescans the same tree with nothing changed.
func BenchmarkFullRescan20000(b *testing.B) {
	ctx := context.Background()
	base := b.TempDir()
	data := filepath.Join(base, "data")
	root := filepath.Join(data, "hd1")
	fillFiles(b, root, layout20k(), 50)
	e := env{state: filepath.Join(base, "state"), data: data}
	e.cfg = newEnvConfig(e)
	core := e.openWith(b)
	sp, err := core.Spaces.Create(ctx, "hd1", root)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := core.Spaces.ScanPath(ctx, sp.ID, domain.ScanRequest{Recursive: true}); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st, err := core.Spaces.Scan(ctx, sp.ID, false)
		if err != nil || st.Unchanged != 20420 {
			b.Fatalf("rescan: %+v, %v", st, err)
		}
	}
}
