package http

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"e-drive/internal/domain"
)

// pageLang is the language of a public page: the visitor has no account, so the browser chooses.
type pageLang string

const (
	langEN pageLang = "en"
	langFR pageLang = "fr"
)

// pageLangOf picks the supported language the Accept-Language header prefers, English when it names none.
func pageLangOf(header string) pageLang {
	best, bestQ := langEN, 0.0
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(part, ";")
		base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		l := pageLang(base)
		if l != langEN && l != langFR {
			continue
		}
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			var err error
			if q, err = strconv.ParseFloat(v, 64); err != nil {
				q = 0
			}
		}
		if q > bestQ {
			best, bestQ = l, q
		}
	}
	return best
}

// pageFR holds the French of the texts of pages.html and public.go, by their English.
var pageFR = map[string]string{
	"Shared with e-drive":        "Partagé avec e-drive",
	"Link not available":         "Lien indisponible",
	"This link is not available": "Ce lien n’est pas disponible",
	"It may have expired, been removed or reached its download limit.": "Il a peut-être expiré, été supprimé ou atteint sa limite de téléchargements.",
	"Error":                         "Erreur",
	"Something went wrong":          "Une erreur est survenue",
	"Please try again in a moment.": "Réessayez dans un instant.",
	"Protected link":                "Lien protégé",
	"This link is protected":        "Ce lien est protégé",
	"Enter the password you were given to continue.": "Saisissez le mot de passe qui vous a été donné pour continuer.",
	"Password":                    "Mot de passe",
	"Continue":                    "Continuer",
	"The form could not be read.": "Le formulaire n’a pas pu être lu.",
	"Too many wrong passwords. Try again later.": "Trop de mots de passe erronés. Réessayez plus tard.",
	"Wrong password.":       "Mot de passe incorrect.",
	"Open the document":     "Ouvrir le document",
	"View as text":          "Afficher le texte",
	"Back to the folder":    "Retour au dossier",
	"modified":              "modifié le",
	"Download":              "Télécharger",
	"Folder path":           "Chemin du dossier",
	"Folder":                "Dossier",
	"This folder is empty.": "Ce dossier est vide.",
}

// text translates an English text of the pages; an unknown one stays in English.
func (l pageLang) text(en string) string {
	if l == langFR {
		if s, ok := pageFR[en]; ok {
			return s
		}
	}
	return en
}

func (l pageLang) size(n int64) string {
	s := humanSize(n)
	if l == langFR {
		s = strings.NewReplacer(".", ",", "iB", "o", "B", "o").Replace(s) // as the web interface writes them
	}
	return s
}

func (l pageLang) date(t time.Time) string {
	if l == langFR {
		return t.UTC().Format("02/01/2006")
	}
	return t.UTC().Format("2006-01-02")
}

// quota says how many downloads a limited link still allows.
func (l pageLang) quota(k domain.Link) string {
	if k.MaxDownloads <= 0 || !k.AllowDownload {
		return ""
	}
	left := max(k.MaxDownloads-k.Downloads, 0)
	if l == langFR {
		return fmt.Sprintf("Téléchargements restants : %d sur %d.", left, k.MaxDownloads)
	}
	return fmt.Sprintf("%d of %d downloads left.", left, k.MaxDownloads)
}
