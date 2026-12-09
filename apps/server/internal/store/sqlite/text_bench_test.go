package sqlite

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

// benchVocabulary returns n pseudo-words: lowercase syllable soup, so that prefixes are shared.
func benchVocabulary(n int, rnd *rand.Rand) []string {
	syl := []string{"ba", "ce", "di", "fo", "gu", "ha", "je", "ki", "lo", "mu", "na", "pe", "qui", "ro", "sa", "te", "vu", "wo", "xa", "zi"}
	out := make([]string, n)
	for i := range out {
		var b strings.Builder
		for k := 0; k < 2+rnd.Intn(3); k++ {
			b.WriteString(syl[rnd.Intn(len(syl))])
		}
		out[i] = fmt.Sprintf("%s%d", b.String(), i%7)
	}
	return out
}

// BenchmarkTextSearch measures the content search over 5,000 documents of about 20 KB of text each
// (100 MB of text), stored straight into node_text (the extraction itself is not measured).
//
//	go test -run xxx -bench TextSearch -benchtime 30x ./internal/store/sqlite
func BenchmarkTextSearch(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	dbs := NewSpaceDBs()
	b.Cleanup(func() { _ = dbs.Close() })
	s := domain.Space{ID: "space-a", Name: "a", Status: domain.SpaceActive, DBPath: filepath.Join(dir, "a.db")}
	ns, err := dbs.For(ctx, s)
	if err != nil {
		b.Fatal(err)
	}
	db := ns.(*SpaceDB)
	root, err := db.Root(ctx)
	if err != nil {
		b.Fatal(err)
	}
	rnd := rand.New(rand.NewSource(7))
	vocab := benchVocabulary(8000, rnd)
	zipf := rand.NewZipf(rnd, 1.2, 4, uint64(len(vocab)-1))

	const docs = 5000
	start := time.Now()
	tx, err := db.writer.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	now := time.Now().UnixNano()
	for i := 0; i < docs; i++ {
		uuid := fmt.Sprintf("u-%06d", i)
		if _, err := tx.ExecContext(ctx, `INSERT INTO nodes (uuid, parent_id, kind, name, size, mtime, created_at, updated_at) VALUES (?, ?, 'file', ?, 20000, ?, '2024-01-01T00:00:00Z', '2024-01-01T00:00:00Z')`,
			uuid, root.ID, fmt.Sprintf("document-%05d.txt", i), now); err != nil {
			b.Fatal(err)
		}
		var text strings.Builder
		for text.Len() < 20_000 {
			text.WriteString(vocab[zipf.Uint64()])
			text.WriteByte(' ')
		}
		if i%500 == 0 {
			text.WriteString("needleword ")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO node_text (node_uuid, source, status, text, chars, file_size, file_mtime, updated_at) VALUES (?, 'plain', 'done', ?, ?, 20000, ?, ?)`,
			uuid, text.String(), text.Len(), now, now); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	b.Logf("indexed %d documents in %s", docs, time.Since(start).Round(time.Millisecond))
	if st, err := os.Stat(s.DBPath); err == nil {
		b.Logf("database file: %.1f MB", float64(st.Size())/1e6)
	}

	for _, q := range []struct{ name, text string }{
		{"rare-word", "needleword"},
		{"common-word", vocab[0]},
		{"two-words", vocab[1] + " " + vocab[2]},
		{"prefix-3", vocab[3][:3]},
		{"prefix-2", "ba"},
		{"absent", "zzzzzz"},
	} {
		b.Run(q.name, func(b *testing.B) {
			var n int
			for i := 0; i < b.N; i++ {
				hits, err := db.Search(ctx, domain.SearchQuery{Text: q.text, Limit: 50, Content: true})
				if err != nil {
					b.Fatal(err)
				}
				n = len(hits)
			}
			b.ReportMetric(float64(n), "hits")
		})
	}
}
