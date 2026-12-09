package importer

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSidecarMatching(t *testing.T) {
	long := "A_very_long_photo_name_from_a_phone_2021-05-06_12.34.56.jpg" // 59 characters: cut at 46
	cut := long[:46]
	type sc struct{ file, title string }
	tests := []struct {
		name     string
		sidecars []sc
		media    string
		want     string // the title of the sidecar that must be found, "" for none
	}{
		{"plain old format", []sc{{"IMG_1234.JPG.json", "IMG_1234.JPG"}}, "IMG_1234.JPG", "IMG_1234.JPG"},
		{"supplemental metadata", []sc{{"IMG_1234.JPG.supplemental-metadata.json", "IMG_1234.JPG"}}, "IMG_1234.JPG", "IMG_1234.JPG"},
		{"supplemental cut a few letters short", []sc{{"IMG_1234.JPG.supplemental-metad.json", "IMG_1234.JPG"}}, "IMG_1234.JPG", "IMG_1234.JPG"},
		{"supplemental cut to a dot", []sc{{"IMG_1234.JPG.s.json", "IMG_1234.JPG"}}, "IMG_1234.JPG", "IMG_1234.JPG"},
		{"supplemental cut to the bare dot", []sc{{"IMG_1234.JPG..json", "IMG_1234.JPG"}}, "IMG_1234.JPG", "IMG_1234.JPG"},
		{"numbered copy, number moved after the extension", []sc{{"IMG_1234.JPG(1).json", "IMG_1234.JPG"}, {"IMG_1234.JPG.json", "IMG_1234.JPG-orig"}}, "IMG_1234(1).JPG", "IMG_1234.JPG"},
		{"numbered copy, supplemental", []sc{{"IMG_1234.JPG.supplemental-metadata(2).json", "IMG_1234.JPG"}, {"IMG_1234.JPG.supplemental-metadata.json", "other"}}, "IMG_1234(2).JPG", "IMG_1234.JPG"},
		{"the original is not the numbered copy", []sc{{"IMG_1234.JPG(1).json", "copy"}, {"IMG_1234.JPG.json", "original"}}, "IMG_1234.JPG", "original"},
		{"title cut at 46 characters", []sc{{cut + ".json", long}}, long, long},
		{"title cut and supplemental", []sc{{cut + ".json", long}}, long, long},
		{"edited picture uses the original", []sc{{"IMG_1234.jpg.json", "IMG_1234.jpg"}}, "IMG_1234-edited.jpg", "IMG_1234.jpg"},
		{"edited, French", []sc{{"IMG_1234.jpg.json", "IMG_1234.jpg"}}, "IMG_1234-modifié.jpg", "IMG_1234.jpg"},
		{"case of the extension", []sc{{"IMG_1234.jpg.json", "IMG_1234.jpg"}}, "IMG_1234.JPG", "IMG_1234.jpg"},
		{"title that holds a number", []sc{{"photo(1).jpg.json", "photo(1).jpg"}}, "photo(1).jpg", "photo(1).jpg"},
		{"found by the title of the JSON", []sc{{"weird-name.json", "IMG_9.PNG"}}, "IMG_9.PNG", "IMG_9.PNG"},
		{"no sidecar", []sc{{"IMG_1.JPG.json", "IMG_1.JPG"}}, "IMG_2.JPG", ""},
		{"another folder is not searched", nil, "IMG_1.JPG", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ix := newSidecarIndex()
			for _, s := range tc.sidecars {
				ix.add("Takeout/Google Photos/Trip", s.file, s.title, sidecarMeta{Desc: s.title})
			}
			got := ix.find("Takeout/Google Photos/Trip", tc.media)
			switch {
			case tc.want == "" && got != nil:
				t.Fatalf("found %q, want none", got.Desc)
			case tc.want != "" && got == nil:
				t.Fatalf("found nothing, want %q", tc.want)
			case tc.want != "" && got.Desc != tc.want:
				t.Fatalf("found %q, want %q", got.Desc, tc.want)
			}
			if ix.find("Takeout/Google Photos/Other", tc.media) != nil {
				t.Fatal("a sidecar of another folder was used")
			}
		})
	}
}

func TestSidecarStem(t *testing.T) {
	tests := []struct {
		in   string
		want skey
		ok   bool
	}{
		{"IMG_1.JPG.json", skey{"img_1.jpg", 0}, true},
		{"IMG_1.JPG.supplemental-metadata.json", skey{"img_1.jpg", 0}, true},
		{"IMG_1.JPG.supplemental-metadata(3).json", skey{"img_1.jpg", 3}, true},
		{"IMG_1.JPG(1).json", skey{"img_1.jpg", 1}, true},
		{"IMG_1.JPG.supplemen.json", skey{"img_1.jpg", 0}, true},
		{"metadata.json", skey{"metadata", 0}, true},
		{"notes.txt", skey{}, false},
		{".json", skey{}, false},
	}
	for _, tc := range tests {
		got, ok := sidecarStem(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("sidecarStem(%q) = %+v, %v; want %+v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseSidecar(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	title, m, err := parseSidecar(strings.NewReader(sidecarText("IMG.jpg", 1590000000, 48.85, 2.35, "A walk")), now)
	if err != nil || title != "IMG.jpg" {
		t.Fatalf("title %q err %v", title, err)
	}
	if !m.Taken.Equal(time.Unix(1590000000, 0)) || !m.HasGeo || m.Lat != 48.85 || m.Lon != 2.35 || m.Desc != "A walk" {
		t.Errorf("meta = %+v", m)
	}
	// Zero coordinates mean "no position"; the EXIF position of the JSON is the second choice.
	_, m, _ = parseSidecar(strings.NewReader(`{"title":"a","geoData":{"latitude":0,"longitude":0},"geoDataExif":{"latitude":10,"longitude":20}}`), now)
	if !m.HasGeo || m.Lat != 10 || m.Lon != 20 {
		t.Errorf("exif geo = %+v", m)
	}
	_, m, _ = parseSidecar(strings.NewReader(`{"title":"a","geoData":{"latitude":0,"longitude":0}}`), now)
	if m.HasGeo || !m.empty() {
		t.Errorf("zero geo = %+v", m)
	}
	// A broken date is not a capture time.
	_, m, _ = parseSidecar(strings.NewReader(`{"title":"a","photoTakenTime":{"timestamp":"99999999999"}}`), now)
	if !m.Taken.IsZero() {
		t.Errorf("a date in the year 5000 was accepted: %v", m.Taken)
	}
	if _, _, err := parseSidecar(strings.NewReader(`not json`), now); err == nil {
		t.Error("no error for broken JSON")
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		in   string
		want classified
	}{
		{"Takeout/Google Photos/Photos from 2020/IMG_1.jpg", classified{Product: "photos", Dir: "Photos from 2020", Name: "IMG_1.jpg"}},
		{"Takeout/Google Photos/Trip to Rome/IMG_1.jpg", classified{Product: "photos", Dir: "Trip to Rome", Name: "IMG_1.jpg", Album: "Trip to Rome"}},
		{"Takeout/Google Fotos/Fotos de 2019/a.jpg", classified{Product: "photos", Dir: "Fotos de 2019", Name: "a.jpg"}},
		{"Takeout/Google Photos/Corbeille/a.jpg", classified{Product: "photos", Dir: "Corbeille", Name: "a.jpg", Trashed: true}},
		{"Takeout/Google Photos/metadata.json", classified{Product: "photos", Name: "metadata.json"}},
		{"Takeout/Drive/Docs/Sub/a.docx", classified{Product: "drive", Dir: "Docs/Sub", Name: "a.docx"}},
		{"Takeout/Drive/a.txt", classified{Product: "drive", Name: "a.txt"}},
		{"Google Photos/Trip/a.jpg", classified{Product: "photos", Dir: "Trip", Name: "a.jpg", Album: "Trip"}}, // tree opened below Takeout
		{"Takeout/Mail/All mail.mbox", classified{Product: "Mail", Name: "All mail.mbox"}},
		{"Takeout/archive_browser.html", classified{Name: "archive_browser.html"}},
	}
	for _, tc := range tests {
		if got := classify(tc.in); got != tc.want {
			t.Errorf("classify(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeName(t *testing.T) {
	tests := map[string]string{
		"IMG_1.jpg":       "IMG_1.jpg",
		"a/b":             "a_b",
		`a\b`:             "a_b",
		"  spaced  ":      "spaced",
		"tab\there":       "tab_here",
		"":                "_",
		"..":              "_..",
		".vault":          "_.vault",
		".edrive-tmp-x":   "_.edrive-tmp-x",
		"Ünïcode é.jpg":   "Ünïcode é.jpg",
		"bad\xffbyte.jpg": "bad_byte.jpg",
	}
	for in, want := range tests {
		if got := SanitizeName(in); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("é", 200) + ".jpg" // 404 bytes
	got := SanitizeName(long)
	if len(got) > 255 || !strings.HasSuffix(got, ".jpg") {
		t.Errorf("long name: %d bytes, %q", len(got), got[len(got)-10:])
	}
}

func TestDestination(t *testing.T) {
	r := Rules{PhotosSpace: "p", PhotosFolder: "Photos/Google", DriveSpace: "d", DriveFolder: "Drive", PhotosLayout: LayoutAlbums}
	c := classified{Product: productPhotos, Dir: "Trip/Day 1", Name: "a:b.jpg"}
	taken := time.Date(2020, 5, 20, 10, 0, 0, 0, time.UTC)
	if f, n := r.destination(c, taken); f != "Photos/Google/Trip/Day 1" || n != "a:b.jpg" {
		t.Errorf("albums layout: %q %q", f, n)
	}
	r.PhotosLayout = LayoutDate
	if f, _ := r.destination(c, taken); f != "Photos/Google/2020/05" {
		t.Errorf("date layout: %q", f)
	}
	if f, _ := r.destination(classified{Product: productDrive, Dir: "Docs", Name: "x"}, taken); f != "Drive/Docs" {
		t.Errorf("drive: %q", f)
	}
	r.DriveFolder = ""
	if f, _ := r.destination(classified{Product: productDrive, Name: "x"}, taken); f != "" {
		t.Errorf("drive at the root: %q", f)
	}
}

func TestGroupArchives(t *testing.T) {
	mk := func(names ...string) []Part {
		var out []Part
		for _, n := range names {
			out = append(out, Part{Name: n, Path: n, Size: 10})
		}
		return out
	}
	g := GroupArchives(mk(
		"takeout-20240101T000000Z-003.zip", "takeout-20240101T000000Z-001.zip", "takeout-20240101T000000Z-004.zip",
		"takeout-20231201T000000Z-001.zip", "takeout-20231201T000000Z-002.zip",
		"photos.tgz", "takeout-2024-1-001.zip",
	))
	var names []string
	for _, x := range g {
		names = append(names, x.Name)
	}
	want := []string{"photos.tgz", "takeout-20231201T000000Z", "takeout-2024-1", "takeout-20240101T000000Z"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("groups = %v, want %v", names, want)
	}
	last := g[3]
	if len(last.Parts) != 3 || last.Parts[0].Number != 1 || last.Parts[2].Number != 4 || last.Size != 30 {
		t.Errorf("parts of the last group: %+v", last)
	}
	if !reflect.DeepEqual(last.Missing, []int{2}) {
		t.Errorf("missing = %v, want [2]", last.Missing)
	}
	if len(g[1].Missing) != 0 {
		t.Errorf("complete group reports %v missing", g[1].Missing)
	}
	if !IsArchiveName("A.ZIP") || !IsArchiveName("x.tar.gz") || IsArchiveName("x.zip.part") || IsArchiveName("x.txt") {
		t.Error("IsArchiveName")
	}
}
