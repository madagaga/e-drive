package app

import (
	"context"
	"errors"
	"os"
	"testing"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

// toSort is the receiving folder used by the tests.
const toSort = "To sort"

// enableReceiving turns the receiving folder on at path p of a space.
func enableReceiving(t *testing.T, core *Core, spaceID, p string, includeSubfolders bool) space.ReceivingInfo {
	t.Helper()
	info, err := core.Spaces.SetReceivingFolder(context.Background(), space.ReceivingConfig{
		Enabled: true, SpaceID: spaceID, Path: p, IncludeSubfolders: includeSubfolders,
	})
	if err != nil {
		t.Fatalf("SetReceivingFolder: %v", err)
	}
	return info
}

func inboxList(t *testing.T, core *Core, parent string) space.InboxResult {
	t.Helper()
	res, err := core.Spaces.Inbox(context.Background(), parent)
	if err != nil {
		t.Fatalf("Inbox(%q): %v", parent, err)
	}
	return res
}

func inboxItems(t *testing.T, core *Core) []space.InboxItem { return inboxList(t, core, "").Items }

func inboxNames(t *testing.T, core *Core) []string {
	t.Helper()
	var out []string
	for _, it := range inboxItems(t, core) {
		out = append(out, it.Node.Name)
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

func accept(t *testing.T, core *Core, spaceID, nodeID string, destSpace string, dest *string) (space.AcceptResult, error) {
	t.Helper()
	return core.Spaces.AcceptInbox(context.Background(), spaceID, nodeID, space.InboxDestination{SpaceID: destSpace, Path: dest})
}

func TestInboxIsOffByDefault(t *testing.T) {
	_, core, s, _ := scanned(t)
	mustIngest(t, core, s.ID, "", "root-upload.txt", "x", "")

	res := inboxList(t, core, "")
	if res.Enabled || len(res.Items) != 0 {
		t.Fatalf("inbox = %+v", res)
	}
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("count = %d", n)
	}
	if _, err := accept(t, core, s.ID, mustNode(t, core, s.ID, "f1.txt").UUID, "", nil); !errors.Is(err, domain.ErrReceivingDisabled) {
		t.Fatalf("accept while disabled: %v", err)
	}
	if err := core.Spaces.DismissInbox(context.Background(), s.ID, "x"); !errors.Is(err, domain.ErrReceivingDisabled) {
		t.Fatalf("dismiss while disabled: %v", err)
	}
	info, err := core.Spaces.ReceivingFolder(context.Background())
	if err != nil || info.Enabled || info.Proposed == nil || info.Proposed.ID != s.ID {
		t.Fatalf("info = %+v, %v", info, err)
	}
}

func TestInboxIsTheReceivingFolderOnly(t *testing.T) {
	_, core, s, root := scanned(t)
	info := enableReceiving(t, core, s.ID, toSort, true)
	if !info.Enabled || info.Path != toSort || !exists(root, toSort) {
		t.Fatalf("info = %+v (folder exists: %v)", info, exists(root, toSort))
	}
	mustMkdir(t, core, s.ID, "", "Docs")

	// What lands elsewhere is not in the inbox: root uploads, deep uploads, files a scan finds.
	mustIngest(t, core, s.ID, "", "root-upload.txt", "x", "")
	mustIngest(t, core, s.ID, "Docs", "deep-upload.txt", "x", "")
	writeFile(t, root, "found-by-scan.txt", "x")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("inbox = %v", inboxNames(t, core))
	}

	// What lands in the folder is, loose files one by one and a subfolder as one unit.
	mustIngest(t, core, s.ID, toSort, "phone.jpg", "x", "")
	mustIngest(t, core, s.ID, toSort, "note.txt", "x", "")
	mustMkdir(t, core, s.ID, toSort, "Holiday")
	mustIngest(t, core, s.ID, toSort+"/Holiday", "a.jpg", "x", "")
	mustIngest(t, core, s.ID, toSort+"/Holiday", "b.jpg", "x", "")
	items := inboxItems(t, core)
	if got := inboxNames(t, core); !sameSet(got, []string{"phone.jpg", "note.txt", "Holiday"}) {
		t.Fatalf("inbox = %v", got)
	}
	for _, it := range items {
		if it.Node.Name == "Holiday" && (it.Node.Kind != domain.KindFolder || it.Children != 2 || it.Path != toSort+"/Holiday") {
			t.Fatalf("unit = %+v", it)
		}
	}
	if n := inboxCount(t, core); n != 3 {
		t.Fatalf("count = %d", n)
	}
	// The unit can be expanded: its files, one by one.
	var sub []string
	for _, it := range inboxList(t, core, "Holiday").Items {
		sub = append(sub, it.Node.Name)
	}
	if !sameSet(sub, []string{"a.jpg", "b.jpg"}) {
		t.Fatalf("expanded unit = %v", sub)
	}
	// Elsewhere than in the folder cannot be listed or decided.
	if _, err := core.Spaces.Inbox(context.Background(), "../Docs"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("listing outside the folder: %v", err)
	}
	if err := core.Spaces.DismissInbox(context.Background(), s.ID, mustNode(t, core, s.ID, "Docs/deep-upload.txt").UUID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("dismiss of a file outside the folder: %v", err)
	}
}

func TestInboxLooseFilesOnly(t *testing.T) {
	_, core, s, _ := scanned(t)
	enableReceiving(t, core, s.ID, toSort, false)
	mustIngest(t, core, s.ID, toSort, "loose.txt", "x", "")
	mustMkdir(t, core, s.ID, toSort, "Sub")
	mustIngest(t, core, s.ID, toSort+"/Sub", "inside.txt", "x", "")
	if got := inboxNames(t, core); len(got) != 1 || got[0] != "loose.txt" {
		t.Fatalf("inbox = %v", got)
	}
	if _, err := core.Spaces.Inbox(context.Background(), "Sub"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("listing a subfolder: %v", err)
	}
}

func TestInboxRootOfADedicatedSpace(t *testing.T) {
	core, _, _, s2, root2 := twoSpaces(t)
	enableReceiving(t, core, s2.ID, "", true)
	writeFile(t, root2, "dropped.txt", "x")
	mustScan(t, core, s2.ID, domain.ScanRequest{Recursive: true})
	if got := inboxNames(t, core); len(got) != 1 || got[0] != "dropped.txt" {
		t.Fatalf("inbox = %v", got)
	}
}

func TestInboxFolderOfflineAndDisabledAgain(t *testing.T) {
	_, core, s, root := scanned(t)
	ctx := context.Background()
	enableReceiving(t, core, s.ID, toSort, true)
	mustIngest(t, core, s.ID, toSort, "waiting.txt", "x", "")

	if err := core.Store.SetSpaceStatus(ctx, s.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	res := inboxList(t, core, "")
	if !res.Enabled || res.Problem != space.ReceivingProblemOffline || len(res.Items) != 0 {
		t.Fatalf("offline inbox = %+v", res)
	}
	if err := core.Store.SetSpaceStatus(ctx, s.ID, domain.SpaceActive); err != nil {
		t.Fatal(err)
	}

	// Turning it off touches nothing: the files stay, the folder is an ordinary one, the location is remembered.
	info, err := core.Spaces.SetReceivingFolder(ctx, space.ReceivingConfig{Enabled: false})
	if err != nil || info.Enabled || info.Path != toSort || info.SpaceID != s.ID {
		t.Fatalf("disable: %+v %v", info, err)
	}
	if !exists(root, toSort+"/waiting.txt") {
		t.Fatal("disabling moved a file")
	}
	if res := inboxList(t, core, ""); res.Enabled || len(res.Items) != 0 {
		t.Fatalf("inbox after disabling = %+v", res)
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
	enableReceiving(t, core, s.ID, toSort, false)

	// Nothing learned yet: no suggestion.
	mustIngest(t, core, s.ID, toSort, "Invoice January.pdf", "x", "")
	mustIngest(t, core, s.ID, toSort, "invoice-february.pdf", "x", "")
	for _, it := range inboxItems(t, core) {
		if it.Suggestion != nil {
			t.Fatalf("unexpected suggestion for %s: %+v", it.Node.Name, it.Suggestion)
		}
	}
	// One past move is not enough, two are.
	mustMove(t, core, s.ID, toSort+"/Invoice January.pdf", "Admin/Bank")
	mustIngest(t, core, s.ID, toSort, "invoice-march.pdf", "x", "")
	if sug := suggestionFor(t, core, "invoice-march.pdf"); sug != nil {
		t.Fatalf("suggestion after one move: %+v", sug)
	}
	mustMove(t, core, s.ID, toSort+"/invoice-february.pdf", "Admin/Bank")
	sug := suggestionFor(t, core, "invoice-march.pdf")
	if sug == nil || sug.Path != "Admin/Bank" || sug.Reason != "2 similar files were moved to Admin/Bank" || sug.SpaceID != s.ID {
		t.Fatalf("journal suggestion = %+v", sug)
	}

	// Another extension does not match the journal.
	mustIngest(t, core, s.ID, toSort, "invoice-april.txt", "x", "")
	if sug := suggestionFor(t, core, "invoice-april.txt"); sug != nil {
		t.Fatalf("suggestion for another extension: %+v", sug)
	}

	// Fallback: the name of a folder appears in the file name (case and accents ignored).
	mustIngest(t, core, s.ID, toSort, "vacation_2027 plan.docx", "x", "")
	sug = suggestionFor(t, core, "vacation_2027 plan.docx")
	if sug == nil || sug.Path != "Vacation 2027" || sug.Reason != "File name matches folder “Vacation 2027”" {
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

func TestInboxNeverSuggestsTheReceivingFolder(t *testing.T) {
	_, core, s, _ := scanned(t)
	enableReceiving(t, core, s.ID, "Photos to sort", true)
	mustIngest(t, core, s.ID, "Photos to sort", "photos to sort holiday.jpg", "x", "")
	if sug := suggestionFor(t, core, "photos to sort holiday.jpg"); sug != nil {
		t.Fatalf("suggested the receiving folder: %+v", sug)
	}
}

func suggestionFor(t *testing.T, core *Core, name string) *space.InboxSuggestion {
	t.Helper()
	for _, it := range inboxItems(t, core) {
		if it.Node.Name == name {
			return it.Suggestion
		}
	}
	t.Fatalf("%s is not in the inbox: %v", name, inboxNames(t, core))
	return nil
}

func TestInboxAcceptCollisionAndUndo(t *testing.T) {
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, true)
	mustMkdir(t, core, s.ID, "", "Docs")
	mustIngest(t, core, s.ID, "Docs", "doc.pdf", "already there", "")
	up := mustIngest(t, core, s.ID, toSort, "doc.pdf", "from the inbox", "")
	id := up.Node.UUID

	// No destination and no suggestion: refused.
	if _, err := accept(t, core, s.ID, id, "", nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept without destination: %v", err)
	}
	// An unknown item or a file path that is not a folder are refused.
	if _, err := accept(t, core, s.ID, "nope", "", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("accept unknown: %v", err)
	}
	notFolder := "f1.txt"
	if _, err := accept(t, core, s.ID, id, "", &notFolder); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept into a file: %v", err)
	}
	// The receiving folder is not a destination.
	inside := toSort
	if _, err := accept(t, core, s.ID, id, "", &inside); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept into the receiving folder: %v", err)
	}

	dest := "/Docs"
	res, err := accept(t, core, s.ID, id, "", &dest)
	if err != nil || res.Move == nil || res.Job != nil {
		t.Fatalf("accept: %+v %v", res, err)
	}
	if res.Move.Path != "Docs/doc (1).pdf" || res.Move.Node.UUID != id {
		t.Fatalf("accept result = %+v", res.Move)
	}
	if got := readDisk(t, root, "Docs/doc.pdf"); got != "already there" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	if got := readDisk(t, root, "Docs/doc (1).pdf"); got != "from the inbox" || exists(root, toSort+"/doc.pdf") {
		t.Fatalf("moved file: %q", got)
	}
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("inbox after accept = %v", inboxNames(t, core))
	}
	evs := moveEvents(t, core, s, "pdf")
	if len(evs) != 1 || evs[0].Origin != domain.MoveOriginInbox || evs[0].NodeUUID != id {
		t.Fatalf("journal after accept = %+v", evs)
	}
	// An accepted entry cannot be accepted again (it is not in the folder any more).
	if _, err := accept(t, core, s.ID, id, "", &dest); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second accept: %v", err)
	}

	// Undo puts the file back in the receiving folder (the name is taken: it gets a suffix) and into the inbox.
	writeFile(t, root, toSort+"/doc (1).pdf", "squatter")
	mustScan(t, core, s.ID, domain.ScanRequest{Recursive: true})
	undone, err := core.Spaces.UndoInbox(context.Background(), s.ID, id)
	if err != nil {
		t.Fatalf("undo: %v", err)
	}
	if undone.Path != toSort+"/doc (1) (1).pdf" || undone.Node.UUID != id {
		t.Fatalf("undo result = %+v", undone)
	}
	if got := readDisk(t, root, toSort+"/doc (1) (1).pdf"); got != "from the inbox" || exists(root, "Docs/doc (1).pdf") {
		t.Fatalf("undone file: %q", got)
	}
	if got := inboxNames(t, core); !sameSet(got, []string{"doc (1).pdf", "doc (1) (1).pdf"}) {
		t.Fatalf("inbox after undo = %v", got)
	}
	if evs := moveEvents(t, core, s, "pdf"); len(evs) != 0 {
		t.Fatalf("journal after undo = %+v", evs)
	}
	if _, err := core.Spaces.UndoInbox(context.Background(), s.ID, id); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("undo of a pending item: %v", err)
	}
	// ... and can be accepted again.
	if _, err := accept(t, core, s.ID, id, "", &dest); err != nil {
		t.Fatalf("accept again: %v", err)
	}
}

func TestInboxAcceptAUnitAndASuggestion(t *testing.T) {
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, true)
	mustMkdir(t, core, s.ID, "", "Taxes")
	mustIngest(t, core, s.ID, toSort, "taxes-2025.txt", "x", "")
	up := mustIngest(t, core, s.ID, toSort, "memo.txt", "x", "")
	mustMkdir(t, core, s.ID, toSort, "Scans")
	mustIngest(t, core, s.ID, toSort+"/Scans", "one.pdf", "x", "")

	var taxes, scans string
	for _, it := range inboxItems(t, core) {
		switch it.Node.Name {
		case "taxes-2025.txt":
			taxes = it.Node.UUID
			if it.Suggestion == nil || it.Suggestion.Path != "Taxes" {
				t.Fatalf("suggestion = %+v", it.Suggestion)
			}
		case "Scans":
			scans = it.Node.UUID
		}
	}
	if _, err := accept(t, core, s.ID, up.Node.UUID, "", nil); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("accept without suggestion: %v", err)
	}
	res, err := accept(t, core, s.ID, taxes, "", nil)
	if err != nil || res.Move == nil || res.Move.Path != "Taxes/taxes-2025.txt" || !exists(root, "Taxes/taxes-2025.txt") {
		t.Fatalf("accept by suggestion: %+v %v", res, err)
	}
	// A unit moves whole.
	dest := "Taxes"
	if res, err = accept(t, core, s.ID, scans, "", &dest); err != nil || res.Move == nil || !exists(root, "Taxes/Scans/one.pdf") || exists(root, toSort+"/Scans") {
		t.Fatalf("accept of a unit: %+v %v", res, err)
	}
}

func TestInboxAcceptToAnotherSpaceKeepsIdentity(t *testing.T) {
	core, s1, root1, s2, root2 := twoSpaces(t)
	ctx := context.Background()
	enableReceiving(t, core, s1.ID, toSort, true)
	mustMkdir(t, core, s2.ID, "", "Vacation 2027")
	up := mustIngest(t, core, s1.ID, toSort, "vacation 2027 plan.txt", "plan", "")
	if err := core.Spaces.SetFavorite(ctx, s1.ID, up.Node.UUID); err != nil {
		t.Fatal(err)
	}

	// The suggestion is a folder of the other space.
	sug := suggestionFor(t, core, "vacation 2027 plan.txt")
	if sug == nil || sug.SpaceID != s2.ID || sug.SpaceName != "hd2" || sug.Path != "Vacation 2027" {
		t.Fatalf("suggestion = %+v", sug)
	}
	res, err := accept(t, core, s1.ID, up.Node.UUID, "", nil)
	if err != nil || res.Job == nil || res.Move != nil {
		t.Fatalf("accept: %+v %v", res, err)
	}
	if res.Job.Origin != domain.MoveOriginInbox {
		t.Fatalf("job = %+v", res.Job)
	}
	j := waitMove(t, core, res.Job.ID)
	if j.State != domain.MoveDone || j.Failed != 0 {
		t.Fatalf("job = %+v", j)
	}
	if got := readDisk(t, root2, "Vacation 2027/vacation 2027 plan.txt"); got != "plan" || exists(root1, toSort+"/vacation 2027 plan.txt") {
		t.Fatalf("moved file: %q", got)
	}
	n := mustNode(t, core, s2.ID, "Vacation 2027/vacation 2027 plan.txt")
	if n.UUID != up.Node.UUID {
		t.Fatalf("identity lost: %s != %s", n.UUID, up.Node.UUID)
	}
	if lst, _ := core.Spaces.Browse(ctx, s2.ID, "Vacation 2027"); !lst.Favorites[n.UUID] {
		t.Fatal("favourite lost")
	}
	if n := inboxCount(t, core); n != 0 {
		t.Fatalf("inbox after accept = %v", inboxNames(t, core))
	}
	// The destination space learned from it.
	if evs := moveEvents(t, core, s2, "txt"); len(evs) != 1 || evs[0].Origin != domain.MoveOriginInbox {
		t.Fatalf("journal = %+v", evs)
	}
}

func TestInboxDismiss(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, false)
	up := mustIngest(t, core, s.ID, toSort, "keep-here.txt", "x", "")
	if err := core.Spaces.DismissInbox(ctx, s.ID, up.Node.UUID); err != nil {
		t.Fatal(err)
	}
	if n := inboxCount(t, core); n != 0 || !exists(root, toSort+"/keep-here.txt") {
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

func TestInboxTrash(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, true)
	mustMkdir(t, core, s.ID, "", "Docs")
	out := mustIngest(t, core, s.ID, "Docs", "report.txt", "r", "")
	up := mustIngest(t, core, s.ID, toSort, "blurry.txt", "x", "")
	it, err := core.Spaces.TrashInbox(ctx, s.ID, up.Node.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if n := inboxCount(t, core); n != 0 || exists(root, toSort+"/blurry.txt") {
		t.Fatalf("after trash: %v", inboxNames(t, core))
	}
	if _, err := core.Spaces.Restore(ctx, s.ID, it.ID); err != nil {
		t.Fatal(err)
	}
	if got := inboxNames(t, core); len(got) != 1 || got[0] != "blurry.txt" {
		t.Fatalf("after restore: %v", got)
	}

	// Nothing else than what waits in the receiving folder: not a file elsewhere, not one that was sorted or left.
	docs := "Docs"
	if _, err := accept(t, core, s.ID, up.Node.UUID, "", &docs); err != nil {
		t.Fatal(err)
	}
	left := mustIngest(t, core, s.ID, toSort, "left.txt", "x", "")
	if err := core.Spaces.DismissInbox(ctx, s.ID, left.Node.UUID); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		id   string
		want error
	}{
		"elsewhere": {out.Node.UUID, domain.ErrNotFound}, "sorted": {up.Node.UUID, domain.ErrNotFound},
		"left": {left.Node.UUID, domain.ErrConflict}, "the folder itself": {mustNode(t, core, s.ID, toSort).UUID, domain.ErrNotFound},
	} {
		if _, err := core.Spaces.TrashInbox(ctx, s.ID, c.id); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if !exists(root, "Docs/report.txt") || !exists(root, "Docs/blurry.txt") || !exists(root, toSort+"/left.txt") {
		t.Fatal("a file was deleted")
	}
}

func TestInboxItemVanishes(t *testing.T) {
	ctx := context.Background()
	_, core, s, root := scanned(t)
	enableReceiving(t, core, s.ID, toSort, false)
	mustMkdir(t, core, s.ID, "", "Docs")
	a := mustIngest(t, core, s.ID, toSort, "trashed.txt", "x", "")
	mustIngest(t, core, s.ID, toSort, "moved.txt", "x", "")
	mustIngest(t, core, s.ID, toSort, "deleted.txt", "x", "")
	mustIngest(t, core, s.ID, toSort, "stays.txt", "x", "")
	if n := inboxCount(t, core); n != 4 {
		t.Fatalf("inbox = %v", inboxNames(t, core))
	}
	if err := core.Spaces.DismissInbox(ctx, s.ID, mustNode(t, core, s.ID, toSort+"/deleted.txt").UUID); err != nil {
		t.Fatal(err)
	}

	if _, err := core.Spaces.Trash(ctx, s.ID, toSort+"/trashed.txt"); err != nil {
		t.Fatal(err)
	}
	mustMove(t, core, s.ID, toSort+"/moved.txt", "Docs")
	if err := os.Remove(osPath(root, toSort+"/deleted.txt")); err != nil {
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
