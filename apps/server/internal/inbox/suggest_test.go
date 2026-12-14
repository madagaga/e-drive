package inbox

import (
	"reflect"
	"testing"

	"e-drive/internal/domain"
)

func TestTokens(t *testing.T) {
	cases := []struct {
		name string
		want []string
	}{
		{"Invoice_March-2027.pdf", []string{"invoice", "march"}},
		{"R\u00e9sum\u00e9 final v2.docx", []string{"resume", "final"}},
		{"a1 to 12345 bb.txt", nil},
		{"scan scan SCAN.pdf", []string{"scan"}},
		{"notes.tar.gz", []string{"notes", "tar"}},
		{".bashrc", []string{"bashrc"}},
	}
	for _, c := range cases {
		if got := Tokens(c.name); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Tokens(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestExt(t *testing.T) {
	for name, want := range map[string]string{"a.PDF": "pdf", "a.tar.gz": "gz", "noext": "", ".bashrc": "bashrc"} {
		if got := Ext(name); got != want {
			t.Errorf("Ext(%q) = %q, want %q", name, got, want)
		}
	}
}

func ev(uuid, name, to string) domain.MoveEvent {
	return domain.MoveEvent{NodeUUID: uuid, Name: name, Ext: Ext(name), ToParent: to, Origin: domain.MoveOriginManual}
}

func TestSuggestJournal(t *testing.T) {
	folders := []domain.FolderRef{{UUID: "bank", Path: "Admin/Bank"}, {UUID: "tax", Path: "Admin/Tax"}}
	events := []domain.MoveEvent{
		ev("1", "invoice-jan.pdf", "bank"),
		ev("2", "invoice-feb.pdf", "bank"),
		ev("3", "invoice-mar.pdf", "tax"),
		ev("4", "holiday.pdf", "tax"),
		ev("5", "holiday2.pdf", "tax"),
		ev("6", "invoice-gone.pdf", "deleted"),
	}
	got := Suggest("Invoice April.pdf", "new", events, folders)
	if got == nil || got.ParentUUID != "bank" || got.Path != "Admin/Bank" || got.Reason != "2 similar files were moved to Admin/Bank" {
		t.Fatalf("suggestion = %+v", got)
	}
	if got.ReasonCode != ReasonCodeJournal || got.ReasonParams["count"] != 2 || got.ReasonParams["path"] != "Admin/Bank" {
		t.Fatalf("reason code = %q %v", got.ReasonCode, got.ReasonParams)
	}
	// One match is not enough.
	if got := Suggest("holiday.pdf", "new", events[3:4], folders); got != nil {
		t.Fatalf("one match gave %+v", got)
	}
	// A move of the file itself does not count, nor does another extension.
	if got := Suggest("invoice-jan.pdf", "1", events[:2], folders); got != nil {
		t.Fatalf("own move counted: %+v", got)
	}
	if got := Suggest("invoice.txt", "new", events, folders); got != nil {
		t.Fatalf("other extension gave %+v", got)
	}
	// Destinations that no longer exist are ignored.
	if got := Suggest("invoice-x.pdf", "new", events[5:], folders); got != nil {
		t.Fatalf("deleted folder gave %+v", got)
	}
	// The journal wins over the folder names.
	both := append(folders, domain.FolderRef{UUID: "inv", Path: "Invoice"})
	if got := Suggest("invoice-x.pdf", "new", events, both); got == nil || got.ParentUUID != "bank" {
		t.Fatalf("journal should win: %+v", got)
	}
}

func TestSuggestFolderName(t *testing.T) {
	folders := []domain.FolderRef{
		{UUID: "v", Path: "Trips/Vacation 2027"},
		{UUID: "t", Path: "Trips"},
		{UUID: "x", Path: "X"},
		{UUID: "c", Path: "Caf\u00e9"},
	}
	got := Suggest("vacation_2027-plan.docx", "n", nil, folders)
	if got == nil || got.ParentUUID != "v" || got.Reason != "File name matches folder \u201cVacation 2027\u201d" {
		t.Fatalf("suggestion = %+v", got)
	}
	if got.ReasonCode != ReasonCodeFolderName || got.ReasonParams["folder"] != "Vacation 2027" {
		t.Fatalf("reason code = %q %v", got.ReasonCode, got.ReasonParams)
	}
	// The word sequence must be contiguous and in order.
	if got := Suggest("2027 vacation.docx", "n", nil, folders); got != nil {
		t.Fatalf("out-of-order words matched: %+v", got)
	}
	// Case and accents are ignored; one-letter folder names never match.
	if got := Suggest("CAFE menu x.pdf", "n", nil, folders); got == nil || got.ParentUUID != "c" {
		t.Fatalf("accent-insensitive match: %+v", got)
	}
	// The folder with the most words wins.
	if got := Suggest("trips vacation 2027.pdf", "n", nil, folders); got == nil || got.ParentUUID != "v" {
		t.Fatalf("longest match: %+v", got)
	}
	if got := Suggest("random.pdf", "n", nil, folders); got != nil {
		t.Fatalf("no clue gave %+v", got)
	}
}
