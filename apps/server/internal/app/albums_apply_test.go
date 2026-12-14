package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/media/mediatest"
)

type applyPreviewJSON struct {
	Path         string `json:"path"`
	DestExists   bool   `json:"dest_exists"`
	Movable      int    `json:"movable"`
	AlreadyThere int    `json:"already_there"`
	OtherSpace   int    `json:"other_space"`
	Missing      int    `json:"missing"`
	Sources      []struct {
		Path  string `json:"path"`
		Count int    `json:"count"`
	} `json:"sources"`
}

type applyStatusJSON struct {
	Job *struct {
		Status  string `json:"status"`
		Total   int    `json:"total"`
		Done    int    `json:"done"`
		Moved   int    `json:"moved"`
		Skipped int    `json:"skipped"`
		Failed  int    `json:"failed"`
	} `json:"job"`
	Applied *struct {
		ID           string  `json:"id"`
		Path         string  `json:"path"`
		FolderExists bool    `json:"folder_exists"`
		Moved        int     `json:"moved"`
		UndoneAt     *string `json:"undone_at"`
		CanUndo      bool    `json:"can_undo"`
	} `json:"applied"`
}

func (m *mediaEnv) applyStatus(album string) applyStatusJSON {
	m.t.Helper()
	rec := m.get("/api/albums/" + album + "/apply")
	if rec.Code != 200 {
		m.t.Fatalf("apply status: %d %s", rec.Code, rec.Body.String())
	}
	var st applyStatusJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		m.t.Fatal(err)
	}
	return st
}

func (m *mediaEnv) waitApplied(album string) applyStatusJSON {
	m.t.Helper()
	var st applyStatusJSON
	eventually(m.t, func() bool {
		st = m.applyStatus(album)
		return st.Job != nil && st.Job.Status == "done"
	})
	return st
}

func jpegSeed(seed uint8, taken time.Time) []byte {
	return mediatest.JPEG(16, 16, seed, &mediatest.EXIF{Taken: taken})
}

func TestApplyAlbum(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	base := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	m.write("a.jpg", jpegSeed(1, base))
	m.write("Trips/b.jpg", jpegSeed(2, base.Add(time.Hour)))
	m.write("Trips/c.jpg", jpegSeed(3, base.Add(2*time.Hour)))
	m.write("Dest/d.jpg", jpegSeed(4, base.Add(3*time.Hour)))
	m.write("Dest/a.jpg", jpegSeed(5, base.Add(4*time.Hour))) // not in the album: a.jpg will collide with it
	m.scan()

	// A second space holds a file of the album that cannot follow.
	otherRoot := filepath.Join(m.e.data, "elsewhere")
	if err := os.MkdirAll(otherRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	other, err := m.core.Spaces.Create(context.Background(), "elsewhere", "elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherRoot, "x.jpg"), jpegSeed(6, base.Add(5*time.Hour)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.core.Spaces.Scan(context.Background(), other.ID, false); err != nil {
		t.Fatal(err)
	}

	rows := m.photoRows("", 6)
	find := func(space, path string) photoRow {
		for _, r := range rows {
			if r.SpaceID == space && r.Path == "/"+path {
				return r
			}
		}
		t.Fatalf("no photo %s in %s: %+v", path, space, rows)
		return photoRow{}
	}
	a, b, c, d := find(m.space.ID, "a.jpg"), find(m.space.ID, "Trips/b.jpg"), find(m.space.ID, "Trips/c.jpg"), find(m.space.ID, "Dest/d.jpg")
	x := find(other.ID, "x.jpg")
	ref := func(spaceID string, r photoRow) string { return `{"space_id":"` + spaceID + `","id":"` + r.ID + `"}` }

	rec := m.send("POST", "/api/albums", `{"name":"Pick","items":[`+ref(m.space.ID, a)+`,`+ref(m.space.ID, b)+`,`+ref(m.space.ID, c)+`,`+
		ref(m.space.ID, d)+`,`+ref(other.ID, x)+`]}`)
	if rec.Code != 201 {
		t.Fatal(rec.Body.String())
	}
	var created struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	id := created.ID
	// The file a.jpg is in another album and a favourite: both must survive the move.
	rec = m.send("POST", "/api/albums", `{"name":"Other","items":[`+ref(m.space.ID, a)+`]}`)
	var otherAlbum struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &otherAlbum)
	if rec := m.send("PUT", "/api/spaces/"+m.space.ID+"/favorites/"+a.ID, ""); rec.Code != 204 {
		t.Fatalf("favorite: %d", rec.Code)
	}

	// Preview: nothing moves.
	pv := func(spaceID, path string) (applyPreviewJSON, int) {
		rec := m.send("POST", "/api/albums/"+id+"/apply/preview", `{"space_id":"`+spaceID+`","path":"`+path+`"}`)
		var p applyPreviewJSON
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		return p, rec.Code
	}
	p, code := pv(m.space.ID, "Dest")
	if code != 200 || !p.DestExists || p.Movable != 3 || p.AlreadyThere != 1 || p.OtherSpace != 1 || p.Missing != 0 ||
		len(p.Sources) != 2 || p.Sources[0].Path != "Trips" || p.Sources[0].Count != 2 || p.Sources[1].Path != "" || p.Sources[1].Count != 1 {
		t.Fatalf("preview = %d %+v", code, p)
	}
	if p, _ := pv(m.space.ID, "New/Sub"); p.DestExists || p.Movable != 4 {
		t.Errorf("preview of a new folder = %+v", p)
	}
	if _, err := os.Stat(filepath.Join(m.root, "a.jpg")); err != nil {
		t.Fatalf("the preview moved a file: %v", err)
	}
	for _, bad := range []string{`{"space_id":"nope","path":"Dest"}`, `{"space_id":"` + m.space.ID + `","path":"../x"}`, `{"space_id":"` + m.space.ID + `","path":"Dest/d.jpg"}`} {
		if rec := m.send("POST", "/api/albums/"+id+"/apply/preview", bad); rec.Code < 400 {
			t.Errorf("preview %s: %d", bad, rec.Code)
		}
	}
	if rec := m.send("POST", "/api/albums/nope/apply", `{"space_id":"`+m.space.ID+`","path":"Dest"}`); rec.Code != 404 {
		t.Errorf("apply of an unknown album: %d", rec.Code)
	}
	if st := m.applyStatus(id); st.Job != nil || st.Applied != nil {
		t.Errorf("status before applying = %+v", st)
	}
	if rec := m.send("POST", "/api/albums/"+id+"/apply/undo", ""); rec.Code != 409 {
		t.Errorf("undo before applying: %d, want 409", rec.Code)
	}

	// Apply: files move, identity is kept, collisions get a suffix, nothing is overwritten.
	if rec := m.send("POST", "/api/albums/"+id+"/apply", `{"space_id":"`+m.space.ID+`","path":"Dest"}`); rec.Code != 202 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	st := m.waitApplied(id)
	if j := st.Job; j.Total != 3 || j.Done != 3 || j.Moved != 3 || j.Skipped != 2 || j.Failed != 0 {
		t.Fatalf("job = %+v", j)
	}
	if ap := st.Applied; ap == nil || ap.Path != "Dest" || !ap.FolderExists || ap.Moved != 3 || !ap.CanUndo || ap.UndoneAt != nil {
		t.Fatalf("applied = %+v", ap)
	}
	for _, f := range []string{"Dest/a (1).jpg", "Dest/b.jpg", "Dest/c.jpg", "Dest/d.jpg", "Dest/a.jpg"} {
		if _, err := os.Stat(filepath.Join(m.root, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	for _, f := range []string{"a.jpg", "Trips/b.jpg", "Trips/c.jpg"} {
		if _, err := os.Stat(filepath.Join(m.root, filepath.FromSlash(f))); !os.IsNotExist(err) {
			t.Errorf("%s is still there (copied, not moved?): %v", f, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(m.root, "Dest", "a.jpg")); string(got) != string(jpegSeed(5, base.Add(4*time.Hour))) {
		t.Error("an existing file was overwritten")
	}
	if _, err := os.Stat(filepath.Join(otherRoot, "x.jpg")); err != nil {
		t.Errorf("a file of another space was touched: %v", err)
	}
	// Identity: same ids in the album, the other album and the favourites.
	v := m.album(id)
	if len(v.Items) != 5 {
		t.Fatalf("the album lost items: %s", names(v.Items))
	}
	if ov := m.album(otherAlbum.ID); len(ov.Items) != 1 || ov.Items[0].ID != a.ID || ov.Items[0].Path != "/Dest/a (1).jpg" || !ov.Items[0].Favorite {
		t.Errorf("the other album / favourite no longer follows the file: %+v", ov.Items)
	}
	sp, _ := m.core.Spaces.Get(context.Background(), m.space.ID)
	ns, _ := m.core.nodes.For(context.Background(), sp)
	evs, err := ns.ListMoveEventsByBatch(context.Background(), st.Applied.ID)
	if err != nil || len(evs) != 3 {
		t.Fatalf("journal = %v, %v", evs, err)
	}
	for _, ev := range evs {
		if ev.Origin != domain.MoveOriginAlbum || ev.BatchID != st.Applied.ID {
			t.Errorf("event = %+v", ev)
		}
	}

	// Undo: a file that left the folder meanwhile is a conflict; the others go back, with their old names.
	mustMkdir(t, m.core, m.space.ID, "", "Elsewhere")
	mustMove(t, m.core, m.space.ID, "Dest/c.jpg", "Elsewhere")
	rec = m.send("POST", "/api/albums/"+id+"/apply/undo", "")
	var undo struct {
		Restored  int `json:"restored"`
		Conflicts []struct {
			Name, Reason string
		} `json:"conflicts"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &undo)
	if rec.Code != 200 || undo.Restored != 2 || len(undo.Conflicts) != 1 || undo.Conflicts[0].Name != "c.jpg" || undo.Conflicts[0].Reason != "moved" {
		t.Fatalf("undo: %d %s", rec.Code, rec.Body.String())
	}
	for _, f := range []string{"a.jpg", "Trips/b.jpg", "Elsewhere/c.jpg", "Dest/a.jpg", "Dest/d.jpg"} {
		if _, err := os.Stat(filepath.Join(m.root, filepath.FromSlash(f))); err != nil {
			t.Errorf("after undo, %s: %v", f, err)
		}
	}
	if st := m.applyStatus(id); st.Applied == nil || st.Applied.UndoneAt == nil || st.Applied.CanUndo {
		t.Errorf("status after undo = %+v", st.Applied)
	}
	if evs, _ := ns.ListMoveEventsByBatch(context.Background(), st.Applied.ID); len(evs) != 0 {
		t.Errorf("the journal of the undone batch was kept: %v", evs)
	}
	if rec := m.send("POST", "/api/albums/"+id+"/apply/undo", ""); rec.Code != 409 {
		t.Errorf("second undo: %d, want 409", rec.Code)
	}
	if ov := m.album(otherAlbum.ID); len(ov.Items) != 1 || ov.Items[0].ID != a.ID || ov.Items[0].Path != "/a.jpg" {
		t.Errorf("after undo: %+v", ov.Items)
	}

	// A new folder is created, nested; a second apply with everything in place skips it all.
	if rec := m.send("POST", "/api/albums/"+id+"/apply", `{"space_id":"`+m.space.ID+`","path":"New/Sub"}`); rec.Code != 202 {
		t.Fatalf("apply to a new folder: %d %s", rec.Code, rec.Body.String())
	}
	st = m.waitApplied(id)
	if st.Job.Moved != 4 || st.Applied == nil || st.Applied.Path != "New/Sub" {
		t.Fatalf("second apply = %+v %+v", st.Job, st.Applied)
	}
	if _, err := os.Stat(filepath.Join(m.root, "New", "Sub", "d.jpg")); err != nil {
		t.Error(err)
	}
	// A folder that existed before the first run was kept by its undo.
	if _, err := os.Stat(filepath.Join(m.root, "Dest")); err != nil {
		t.Errorf("an existing destination folder was removed by the undo: %v", err)
	}

	// Undoing a run that created its folders removes them (the parents it created too).
	if rec := m.send("POST", "/api/albums/"+id+"/apply/undo", ""); rec.Code != 200 {
		t.Fatalf("undo of the new folder: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(m.root, "New")); !os.IsNotExist(err) {
		t.Errorf("the folders created by the run are still there: %v", err)
	}

	// ...but never when something else is in them.
	if rec := m.send("POST", "/api/albums/"+id+"/apply", `{"space_id":"`+m.space.ID+`","path":"Keep"}`); rec.Code != 202 {
		t.Fatalf("apply to Keep: %d %s", rec.Code, rec.Body.String())
	}
	m.waitApplied(id)
	if err := os.WriteFile(filepath.Join(m.root, "Keep", "stray.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec := m.send("POST", "/api/albums/"+id+"/apply/undo", ""); rec.Code != 200 {
		t.Fatalf("undo of Keep: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(m.root, "Keep", "stray.txt")); err != nil {
		t.Errorf("a non-empty folder was removed by the undo: %v", err)
	}
}
