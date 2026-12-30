package app

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/inbox"
	"e-drive/internal/space"
)

const byDay = "Photos/<year>/<year>-<month>-<day>"

func photoRule(spaceID, target string) inbox.Rule {
	return inbox.Rule{Name: "Photos", Enabled: true, Mode: inbox.ModeSimple, Kind: inbox.RuleKindPhotos, SpaceID: spaceID, Target: target}
}

func setRules(t *testing.T, core *Core, rules ...inbox.Rule) []inbox.Rule {
	t.Helper()
	out, err := core.Spaces.SetSortingRules(context.Background(), rules)
	if err != nil {
		t.Fatalf("SetSortingRules: %v", err)
	}
	return out
}

func suggestions(t *testing.T, core *Core) map[string]*space.InboxSuggestion {
	t.Helper()
	out := map[string]*space.InboxSuggestion{}
	for _, it := range inboxItems(t, core) {
		out[it.Node.Name] = it.Suggestion
	}
	return out
}

func TestRuleSuggestsAndCreatesTheFolder(t *testing.T) {
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, false)
	mustMkdir(t, core, s.ID, "", "photos") // the target says "Photos"
	mustIngest(t, core, s.ID, toSort, "IMG_20261230_142501.jpg", "x", "")
	mustIngest(t, core, s.ID, toSort, "photos notes.txt", "x", "")
	off := photoRule(s.ID, "Never")
	off.Enabled = false
	setRules(t, core, off, photoRule(s.ID, byDay), photoRule(s.ID, "Second"))

	sugs := suggestions(t, core)
	sug := sugs["IMG_20261230_142501.jpg"]
	if sug == nil || sug.Path != "photos/2026/2026-12-30" || !sug.NewFolder || sug.ReasonCode != inbox.ReasonCodeRule || sug.ReasonParams["rule"] != "Photos" {
		t.Fatalf("suggestion = %+v", sug)
	}
	// A file no rule takes keeps the suggestion made from the names of the folders.
	if o := sugs["photos notes.txt"]; o == nil || o.ReasonCode != inbox.ReasonCodeFolderName || o.NewFolder {
		t.Fatalf("other suggestion = %+v", o)
	}
	if exists(root, "photos/2026") {
		t.Fatal("a suggestion must not create anything")
	}
	id := mustNode(t, core, s.ID, toSort+"/IMG_20261230_142501.jpg").UUID
	res, err := accept(t, core, s.ID, id, "", nil)
	if err != nil || res.Move == nil || res.Move.Path != "photos/2026/2026-12-30/IMG_20261230_142501.jpg" || !exists(root, res.Move.Path) {
		t.Fatalf("accept = %+v, %v", res, err)
	}
	if _, err := core.Spaces.UndoInbox(context.Background(), s.ID, id); err != nil || !exists(root, toSort+"/IMG_20261230_142501.jpg") {
		t.Fatalf("undo: %v", err)
	}
	if sug := suggestions(t, core)["IMG_20261230_142501.jpg"]; sug.NewFolder {
		t.Fatalf("the folder exists now: %+v", sug)
	}
}

func TestRulesAreChecked(t *testing.T) {
	_, core, s, _ := scanned(t)
	enableReceiving(t, core, s.ID, toSort, false)
	ctx := context.Background()
	for code, r := range map[string]inbox.Rule{
		inbox.RuleErrInside: photoRule(s.ID, toSort+"/<year>"),
		inbox.RuleErrSpace:  photoRule("nope", "x"),
		inbox.RuleErrTarget: photoRule(s.ID, "../x"),
	} {
		var re *inbox.RuleError
		if _, err := core.Spaces.SetSortingRules(ctx, []inbox.Rule{r}); !errors.As(err, &re) || re.Code != code {
			t.Errorf("%s: %v", code, err)
		}
		if p, err := core.Spaces.PreviewRule(ctx, r, ""); err != nil || p.Problem == nil || p.Problem.Code != code {
			t.Errorf("preview %s: %+v, %v", code, p, err)
		}
	}
	if _, err := core.Spaces.SetSortingRules(ctx, []inbox.Rule{photoRule(s.ID, ".vault/x")}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("vault: %v", err)
	}
	noName := photoRule(s.ID, "x")
	noName.Name = " "
	if _, err := core.Spaces.SetSortingRules(ctx, []inbox.Rule{noName}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("no name: %v", err)
	}
	saved := setRules(t, core, photoRule(s.ID, "x"), photoRule(s.ID, "y"))
	if saved[0].ID == "" || saved[0].ID == saved[1].ID {
		t.Fatalf("ids = %+v", saved)
	}
	if got, err := core.Spaces.SortingRules(ctx); err != nil || len(got) != 2 || got[0] != saved[0] {
		t.Fatalf("stored = %+v, %v", got, err)
	}
}

func TestPreviewRule(t *testing.T) {
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, false)
	for i := range 7 {
		mustIngest(t, core, s.ID, toSort, fmt.Sprintf("IMG_2026123%d_1.jpg", i%2), "x", "")
	}
	mustIngest(t, core, s.ID, toSort, "DSC_0001.jpg", "x", "")
	r := photoRule(s.ID, byDay)
	r.Name = "" // not needed to try it
	p, err := core.Spaces.PreviewRule(context.Background(), r, "VID_20200105_1.mp4")
	if err != nil || p.Problem != nil || p.Total < 3 || p.Matches != p.Total-1 || p.Sample != "/Photos/2020/2020-01-05" || len(p.Examples) != min(5, p.Matches) {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if exists(root, "Photos") {
		t.Fatal("a preview must not create anything")
	}
}

func TestSortInbox(t *testing.T) {
	core, s1, root1, s2, root2 := twoSpaces(t)
	enableReceiving(t, core, s1.ID, toSort, false)
	pics := photoRule(s2.ID, byDay)
	docs := inbox.Rule{Name: "Bills", Enabled: true, Mode: inbox.ModePattern, Pattern: `^bill_(?<who>[a-z]+)`, SpaceID: s1.ID, Target: "Bills/<who>"}
	setRules(t, core, pics, docs)
	var ids []string
	add := func(name string) {
		mustIngest(t, core, s1.ID, toSort, name, name, "")
		ids = append(ids, mustNode(t, core, s1.ID, toSort+"/"+name).UUID)
	}
	add("IMG_20261230_1.jpg")
	add("IMG_20261230_2.jpg")
	add("IMG_20261231_1.jpg")
	add("bill_edf.pdf")
	add("nothing.xyz")
	done, failed := 0, 0
	err := core.Spaces.SortInbox(context.Background(), ids, space.SortProgress{
		Done: func(n int) { done += n }, Failed: func(string, error) { failed++ },
	})
	if err != nil || done != 4 || failed != 1 {
		t.Fatalf("sort: done %d, failed %d, %v", done, failed, err)
	}
	for _, p := range []string{"Photos/2026/2026-12-30/IMG_20261230_1.jpg", "Photos/2026/2026-12-30/IMG_20261230_2.jpg", "Photos/2026/2026-12-31/IMG_20261231_1.jpg"} {
		if !exists(root2, p) {
			t.Errorf("%s is missing", p)
		}
	}
	if !exists(root1, "Bills/edf/bill_edf.pdf") || !exists(root1, toSort+"/nothing.xyz") {
		t.Error("the files of the space are not where they should be")
	}
	// One move per folder, not one per file, and nothing said about each.
	if moves, err := core.Spaces.ListMoveJobs(context.Background()); err != nil || len(moves) != 2 {
		t.Fatalf("moves = %+v, %v", moves, err)
	}
	if n := inboxCount(t, core); n != 1 {
		t.Fatalf("left = %d", n)
	}
	// Again: everything fails, nothing moves.
	done, failed = 0, 0
	_ = core.Spaces.SortInbox(context.Background(), ids[:3], space.SortProgress{Done: func(n int) { done += n }, Failed: func(string, error) { failed++ }})
	if done != 0 || failed != 3 {
		t.Fatalf("second sort: done %d, failed %d", done, failed)
	}
}
