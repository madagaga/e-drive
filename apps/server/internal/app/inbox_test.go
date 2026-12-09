package app

import (
	"context"
	"errors"
	"os"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

func inboxItems(t *testing.T, core *Core) []space.InboxItem {
	t.Helper()
	res, err := core.Spaces.Inbox(context.Background())
	if err != nil {
		t.Fatalf("Inbox: %v", err)
	}
	return res.Items
}

func inboxNames(t *testing.T, core *Core) []string {
	t.Helper()
	var out []string
	for _, it := range inboxItems(t, core) {
		out = append(out, it.Entry.Node.Name)
	}
	return out
}

func inboxCount(t *testing.T, core *Core) int {
	t.Helper()
	n, err := core.Spaces.InboxCount(context.Background())
	if err != nil {
		t.Fatalf("InboxCount: %v", err)
	}
	if got := len(inboxItems(t, core)); got != n {
		t.Fatalf("InboxCount = %d but the list has %d items", n, got)
	}
	return n
}

func mustMkdir(t *testing.T, core *Core, spaceID, parent, name string) {
	t.Helper()
	if _, err := core.Spaces.Mkdir(context.Background(), spaceID, parent, name, false); err != nil {
		t.Fatalf("Mkdir %s/%s: %v", parent, name, err)
	}
}

func mustMove(t *testing.T, core *Core, spaceID, from, destParent string) space.MoveResult {
	t.Helper()
	res, err := core.Spaces.Move(context.Background(), spaceID, space.MoveRequest{Path: from, ParentPath: &destParent})
	if err != nil {
		t.Fatalf("Move %s -> %s: %v", from, destParent, err)
	}
	return res
}

func moveEvents(t *testing.T, core *Core, sp domain.Space, ext string) []domain.MoveEvent {
	t.Helper()
	ns, err := core.nodes.For(context.Background(), sp)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := ns.ListMoveEventsByExt(context.Background(), ext)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func TestInboxUploadToRootOnly(t *testing.T) {
	_, core, s, _ := scanned(t)
	mustMkdir(t, core, s.ID, "", "Docs")
	mustIngest(t, core, s.ID, "", "root-upload.txt", "x", "")
	mustIngest(t, core, s.ID, "Docs", "deep-upload.txt", "x", "")

	items := inboxItems(t, core)
	if len(items) != 1 || items[0].Entry.Node.Name != "root-upload.txt" || items[0].Entry.Item.Source != domain.InboxSourceUpload {
		t.Fatalf("inbox = %v", inboxNames(t, core))
	}
	if items[0].SpaceID != s.ID || items[0].SpaceName != s.Name || items[0].Suggestion != nil {
		t.Fatalf("item = %+v", items[0])
	}
	if n := inboxCount(t, core); n != 1 {
		t.Fatalf("count = %d", n)
	}
	// An upload that replaces an existing file is not a new file.
	mustIngest(t, core, s.ID, "", "f1.txt", "new content", space.OnConflictReplace)
	if got := inboxNames(t, core); len(got) != 1 {
		t.Fatalf("inbox after replace = %v", got)
	}
}

func TestInboxScanDoesNotFloodOnFirstScan(t *testing.T) {
	e := newEnv(t)
	core := e.openWith(t)
	s, root := seedSpace(t, e, core) // 11 files, 10 of them in the root

	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true}) // first full scan: adopts the disk
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("first scan filled the inbox: %v", inboxNames(t, core))
	}

	writeFile(t, root, "later.txt", "later")
	writeFile(t, root, "a/later-deep.txt", "deep")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	items := inboxItems(t, core)
	if len(items) != 1 || items[0].Entry.Node.Name != "later.txt" || items[0].Entry.Item.Source != domain.InboxSourceScan {
		t.Fatalf("inbox = %v", inboxNames(t, core))
	}

	// A root-only scan finds new files too, and a rescan does not duplicate or revive anything.
	writeFile(t, root, "shallow.txt", "s")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: false})
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	if got := inboxNames(t, core); !sameSet(got, []string{"later.txt", "shallow.txt"}) {
		t.Fatalf("inbox = %v", got)
	}

	// A file moved into the root from a subfolder on disk is not new.
	rename(t, root, "a/x.txt", "x-moved.txt")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	if got := inboxNames(t, core); !sameSet(got, []string{"later.txt", "shallow.txt"}) {
		t.Fatalf("inbox after external move = %v", got)
	}
}

func TestMoveJournal(t *testing.T) {
	_, core, s, _ := scanned(t)
	mustMkdir(t, core, s.ID, "", "Admin")

	newName := "renamed.txt"
	if _, err := core.Spaces.Move(context.Background(), s.ID, space.MoveRequest{Path: "f2.txt", Name: &newName}); err != nil {
		t.Fatal(err)
	}
	if evs := moveEvents(t, core, s, "txt"); len(evs) != 0 {
		t.Fatalf("a rename was journaled: %+v", evs)
	}

	n := mustNode(t, core, s.ID, "f1.txt")
	mustMove(t, core, s.ID, "f1.txt", "Admin")
	evs := moveEvents(t, core, s, "txt")
	if len(evs) != 1 {
		t.Fatalf("events = %+v", evs)
	}
	ev := evs[0]
	admin := mustNode(t, core, s.ID, "Admin")
	if ev.NodeUUID != n.UUID || ev.Name != "f1.txt" || ev.Ext != "txt" || ev.Origin != domain.MoveOriginManual || ev.ToParent != admin.UUID || ev.FromParent == "" || ev.FromParent == ev.ToParent {
		t.Fatalf("event = %+v", ev)
	}

	// Move and rename together is a move; a failed move is not journaled.
	other := "other.txt"
	dest := "Admin"
	if _, err := core.Spaces.Move(context.Background(), s.ID, space.MoveRequest{Path: "f3.txt", Name: &other, ParentPath: &dest}); err != nil {
		t.Fatal(err)
	}
	if _, err := core.Spaces.Move(context.Background(), s.ID, space.MoveRequest{Path: "f4.txt", ParentPath: &dest, Name: &other}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("collision err = %v", err)
	}
	if evs := moveEvents(t, core, s, "txt"); len(evs) != 2 || evs[0].Name != "other.txt" {
		t.Fatalf("events = %+v", evs)
	}
}

func TestInboxSuggestions(t *testing.T) {
	_, core, s, _ := scanned(t)
	mustMkdir(t, core, s.ID, "", "Admin")
	mustMkdir(t, core, s.ID, "Admin", "Bank")
	mustMkdir(t, core, s.ID, "", "Vacation 2027")

	// Nothing learned yet: no suggestion.
	mustIngest(t, core, s.ID, "", "Invoice January.pdf", "x", "")
	mustIngest(t, core, s.ID, "", "invoice-february.pdf", "x", "")
	for _, it := range inboxItems(t, core) {
		if it.Suggestion != nil {
			t.Fatalf("unexpected suggestion for %s: %+v", it.Entry.Node.Name, it.Suggestion)
		}
	}
	// One past move is not enough, two are.
	mustMove(t, core, s.ID, "Invoice January.pdf", "Admin/Bank")
	mustIngest(t, core, s.ID, "", "invoice-march.pdf", "x", "")
	if sug := suggestionFor(t, core, "invoice-march.pdf"); sug != nil {
		t.Fatalf("suggestion after one move: %+v", sug)
	}
	mustMove(t, core, s.ID, "invoice-february.pdf", "Admin/Bank")
	sug := suggestionFor(t, core, "invoice-march.pdf")
	if sug == nil || sug.Path != "Admin/Bank" || sug.Reason != "2 similar files were moved to Admin/Bank" {
		t.Fatalf("journal suggestion = %+v", sug)
	}

	// Another extension does not match the journal.
	mustIngest(t, core, s.ID, "", "invoice-april.txt", "x", "")
	if sug := suggestionFor(t, core, "invoice-april.txt"); sug != nil {
		t.Fatalf("suggestion for another extension: %+v", sug)
	}

	// Fallback: the name of a folder appears in the file name (case and accents ignored).
	mustIngest(t, core, s.ID, "", "vacation_2027 plan.docx", "x", "")
	sug = suggestionFor(t, core, "vacation_2027 plan.docx")
	if sug == nil || sug.Path != "Vacation 2027" || sug.Reason != "File name matches folder \u201cVacation 2027\u201d" {
		t.Fatalf("folder name suggestion = %+v", sug)
	}

	// A suggested folder that was deleted is not suggested any more.
	if _, err := core.Spaces.Trash(context.Background(), s.ID, "Admin/Bank"); err != nil {
		t.Fatal(err)
	}
	if sug := suggestionFor(t, core, "invoice-march.pdf"); sug != nil {
		t.Fatalf("suggestion for a deleted folder: %+v", sug)
	}
}

func suggestionFor(t *testing.T, core *Core, name string) *struct{ Path, Reason string } {
	t.Helper()
	for _, it := range inboxItems(t, core) {
		if it.Entry.Node.Name == name {
			if it.Suggestion == nil {
				return nil
			}
			return &struct{ Path, Reason string }{it.Suggestion.Path, it.Suggestion.Reason}
		}
	}
	t.Fatalf("%s is not in the inbox: %v", name, inboxNames(t, core))
	return nil
}

func TestInboxAcceptCollisionAndUndo(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	mustMkdir(t, core, s.ID, "", "Docs")
	mustIngest(t, core, s.ID, "Docs", "doc.pdf", "already there", "")
	up := mustIngest(t, core, s.ID, "", "doc.pdf", "from the inbox", "")
	id := up.Node.UUID

	// No destination and no suggestion: refused.
	if _, err := core.Spaces.AcceptInbox(ctx, s.ID, id, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept without destination: %v", err)
	}
	// An unknown item or a file path that is not a folder are refused.
	if _, err := core.Spaces.AcceptInbox(ctx, s.ID, "nope", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("accept unknown: %v", err)
	}
	notFolder := "f1.txt"
	if _, err := core.Spaces.AcceptInbox(ctx, s.ID, id, &notFolder); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept into a file: %v", err)
	}

	dest := "/Docs"
	res, err := core.Spaces.AcceptInbox(ctx, s.ID, id, &dest)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if res.Path != "Docs/doc (1).pdf" || res.Node.UUID != id {
		t.Fatalf("accept result = %+v", res)
	}
	if got := readDisk(t, root, "Docs/doc.pdf"); got != "already there" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	if got := readDisk(t, root, "Docs/doc (1).pdf"); got != "from the inbox" || exists(root, "doc.pdf") {
		t.Fatalf("moved file: %q", got)
	}
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("inbox after accept = %v", inboxNames(t, core))
	}
	evs := moveEvents(t, core, s, "pdf")
	if len(evs) != 1 || evs[0].Origin != domain.MoveOriginInbox || evs[0].NodeUUID != id {
		t.Fatalf("journal after accept = %+v", evs)
	}
	// A decided item cannot be accepted again.
	if _, err := core.Spaces.AcceptInbox(ctx, s.ID, id, &dest); !errors.Is(err, domain.ErrNotFound) && !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second accept: %v", err)
	}

	// Undo puts the file back in the root (its name is free there) and into the inbox.
	writeFile(t, root, "doc (1).pdf", "squatter") // the undo has to suffix the name
	res, err = core.Spaces.UndoInbox(ctx, s.ID, id)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if res.Path != "doc (1) (1).pdf" || res.Node.UUID != id {
		t.Fatalf("undo result = %+v", res)
	}
	if got := readDisk(t, root, "doc (1) (1).pdf"); got != "from the inbox" || exists(root, "Docs/doc (1).pdf") {
		t.Fatalf("undone file: %q", got)
	}
	if got := inboxNames(t, core); len(got) != 1 || got[0] != "doc (1) (1).pdf" {
		t.Fatalf("inbox after undo = %v", got)
	}
	if evs := moveEvents(t, core, s, "pdf"); len(evs) != 0 {
		t.Fatalf("journal after undo = %+v", evs)
	}
	if _, err := core.Spaces.UndoInbox(ctx, s.ID, id); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("undo of a pending item: %v", err)
	}
	// ... and can be accepted again.
	if _, err := core.Spaces.AcceptInbox(ctx, s.ID, id, &dest); err != nil {
		t.Fatalf("accept again: %v", err)
	}
}

func TestInboxAcceptSuggestion(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	mustMkdir(t, core, s.ID, "", "Taxes")
	mustIngest(t, core, s.ID, "", "taxes-2025.txt", "x", "")
	up := mustIngest(t, core, s.ID, "", "memo.txt", "x", "")
	// "taxes-2025.txt" matches the folder "Taxes" by name; memo.txt has nothing.
	taxes := ""
	for _, it := range inboxItems(t, core) {
		if it.Entry.Node.Name == "taxes-2025.txt" {
			taxes = it.Entry.Node.UUID
			if it.Suggestion == nil || it.Suggestion.Path != "Taxes" {
				t.Fatalf("suggestion = %+v", it.Suggestion)
			}
		}
	}
	if _, err := core.Spaces.AcceptInbox(ctx, s.ID, up.Node.UUID, nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept without suggestion: %v", err)
	}
	res, err := core.Spaces.AcceptInbox(ctx, s.ID, taxes, nil)
	if err != nil || res.Path != "Taxes/taxes-2025.txt" || !exists(root, "Taxes/taxes-2025.txt") {
		t.Fatalf("accept by suggestion: %+v %v", res, err)
	}
}

func TestInboxDismiss(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	up := mustIngest(t, core, s.ID, "", "keep-here.txt", "x", "")
	if err := core.Spaces.DismissInbox(ctx, s.ID, up.Node.UUID); err != nil {
		t.Fatal(err)
	}
	if n := inboxCount(t, core); n != 0 || !exists(root, "keep-here.txt") {
		t.Fatalf("after dismiss: %v", inboxNames(t, core))
	}
	if err := core.Spaces.DismissInbox(ctx, s.ID, up.Node.UUID); err != nil { // idempotent
		t.Fatal(err)
	}
	// A rescan does not bring a dismissed file back.
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("dismissed file came back: %v", inboxNames(t, core))
	}
	if _, err := core.Spaces.UndoInbox(ctx, s.ID, up.Node.UUID); err != nil {
		t.Fatalf("undo dismiss: %v", err)
	}
	if got := inboxNames(t, core); len(got) != 1 || got[0] != "keep-here.txt" {
		t.Fatalf("after undo dismiss: %v", got)
	}
	if err := core.Spaces.DismissInbox(ctx, s.ID, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("dismiss unknown: %v", err)
	}
}

func TestInboxItemVanishes(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	mustMkdir(t, core, s.ID, "", "Docs")
	a := mustIngest(t, core, s.ID, "", "trashed.txt", "x", "")
	mustIngest(t, core, s.ID, "", "moved.txt", "x", "")
	mustIngest(t, core, s.ID, "", "deleted.txt", "x", "")
	mustIngest(t, core, s.ID, "", "stays.txt", "x", "")
	if n := inboxCount(t, core); n != 4 {
		t.Fatalf("inbox = %v", inboxNames(t, core))
	}

	if _, err := core.Spaces.Trash(ctx, s.ID, "trashed.txt"); err != nil {
		t.Fatal(err)
	}
	mustMove(t, core, s.ID, "moved.txt", "Docs")
	if err := os.Remove(osPath(root, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	if got := inboxNames(t, core); len(got) != 1 || got[0] != "stays.txt" {
		t.Fatalf("inbox = %v", got)
	}
	if err := core.Spaces.DismissInbox(ctx, s.ID, a.Node.UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("dismiss of a trashed file: %v", err)
	}
}
