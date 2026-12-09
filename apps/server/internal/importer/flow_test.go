package importer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"e-drive/internal/domain"
)

var (
	t2018 = time.Date(2018, 3, 3, 12, 0, 0, 0, time.UTC)
	t2020 = time.Date(2020, 5, 20, 8, 26, 40, 0, time.UTC) // 1590000000
)

func photoRules() Rules {
	return Rules{PhotosSpace: "p", PhotosFolder: "Photos/Google", DriveSpace: "d", DriveFolder: "Drive", Albums: true}
}

// takeoutParts writes the two parts of a synthetic Takeout and returns their names.
func takeoutParts(e *testEnv) []string {
	pic1, pic2, pic3, pic4, pic5 := string(randomBytes(300)), string(randomBytes(301)), string(randomBytes(302)), string(randomBytes(303)), string(randomBytes(304))
	a := e.zip("takeout-20240101T000000Z-001.zip",
		zentry{name: "Takeout/Google Photos/Photos from 2020/IMG_0001.jpg", data: pic1, mod: t2018},
		zentry{name: "Takeout/Google Photos/Photos from 2020/IMG_0001.jpg.supplemental-metadata.json", data: sidecarText("IMG_0001.jpg", t2020.Unix(), 48.85, 2.35, "On the bridge")},
		zentry{name: "Takeout/Google Photos/Photos from 2020/IMG_0002.jpg", data: pic2, mod: t2018},
		zentry{name: "Takeout/Google Photos/Photos from 2020/IMG_0003.jpg", data: pic3, mod: t2018}, // no sidecar: the file time
		// The same picture in an album: a duplicate of the first, which must still join the album.
		zentry{name: "Takeout/Google Photos/Trip/IMG_0001.jpg", data: pic1, mod: t2018},
		zentry{name: "Takeout/Google Photos/Trip/IMG_0001.jpg.json", data: sidecarText("IMG_0001.jpg", t2020.Unix(), 0, 0, "")},
		zentry{name: "Takeout/Google Photos/Trip/IMG_0004.jpg", data: pic4, mod: t2018},
		// The sidecar of a picture of the second part.
		zentry{name: "Takeout/Google Photos/Trip/IMG_0005.jpg.json", data: sidecarText("IMG_0005.jpg", t2020.Add(time.Hour).Unix(), 0, 0, "")},
		zentry{name: "Takeout/Google Photos/Trip/metadata.json", data: `{"title":"Trip"}`},
		zentry{name: "Takeout/Google Photos/Trash/IMG_dead.jpg", data: "dead"},
		zentry{name: "Takeout/Drive/Docs/notes.txt", data: "my notes", mod: t2018},
		zentry{name: "Takeout/Gmail/All mail.mbox", data: "From: x"},
		zentry{name: "Takeout/archive_browser.html", data: "<html></html>"},
		zentry{name: "../evil.txt", data: "evil"},
		zentry{name: "Takeout/Drive/link", data: "/etc/passwd", mode: os.ModeSymlink | 0o777},
	)
	b := e.zip("takeout-20240101T000000Z-002.zip",
		zentry{name: "Takeout/Google Photos/Trip/IMG_0005.jpg", data: pic5, mod: t2018},
		zentry{name: "Takeout/Drive/Docs/sub/data.bin", data: string(randomBytes(500))},
		zentry{name: "Takeout/Drive/empty.txt", data: ""},
	)
	return []string{a, b}
}

func TestSimulationWritesNothing(t *testing.T) {
	e := newTestEnv(t)
	parts := takeoutParts(e)
	v := e.run(folderReq(parts, photoRules(), true))
	if v.Job.Status != domain.ImportDone || v.Report == nil {
		t.Fatalf("job = %+v", v.Job)
	}
	r := v.Report
	if !r.DryRun || r.Imported != 8 || r.Duplicates != 1 {
		t.Errorf("simulated report: imported %d, duplicates %d (want 8 and 1): %+v", r.Imported, r.Duplicates, r)
	}
	if got := e.spaces.paths("p"); len(got) != 0 {
		t.Errorf("a simulation wrote files: %v", got)
	}
	if got := e.spaces.paths("d"); len(got) != 0 {
		t.Errorf("a simulation wrote files: %v", got)
	}
	if len(e.spaces.dirs) != 0 || len(e.spaces.sidecars) != 0 || len(e.albums.byName) != 0 {
		t.Errorf("a simulation created folders (%d), sidecars (%d) or albums (%d)", len(e.spaces.dirs), len(e.spaces.sidecars), len(e.albums.byName))
	}
	for _, p := range parts { // the archives are untouched
		if _, err := os.Stat(filepath.Join(e.importDir, p)); err != nil {
			t.Error(err)
		}
	}
	// The job leaves nothing to resume, and no temporary file.
	if entries, _ := os.ReadDir(filepath.Join(e.state, "tmp", "import")); len(entries) != 0 {
		t.Errorf("leftovers in the work folder: %v", entries)
	}
	var n int
	if err := e.store.ForEachImportAlbumItem(context.Background(), v.Job.ID, func(domain.ImportAlbumItem) error { n++; return nil }); err != nil || n != 0 {
		t.Errorf("a simulation recorded %d album entries (%v)", n, err)
	}
	// It does show what the real import would need and what is free.
	if len(r.Destinations) != 2 || r.Destinations[0].FreeBytes <= 0 || r.Destinations[0].RequiredBytes == 0 {
		t.Errorf("destinations = %+v", r.Destinations)
	}
}

func TestImportTakeout(t *testing.T) {
	e := newTestEnv(t)
	parts := takeoutParts(e)
	sim := e.run(folderReq(parts, photoRules(), true)).Report

	v := e.run(folderReq(parts, photoRules(), false))
	if v.Job.Status != domain.ImportDone {
		t.Fatalf("job = %+v", v.Job)
	}
	r := v.Report
	// The simulation and the import agree.
	if r.Imported != sim.Imported || r.Duplicates != sim.Duplicates || r.ImportedBytes != sim.ImportedBytes || r.Unsupported != sim.Unsupported {
		t.Errorf("import %+v differs from the simulation %+v", r, sim)
	}

	wantP := []string{
		"Photos/Google/Photos from 2020/IMG_0001.jpg", "Photos/Google/Photos from 2020/IMG_0002.jpg", "Photos/Google/Photos from 2020/IMG_0003.jpg",
		"Photos/Google/Trip/IMG_0004.jpg", "Photos/Google/Trip/IMG_0005.jpg",
	}
	if got := e.spaces.paths("p"); !reflect.DeepEqual(got, wantP) {
		t.Errorf("photos:\n got %v\nwant %v", got, wantP)
	}
	wantD := []string{"Drive/Docs/notes.txt", "Drive/Docs/sub/data.bin", "Drive/empty.txt"}
	if got := e.spaces.paths("d"); !reflect.DeepEqual(got, wantD) {
		t.Errorf("drive:\n got %v\nwant %v", got, wantD)
	}
	for _, p := range e.spaces.paths("p") {
		if strings.HasSuffix(p, ".json") {
			t.Errorf("a sidecar was written into the space: %s", p)
		}
	}

	// Counts: 5 photos + 3 drive files imported, the album copy is a duplicate; the trash, the mail, the index page
	// and the link are not imported; the entry that leaves the archive is an error.
	if r.Imported != 8 || r.Duplicates != 1 || r.Errors != 1 {
		t.Errorf("imported %d duplicates %d errors %d; want 8, 1, 1", r.Imported, r.Duplicates, r.Errors)
	}
	if r.Unsupported != 4 || r.UnsupportedBy["In the Google Photos trash"] != 1 || r.UnsupportedBy["Gmail is not imported"] != 1 ||
		r.UnsupportedBy["Links and special files"] != 1 {
		t.Errorf("unsupported %d: %v", r.Unsupported, r.UnsupportedBy)
	}
	if len(r.ErrorList) != 1 || !strings.Contains(r.ErrorList[0].Path, "evil.txt") {
		t.Errorf("errors = %+v", r.ErrorList)
	}
	if r.MetadataFiles != 4 {
		t.Errorf("metadata files = %d, want 4", r.MetadataFiles)
	}
	if r.ImportedBytes == 0 || r.DurationSeconds < 0 || len(r.Archives) != 2 {
		t.Errorf("report = %+v", r)
	}

	// Metadata goes to the database, not into the file; and the stored file keeps the capture time as its mtime.
	one := e.spaces.file("p", "Photos/Google/Photos from 2020/IMG_0001.jpg")
	sc, ok := e.spaces.sidecars["p/"+one.uuid]
	if !ok || sc.TakenAt == nil || !sc.TakenAt.Equal(t2020) || sc.GPSLat == nil || *sc.GPSLat != 48.85 || sc.Description != "On the bridge" {
		t.Errorf("sidecar of IMG_0001 = %+v", sc)
	}
	if !one.mod.Equal(t2020) {
		t.Errorf("mtime of IMG_0001 = %v, want the capture time", one.mod)
	}
	// The sidecar of a picture lives in another archive.
	five := e.spaces.file("p", "Photos/Google/Trip/IMG_0005.jpg")
	if sc := e.spaces.sidecars["p/"+five.uuid]; sc.TakenAt == nil || !sc.TakenAt.Equal(t2020.Add(time.Hour)) {
		t.Errorf("sidecar of IMG_0005 (other archive) = %+v", sc)
	}
	// Without a sidecar the date of the entry is kept.
	three := e.spaces.file("p", "Photos/Google/Photos from 2020/IMG_0003.jpg")
	if !three.mod.Equal(t2018) {
		t.Errorf("mtime of IMG_0003 = %v, want %v", three.mod, t2018)
	}
	if _, has := e.spaces.sidecars["p/"+three.uuid]; has {
		t.Error("a sidecar was invented for IMG_0003")
	}

	// Albums: the album copy joined the album although it was a duplicate.
	trip := e.albums.items("Trip")
	var uuids []string
	for _, it := range trip {
		uuids = append(uuids, it.NodeUUID)
	}
	wantTrip := []string{one.uuid, e.spaces.file("p", "Photos/Google/Trip/IMG_0004.jpg").uuid, five.uuid}
	if !reflect.DeepEqual(uuids, wantTrip) {
		t.Errorf("album Trip = %v, want %v", uuids, wantTrip)
	}
	if e.albums.items("Photos from 2020") != nil || len(e.albums.byName) != 1 {
		t.Errorf("albums = %v: a year folder is not an album", e.albums.byName)
	}
	if len(r.Albums) != 1 || r.Albums[0].Name != "Trip" || r.Albums[0].Imported != 2 || r.Albums[0].Duplicates != 1 || r.AlbumsCreated != 1 {
		t.Errorf("album report = %+v (created %d)", r.Albums, r.AlbumsCreated)
	}

	// Nothing left behind: the progress rows are gone, and so are the temporary files.
	if has, _ := e.store.HasImportEntry(context.Background(), v.Job.ID, parts[0], "Takeout/Drive/Docs/notes.txt"); has {
		t.Error("the entries of a finished job are kept")
	}
	if entries, _ := os.ReadDir(filepath.Join(e.state, "tmp", "import")); len(entries) != 0 {
		t.Errorf("leftovers: %v", entries)
	}
	// The archives are kept: deleting them is an option.
	for _, p := range parts {
		if _, err := os.Stat(filepath.Join(e.importDir, p)); err != nil {
			t.Error(err)
		}
	}

	// Importing the same Takeout again adds nothing (every file is a duplicate) and reuses the album.
	again := e.run(folderReq(parts, photoRules(), false)).Report
	if again.Imported != 1 /* the empty file is not deduplicated */ || again.Duplicates != 8 {
		t.Errorf("second import: imported %d duplicates %d; want 1 and 8", again.Imported, again.Duplicates)
	}
	if len(e.albums.byName) != 1 || len(e.albums.items("Trip")) != 3 || again.AlbumsCreated != 0 {
		t.Errorf("the album was not reused: %d albums, %d items", len(e.albums.byName), len(e.albums.items("Trip")))
	}
}

func TestDateLayoutAndSelection(t *testing.T) {
	e := newTestEnv(t)
	parts := takeoutParts(e)
	rules := photoRules()
	rules.PhotosLayout = LayoutDate
	rules.DriveSpace, rules.DriveFolder = "", ""
	rules.Albums = false
	v := e.run(folderReq(parts, rules, false))
	if v.Job.Status != domain.ImportDone {
		t.Fatalf("job = %+v", v.Job)
	}
	got := e.spaces.paths("p")
	for _, p := range got {
		if !strings.HasPrefix(p, "Photos/Google/20") || strings.Count(p, "/") != 4 {
			t.Errorf("%s is not in a year/month folder", p)
		}
	}
	has := func(p string) bool {
		for _, g := range got {
			if g == p {
				return true
			}
		}
		return false
	}
	if !has("Photos/Google/2020/05/IMG_0001.jpg") || !has("Photos/Google/2018/03/IMG_0002.jpg") || !has("Photos/Google/2020/05/IMG_0005.jpg") {
		t.Errorf("paths = %v", got)
	}
	if len(e.spaces.paths("d")) != 0 {
		t.Error("Google Drive was imported although no destination was chosen")
	}
	if len(e.albums.byName) != 0 {
		t.Error("albums were created although the rule is off")
	}
	if v.Report.UnsupportedBy["Google Drive is not selected"] != 3 {
		t.Errorf("unsupported = %v", v.Report.UnsupportedBy)
	}
}

func TestResumeAfterCancel(t *testing.T) {
	e := newTestEnv(t)
	parts := takeoutParts(e)
	// The job is cancelled while it imports, as a crash or a restart would stop it.
	e.spaces.onIngest = func(n int) {
		if n == 3 {
			e.svc.Cancel()
		}
	}
	j, err := e.svc.Start(context.Background(), folderReq(parts, photoRules(), false))
	if err != nil {
		t.Fatal(err)
	}
	v := e.wait(j.ID)
	if v.Job.Status != domain.ImportCanceled {
		t.Fatalf("status = %s", v.Job.Status)
	}
	before := e.spaces.ingests
	if before < 3 || before >= 8 {
		t.Fatalf("%d files stored before the cancel", before)
	}
	if len(e.svc.Jobs0(t)) == 0 {
		t.Fatal("no history")
	}

	e.spaces.onIngest = nil
	if _, err := e.svc.Resume(context.Background(), j.ID); err != nil {
		t.Fatal(err)
	}
	v = e.wait(j.ID)
	if v.Job.Status != domain.ImportDone {
		t.Fatalf("resumed status = %s (%s)", v.Job.Status, v.Job.Error)
	}
	// Nothing was imported twice: 8 files in all, none with a " (1)" suffix, and the counts add up.
	if e.spaces.ingests != 8 {
		t.Errorf("%d files stored in all, want 8", e.spaces.ingests)
	}
	for _, p := range append(e.spaces.paths("p"), e.spaces.paths("d")...) {
		if strings.Contains(p, " (1)") {
			t.Errorf("%s was imported twice", p)
		}
	}
	r := v.Report
	if !r.Resumed || r.Imported != 8 || r.Duplicates != 1 || r.Errors != 1 {
		t.Errorf("report of the resumed job: %+v", r)
	}
	if len(e.albums.items("Trip")) != 3 || len(e.albums.byName) != 1 {
		t.Errorf("album after resume: %d items in %d albums", len(e.albums.items("Trip")), len(e.albums.byName))
	}
}

// Jobs0 is a helper: the history, failing the test on an error.
func (s *Service) Jobs0(t *testing.T) []JobView {
	t.Helper()
	jobs, err := s.Jobs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func TestResumeAfterRestart(t *testing.T) {
	e := newTestEnv(t)
	parts := takeoutParts(e)
	// "Crash": the server dies in the middle of a file, so the job stays "running" in the database.
	e.spaces.onIngest = func(n int) {
		if n == 4 {
			e.svc.Cancel()
		}
	}
	j, err := e.svc.Start(context.Background(), folderReq(parts, photoRules(), false))
	if err != nil {
		t.Fatal(err)
	}
	e.wait(j.ID)
	job, _ := e.store.GetImportJob(context.Background(), j.ID)
	job.Status, job.FinishedAt, job.Report = domain.ImportRunning, time.Time{}, ""
	if err := e.store.UpdateImportJob(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	e.spaces.onIngest = nil

	e.reopen() // the new process finds a job that was running
	v, err := e.svc.Job(context.Background(), j.ID)
	if err != nil || v.Job.Status != domain.ImportInterrupted {
		t.Fatalf("after the restart: %v %v", v.Job.Status, err)
	}
	alerts := e.svc.Alerts(context.Background())
	if len(alerts) != 1 || alerts[0].ID != "import.interrupted" {
		t.Errorf("alerts = %+v", alerts)
	}
	if _, err := e.svc.Resume(context.Background(), j.ID); err != nil {
		t.Fatal(err)
	}
	v = e.wait(j.ID)
	if v.Job.Status != domain.ImportDone || e.spaces.ingests != 8 {
		t.Fatalf("status %s, %d files stored (want 8)", v.Job.Status, e.spaces.ingests)
	}
	if e.svc.Alerts(context.Background()) != nil {
		t.Error("an alert remains after the job finished")
	}
	// A finished job cannot be resumed.
	if _, err := e.svc.Resume(context.Background(), j.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("resume of a done job: %v", err)
	}
}

func TestEntriesThatFailAreRetriedOnResume(t *testing.T) {
	e := newTestEnv(t)
	e.zip("a.zip",
		zentry{name: "Takeout/Drive/ok1.txt", data: "fine"},
		zentry{name: "Takeout/Drive/bad.txt", data: "unlucky"},
		zentry{name: "Takeout/Drive/ok2.txt", data: "fine too"},
		zentry{name: "Takeout/Drive/ok3.txt", data: "and this"},
	)
	e.spaces.failName = "bad.txt"
	e.spaces.onIngest = func(n int) {
		if n == 2 { // ok1 and ok2 are stored, bad.txt failed in between, ok3 is not reached
			e.svc.Cancel()
		}
	}
	rules := Rules{DriveSpace: "d"}
	j, err := e.svc.Start(context.Background(), folderReq([]string{"a.zip"}, rules, false))
	if err != nil {
		t.Fatal(err)
	}
	v := e.wait(j.ID)
	if v.Job.Status != domain.ImportCanceled || v.Report.Errors != 1 || v.Report.Imported != 2 {
		t.Fatalf("first run: %s %+v", v.Job.Status, v.Report)
	}
	if len(v.Report.ErrorList) != 1 || !strings.Contains(v.Report.ErrorList[0].Reason, "disk says no") {
		t.Errorf("error list = %+v", v.Report.ErrorList)
	}

	// The disk works again: resuming tries the entry that failed, and only that one.
	e.spaces.failName, e.spaces.onIngest = "", nil
	if _, err := e.svc.Resume(context.Background(), j.ID); err != nil {
		t.Fatal(err)
	}
	v = e.wait(j.ID)
	if v.Job.Status != domain.ImportDone || v.Report.Imported != 4 || v.Report.Errors != 0 || e.spaces.ingests != 4 {
		t.Fatalf("resumed: %s imported %d errors %d, %d stored", v.Job.Status, v.Report.Imported, v.Report.Errors, e.spaces.ingests)
	}
}

func TestDeleteArchivesOnlyWhenEverythingWorked(t *testing.T) {
	e := newTestEnv(t)
	a := e.zip("a.zip", zentry{name: "Takeout/Drive/a.txt", data: "A"})
	b := e.zip("b.zip", zentry{name: "Takeout/Drive/b.txt", data: "B"})
	keep := filepath.Join(e.importDir, "other.zip")
	writeZip(t, keep, zentry{name: "x", data: "x"})
	rules := Rules{DriveSpace: "d", DeleteArchives: true}

	// A simulation never deletes.
	e.run(folderReq([]string{a, b}, rules, true))
	for _, n := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(e.importDir, n)); err != nil {
			t.Fatalf("a simulation deleted %s", n)
		}
	}
	v := e.run(folderReq([]string{a, b}, rules, false))
	if v.Job.Status != domain.ImportDone || len(v.Report.ArchivesDeleted) != 2 {
		t.Fatalf("report = %+v", v.Report)
	}
	for _, n := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(e.importDir, n)); !os.IsNotExist(err) {
			t.Errorf("%s was not deleted", n)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("an archive that was not part of the import was deleted")
	}

	// With an error, the archives stay.
	c := e.zip("c.zip", zentry{name: "Takeout/Drive/c.txt", data: "C"}, zentry{name: "../evil", data: "x"})
	v = e.run(folderReq([]string{c}, rules, false))
	if v.Report.Errors != 1 || len(v.Report.ArchivesDeleted) != 0 {
		t.Errorf("report = %+v", v.Report)
	}
	if _, err := os.Stat(filepath.Join(e.importDir, c)); err != nil {
		t.Error("the archive of an import with errors was deleted")
	}
	if len(v.Report.Warnings) == 0 {
		t.Error("no warning explains why the archive was kept")
	}

	// Deleting needs an archive among the chosen items; folders and files are never deleted.
	tree := filepath.Join(e.importDir, "mytakeout")
	if err := os.MkdirAll(filepath.Join(tree, "Takeout", "Drive"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "Takeout", "Drive", "t.txt"), []byte("T"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Start(context.Background(), folderReq([]string{"mytakeout"}, rules, false))
	if !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("delete-after-import of a folder: err = %v", err)
	}
	// An extracted tree can be imported (nothing is deleted).
	rules.DeleteArchives = false
	v = e.run(folderReq([]string{"mytakeout"}, rules, false))
	if v.Report == nil || v.Report.Imported != 1 || e.spaces.file("d", "t.txt") == nil {
		t.Errorf("tree import: %+v", v.Report)
	}
	if _, err := os.Stat(filepath.Join(tree, "Takeout", "Drive", "t.txt")); err != nil {
		t.Error("a file of the tree was removed")
	}
}

func TestDeleteArchivesNeedsAWritableImportFolder(t *testing.T) {
	e := newTestEnv(t)
	a := e.zip("a.zip", zentry{name: "Takeout/Drive/a.txt", data: "A"})
	if !e.svc.Settings().Writable {
		t.Fatal("the import folder of the test is not writable")
	}
	// A folder that cannot be written to cannot be faked portably: a folder that is gone fails every write the same way.
	rules := Rules{DriveSpace: "d", DeleteArchives: true}
	if err := os.RemoveAll(e.importDir); err != nil {
		t.Fatal(err)
	}
	if e.svc.Settings().Writable {
		t.Error("a missing import folder is reported as writable")
	}
	if _, err := e.svc.Start(context.Background(), folderReq([]string{a}, rules, false)); err == nil {
		t.Error("an import of a missing folder was started")
	}
}

func TestPlainFileFromTheImportFolder(t *testing.T) {
	e := newTestEnv(t)
	modTime := time.Date(2019, 7, 4, 10, 0, 0, 0, time.UTC)
	p := filepath.Join(e.importDir, "report.pdf")
	if err := os.WriteFile(p, []byte("%PDF-1.4 hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	// The data folder is not a source, and neither is a root that does not exist.
	for _, root := range []string{"data", "etc"} {
		req := folderReq([]string{"report.pdf"}, Rules{DriveSpace: "d"}, false)
		req.Source.Root = root
		if _, err := e.svc.Start(context.Background(), req); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("root %q: err = %v", root, err)
		}
		if _, err := e.svc.List(root, ""); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("listing root %q: err = %v", root, err)
		}
	}
	v := e.run(folderReq([]string{"report.pdf"}, Rules{DriveSpace: "d", DriveFolder: "Inbox"}, false))
	if v.Job.Status != domain.ImportDone || v.Report.Imported != 1 || v.Report.Errors != 0 {
		t.Fatalf("report = %+v", v.Report)
	}
	f := e.spaces.file("d", "Inbox/report.pdf")
	if f == nil || string(f.data) != "%PDF-1.4 hello" || !f.mod.Equal(modTime) {
		t.Fatalf("stored = %+v (all: %v)", f, e.spaces.paths("d"))
	}
	if _, err := os.Stat(p); err != nil {
		t.Error("the source file was removed")
	}
	// A plain file is not an archive: deleting archives refuses it.
	if _, err := e.svc.Start(context.Background(), folderReq([]string{"report.pdf"}, Rules{DriveSpace: "d", DeleteArchives: true}, false)); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("delete of a plain file: %v", err)
	}
}

func TestPlainFolderKeepsItsStructure(t *testing.T) {
	e := newTestEnv(t)
	root := filepath.Join(e.importDir, "usb")
	files := map[string]string{
		"holidays/2020/IMG_1.jpg":                            "pic1",
		"holidays/2020/IMG_1.jpg.supplemental-metadata.json": sidecarText("IMG_1.jpg", t2020.Unix(), 48.85, 2.35, "must stay a file"),
		"holidays/Trip/IMG_2.jpg":                            "pic2",
		"docs/Takeout-notes.txt":                             "notes",
		"top.txt":                                            "top",
		"System Volume Information/tracking.log":             "junk",
		".Trash-1000/files/old.txt":                          "junk",
		"docs/Thumbs.db":                                     "junk",
	}
	for name, data := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Both destinations are set (as the wizard does): a plain folder goes through the one of the files, under its own name.
	rules := Rules{PhotosSpace: "p", PhotosFolder: "Dest", DriveSpace: "p", DriveFolder: "Dest", Albums: true}
	v := e.run(folderReq([]string{"usb"}, rules, false))
	if v.Job.Status != domain.ImportDone || v.Report.Errors != 0 {
		t.Fatalf("report = %+v", v.Report)
	}
	want := []string{
		"Dest/usb/docs/Takeout-notes.txt", "Dest/usb/holidays/2020/IMG_1.jpg",
		"Dest/usb/holidays/2020/IMG_1.jpg.supplemental-metadata.json", "Dest/usb/holidays/Trip/IMG_2.jpg", "Dest/usb/top.txt",
	}
	if got := e.spaces.paths("p"); !reflect.DeepEqual(got, want) {
		t.Errorf("stored:\n got %v\nwant %v", got, want)
	}
	if len(e.spaces.sidecars) != 0 || len(e.albums.byName) != 0 || v.Report.MetadataFiles != 0 || len(v.Report.Albums) != 0 {
		t.Errorf("a plain folder got Google processing: %d sidecars, %d albums, %d metadata files", len(e.spaces.sidecars), len(e.albums.byName), v.Report.MetadataFiles)
	}
	if v.Report.UnsupportedBy["System files"] != 3 {
		t.Errorf("unsupported = %v", v.Report.UnsupportedBy)
	}
	// The date of the file is its modification time: there is no sidecar to read.
	if f := e.spaces.file("p", "Dest/usb/holidays/2020/IMG_1.jpg"); f == nil || f.mod.IsZero() {
		t.Errorf("file = %+v", f)
	}
}

func TestDetectsATakeoutPerArchive(t *testing.T) {
	e := newTestEnv(t)
	a := e.zip("takeout.zip",
		zentry{name: "Takeout/Google Photos/Trip/IMG_1.jpg", data: "pic1"},
		zentry{name: "Takeout/Google Photos/Trip/IMG_1.jpg.json", data: sidecarText("IMG_1.jpg", t2020.Unix(), 0, 0, "")},
	)
	b := e.zip("plain.zip",
		zentry{name: "Trip/IMG_9.jpg", data: "pic9"},
		zentry{name: "Trip/IMG_9.jpg.json", data: sidecarText("IMG_9.jpg", t2020.Unix(), 0, 0, "")},
	)
	rules := Rules{PhotosSpace: "p", PhotosFolder: "Photos", DriveSpace: "p", DriveFolder: "Photos", Albums: true}
	v := e.run(folderReq([]string{a, b}, rules, false))
	if v.Job.Status != domain.ImportDone || v.Report.Errors != 0 {
		t.Fatalf("report = %+v", v.Report)
	}
	// The Takeout: its sidecar is metadata and its folder an album. The plain archive keeps all its files.
	want := []string{"Photos/Trip/IMG_1.jpg", "Photos/Trip/IMG_9.jpg", "Photos/Trip/IMG_9.jpg.json"}
	if got := e.spaces.paths("p"); !reflect.DeepEqual(got, want) {
		t.Errorf("stored:\n got %v\nwant %v", got, want)
	}
	if v.Report.MetadataFiles != 1 || len(v.Report.Albums) != 1 || v.Report.Albums[0].Name != "Trip" {
		t.Errorf("metadata %d, albums %+v", v.Report.MetadataFiles, v.Report.Albums)
	}
}

func TestLooksTakeout(t *testing.T) {
	for p, want := range map[string]string{
		"Takeout/Google Photos/a.jpg":  "strong",
		"takeout/Drive/a.txt":          "strong",
		"Takeout/Gmail/x.mbox":         "strong",
		"Google Photos/Trip/a.jpg":     "strong",
		"Google Fotos/Trip/a.jpg":      "strong",
		"Google Drive/a.txt":           "strong",
		"Takeout/archive_browser.html": "index",
		"archive_browser.html":         "index",
		"Takeout/notes.txt":            "",
		"Drive/a.txt":                  "",
		"holidays/Google Photos/a.jpg": "",
		"Google Photos":                "",
		"photos/a.jpg":                 "",
	} {
		strong, index := looksTakeout(p)
		got := ""
		if strong {
			got = "strong"
		} else if index {
			got = "index"
		}
		if got != want {
			t.Errorf("looksTakeout(%q) = %q, want %q", p, got, want)
		}
	}
}

func TestStartValidation(t *testing.T) {
	e := newTestEnv(t)
	a := e.zip("a.zip", zentry{name: "Takeout/Drive/a.txt", data: "A"})
	ctx := context.Background()
	rules := Rules{DriveSpace: "d"}
	bad := map[string]Request{
		"no destination":         folderReq([]string{a}, Rules{}, false),
		"unknown space":          folderReq([]string{a}, Rules{DriveSpace: "missing"}, false),
		"no source":              folderReq(nil, rules, false),
		"path traversal":         folderReq([]string{"../x.zip"}, rules, false),
		"absolute path":          folderReq([]string{"/etc/passwd"}, rules, false),
		"missing archive":        folderReq([]string{"nope.zip"}, rules, false),
		"unknown root":           {Source: SourceSpec{Kind: "folder", Root: "etc", Paths: []string{a}}, Rules: rules},
		"bad layout":             folderReq([]string{a}, Rules{DriveSpace: "d", PhotosLayout: "weird"}, false),
		"bad folder":             folderReq([]string{a}, Rules{DriveSpace: "d", DriveFolder: "../up"}, false),
		"google drive connector": {Source: SourceSpec{Kind: domain.ImportModeDrive}, Rules: rules},
		"http url":               {Source: SourceSpec{Kind: domain.ImportModeURL, URLs: []string{"http://example.com/a.zip"}}, Rules: rules},
		"url and delete":         {Source: SourceSpec{Kind: domain.ImportModeURL, URLs: []string{"https://example.com/a.zip"}}, Rules: Rules{DriveSpace: "d", DeleteArchives: true}},
		"unknown mode":           {Source: SourceSpec{Kind: "carrier-pigeon"}, Rules: rules},
	}
	for name, req := range bad {
		if _, err := e.svc.Start(ctx, req); !errors.Is(err, domain.ErrInvalid) && !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := e.svc.Start(ctx, Request{Source: SourceSpec{Kind: domain.ImportModeDrive}, Rules: rules}); !errors.Is(err, ErrDriveUnavailable) {
		t.Errorf("drive mode: %v", err)
	}
	e.spaces.readOnly["d"] = true
	if _, err := e.svc.Start(ctx, folderReq([]string{a}, rules, false)); !errors.Is(err, domain.ErrReadOnly) {
		t.Errorf("read-only destination: %v", err)
	}
	// ...but a simulation does not need to write.
	if v := e.run(folderReq([]string{a}, rules, true)); v.Job.Status != domain.ImportDone {
		t.Errorf("simulation on a read-only space: %+v", v.Job)
	}
}

func TestOnlyOneJobAtATime(t *testing.T) {
	e := newTestEnv(t)
	a := e.zip("a.zip", zentry{name: "Takeout/Drive/a.txt", data: "A"}, zentry{name: "Takeout/Drive/b.txt", data: "B"})
	gate := make(chan struct{})
	e.spaces.onIngest = func(int) { <-gate }
	j, err := e.svc.Start(context.Background(), folderReq([]string{a}, Rules{DriveSpace: "d"}, false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Start(context.Background(), folderReq([]string{a}, Rules{DriveSpace: "d"}, true)); !errors.Is(err, ErrBusy) || !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second job: %v", err)
	}
	if p := e.svc.Running(); p == nil || p.JobID != j.ID || p.Phase == "" {
		t.Errorf("progress = %+v", p)
	}
	if err := e.svc.Delete(context.Background(), j.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("deleting a running job: %v", err)
	}
	close(gate)
	e.wait(j.ID)
	if err := e.svc.Delete(context.Background(), j.ID); err != nil {
		t.Errorf("delete: %v", err)
	}
	if _, err := e.svc.Job(context.Background(), j.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("deleted job: %v", err)
	}
}

func TestTooManyConsecutiveErrorsFailTheJob(t *testing.T) {
	e := newTestEnv(t)
	var entries []zentry
	for i := 0; i < maxConsecutiveErrors+5; i++ {
		entries = append(entries, zentry{name: fmt.Sprintf("Takeout/Drive/%03d.txt", i), data: "x"})
	}
	e.zip("a.zip", entries...)
	e.spaces.failName = "" // every ingest fails: use a space that errors
	e.svc.cfg.Spaces = failingSpaces{e.spaces}
	v := e.run(folderReq([]string{"a.zip"}, Rules{DriveSpace: "d"}, false))
	if v.Job.Status != domain.ImportFailed || !strings.Contains(v.Job.Error, "consecutive") {
		t.Errorf("job = %+v", v.Job)
	}
	if v.Report == nil || v.Report.Errors < maxConsecutiveErrors {
		t.Errorf("report = %+v", v.Report)
	}
	if al := e.svc.Alerts(context.Background()); len(al) != 1 || al[0].ID != "import.failed" {
		t.Errorf("alerts = %+v", al)
	}
}

type failingSpaces struct{ *fakeSpaces }

func (failingSpaces) Ingest(context.Context, string, string, string, string, time.Time) (Stored, error) {
	return Stored{}, fmt.Errorf("broken: %w", domain.ErrInvalid)
}

func TestNotEnoughSpaceIsRefused(t *testing.T) {
	e := newTestEnv(t)
	e.zip("a.zip", zentry{name: "Takeout/Drive/big.bin", data: string(randomBytes(5000))})
	e.spaces.free = 1000
	v := e.run(folderReq([]string{"a.zip"}, Rules{DriveSpace: "d"}, false))
	if v.Job.Status != domain.ImportFailed || !strings.Contains(v.Job.Error, "not enough room") {
		t.Errorf("job = %+v", v.Job)
	}
	// A simulation reports the need instead.
	v = e.run(folderReq([]string{"a.zip"}, Rules{DriveSpace: "d"}, true))
	if v.Job.Status != domain.ImportDone || v.Report.Destinations[0].RequiredBytes != 5000 || v.Report.Destinations[0].FreeBytes != 1000 {
		t.Errorf("simulation = %+v", v.Report.Destinations)
	}
}

func TestUnreadableArchiveDoesNotStopTheOthers(t *testing.T) {
	e := newTestEnv(t)
	good := e.zip("good.zip", zentry{name: "Takeout/Drive/a.txt", data: "A"})
	bad := filepath.Join(e.importDir, "bad.zip")
	if err := os.WriteFile(bad, []byte("PK\x03\x04 this is not really a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := e.run(folderReq([]string{"bad.zip", good}, Rules{DriveSpace: "d", DeleteArchives: true}, false))
	if v.Job.Status != domain.ImportDone || v.Report.Imported != 1 || v.Report.Errors != 1 {
		t.Fatalf("report = %+v", v.Report)
	}
	if !strings.Contains(v.Report.ErrorList[0].Reason, "not read") || v.Report.ErrorList[0].Archive != "bad.zip" {
		t.Errorf("errors = %+v", v.Report.ErrorList)
	}
	if len(v.Report.ArchivesDeleted) != 0 {
		t.Error("archives were deleted although one could not be read")
	}
}

func TestListFolder(t *testing.T) {
	e := newTestEnv(t)
	e.zip("takeout-20240101T000000Z-001.zip", zentry{name: "a", data: "a"})
	e.zip("takeout-20240101T000000Z-003.zip", zentry{name: "a", data: "a"})
	if err := os.MkdirAll(filepath.Join(e.importDir, "extracted", "Takeout"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.importDir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := e.svc.List(RootImport, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Groups) != 1 || len(l.Groups[0].Parts) != 2 || !reflect.DeepEqual(l.Groups[0].Missing, []int{2}) ||
		len(l.Folders) != 1 || l.Folders[0].Name != "extracted" || l.Folders[0].Mount ||
		len(l.Files) != 1 || l.Files[0].Name != "notes.txt" || l.Files[0].Size != 1 || l.Files[0].Path != "notes.txt" {
		t.Errorf("listing = %+v", l)
	}
	for _, bad := range []string{"../", "extracted/../../..", "nope"} {
		if _, err := e.svc.List(RootImport, bad); err == nil {
			t.Errorf("List(%q) succeeded", bad)
		}
	}
	if _, err := e.svc.List("elsewhere", ""); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown root: %v", err)
	}
	if l2, err := e.svc.List("", ""); err != nil || len(l2.Folders) != 1 {
		t.Errorf("default root: %+v, %v", l2, err)
	}
	// A symlink inside the import folder that points outside is not followed.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(e.importDir, "escape")); err == nil {
		if _, err := e.svc.List(RootImport, "escape"); err == nil {
			t.Error("a link leaving the import folder was followed")
		}
	}
}

func TestListFlagsTheDrivesMountedInTheImportFolder(t *testing.T) {
	e := newTestEnv(t)
	for _, d := range []string{"usb-stick/photos", "plain/sub", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(e.importDir, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	real := deviceOf
	t.Cleanup(func() { deviceOf = real })
	// Pretend "usb-stick" is a drive of its own, and so is everything below it.
	deviceOf = func(p string) (uint64, bool) {
		if strings.Contains(p, "usb-stick") {
			return 2, true
		}
		return 1, true
	}
	l, err := e.svc.List(RootImport, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Folders) != 2 || l.Folders[0].Name != "plain" || l.Folders[0].Mount || l.Folders[1].Name != "usb-stick" || !l.Folders[1].Mount {
		t.Fatalf("folders = %+v", l.Folders)
	}
	if l.Folders[0].TotalBytes != -1 || l.Folders[1].TotalBytes <= 0 || l.Folders[1].FreeBytes < 0 {
		t.Errorf("sizes = %+v", l.Folders)
	}
	// Inside a drive, its folders are plain folders.
	l, err = e.svc.List(RootImport, "usb-stick")
	if err != nil || len(l.Folders) != 1 || l.Folders[0].Mount {
		t.Errorf("inside the drive: %+v, %v", l, err)
	}
}
