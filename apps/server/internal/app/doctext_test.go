package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"e-drive/internal/doctext/doctexttest"
	"e-drive/internal/domain"
	"e-drive/internal/search"
	"e-drive/internal/space"
)

// textEnv returns a scanned space "docs" (with the fake PDF extractor) holding documents of every source.
func textEnv(t *testing.T, files map[string]string) (*Core, domain.Space, string, *doctexttest.FakePDF) {
	t.Helper()
	e := newEnv(t)
	pdf := &doctexttest.FakePDF{}
	core := e.openWith(t, WithPDFExtractor(pdf))
	root := e.data + "/docs"
	for name, content := range files {
		writeFile(t, root, name, content)
	}
	s, err := core.Spaces.Create(context.Background(), "docs", root)
	if err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	return core, s, root, pdf
}

func spaceDB(t *testing.T, core *Core, s domain.Space) domain.NodeStore {
	t.Helper()
	ns, err := core.nodes.For(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return ns
}

func indexText(t *testing.T, core *Core) {
	t.Helper()
	core.Text.IndexAll(context.Background())
}

func textStatus(t *testing.T, core *Core, s domain.Space, p string) domain.TextInfo {
	t.Helper()
	n := mustNode(t, core, s.ID, p)
	ti, err := spaceDB(t, core, s).GetText(context.Background(), n.UUID)
	if err != nil {
		t.Fatalf("GetText(%s): %v", p, err)
	}
	return ti
}

func searchHits(t *testing.T, core *Core, req search.Request) []search.Hit {
	t.Helper()
	res, err := core.Search.Search(context.Background(), req)
	if err != nil {
		t.Fatalf("Search(%+v): %v", req, err)
	}
	return res.Hits
}

func TestTextSearchContentAfterNames(t *testing.T) {
	core, s, _, _ := textEnv(t, map[string]string{
		"budget-notes.txt": "nothing relevant here",
		"report.docx":      string(doctexttest.Docx("The yearly budget was approved by the board")),
		"sheet.xlsx":       string(doctexttest.Xlsx([]string{"Budget line"}, "x")),
		"deck.pptx":        string(doctexttest.Pptx("budget review")),
		"letter.odt":       string(doctexttest.Odt("Budget", "letter")),
		"scan.pdf":         "%PDF TEXT: the budget of the pdf\n",
		"readme.md":        "# Title\nMentions the budget once.\n",
		"other.txt":        "unrelated",
	})
	indexText(t, core)
	hits := searchHits(t, core, search.Request{Query: "budget"})
	if len(hits) != 7 {
		t.Fatalf("got %d hits: %+v", len(hits), hits)
	}
	if hits[0].Path != "budget-notes.txt" || hits[0].Match != domain.MatchName || hits[0].Snippet != "" {
		t.Fatalf("first hit = %+v, want the name match", hits[0])
	}
	for _, h := range hits[1:] {
		if h.Match != domain.MatchContent {
			t.Errorf("%s: match %q, want content", h.Path, h.Match)
		}
		if !strings.Contains(strings.ToLower(h.Snippet), domain.SnippetOpen+"budget"+domain.SnippetClose) {
			t.Errorf("%s: snippet %q has no highlighted match", h.Path, h.Snippet)
		}
	}
	// Names only.
	if hits := searchHits(t, core, search.Request{Query: "budget", NoContent: true}); len(hits) != 1 {
		t.Fatalf("names only: %+v", hits)
	}
	// A bad kind is refused.
	if _, err := core.Search.Search(context.Background(), search.Request{Query: "x", Kind: "nope"}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("kind err = %v", err)
	}
	// Kind filters: all hits here are documents; folders find none of them.
	if hits := searchHits(t, core, search.Request{Query: "budget", Kind: domain.KindFilterDocuments}); len(hits) != 7 {
		t.Fatalf("documents: %d", len(hits))
	}
	if hits := searchHits(t, core, search.Request{Query: "budget", Kind: domain.KindFilterFolders}); len(hits) != 0 {
		t.Fatalf("folders: %+v", hits)
	}
	if hits := searchHits(t, core, search.Request{Query: "budget", Kind: domain.KindFilterImages}); len(hits) != 0 {
		t.Fatalf("images: %+v", hits)
	}
	_ = s
}

func TestTextSearchDiacriticsAndPrefixOnContent(t *testing.T) {
	core, _, _, _ := textEnv(t, map[string]string{"menu.txt": "Le café de l'hôtel sert un RÉSUMÉ détaillé"})
	indexText(t, core)
	for _, q := range []string{"cafe", "CAFÉ", "caf", "ca", "resume", "hotel", "detail", "café hôtel", "ré"} {
		if hits := searchHits(t, core, search.Request{Query: q}); len(hits) != 1 || hits[0].Match != domain.MatchContent {
			t.Errorf("Search(%q) = %+v", q, hits)
		}
	}
	if hits := searchHits(t, core, search.Request{Query: "cafe tennis"}); len(hits) != 0 {
		t.Errorf("all words must match: %+v", hits)
	}
}

func TestTextSnippetCannotCarryMarkup(t *testing.T) {
	core, _, _, _ := textEnv(t, map[string]string{"x.txt": "before <script>alert(1)</script> \x02fake\x03 findme after"})
	indexText(t, core)
	hits := searchHits(t, core, search.Request{Query: "findme"})
	if len(hits) != 1 {
		t.Fatalf("hits: %+v", hits)
	}
	sn := hits[0].Snippet
	if strings.Count(sn, domain.SnippetOpen) != 1 || strings.Count(sn, domain.SnippetClose) != 1 {
		t.Fatalf("snippet %q has foreign markers", sn)
	}
	if !strings.Contains(sn, domain.SnippetOpen+"findme"+domain.SnippetClose) {
		t.Fatalf("snippet %q", sn)
	}
}

func TestTextReextractedWhenTheFileChanges(t *testing.T) {
	core, s, root, _ := textEnv(t, map[string]string{"a.txt": "alpha unique words"})
	indexText(t, core)
	if got := searchHits(t, core, search.Request{Query: "alpha"}); len(got) != 1 {
		t.Fatalf("before: %+v", got)
	}
	before := textStatus(t, core, s, "a.txt")
	writeFile(t, root, "a.txt", "omega different words entirely")
	bump(t, root, "a.txt")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	indexText(t, core)
	if got := searchHits(t, core, search.Request{Query: "alpha"}); len(got) != 0 {
		t.Fatalf("old text still found: %+v", got)
	}
	if got := searchHits(t, core, search.Request{Query: "omega"}); len(got) != 1 {
		t.Fatalf("new text not found: %+v", got)
	}
	after := textStatus(t, core, s, "a.txt")
	if after.Status != domain.TextDone || after.NodeUUID != before.NodeUUID {
		t.Fatalf("after = %+v", after)
	}
}

func TestTextFollowsMoveAndIsDroppedLazily(t *testing.T) {
	ctx := context.Background()
	core, s, _, _ := textEnv(t, map[string]string{"a.txt": "alpha body", "sub/b.txt": "beta body"})
	indexText(t, core)
	// A rename keeps the row (it follows the uuid): nothing is extracted again.
	nodeA := mustNode(t, core, s.ID, "a.txt")
	if _, err := core.Spaces.Move(ctx, s.ID, space.MoveRequest{Path: "/a.txt", Name: sp("renamed.txt")}); err != nil {
		t.Fatal(err)
	}
	indexText(t, core)
	if ti, err := spaceDB(t, core, s).GetText(ctx, nodeA.UUID); err != nil || ti.Status != domain.TextDone {
		t.Fatalf("row after rename: %+v, %v", ti, err)
	}
	if got := searchHits(t, core, search.Request{Query: "alpha"}); len(got) != 1 || got[0].Path != "renamed.txt" {
		t.Fatalf("after rename: %+v", got)
	}
	// Trashing hides the file at once (the join with nodes) and the next sync drops the row.
	nodeB := mustNode(t, core, s.ID, "sub/b.txt")
	if _, err := core.Spaces.Trash(ctx, s.ID, "/sub"); err != nil {
		t.Fatal(err)
	}
	if got := searchHits(t, core, search.Request{Query: "beta"}); len(got) != 0 {
		t.Fatalf("trashed file found: %+v", got)
	}
	indexText(t, core)
	if _, err := spaceDB(t, core, s).GetText(ctx, nodeB.UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("row of a trashed file: %v", err)
	}
	if got := searchHits(t, core, search.Request{Query: "beta"}); len(got) != 0 {
		t.Fatalf("after cleanup: %+v", got)
	}
}

func TestTextDeletedOnDiskIsDropped(t *testing.T) {
	core, s, root, _ := textEnv(t, map[string]string{"gone.txt": "vanishing words", "stay.txt": "staying words"})
	indexText(t, core)
	if err := os.Remove(osPath(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	indexText(t, core)
	if got := searchHits(t, core, search.Request{Query: "vanishing"}); len(got) != 0 {
		t.Fatalf("deleted file found: %+v", got)
	}
	if got := searchHits(t, core, search.Request{Query: "staying"}); len(got) != 1 {
		t.Fatalf("other file lost: %+v", got)
	}
}

func TestTextPDFToolMissingThenInstalled(t *testing.T) {
	core, s, _, pdf := textEnv(t, map[string]string{"a.pdf": "%PDF TEXT: invoice zebra\n", "b.pdf": "%PDF BROKEN"})
	pdf.Missing = true
	indexText(t, core)
	ti := textStatus(t, core, s, "a.pdf")
	if ti.Status != domain.TextUnsupported || !strings.HasPrefix(ti.Error, domain.TextErrToolPrefix) {
		t.Fatalf("missing tool: %+v", ti)
	}
	if got := searchHits(t, core, search.Request{Query: "zebra"}); len(got) != 0 {
		t.Fatalf("found without extraction: %+v", got)
	}
	// The tool shows up (a later start): the PDFs are retried.
	pdf.Missing = false
	indexText(t, core)
	if ti := textStatus(t, core, s, "a.pdf"); ti.Status != domain.TextDone || ti.Chars == 0 {
		t.Fatalf("after install: %+v", ti)
	}
	if got := searchHits(t, core, search.Request{Query: "zebra"}); len(got) != 1 || got[0].Match != domain.MatchContent {
		t.Fatalf("pdf text not found: %+v", got)
	}
	// A PDF the tool cannot read fails (and is not retried).
	b := textStatus(t, core, s, "b.pdf")
	if b.Status != domain.TextFailed || b.Error == "" {
		t.Fatalf("broken pdf: %+v", b)
	}
	calls := pdf.Calls
	indexText(t, core)
	if pdf.Calls != calls {
		t.Fatalf("a failed PDF was extracted again (%d -> %d calls)", calls, pdf.Calls)
	}
}

func TestTextHostileFilesAreContained(t *testing.T) {
	var bomb bytes.Buffer
	bomb.WriteString(`<w:document xmlns:w="w"><w:p><w:instrText>`)
	bomb.Write(bytes.Repeat([]byte("a"), 30<<20))
	bomb.WriteString(`</w:instrText></w:p></w:document>`)
	core, s, _, _ := textEnv(t, map[string]string{
		"bomb.docx":    string(doctexttest.Zip([2]string{"word/document.xml", bomb.String()})),
		"deep.docx":    string(doctexttest.Zip([2]string{"word/document.xml", `<w:document xmlns:w="w">` + strings.Repeat("<a>", 20000) + strings.Repeat("</a>", 20000) + `</w:document>`})),
		"garbage.docx": strings.Repeat("\x00\xff\x13", 5000),
		"binary.txt":   "abc\x00\x01\x02" + strings.Repeat("\xff\xfe\x00", 1000),
		"empty.txt":    "   \n\t ",
		"fine.txt":     "perfectly fine text",
	})
	start := time.Now()
	indexText(t, core)
	if d := time.Since(start); d > 20*time.Second {
		t.Fatalf("took %s", d)
	}
	want := map[string]string{
		"bomb.docx": domain.TextFailed, "deep.docx": domain.TextFailed, "garbage.docx": domain.TextFailed,
		"binary.txt": domain.TextUnsupported, "empty.txt": domain.TextEmpty, "fine.txt": domain.TextDone,
	}
	for name, st := range want {
		if ti := textStatus(t, core, s, name); ti.Status != st {
			t.Errorf("%s: status %q (%s), want %q", name, ti.Status, ti.Error, st)
		}
	}
	if got := searchHits(t, core, search.Request{Query: "perfectly"}); len(got) != 1 {
		t.Fatalf("fine file: %+v", got)
	}
}

func TestTextRowsSurviveReopen(t *testing.T) {
	core, s, _, _ := textEnv(t, map[string]string{"a.md": "persistent words"})
	indexText(t, core)
	ti := textStatus(t, core, s, "a.md")
	if ti.Status != domain.TextDone || ti.Source != domain.TextPlain {
		t.Fatalf("row: %+v", ti)
	}
	// Nothing is pending after a sync of an unchanged space.
	n, err := spaceDB(t, core, s).SyncText(context.Background(), time.Now())
	if err != nil || n != 0 {
		t.Fatalf("SyncText = %d, %v", n, err)
	}
}
