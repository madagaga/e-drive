package inbox

import (
	"errors"
	"testing"
	"time"

	"e-drive/internal/domain"
)

func TestDateInName(t *testing.T) {
	for name, want := range map[string]string{
		"IMG_20261230_142501.jpg":                    "2026-12-30",
		"PXL_20261230_142501123.jpg":                 "2026-12-30",
		"20261230142501.jpg":                         "2026-12-30",
		"IMG-20261230-WA0001.jpg":                    "2026-12-30",
		"2026-12-30 14.25.01.jpg":                    "2026-12-30",
		"Screenshot_2026-12-30-14-25-01-123_app.png": "2026-12-30",
		"signal-2026-02-28-142501.jpg":               "2026-02-28",
		"2026_12_30.jpg":                             "2026-12-30",
		"DSC_0001 2020 01 05.jpg":                    "2020-01-05",
		"scan 4711 20200105.pdf":                     "2020-01-05",
		"DSC_0001.jpg":                               "",
		"IMG_20261330.jpg":                           "", // month 13
		"IMG_20260230.jpg":                           "", // 30 February
		"1609459200000.jpg":                          "", // a timestamp
		"2012123045678.jpg":                          "", // a longer number
		"120261230.jpg":                              "",
		"2026-12.jpg":                                "",
		"2026-12_30.jpg":                             "",
		"report 2026.pdf":                            "",
		"":                                           "",
	} {
		d, ok := DateInName(name)
		got := ""
		if ok {
			got = d.Format("2006-01-02")
		}
		if got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestRuleDestination(t *testing.T) {
	taken := time.Date(2021, 3, 4, 5, 6, 7, 0, time.UTC)
	byDate := Rule{Mode: ModeSimple, Kind: RuleKindPhotos, Target: "Photos/<year>/<year>-<month>-<day>"}
	camera := Rule{Mode: ModePattern, Pattern: `^IMG_(?<year>\d{4})(?<month>\d{2})(?<day>\d{2})_.*\.jpe?g$`, Target: "P/<year>/<year>-<month>-<day>"}
	bills := Rule{Mode: ModePattern, Pattern: `^Facture_(?<client>[^_]+)_(?P<year>\d{4})`, Target: "Factures/<client>/<year>"}
	for _, c := range []struct {
		about string
		rule  Rule
		name  string
		taken *time.Time
		want  string // "" when the rule does not apply
	}{
		{"date in the name", byDate, "IMG_20261230_1.JPG", nil, "Photos/2026/2026-12-30"},
		{"the name wins over the picture", byDate, "IMG_20261230_142501.jpg", &taken, "Photos/2026/2026-12-30"},
		{"date of the picture", byDate, "DSC_0001.jpg", &taken, "Photos/2021/2021-03-04"},
		{"no date at all", byDate, "DSC_0001.jpg", nil, ""},
		{"another kind", byDate, "20261230.pdf", nil, ""},
		{"a video", byDate, "VID_20261230_142501.mp4", nil, "Photos/2026/2026-12-30"},
		{"text ignoring case and accents", Rule{Mode: ModeSimple, Kind: "documents", Contains: "Électricité", Target: "Admin"}, "facture ELECTRICITE.pdf", nil, "Admin"},
		{"text missing", Rule{Mode: ModeSimple, Kind: RuleKindAny, Contains: "facture", Target: "Admin"}, "devis.pdf", nil, ""},
		{"pattern", camera, "img_20261230_142501.JPG", nil, "P/2026/2026-12-30"},
		{"pattern, impossible month", camera, "IMG_20261330_142501.jpg", nil, ""},
		{"pattern, impossible day", camera, "IMG_20260230_142501.jpg", nil, ""},
		{"pattern, no match", camera, "DSC_20261230_1.jpg", &taken, ""},
		{"free group", bills, "Facture_EDF_2026-03.pdf", nil, "Factures/EDF/2026"},
		{"group padded", Rule{Mode: ModePattern, Pattern: `(?<day>\d+)-(?<month>\d+)-(?<year>\d{4})`, Target: "<year>/<month>/<day>"}, "le 3-7-2026.pdf", nil, "2026/07/03"},
		{"date not captured", Rule{Mode: ModePattern, Pattern: `^IMG`, Target: "<year>"}, "IMG_20261230_1.jpg", nil, "2026"},
		{"group that took no part", Rule{Mode: ModePattern, Pattern: `^a(?<x>b)?`, Target: "<x>"}, "acd.pdf", nil, ""},
		{"alternatives with one name", Rule{Mode: ModePattern, Pattern: `^(?:a(?<x>\d)|b(?<x2>\d))`, Target: "<x>"}, "a7.pdf", nil, "7"},
	} {
		r, err := Compile(c.rule)
		if err != nil {
			t.Fatalf("%s: %v", c.about, err)
		}
		if got, ok := r.Destination(c.name, c.taken); got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q (%v), want %q", c.about, got, ok, c.want)
		}
	}
}

func TestCompileRefusesBadRules(t *testing.T) {
	for want, r := range map[string]Rule{
		RuleErrPattern:  {Mode: ModePattern, Pattern: `(\d{4}`, Target: "x"},
		RuleErrCond:     {Mode: ModeSimple, Kind: "nope", Target: "x"},
		RuleErrVariable: {Mode: ModePattern, Pattern: `(?<a>\d)`, Target: "<b>"},
		RuleErrTarget:   {Mode: ModeSimple, Kind: RuleKindAny, Target: "a<year"},
	} {
		_, err := Compile(r)
		var re *RuleError
		if !errors.As(err, &re) || re.Code != want || !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := Compile(Rule{Mode: ModePattern, Pattern: "  ", Target: "x"}); err == nil {
		t.Error("an empty pattern would take every file")
	}
	if _, err := Compile(Rule{Mode: ModeSimple, Kind: RuleKindAny, Target: "<client>"}); err == nil {
		t.Error("a simple rule has no groups")
	}
}
