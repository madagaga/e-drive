package app

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/media/mediatest"
)

// importEnv is a core with a media service, an import folder and a space "photos".
type importEnv struct {
	*mediaEnv
	importDir string
	raw       nethttp.Handler // without a session
}

func newImportEnv(t *testing.T) *importEnv {
	t.Helper()
	e := newEnv(t)
	e.cfg.ImportDir = filepath.Join(filepath.Dir(e.data), "import")
	if err := os.MkdirAll(e.cfg.ImportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	core := e.openWith(t, WithThumbnailer(&fakeThumbs{}), WithMediaWorkers(1))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); core.Media.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	if err := os.MkdirAll(filepath.Join(e.data, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	sp, err := core.Spaces.Create(context.Background(), "photos", "photos")
	if err != nil {
		t.Fatal(err)
	}
	spa := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) { _, _ = io.WriteString(w, "spa") })
	h, err := core.Handler("test", spa)
	if err != nil {
		t.Fatal(err)
	}
	return &importEnv{
		mediaEnv:  &mediaEnv{t: t, e: e, core: core, h: withTestSession(t, core, h), space: sp, root: filepath.Join(e.data, "photos")},
		importDir: e.cfg.ImportDir, raw: h,
	}
}

type zipEntry struct {
	name, data string
	mod        time.Time
}

func (ie *importEnv) zip(name string, entries ...zipEntry) {
	ie.t.Helper()
	f, err := os.Create(filepath.Join(ie.importDir, name))
	if err != nil {
		ie.t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: e.mod}
		w, err := zw.CreateHeader(h)
		if err != nil {
			ie.t.Fatal(err)
		}
		_, _ = io.WriteString(w, e.data)
	}
	if err := zw.Close(); err != nil {
		ie.t.Fatal(err)
	}
}

func (ie *importEnv) code(rec *httptest.ResponseRecorder, want int) {
	ie.t.Helper()
	if rec.Code != want {
		ie.t.Fatalf("status = %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
}

type importJobView struct {
	ID     string  `json:"id"`
	Status string  `json:"status"`
	DryRun bool    `json:"dry_run"`
	Error  *string `json:"error"`
	Report *struct {
		Imported   int                     `json:"imported"`
		Duplicates int                     `json:"duplicates"`
		Errors     int                     `json:"errors"`
		Unsupp     int                     `json:"unsupported"`
		Albums     []struct{ Name string } `json:"albums"`
		Dest       []struct {
			FreeBytes int64 `json:"free_bytes"`
		} `json:"destinations"`
	} `json:"report"`
}

// startImport posts a job and waits for it to end.
func (ie *importEnv) startImport(body string, want int) importJobView {
	ie.t.Helper()
	rec := ie.send("POST", "/api/imports", body)
	if rec.Code != want {
		ie.t.Fatalf("POST /api/imports = %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
	if want != 202 {
		return importJobView{}
	}
	var out struct {
		ID string `json:"id"`
	}
	decodeJSON(ie.t, rec.Body.Bytes(), &out)
	var v importJobView
	eventually(ie.t, func() bool {
		rec := ie.get("/api/imports/" + out.ID)
		if rec.Code != 200 {
			ie.t.Fatalf("GET import: %d %s", rec.Code, rec.Body.String())
		}
		v = importJobView{}
		decodeJSON(ie.t, rec.Body.Bytes(), &v)
		return v.Status != domain.ImportRunning
	})
	return v
}

func (ie *importEnv) importBody(dry bool, paths string, extra string) string {
	return fmt.Sprintf(`{"dry_run":%v,"source":{"kind":"folder","root":"import","paths":%s},"rules":{"photos_space":%q,"photos_folder":"Imported/Photos","drive_space":%q,"drive_folder":"Imported/Drive","albums":true%s}}`,
		dry, paths, ie.space.ID, ie.space.ID, extra)
}

func TestTakeoutImportEndToEnd(t *testing.T) {
	ie := newImportEnv(t)
	t2018 := time.Date(2018, 3, 3, 12, 0, 0, 0, time.UTC)
	exif2019 := time.Date(2019, 1, 1, 10, 0, 0, 0, time.UTC)
	sidecar := func(title string, unix int64) string {
		return fmt.Sprintf(`{"title":%q,"description":"A bridge","photoTakenTime":{"timestamp":"%d"},"geoData":{"latitude":48.85,"longitude":2.35}}`, title, unix)
	}
	pic1 := string(mediatest.JPEG(16, 16, 1, nil))
	pic2 := string(mediatest.JPEG(16, 16, 2, &mediatest.EXIF{Taken: exif2019}))
	pic3 := string(mediatest.JPEG(16, 16, 3, nil))
	pic4 := string(mediatest.JPEG(16, 16, 4, nil))
	ie.zip("takeout-20240101T000000Z-001.zip",
		zipEntry{"Takeout/Google Photos/Photos from 2020/IMG_0001.jpg", pic1, t2018},
		zipEntry{"Takeout/Google Photos/Photos from 2020/IMG_0001.jpg.supplemental-metadata.json", sidecar("IMG_0001.jpg", 1590000000), t2018},
		zipEntry{"Takeout/Google Photos/Photos from 2020/IMG_0002.jpg", pic2, t2018},
		zipEntry{"Takeout/Google Photos/Photos from 2020/IMG_0002.jpg.json", sidecar("IMG_0002.jpg", 1590000000), t2018},
		zipEntry{"Takeout/Google Photos/Photos from 2020/IMG_0003.jpg", pic3, t2018},
		zipEntry{"Takeout/Google Photos/Trip/IMG_0001.jpg", pic1, t2018},
		zipEntry{"Takeout/Google Photos/Trip/IMG_0004.jpg", pic4, t2018},
		zipEntry{"Takeout/Drive/Docs/notes.txt", "my notes", t2018},
		zipEntry{"Takeout/Gmail/mail.mbox", "From: x", t2018},
		zipEntry{"../evil.txt", "evil", t2018},
	)
	paths := `["takeout-20240101T000000Z-001.zip"]`

	// Nothing works without a session.
	for _, p := range []string{"/api/imports", "/api/imports/archives"} {
		rec := httptest.NewRecorder()
		ie.raw.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != 401 {
			t.Errorf("GET %s without a session = %d", p, rec.Code)
		}
	}

	// The overview and the archives of the import folder.
	rec := ie.get("/api/imports")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"import_dir":`) || !strings.Contains(rec.Body.String(), `"drive_available":false`) || !strings.Contains(rec.Body.String(), `"writable":true`) {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	rec = ie.get("/api/imports/archives?root=import")
	var listing struct {
		Groups []struct {
			Name  string `json:"name"`
			Parts []struct {
				Name string `json:"name"`
			} `json:"parts"`
		} `json:"groups"`
	}
	decodeJSON(t, rec.Body.Bytes(), &listing)
	if len(listing.Groups) != 1 || listing.Groups[0].Name != "takeout-20240101T000000Z" || len(listing.Groups[0].Parts) != 1 {
		t.Errorf("archives = %s", rec.Body.String())
	}
	ie.code(ie.get("/api/imports/archives?root=import&path=../.."), 400)
	ie.code(ie.get("/api/imports/archives?root=bogus"), 400)
	ie.code(ie.get("/api/imports/archives?root=data"), 400)
	if !strings.Contains(rec.Body.String(), `"files":[]`) || !strings.Contains(rec.Body.String(), `"folders":[]`) {
		t.Errorf("listing without files and folders = %s", rec.Body.String())
	}

	// A simulation reports and writes nothing.
	sim := ie.startImport(ie.importBody(true, paths, ""), 202)
	if sim.Status != domain.ImportDone || !sim.DryRun || sim.Report == nil || sim.Report.Imported != 5 || sim.Report.Duplicates != 1 || sim.Report.Errors != 1 {
		t.Fatalf("simulation = %+v %+v", sim, sim.Report)
	}
	if got := snapshot(t, ie.core, ie.space.ID); len(got) != 0 {
		t.Errorf("a simulation wrote: %v", got)
	}
	if al, _ := ie.core.Albums.List(context.Background()); len(al) != 0 {
		t.Errorf("a simulation created albums: %v", al)
	}

	// The import.
	v := ie.startImport(ie.importBody(false, paths, ""), 202)
	if v.Status != domain.ImportDone || v.Report == nil || v.Report.Imported != 5 || v.Report.Duplicates != 1 || v.Report.Errors != 1 {
		t.Fatalf("import = %+v (%v)", v, v.Error)
	}
	got := snapshot(t, ie.core, ie.space.ID)
	var files []string
	for _, l := range got {
		if p, _, ok := strings.Cut(l, " file "); ok {
			files = append(files, p)
		}
	}
	sort.Strings(files)
	wantFiles := []string{
		"/Imported/Drive/Docs/notes.txt", "/Imported/Photos/Photos from 2020/IMG_0001.jpg", "/Imported/Photos/Photos from 2020/IMG_0002.jpg",
		"/Imported/Photos/Photos from 2020/IMG_0003.jpg", "/Imported/Photos/Trip/IMG_0004.jpg",
	}
	if !reflect.DeepEqual(files, wantFiles) {
		t.Errorf("files:\n got %v\nwant %v", files, wantFiles)
	}
	if _, err := os.Stat(filepath.Join(ie.root, "..", "evil.txt")); err == nil {
		t.Error("the entry that leaves the archive was written")
	}
	if _, err := os.Stat(filepath.Join(ie.root, "Imported", "Photos", "Photos from 2020", "IMG_0001.jpg.supplemental-metadata.json")); err == nil {
		t.Error("a sidecar was written into the space")
	}

	// Capture dates: EXIF over the sidecar over the file time; the position comes from the sidecar.
	ctx := context.Background()
	ns, err := ie.core.nodes.For(ctx, ie.space)
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		path   string
		source string
		taken  time.Time
		gps    bool
	}
	for _, w := range []want{
		{"Imported/Photos/Photos from 2020/IMG_0001.jpg", domain.TakenSidecar, time.Unix(1590000000, 0).UTC(), true},
		{"Imported/Photos/Photos from 2020/IMG_0002.jpg", domain.TakenExif, exif2019, true}, // the file has no position of its own
		{"Imported/Photos/Photos from 2020/IMG_0003.jpg", domain.TakenFile, t2018, false},
	} {
		n := mustNode(t, ie.core, ie.space.ID, w.path)
		var m domain.MediaInfo
		eventually(t, func() bool {
			m, err = ns.GetMedia(ctx, n.UUID)
			return err == nil && m.MetaDone
		})
		if m.TakenSource != w.source || m.TakenAt == nil || !m.TakenAt.Equal(w.taken) {
			t.Errorf("%s: taken %v from %q, want %v from %q", w.path, m.TakenAt, m.TakenSource, w.taken, w.source)
		}
		if w.gps != (m.GPSLat != nil) || (w.gps && *m.GPSLat != 48.85) {
			t.Errorf("%s: position %v", w.path, m.GPSLat)
		}
		if sc, err := ns.GetSidecar(ctx, n.UUID); w.source == domain.TakenFile && err == nil {
			t.Errorf("%s has a sidecar: %+v", w.path, sc)
		} else if w.source != domain.TakenFile && (err != nil || sc.Description != "A bridge") {
			t.Errorf("%s: sidecar %+v %v", w.path, sc, err)
		}
	}

	// The album of Google Photos is a virtual album that holds the duplicate too.
	al, err := ie.core.Albums.List(ctx)
	if err != nil || len(al) != 1 || al[0].Name != "Trip" || al[0].Count != 2 {
		t.Fatalf("albums = %+v %v", al, err)
	}

	// The same Takeout again: everything is a duplicate, and the album is reused.
	again := ie.startImport(ie.importBody(false, paths, ""), 202)
	if again.Report.Imported != 0 || again.Report.Duplicates != 6 {
		t.Errorf("second import: imported %d duplicates %d", again.Report.Imported, again.Report.Duplicates)
	}
	if al, _ := ie.core.Albums.List(ctx); len(al) != 1 || al[0].Count != 2 {
		t.Errorf("albums after the second import = %+v", al)
	}

	// The report is a download; the history lists the three jobs.
	rec = ie.get("/api/imports/" + v.ID + "/report")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("report: %d %v", rec.Code, rec.Header())
	}
	var rep map[string]any
	decodeJSON(t, rec.Body.Bytes(), &rep)
	if rep["imported"].(float64) != 5 || rep["job_id"] != v.ID {
		t.Errorf("report = %v", rep)
	}
	rec = ie.get("/api/imports")
	var overview struct {
		Jobs []importJobView `json:"jobs"`
	}
	decodeJSON(t, rec.Body.Bytes(), &overview)
	if len(overview.Jobs) != 3 || overview.Jobs[0].Status != domain.ImportDone {
		t.Errorf("history = %+v", overview.Jobs)
	}

	// Audit: start and finish of each job, none for the simulation... all three were started by the owner.
	events, err := ie.core.Audit.List(ctx, domain.AuditFilter{Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, e := range events {
		count[e.Action]++
		if e.Action == "import.finish" && e.Actor != domain.ActorSystem {
			t.Errorf("import.finish by %q", e.Actor)
		}
	}
	if count["import.start"] != 3 || count["import.finish"] != 3 {
		t.Errorf("audit events = %v", count)
	}

	// Cancelling when nothing runs is harmless; a finished job can be forgotten, not resumed.
	ie.code(ie.send("POST", "/api/imports/cancel", ""), 204)
	ie.code(ie.send("POST", "/api/imports/"+v.ID+"/resume", ""), 409)
	ie.code(ie.send("DELETE", "/api/imports/"+sim.ID, ""), 204)
	ie.code(ie.get("/api/imports/"+sim.ID), 404)
}

func TestImportRefusesWhatItShould(t *testing.T) {
	ie := newImportEnv(t)
	ie.zip("a.zip", zipEntry{"Takeout/Drive/a.txt", "A", time.Time{}})

	// Validation.
	rules := `"rules":{"drive_space":"` + ie.space.ID + `"}`
	for name, body := range map[string]string{
		"no source":        `{"source":{"kind":"folder","root":"import","paths":[]},` + rules + `}`,
		"traversal":        `{"source":{"kind":"folder","root":"import","paths":["../x.zip"]},` + rules + `}`,
		"unknown field":    `{"source":{"kind":"folder","root":"import","paths":["a.zip"]},` + rules + `,"x":1}`,
		"no destination":   `{"source":{"kind":"folder","root":"import","paths":["a.zip"]},"rules":{}}`,
		"unknown space":    `{"source":{"kind":"folder","root":"import","paths":["a.zip"]},"rules":{"drive_space":"nope"}}`,
		"google drive":     `{"source":{"kind":"drive"},` + rules + `}`,
		"plain http":       `{"source":{"kind":"url","urls":["http://example.com/a.zip"]},` + rules + `}`,
		"delete from data": `{"source":{"kind":"folder","root":"data","paths":["photos"]},"rules":{"drive_space":"` + ie.space.ID + `","delete_archives":true}}`,
	} {
		rec := ie.send("POST", "/api/imports", body)
		if rec.Code != 400 && rec.Code != 404 {
			t.Errorf("%s: status %d %s", name, rec.Code, rec.Body.String())
		}
	}

	// An address that leads inside the machine is refused when the job connects (SSRF).
	v := ie.startImport(`{"source":{"kind":"url","urls":["https://localhost/takeout.zip"]},`+rules+`}`, 202)
	if v.Status != domain.ImportFailed || v.Error == nil || !strings.Contains(*v.Error, "not a public one") {
		t.Errorf("job on localhost = %+v (%v)", v.Status, v.Error)
	}
	// The alert points to the Import tab.
	rec := ie.get("/api/alerts")
	if rec.Code == 200 && !strings.Contains(rec.Body.String(), `"tab":"import"`) {
		t.Errorf("alerts = %s", rec.Body.String())
	}
}
