// Package inbox computes the destination suggested for a file of the inbox. It is
// a simple, explainable heuristic (no model): the move journal first, then the
// names of the folders.
package inbox

import (
	"fmt"
	"path"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"e-drive/internal/domain"
)

// MinMatches is the number of similar past moves required by the journal rule.
const MinMatches = 2

// minTokenLen is the shortest name token that counts as a similarity clue.
const minTokenLen = 3

// Suggestion is a proposed destination folder with the reason it is proposed.
type Suggestion struct {
	ParentUUID string
	Path       string // logical path of the folder, without leading slash
	Reason     string // English text
	// ReasonCode and ReasonParams are the translatable form of Reason.
	ReasonCode   string
	ReasonParams map[string]any
	// Score ranks suggestions made for the same file in different spaces: the journal rule always outranks the
	// folder-name rule (1000 + the number of similar moves, else the number of words matched).
	Score int
}

// Codes of the reasons of a suggestion.
const (
	// ReasonCodeJournal: params count (similar files moved) and path (the folder).
	ReasonCodeJournal = "journal"
	// ReasonCodeFolderName: param folder (the name of the folder).
	ReasonCodeFolderName = "folderName"
	// ReasonCodeRule: param rule (the name of the sorting rule).
	ReasonCodeRule = "rule"
)

// Ext returns the lowercase extension of a file name, without the dot ("" when none).
func Ext(name string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
}

// stem is the name without its extension.
func stem(name string) string {
	ext := path.Ext(name)
	if ext == name { // dotfile such as ".bashrc"
		return name
	}
	return strings.TrimSuffix(name, ext)
}

func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(r)
		}
	}
	return cases.Fold().String(b.String())
}

// words splits s on everything that is not a letter or a digit, case and
// diacritics folded.
func words(s string) []string {
	return strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func pureDigits(s string) bool {
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return s != ""
}

// Tokens returns the similarity tokens of a file name: its words, without the
// extension, lowercased and unaccented, minus the words shorter than 3
// characters and the purely numeric ones. Duplicates are removed.
func Tokens(name string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range words(stem(name)) {
		if len([]rune(w)) < minTokenLen || pureDigits(w) || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// Suggest proposes a destination for the file called name (node uuid nodeUUID).
// events are the journal entries of files with the same extension; folders are
// the folders that exist now: a destination that is not in folders is ignored.
//
//  1. The folder most often used for files that share a name token with this one
//     (at least MinMatches moves).
//  2. Otherwise a folder whose name appears, as a sequence of words, in the file
//     name (the folder with the most words wins).
//
// It returns nil when nothing fits.
func Suggest(name, nodeUUID string, events []domain.MoveEvent, folders []domain.FolderRef) *Suggestion {
	byUUID := make(map[string]domain.FolderRef, len(folders))
	for _, f := range folders {
		byUUID[f.UUID] = f
	}
	if s := fromJournal(name, nodeUUID, events, byUUID); s != nil {
		return s
	}
	return fromFolderNames(name, folders)
}

func fromJournal(name, nodeUUID string, events []domain.MoveEvent, byUUID map[string]domain.FolderRef) *Suggestion {
	ext := Ext(name)
	tokens := Tokens(name)
	if ext == "" || len(tokens) == 0 {
		return nil
	}
	mine := make(map[string]bool, len(tokens))
	for _, t := range tokens {
		mine[t] = true
	}
	counts := map[string]int{}
	for _, ev := range events {
		if ev.NodeUUID == nodeUUID || ev.Ext != ext {
			continue
		}
		if _, ok := byUUID[ev.ToParent]; !ok {
			continue
		}
		for _, t := range Tokens(ev.Name) {
			if mine[t] {
				counts[ev.ToParent]++
				break
			}
		}
	}
	var best *domain.FolderRef
	bestN := 0
	for u, n := range counts {
		f := byUUID[u]
		if n > bestN || (n == bestN && best != nil && f.Path < best.Path) {
			best, bestN = &f, n
		}
	}
	if best == nil || bestN < MinMatches {
		return nil
	}
	return &Suggestion{
		ParentUUID: best.UUID, Path: best.Path,
		Reason:     fmt.Sprintf("%d similar files were moved to %s", bestN, best.Path),
		ReasonCode: ReasonCodeJournal, ReasonParams: map[string]any{"count": bestN, "path": best.Path},
		Score: 1000 + bestN,
	}
}

func fromFolderNames(name string, folders []domain.FolderRef) *Suggestion {
	file := words(stem(name))
	if len(file) == 0 {
		return nil
	}
	var best *domain.FolderRef
	bestLen := 0
	for i := range folders {
		f := folders[i]
		fw := words(path.Base(f.Path))
		if len(fw) == 0 || (len(fw) == 1 && len([]rune(fw[0])) < minTokenLen) || !containsSeq(file, fw) {
			continue
		}
		if len(fw) > bestLen || (len(fw) == bestLen && f.Path < best.Path) {
			best, bestLen = &f, len(fw)
		}
	}
	if best == nil {
		return nil
	}
	return &Suggestion{
		ParentUUID: best.UUID, Path: best.Path,
		Reason:     fmt.Sprintf("File name matches folder “%s”", path.Base(best.Path)),
		ReasonCode: ReasonCodeFolderName, ReasonParams: map[string]any{"folder": path.Base(best.Path)},
		Score: bestLen,
	}
}

// containsSeq reports whether sub appears in s as a contiguous run.
func containsSeq(s, sub []string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		ok := true
		for j := range sub {
			if s[i+j] != sub[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
