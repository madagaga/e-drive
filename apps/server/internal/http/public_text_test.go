package http

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestPageLangOf(t *testing.T) {
	for header, want := range map[string]pageLang{
		"":                                     langEN,
		"fr":                                   langFR,
		"fr-CH, fr;q=0.9, en;q=0.8, *;q=0.5":   langFR,
		"en-US,en;q=0.9,fr;q=0.8":              langEN,
		"de-DE,de;q=0.9,fr;q=0.6,en;q=0.4":     langFR,
		"de, es;q=0.5":                         langEN,
		"fr;q=0":                               langEN,
		"fr;q=oops":                            langEN,
		"FR-ca ; q=1":                          langFR,
		strings.Repeat(",;q=,", 50) + "<html>": langEN,
	} {
		if got := pageLangOf(header); got != want {
			t.Errorf("pageLangOf(%q) = %s, want %s", header, got, want)
		}
	}
}

// TestPublicPagesAreFullyTranslated: every text of the templates and of public.go has its French, and none is unused.
func TestPublicPagesAreFullyTranslated(t *testing.T) {
	used := map[string]bool{"Link not available": true, "Error": true, "Protected link": true, "The form could not be read.": true,
		"Too many wrong passwords. Try again later.": true, "Wrong password.": true} // given by public.go
	for _, m := range regexp.MustCompile(`\{\{t "([^"]+)"\}\}`).FindAllStringSubmatch(pagesHTML, -1) {
		used[m[1]] = true
	}
	for en := range used {
		if pageFR[en] == "" {
			t.Errorf("no French for %q", en)
		}
	}
	for en := range pageFR {
		if !used[en] {
			t.Errorf("unused text %q", en)
		}
	}
	// What is left between the tags is not a word.
	bare := regexp.MustCompile(`(?s)\{\{.*?\}\}|<[^>]*>|&\w+;|&#\d+;`).ReplaceAllString(pagesHTML, " ")
	if w := regexp.MustCompile(`[A-Za-z]{3,}`).FindAllString(strings.ReplaceAll(bare, "e-drive", ""), -1); len(w) > 0 {
		t.Errorf("texts outside t: %v", w)
	}
}

func TestPublicPageInFrench(t *testing.T) {
	at := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	link := domain.Link{AllowDownload: true, MaxDownloads: 5, Downloads: 3}
	for lang, want := range map[pageLang][]string{
		langEN: {`<html lang="en">`, "1.5 KiB &middot; modified 2026-12-31", ">Download<", "2 of 5 downloads left."},
		langFR: {`<html lang="fr">`, "1,5 Ko &middot; modifié le 31/12/2026", ">Télécharger<", "Téléchargements restants : 2 sur 5."},
	} {
		var buf bytes.Buffer
		// A name that is also a text of the page is shown as it is.
		p := pubPage{Title: "Folder", Name: "Folder", Size: lang.size(1536), Modified: lang.date(at), Download: "/x", Quota: lang.quota(link)}
		if err := pageTemplates[lang].ExecuteTemplate(&buf, "file", p); err != nil {
			t.Fatal(err)
		}
		for _, s := range append(want, "<title>Folder</title>", `<h1 class="name">Folder</h1>`) {
			if !strings.Contains(buf.String(), s) {
				t.Errorf("%s: %q is missing in\n%s", lang, s, buf.String())
			}
		}
	}
	if got := langFR.size(12); got != "12 o" {
		t.Errorf("size = %q", got)
	}
}
