package importer

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// maxSidecarBytes bounds the JSON file of one photo: a real one is about a kilobyte.
const maxSidecarBytes = 1 << 20

// maxDescriptionBytes bounds the description kept in memory and in the database.
const maxDescriptionBytes = 4000

// titleCut is the length (in characters) at which Google Photos cuts the title of a file to make the name of its
// JSON file: the name of the JSON is "<title cut to 46>.json", 51 characters at most.
const titleCut = 46

// sidecarMeta is what the importer keeps of a Takeout JSON file.
type sidecarMeta struct {
	Taken  time.Time // zero when the file states none
	Lat    float64
	Lon    float64
	HasGeo bool
	Desc   string
}

type sidecarJSON struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	PhotoTakenTime struct {
		Timestamp json.Number `json:"timestamp"`
	} `json:"photoTakenTime"`
	GeoData     geoJSON `json:"geoData"`
	GeoDataExif geoJSON `json:"geoDataExif"`
}

type geoJSON struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// parseSidecar reads a Takeout JSON file: the title it names, and its metadata.
func parseSidecar(r io.Reader, now time.Time) (title string, m sidecarMeta, err error) {
	var j sidecarJSON
	dec := json.NewDecoder(io.LimitReader(r, maxSidecarBytes))
	if err := dec.Decode(&j); err != nil {
		return "", m, fmt.Errorf("decode sidecar: %w", err)
	}
	if ts, err := j.PhotoTakenTime.Timestamp.Int64(); err == nil && ts > 0 {
		t := time.Unix(ts, 0).UTC()
		// A date before 1970 or far in the future is a broken file, not a capture time.
		if t.Year() >= 1970 && t.Before(now.AddDate(1, 0, 0)) {
			m.Taken = t
		}
	}
	for _, g := range []geoJSON{j.GeoData, j.GeoDataExif} {
		if (g.Latitude != 0 || g.Longitude != 0) && g.Latitude >= -90 && g.Latitude <= 90 && g.Longitude >= -180 && g.Longitude <= 180 {
			m.Lat, m.Lon, m.HasGeo = g.Latitude, g.Longitude, true
			break
		}
	}
	m.Desc = strings.ToValidUTF8(j.Description, "")
	if len(m.Desc) > maxDescriptionBytes {
		m.Desc = strings.ToValidUTF8(m.Desc[:maxDescriptionBytes], "")
	}
	return j.Title, m, nil
}

func (m sidecarMeta) empty() bool { return m.Taken.IsZero() && !m.HasGeo && m.Desc == "" }

// ---- Matching a sidecar to its file -----------------------------------------------------------

// skey identifies a sidecar inside a folder: the title it is for (lowercase, as cut in its name) and the number
// Google adds when several files of a folder share a title ("IMG_1(1).JPG" has "IMG_1.JPG(1).json").
type skey struct {
	stem string
	n    int
}

const supplemental = "supplemental-metadata"

var counterRe = regexp.MustCompile(`^(.*)\((\d+)\)$`)

// sidecarStem derives the key of a sidecar from its file name. Takeout has used "<title>.json", then
// "<title>.supplemental-metadata.json", both cut so that the whole name stays within 51 characters, which leaves a
// title cut at 46 characters or a "supplemental-metadata" suffix cut anywhere ("IMG_1.JPG.supplemental-meta.json").
func sidecarStem(name string) (skey, bool) {
	if len(name) < 6 || !strings.EqualFold(name[len(name)-5:], ".json") {
		return skey{}, false
	}
	s := name[:len(name)-5]
	n := 0
	if m := counterRe.FindStringSubmatch(s); m != nil {
		if v, err := strconv.Atoi(m[2]); err == nil {
			s, n = m[1], v
		}
	}
	for k := len(supplemental); k >= 0; k-- {
		if suf := "." + supplemental[:k]; strings.HasSuffix(s, suf) && len(s) > len(suf) {
			s = strings.TrimSuffix(s, suf)
			break
		}
	}
	return skey{strings.ToLower(s), n}, s != ""
}

// editedSuffixes are what Google Photos appends to the name of an edited picture ("IMG_1-edited.jpg"), in the
// languages we know; an edited file has the sidecar of the original.
var editedSuffixes = []string{"-edited", "-modifié", "-bearbeitet", "-editado", "-modificato", "-bewerkt", "-edytowane", "-redigerad", "-редактировано"}

func cutRunes(s string, n int) (string, bool) {
	r := []rune(s)
	if len(r) <= n {
		return s, false
	}
	return string(r[:n]), true
}

// sidecarCandidates lists the keys under which the sidecar of a media file may be stored, best first.
func sidecarCandidates(file string) []skey {
	var out []skey
	add := func(title string, n int) {
		l := strings.ToLower(title)
		out = append(out, skey{l, n})
		if c, cut := cutRunes(l, titleCut); cut {
			out = append(out, skey{c, n})
		}
	}
	ext := path.Ext(file)
	base := strings.TrimSuffix(file, ext)
	n := 0
	if m := counterRe.FindStringSubmatch(base); m != nil {
		if v, err := strconv.Atoi(m[2]); err == nil {
			base, n = m[1], v
		}
	}
	add(base+ext, n)
	if n > 0 {
		add(file, 0) // the number belongs to the title itself
	}
	for _, suf := range editedSuffixes {
		if strings.HasSuffix(strings.ToLower(base), suf) {
			orig := base[:len(base)-len(suf)]
			add(orig+ext, n)
			break
		}
	}
	return out
}

// sidecarIndex finds the sidecar of a file among the JSON files of its folder, whichever archive of the Takeout
// holds them.
type sidecarIndex struct {
	dirs map[string]*dirSidecars
	n    int
}

type dirSidecars struct {
	byName  map[skey]*sidecarMeta
	byTitle map[skey]*sidecarMeta
}

func newSidecarIndex() *sidecarIndex { return &sidecarIndex{dirs: map[string]*dirSidecars{}} }

// add registers the sidecar called file (a name, without folder) of a folder; title is the title the JSON names.
func (ix *sidecarIndex) add(dir, file, title string, m sidecarMeta) {
	key, ok := sidecarStem(file)
	if !ok {
		return
	}
	d := ix.dirs[dir]
	if d == nil {
		d = &dirSidecars{byName: map[skey]*sidecarMeta{}, byTitle: map[skey]*sidecarMeta{}}
		ix.dirs[dir] = d
	}
	mp := &m
	if _, dup := d.byName[key]; !dup {
		d.byName[key] = mp
		ix.n++
	}
	if title != "" {
		tk := skey{strings.ToLower(title), key.n}
		if _, dup := d.byTitle[tk]; !dup {
			d.byTitle[tk] = mp
		}
	}
}

// find returns the sidecar of the media file called file in a folder, nil when there is none.
func (ix *sidecarIndex) find(dir, file string) *sidecarMeta {
	d := ix.dirs[dir]
	if d == nil {
		return nil
	}
	for _, k := range sidecarCandidates(file) {
		if m, ok := d.byName[k]; ok {
			return m
		}
	}
	for _, k := range sidecarCandidates(file) {
		if m, ok := d.byTitle[k]; ok {
			return m
		}
	}
	return nil
}
