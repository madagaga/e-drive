package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/search"
	"e-drive/internal/space"
)

// searchEnv returns a scanned space "docs" with a small tree built for the search tests.
func searchEnv(t *testing.T) (env, *Core, domain.Space, string) {
	t.Helper()
	e := newEnv(t)
	core := e.openWith(t)
	t.Cleanup(func() { core.Close() })
	root := filepath.Join(e.data, "docs")
	for _, f := range []string{
		"Report.pdf",
		"Résumé_final-v2.docx",
		"my.notes.txt",
		"projects/alpha/plan.md",
		"projects/alpha/Report-draft.md",
		"projects/beta/budget.xlsx",
		"near.txt",
	} {
		writeFile(t, root, f, "x")
	}
	s, err := core.Spaces.Create(context.Background(), "docs", root)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	return e, core, s, root
}

// found returns the "space:path" of the results of a query, in order.
func found(t *testing.T, core *Core, q string) []string {
	t.Helper()
	res, err := core.Search.Search(context.Background(), search.Request{Query: q})
	if err != nil {
		t.Fatalf("Search(%q): %v", q, err)
	}
	var out []string
	for _, h := range res.Hits {
		out = append(out, h.SpaceName+":"+h.Path)
	}
	return out
}

func sameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	m := map[string]int{}
	for _, g := range got {
		m[g]++
	}
	for _, w := range want {
		m[w]--
	}
	for _, n := range m {
		if n != 0 {
			return false
		}
	}
	return true
}

func expectFound(t *testing.T, core *Core, q string, want ...string) {
	t.Helper()
	if got := found(t, core, q); !sameSet(got, want) {
		t.Fatalf("Search(%q) = %v; want %v", q, got, want)
	}
}

func TestSearchPrefixDiacriticsAndSeparators(t *testing.T) {
	_, core, _, _ := searchEnv(t)
	// Prefix and case.
	expectFound(t, core, "rep", "docs:Report.pdf", "docs:projects/alpha/Report-draft.md")
	expectFound(t, core, "REPORT", "docs:Report.pdf", "docs:projects/alpha/Report-draft.md")
	// Separators: _ - . split words.
	expectFound(t, core, "final", "docs:Résumé_final-v2.docx")
	expectFound(t, core, "v2", "docs:Résumé_final-v2.docx")
	expectFound(t, core, "docx", "docs:Résumé_final-v2.docx")
	expectFound(t, core, "notes", "docs:my.notes.txt")
	expectFound(t, core, "draft", "docs:projects/alpha/Report-draft.md")
	// Diacritics are folded both ways.
	expectFound(t, core, "resume", "docs:Résumé_final-v2.docx")
	expectFound(t, core, "RÉSUMÉ", "docs:Résumé_final-v2.docx")
	// All words must match (any order); folders are found too.
	expectFound(t, core, "final docx", "docs:Résumé_final-v2.docx")
	expectFound(t, core, "docx report")
	expectFound(t, core, "alp", "docs:projects/alpha")
	expectFound(t, core, "zzz")
	// A query made of separators only has nothing to search for.
	expectFound(t, core, "._-")
}

func TestSearchInsideWords(t *testing.T) {
	ctx := context.Background()
	e, core, s, root := searchEnv(t)
	for _, f := range []string{"IMG20260715.jpg", "MonRapportAnnuel.xlsx", "PreReport.txt", "dossierRe\u0301sume\u0301.txt"} {
		writeFile(t, root, f, "x")
	}
	root2 := filepath.Join(e.data, "other")
	writeFile(t, root2, "report.txt", "x")
	s2, err := core.Spaces.Create(ctx, "other", root2)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{s.ID, s2.ID} {
		mustScan(t, core, id, domain.ScanRequest{Recursive: true})
	}

	expectFound(t, core, "20260715", "docs:IMG20260715.jpg")
	expectFound(t, core, "annuel rapport", "docs:MonRapportAnnuel.xlsx")
	expectFound(t, core, "ANNUÉL", "docs:MonRapportAnnuel.xlsx")
	// Accents written as separate marks (names coming from a Mac) are folded too.
	expectFound(t, core, "resume", "docs:Résumé_final-v2.docx", "docs:dossierRe\u0301sume\u0301.txt")
	// A short word is the beginning of a word, alone or next to a longer one.
	expectFound(t, core, "nu")
	expectFound(t, core, "annuel xl", "docs:MonRapportAnnuel.xlsx")
	expectFound(t, core, "annuel nu")

	// Last, whatever the space, and once.
	got := found(t, core, "report")
	if len(got) != 4 || got[3] != "docs:PreReport.txt" {
		t.Fatalf("order: %v", got)
	}
	// With a kind and a folder.
	folder := "projects"
	for _, c := range []struct {
		req  search.Request
		want int
	}{
		{search.Request{Query: "0715", Kind: domain.KindFilterImages}, 1},
		{search.Request{Query: "0715", Kind: domain.KindFilterDocuments}, 0},
		{search.Request{Query: "udget", SpaceID: s.ID, Folder: &folder}, 1},
		{search.Request{Query: "0715", SpaceID: s.ID, Folder: &folder}, 0},
	} {
		if res, err := core.Search.Search(ctx, c.req); err != nil || len(res.Hits) != c.want {
			t.Fatalf("%+v: %d hits, %v; want %d", c.req, len(res.Hits), err, c.want)
		}
	}

	// The index follows a rename and a deletion.
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/MonRapportAnnuel.xlsx", Name: sp("MonBilanAnnuel.xlsx")}); err != nil {
		t.Fatal(err)
	}
	expectFound(t, core, "apport")
	expectFound(t, core, "ilan", "docs:MonBilanAnnuel.xlsx")
	if err := os.Remove(osPath(root, "MonBilanAnnuel.xlsx")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true, Force: true})
	expectFound(t, core, "ilan")
}

func TestSearchSanitizesTheQuery(t *testing.T) {
	_, core, _, _ := searchEnv(t)
	for _, q := range []string{
		`"`, `""`, `"unterminated`, `*`, `-`, `--`, `a*`, `-report`, `NEAR`, `NEAR(a b)`, `NEAR/3`, `(`, `)`, `((report)`,
		`report OR`, `AND`, `report AND`, `NOT report`, `name:report`, `name : report`, `^report`, `{name}:x`, `'`, `a'b`,
		`;DROP TABLE nodes;--`, `report"*`, `\`, `%`, `_`,
	} {
		if _, err := core.Search.Search(context.Background(), search.Request{Query: q}); err != nil {
			t.Fatalf("Search(%q): %v", q, err)
		}
	}
	// Words that are FTS keywords are plain words.
	expectFound(t, core, "NEAR", "docs:near.txt")
	expectFound(t, core, `"near"`, "docs:near.txt")
	expectFound(t, core, "report*", "docs:Report.pdf", "docs:projects/alpha/Report-draft.md")
	expectFound(t, core, "-report", "docs:Report.pdf", "docs:projects/alpha/Report-draft.md")
	// Many words: only the first ones are used; an over-long query is refused.
	expectFound(t, core, strings.Repeat("rep ", 20), "docs:Report.pdf", "docs:projects/alpha/Report-draft.md")
	if _, err := core.Search.Search(context.Background(), search.Request{Query: strings.Repeat("a ", 200)}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("long query: %v", err)
	}
	// Empty query.
	for _, q := range []string{"", "   "} {
		if _, err := core.Search.Search(context.Background(), search.Request{Query: q}); err == nil || !strings.Contains(err.Error(), "required") {
			t.Fatalf("Search(%q) error = %v", q, err)
		}
	}
}

func TestSearchFollowsRenameMoveAndTrash(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := searchEnv(t)

	// Rename.
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/Report.pdf", Name: sp("Invoice.pdf")}); err != nil {
		t.Fatal(err)
	}
	expectFound(t, core, "rep", "docs:projects/alpha/Report-draft.md")
	expectFound(t, core, "invoice", "docs:Invoice.pdf")

	// Move: the name is unchanged, the path follows.
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/Invoice.pdf", ParentPath: sp("/projects/beta")}); err != nil {
		t.Fatal(err)
	}
	expectFound(t, core, "invoice", "docs:projects/beta/Invoice.pdf")

	// Moving a folder moves what is below it.
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/projects/alpha", Name: sp("gamma")}); err != nil {
		t.Fatal(err)
	}
	expectFound(t, core, "plan", "docs:projects/gamma/plan.md")
	expectFound(t, core, "alpha")

	// Trashing a folder removes its whole subtree from the index.
	if _, err := core.Spaces.Trash(ctx, s.ID, "/projects/gamma"); err != nil {
		t.Fatal(err)
	}
	expectFound(t, core, "plan")
	expectFound(t, core, "gamma")
	expectFound(t, core, "report")
	// Trashing a file.
	if _, err := core.Spaces.Trash(ctx, s.ID, "/near.txt"); err != nil {
		t.Fatal(err)
	}
	expectFound(t, core, "near")

	// Restore indexes the item again.
	items := trashItems(t, core, s.ID)
	for _, it := range items {
		if it.Name == "near.txt" {
			if _, err := core.Spaces.Restore(ctx, s.ID, it.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	expectFound(t, core, "near", "docs:near.txt")
	_ = root
}

func TestSearchScanAddDeleteAndTombstones(t *testing.T) {
	_, core, s, root := searchEnv(t)

	// Added by a scan (batched writes).
	writeFile(t, root, "projects/beta/zeppelin.txt", "z")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	expectFound(t, core, "zepp", "docs:projects/beta/zeppelin.txt")

	// Deleted on disk and seen by a partial scan: tombstone, hidden.
	if err := os.Remove(osPath(root, "projects/beta/zeppelin.txt")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Path: "projects/beta", Recursive: true})
	if n := len(missingNodes(t, core, s.ID)); n != 1 {
		t.Fatalf("%d tombstones, want 1", n)
	}
	expectFound(t, core, "zepp")

	// The same file coming back revives the node and it is found again.
	writeFile(t, root, "projects/beta/zeppelin.txt", "z")
	bump(t, root, "projects/beta/zeppelin.txt")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	expectFound(t, core, "zepp", "docs:projects/beta/zeppelin.txt")

	// A tombstoned folder hides what is below it (those nodes are not tombstoned themselves).
	if err := os.RemoveAll(osPath(root, "projects/alpha")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Path: "projects", Recursive: true})
	expectFound(t, core, "plan")
	expectFound(t, core, "alpha")
	expectFound(t, core, "report", "docs:Report.pdf")

	// A full scan purges the tombstones for good.
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true, Force: true})
	if n := len(missingNodes(t, core, s.ID)); n != 0 {
		t.Fatalf("%d tombstones left", n)
	}
	expectFound(t, core, "plan")

	// External rename detected by the scan (node identity kept, name changed).
	rename(t, root, "my.notes.txt", "diary.txt")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	expectFound(t, core, "notes")
	expectFound(t, core, "diary", "docs:diary.txt")
}

func TestSearchMigrationBackfillsExistingRows(t *testing.T) {
	ctx := context.Background()
	e, core, s, _ := searchEnv(t)
	ns, err := core.nodes.For(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if hits, err := ns.SearchNodes(ctx, "report", 10); err != nil || len(hits) != 2 {
		t.Fatalf("SearchNodes: %v, %v", hits, err)
	}
	// Rebuild from scratch: dropping the database and scanning again fills the index through the triggers.
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.DBPath); err != nil {
		t.Fatal(err)
	}
	core2 := e.openWith(t)
	defer core2.Close()
	mustScan(t, core2, s.ID, domain.ScanRequest{Recursive: true})
	expectFound(t, core2, "rep", "docs:Report.pdf", "docs:projects/alpha/Report-draft.md")
}

func TestSearchAcrossSpacesMergesAndSkipsOffline(t *testing.T) {
	ctx := context.Background()
	e, core, _, _ := searchEnv(t)
	root2 := filepath.Join(e.data, "photos")
	writeFile(t, root2, "Report-trip.txt", "x")
	writeFile(t, root2, "holiday/report.jpg", "x")
	writeFile(t, root2, "holiday/other.jpg", "x")
	s2, err := core.Spaces.Create(ctx, "photos", root2)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s2.ID, domain.ScanRequest{Recursive: true})

	expectFound(t, core, "report", "docs:Report.pdf", "docs:projects/alpha/Report-draft.md", "photos:Report-trip.txt", "photos:holiday/report.jpg")

	// Restricting to one space.
	res, err := core.Search.Search(ctx, search.Request{Query: "report", SpaceID: s2.ID})
	if err != nil || len(res.Hits) != 2 || res.Hits[0].SpaceID != s2.ID {
		t.Fatalf("one space: %+v, %v", res, err)
	}
	if _, err := core.Search.Search(ctx, search.Request{Query: "report", SpaceID: "nope"}); err == nil {
		t.Fatal("unknown space must fail")
	}

	// The limit applies to the merged list, ordered by rank then name.
	res, err = core.Search.Search(ctx, search.Request{Query: "report", Limit: 3})
	if err != nil || len(res.Hits) != 3 {
		t.Fatalf("limit: %d hits, %v", len(res.Hits), err)
	}
	for i := 1; i < len(res.Hits); i++ {
		a, b := res.Hits[i-1], res.Hits[i]
		if a.Rank > b.Rank || a.Rank == b.Rank && strings.ToLower(a.Node.Name) > strings.ToLower(b.Node.Name) {
			t.Fatalf("hits not ordered: %v then %v", a, b)
		}
	}

	// An offline space is skipped and reported; the others still answer.
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	res, err = core.Search.Search(ctx, search.Request{Query: "report"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) != 2 || len(res.Skipped) != 1 || res.Skipped[0].SpaceID != s2.ID || res.Skipped[0].Reason != domain.SpaceOffline {
		t.Fatalf("offline: %+v", res)
	}
}

// ---- favourites --------------------------------------------------------------

func favPaths(t *testing.T, core *Core) []string {
	t.Helper()
	res, err := core.Search.Favorites(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, h := range res.Hits {
		if !h.Favorite {
			t.Fatalf("favourite not flagged: %+v", h)
		}
		out = append(out, h.SpaceName+":"+h.Path)
	}
	return out
}

func listedFavorite(t *testing.T, core *Core, spaceID, dir, name string) bool {
	t.Helper()
	l, err := core.Spaces.Browse(context.Background(), spaceID, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range l.Nodes {
		if n.Name == name {
			return l.Favorites[n.UUID]
		}
	}
	t.Fatalf("%s/%s not listed", dir, name)
	return false
}

func TestFavoritesSetUnsetAndListingFlag(t *testing.T) {
	ctx := context.Background()
	_, core, s, _ := searchEnv(t)
	rep := mustNode(t, core, s.ID, "Report.pdf")
	proj := mustNode(t, core, s.ID, "projects")

	if err := core.Spaces.SetFavorite(ctx, s.ID, rep.UUID); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.SetFavorite(ctx, s.ID, rep.UUID); err != nil { // idempotent
		t.Fatal(err)
	}
	if err := core.Spaces.SetFavorite(ctx, s.ID, proj.UUID); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.SetFavorite(ctx, s.ID, "no-such-node"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown node: %v", err)
	}
	if err := core.Spaces.SetFavorite(ctx, "no-such-space", rep.UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown space: %v", err)
	}
	if got := favPaths(t, core); !reflect.DeepEqual(got, []string{"docs:projects", "docs:Report.pdf"}) && !sameSet(got, []string{"docs:projects", "docs:Report.pdf"}) {
		t.Fatalf("favourites: %v", got)
	}
	if !listedFavorite(t, core, s.ID, "", "Report.pdf") || listedFavorite(t, core, s.ID, "", "near.txt") {
		t.Fatal("listing flag wrong")
	}
	// The flag shows in search results too.
	res, _ := core.Search.Search(ctx, search.Request{Query: "report"})
	flags := map[string]bool{}
	for _, h := range res.Hits {
		flags[h.Path] = h.Favorite
	}
	if !flags["Report.pdf"] || flags["projects/alpha/Report-draft.md"] {
		t.Fatalf("search flags: %v", flags)
	}

	if err := core.Spaces.UnsetFavorite(ctx, s.ID, rep.UUID); err != nil {
		t.Fatal(err)
	}
	if err := core.Spaces.UnsetFavorite(ctx, s.ID, rep.UUID); err != nil { // idempotent
		t.Fatal(err)
	}
	if got := favPaths(t, core); !reflect.DeepEqual(got, []string{"docs:projects"}) {
		t.Fatalf("after unset: %v", got)
	}
	if listedFavorite(t, core, s.ID, "", "Report.pdf") {
		t.Fatal("listing flag still set")
	}
}

func TestFavoritesSurviveRenameAndMove(t *testing.T) {
	ctx := context.Background()
	_, core, s, _ := searchEnv(t)
	plan := mustNode(t, core, s.ID, "projects/alpha/plan.md")
	alpha := mustNode(t, core, s.ID, "projects/alpha")
	for _, n := range []domain.Node{plan, alpha} {
		if err := core.Spaces.SetFavorite(ctx, s.ID, n.UUID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/projects/alpha/plan.md", Name: sp("roadmap.md")}); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/projects/alpha", ParentPath: sp("/projects/beta")}); err != nil {
		t.Fatal(err)
	}
	if got := favPaths(t, core); !sameSet(got, []string{"docs:projects/beta/alpha", "docs:projects/beta/alpha/roadmap.md"}) {
		t.Fatalf("favourites after rename+move: %v", got)
	}
	if !listedFavorite(t, core, s.ID, "projects/beta/alpha", "roadmap.md") {
		t.Fatal("listing flag lost after rename+move")
	}
}

func TestFavoritesRemovedOnTrashAndPurge(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := searchEnv(t)
	near := mustNode(t, core, s.ID, "near.txt")
	plan := mustNode(t, core, s.ID, "projects/alpha/plan.md")
	budget := mustNode(t, core, s.ID, "projects/beta/budget.xlsx")
	notes := mustNode(t, core, s.ID, "my.notes.txt")
	for _, n := range []domain.Node{near, plan, budget, notes} {
		if err := core.Spaces.SetFavorite(ctx, s.ID, n.UUID); err != nil {
			t.Fatal(err)
		}
	}

	// Trashing drops the favourite (documented): a restored item is not a favourite any more.
	it, err := core.Spaces.Trash(ctx, s.ID, "/near.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := favPaths(t, core); len(got) != 3 {
		t.Fatalf("after trashing a file: %v", got)
	}
	if _, err := core.Spaces.Restore(ctx, s.ID, it.ID); err != nil {
		t.Fatal(err)
	}
	if listedFavorite(t, core, s.ID, "", "near.txt") {
		t.Fatal("restored item is still a favourite")
	}
	// Trashing a folder drops the favourites of everything below it (cascade).
	if _, err := core.Spaces.Trash(ctx, s.ID, "/projects/alpha"); err != nil {
		t.Fatal(err)
	}
	if got := favPaths(t, core); !sameSet(got, []string{"docs:projects/beta/budget.xlsx", "docs:my.notes.txt"}) {
		t.Fatalf("after trashing a folder: %v", got)
	}
	// Setting a favourite on a trashed node is refused.
	if err := core.Spaces.SetFavorite(ctx, s.ID, plan.UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("favourite of a trashed node: %v", err)
	}

	// A tombstone is hidden from the favourites but keeps the mark (a scan may revive it).
	if err := os.Remove(osPath(root, "my.notes.txt")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Path: "/", Recursive: false})
	if got := favPaths(t, core); !sameSet(got, []string{"docs:projects/beta/budget.xlsx"}) {
		t.Fatalf("with a tombstone: %v", got)
	}
	// The full scan purges the node and the favourite with it.
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true, Force: true})
	ns, err := core.nodes.For(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if err := ns.SetFavorite(ctx, notes.UUID, time.Now()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("purged node: %v", err)
	}
	if got := favPaths(t, core); !sameSet(got, []string{"docs:projects/beta/budget.xlsx"}) {
		t.Fatalf("after purge: %v", got)
	}
	// And the row is really gone (not only hidden).
	hits, err := ns.ListFavorites(ctx)
	if err != nil || len(hits) != 1 {
		t.Fatalf("ListFavorites: %v, %v", hits, err)
	}
}

// ---- HTTP --------------------------------------------------------------------

func TestSearchAndFavoritesOverHTTP(t *testing.T) {
	_, core, s, _ := searchEnv(t)
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	do := func(method, url string) (int, string) {
		t.Helper()
		req, err := nethttp.NewRequest(method, srv.URL+url, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := nethttp.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	expect := func(code int, contains string, gotCode int, body string) {
		t.Helper()
		if gotCode != code || !strings.Contains(body, contains) {
			t.Fatalf("got %d %s; want %d containing %q", gotCode, body, code, contains)
		}
	}

	c, b := do("GET", "/api/search")
	expect(400, `"error"`, c, b)
	c, b = do("GET", "/api/search?q=")
	expect(400, `"error"`, c, b)
	c, b = do("GET", "/api/search?q=%20%20")
	expect(400, `"error"`, c, b)
	c, b = do("GET", "/api/search?q=rep&limit=0")
	expect(400, `"error"`, c, b)
	c, b = do("GET", "/api/search?q=rep&limit=abc")
	expect(400, `"error"`, c, b)
	c, b = do("GET", "/api/search?q=rep&space=nope")
	expect(404, `"error"`, c, b)
	c, b = do("GET", "/api/search?q=%22%28%2A-")
	expect(200, `"items":[]`, c, b)

	c, b = do("GET", "/api/search?q=rep&limit=1")
	expect(200, `"space_name":"docs"`, c, b)
	var res struct {
		Items []struct {
			SpaceID    string `json:"space_id"`
			ParentPath string `json:"parent_path"`
			Node       struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Path     string `json:"path"`
				Kind     string `json:"kind"`
				Favorite bool   `json:"favorite"`
			} `json:"node"`
		} `json:"items"`
		Skipped []any `json:"skipped_spaces"`
	}
	if err := json.Unmarshal([]byte(b), &res); err != nil || len(res.Items) != 1 || res.Skipped == nil {
		t.Fatalf("search body: %s (%v)", b, err)
	}
	it := res.Items[0]
	if it.SpaceID != s.ID || !strings.HasPrefix(it.Node.Path, "/") || !strings.HasSuffix(it.Node.Path, it.Node.Name) || it.Node.Kind != "file" {
		t.Fatalf("item: %+v", it)
	}
	if want := it.Node.Path[:len(it.Node.Path)-len(it.Node.Name)]; want != "/" && want != it.ParentPath+"/" {
		t.Fatalf("parent_path %q does not match path %q", it.ParentPath, it.Node.Path)
	}
	c, b = do("GET", "/api/search?q=alp&space="+s.ID)
	expect(200, `"parent_path":"/projects"`, c, b)

	// Favourites.
	id := mustNode(t, core, s.ID, "Report.pdf").UUID
	fav := "/api/spaces/" + s.ID + "/favorites/"
	c, b = do("PUT", fav+id)
	expect(204, "", c, b)
	c, b = do("PUT", fav+id)
	expect(204, "", c, b)
	c, b = do("PUT", fav+"nope")
	expect(404, `"error"`, c, b)
	c, b = do("PUT", "/api/spaces/nope/favorites/"+id)
	expect(404, `"error"`, c, b)
	c, b = do("GET", "/api/favorites")
	expect(200, `"path":"/Report.pdf"`, c, b)
	if !strings.Contains(b, `"favorite":true`) || !strings.Contains(b, `"parent_path":"/"`) {
		t.Fatalf("favourites body: %s", b)
	}
	c, b = do("GET", "/api/spaces/"+s.ID+"/nodes?path=/")
	expect(200, `"id":"`+id+`","name":"Report.pdf","path":"/Report.pdf","kind":"file","size":1,"mtime":`, c, b)
	if strings.Count(b, `"favorite":true`) != 1 || !strings.Contains(b, `"favorite":false`) {
		t.Fatalf("listing flags: %s", b)
	}
	c, b = do("GET", "/api/search?q=report.pdf")
	expect(200, `"favorite":true`, c, b)
	c, b = do("DELETE", fav+id)
	expect(204, "", c, b)
	c, b = do("DELETE", fav+id)
	expect(204, "", c, b)
	c, b = do("GET", "/api/favorites")
	expect(200, `"items":[]`, c, b)
	c, b = do("DELETE", "/api/spaces/nope/favorites/"+id)
	expect(404, `"error"`, c, b)
}

func TestSearchScopedToFolderAndMedia(t *testing.T) {
	_, core, s, root := searchEnv(t)
	writeFile(t, root, "projects/alpha/deep/Report-deep.md", "x")
	writeFile(t, root, "projects/beta/Report-beta.md", "x")
	writeFile(t, root, "projects/beta/report-photo.jpg", "x")
	writeFile(t, root, "Report-clip.mp4", "x")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})

	run := func(q, kind string, folder *string) []string {
		t.Helper()
		res, err := core.Search.Search(context.Background(), search.Request{Query: q, SpaceID: s.ID, Folder: folder, Kind: kind})
		if err != nil {
			t.Fatalf("Search(%q, %q): %v", q, kind, err)
		}
		var out []string
		for _, h := range res.Hits {
			out = append(out, h.Path)
		}
		return out
	}
	p := func(v string) *string { return &v }

	// A folder scope covers the folder and its subfolders, nothing else.
	if got, want := run("report", "", p("/projects/alpha")), []string{"projects/alpha/Report-draft.md", "projects/alpha/deep/Report-deep.md"}; !sameSet(got, want) {
		t.Errorf("alpha scope = %v; want %v", got, want)
	}
	if got, want := run("report", "", p("projects")), []string{"projects/alpha/Report-draft.md", "projects/alpha/deep/Report-deep.md", "projects/beta/Report-beta.md", "projects/beta/report-photo.jpg"}; !sameSet(got, want) {
		t.Errorf("projects scope = %v; want %v", got, want)
	}
	// "" and "/" are the root: the whole space.
	if got := run("report", "", p("/")); len(got) != 6 {
		t.Errorf("root scope = %v; want 6 hits", got)
	}
	// No scope is the whole space too; a path with a trailing or leading slash is the same folder.
	if a, b := run("report", "", nil), run("report", "", p("")); !sameSet(a, b) {
		t.Errorf("nil scope %v differs from root scope %v", a, b)
	}
	if got := run("report", "", p("/projects/alpha/")); len(got) != 2 {
		t.Errorf("trailing slash scope = %v", got)
	}
	// Media only: pictures and videos, no document, no folder.
	if got, want := run("report", "media", nil), []string{"projects/beta/report-photo.jpg", "Report-clip.mp4"}; !sameSet(got, want) {
		t.Errorf("media = %v; want %v", got, want)
	}
	if got, want := run("report", "media", p("projects/beta")), []string{"projects/beta/report-photo.jpg"}; !sameSet(got, want) {
		t.Errorf("media in beta = %v; want %v", got, want)
	}
	// Errors: unknown folder; a folder without a space.
	if _, err := core.Search.Search(context.Background(), search.Request{Query: "report", SpaceID: s.ID, Folder: p("nope")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown folder: %v; want ErrNotFound", err)
	}
	if _, err := core.Search.Search(context.Background(), search.Request{Query: "report", Folder: p("projects")}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("folder without space: %v; want ErrInvalid", err)
	}
}
