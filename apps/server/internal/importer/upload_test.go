package importer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

// zipOf builds a zip archive in memory.
func zipOf(t *testing.T, entries ...zentry) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.zip")
	writeZip(t, p, entries...)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (e *testEnv) upload(name string, data []byte) UploadInfo {
	e.t.Helper()
	u, err := e.svc.SaveUpload(context.Background(), name, int64(len(data)), bytes.NewReader(data))
	if err != nil {
		e.t.Fatalf("SaveUpload: %v", err)
	}
	return u
}

func uploadReq(rules Rules, dry bool, ids ...string) Request {
	return Request{Source: SourceSpec{Kind: domain.ImportModeUpload, Uploads: ids}, Rules: rules, DryRun: dry}
}

// leftovers lists what the importer keeps on the disk for uploads.
func (e *testEnv) leftovers() []string {
	var out []string
	for _, d := range []string{e.svc.uploadsDir()} {
		entries, _ := os.ReadDir(d)
		for _, en := range entries {
			out = append(out, filepath.Join(filepath.Base(d), en.Name()))
		}
	}
	return out
}

func TestUploadImportRemovesItsFilesWhenDone(t *testing.T) {
	e := newTestEnv(t)
	data := zipOf(t,
		zentry{name: "Docs/a.txt", data: "alpha"},
		zentry{name: "Docs/sub/b.txt", data: "beta"})
	u := e.upload("My Files.zip", data)
	if u.Name != "My Files.zip" || u.Size != int64(len(data)) {
		t.Fatalf("upload = %+v", u)
	}
	// The archive is under the state folder, never in a space.
	if _, err := os.Stat(filepath.Join(e.state, "tmp", "import", "uploads", u.ID, "archive")); err != nil {
		t.Fatal(err)
	}
	v := e.run(uploadReq(Rules{DriveSpace: "d", DriveFolder: "In"}, false, u.ID))
	if v.Job.Status != domain.ImportDone {
		t.Fatalf("status = %s (%s)", v.Job.Status, v.Job.Error)
	}
	if v.Job.Mode != domain.ImportModeUpload {
		t.Errorf("mode = %q", v.Job.Mode)
	}
	if got := e.spaces.file("d", "In/Docs/a.txt"); got == nil || string(got.data) != "alpha" {
		t.Errorf("a.txt = %+v (files %v)", got, e.spaces.paths("d"))
	}
	if got := e.spaces.file("d", "In/Docs/sub/b.txt"); got == nil {
		t.Errorf("b.txt missing (files %v)", e.spaces.paths("d"))
	}
	if l := e.leftovers(); len(l) != 0 {
		t.Errorf("temporary files left: %v", l)
	}
}

func TestUploadImportSimulationKeepsOnlyTheUpload(t *testing.T) {
	e := newTestEnv(t)
	u := e.upload("a.zip", zipOf(t, zentry{name: "x.txt", data: "x"}))
	rules := Rules{DriveSpace: "d"}
	if v := e.run(uploadReq(rules, true, u.ID)); v.Job.Status != domain.ImportDone {
		t.Fatalf("simulation: %s (%s)", v.Job.Status, v.Job.Error)
	}
	if l := e.leftovers(); len(l) != 1 {
		t.Fatalf("after a simulation: %v, want the uploaded archive", l)
	}
	if len(e.spaces.paths("d")) != 0 {
		t.Error("a simulation wrote files")
	}
	if v := e.run(uploadReq(rules, false, u.ID)); v.Job.Status != domain.ImportDone {
		t.Fatalf("import: %s (%s)", v.Job.Status, v.Job.Error)
	}
	if l := e.leftovers(); len(l) != 0 {
		t.Errorf("temporary files left: %v", l)
	}
}

func TestUploadImportRemovesItsFilesWhenCanceled(t *testing.T) {
	e := newTestEnv(t)
	u := e.upload("a.zip", zipOf(t,
		zentry{name: "a.txt", data: "1"}, zentry{name: "b.txt", data: "22"}, zentry{name: "c.txt", data: "333"}))
	e.spaces.onIngest = func(n int) {
		if n == 1 {
			e.svc.Cancel()
		}
	}
	v := e.run(uploadReq(Rules{DriveSpace: "d"}, false, u.ID))
	if v.Job.Status != domain.ImportCanceled {
		t.Fatalf("status = %s", v.Job.Status)
	}
	if l := e.leftovers(); len(l) != 0 {
		t.Errorf("temporary files left after a cancel: %v", l)
	}
	// What is gone cannot be resumed.
	if _, err := e.svc.Resume(context.Background(), v.Job.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Resume = %v, want not found", err)
	}
}

func TestUploadImportRemovesItsFilesWhenItFails(t *testing.T) {
	// A bomb: the archive is refused as a whole, the job fails and the upload goes.
	e := newTestEnv(t, func(c *Config) {
		c.Limits = Limits{MaxEntries: 10, MaxTotalBytes: 1000, MaxEntryBytes: 1 << 30, MaxRatio: 1000, RatioFloor: 1 << 20}
	})
	u := e.upload("a.zip", zipOf(t, zentry{name: "big.txt", data: strings.Repeat("y", 4096)}))
	v := e.run(uploadReq(Rules{DriveSpace: "d"}, false, u.ID))
	if v.Job.Status != domain.ImportFailed && (v.Report == nil || v.Report.Errors == 0) {
		t.Fatalf("status = %s, report = %+v", v.Job.Status, v.Report)
	}
	if len(e.spaces.paths("d")) != 0 {
		t.Errorf("files imported from a bomb: %v", e.spaces.paths("d"))
	}
	if l := e.leftovers(); len(l) != 0 {
		t.Errorf("temporary files left after a failure: %v", l)
	}
}

func TestUploadImportSkipsUnsafeEntriesOfATar(t *testing.T) {
	e := newTestEnv(t)
	u := e.upload("evil.tar", tarBytes(t, tarEntry{name: "ok.txt", data: "1"}, tarEntry{name: "../../escape.txt", data: "evil"}))
	v := e.run(uploadReq(Rules{DriveSpace: "d"}, false, u.ID))
	if v.Job.Status != domain.ImportDone {
		t.Fatalf("status = %s (%s)", v.Job.Status, v.Job.Error)
	}
	for _, p := range e.spaces.paths("d") {
		if strings.Contains(p, "escape") {
			t.Errorf("unsafe entry imported: %v", e.spaces.paths("d"))
		}
	}
	if len(e.spaces.paths("d")) != 1 {
		t.Errorf("files = %v, want ok.txt only", e.spaces.paths("d"))
	}
	if l := e.leftovers(); len(l) != 0 {
		t.Errorf("temporary files left: %v", l)
	}
}
func TestSaveUploadValidation(t *testing.T) {
	e := newTestEnv(t, func(c *Config) { c.MaxUpload = 1 << 10 })
	ctx := context.Background()
	good := zipOf(t, zentry{name: "a", data: "1"})
	for name, c := range map[string]struct {
		file string
		data []byte
		size int64
	}{
		"not an archive name": {"a.txt", good, int64(len(good))},
		"no name":             {"", good, int64(len(good))},
		"not an archive":      {"a.zip", []byte("this is plain text, not an archive"), 34},
		"xz":                  {"a.zip", append([]byte{0xfd, 0x37, 0x7a, 0x58, 0x5a, 0}, make([]byte, 600)...), 606},
		"too large":           {"a.zip", bytes.Repeat([]byte("z"), 2<<10), 2 << 10},
		"truncated":           {"a.zip", good[:len(good)-5], int64(len(good))},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := e.svc.SaveUpload(ctx, c.file, c.size, bytes.NewReader(c.data)); !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want invalid", err)
			}
			if l := e.leftovers(); len(l) != 0 {
				t.Errorf("a refused upload left %v", l)
			}
		})
	}
	// Free space is checked up front when the size is known.
	e2 := newTestEnv(t, func(c *Config) { c.Free = func(string) (int64, error) { return 10, nil } })
	if _, err := e2.svc.SaveUpload(ctx, "a.zip", int64(len(good)), bytes.NewReader(good)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("no room: %v", err)
	}
	// A path in the name is dropped.
	u := e.upload(`..\..\evil/name.zip`, good)
	if u.Name != "name.zip" {
		t.Errorf("name = %q", u.Name)
	}
}

func TestDeleteUploadAndValidation(t *testing.T) {
	e := newTestEnv(t)
	u := e.upload("a.zip", zipOf(t, zentry{name: "a", data: "1"}))
	if err := e.svc.DeleteUpload("../../etc"); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("bad id: %v", err)
	}
	if _, err := e.svc.Start(context.Background(), uploadReq(Rules{DriveSpace: "d"}, false, "../x")); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("bad id in a request: %v", err)
	}
	if err := e.svc.DeleteUpload(u.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.DeleteUpload(u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	if _, err := e.svc.Start(context.Background(), uploadReq(Rules{DriveSpace: "d"}, false, u.ID)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("start on a deleted upload: %v", err)
	}
	if _, err := e.svc.Start(context.Background(), uploadReq(Rules{DriveSpace: "d", DeleteArchives: true}, false, u.ID)); err == nil {
		t.Error("delete_archives must be refused in upload mode")
	}
}
