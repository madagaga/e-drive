package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"e-drive/internal/media/mediatest"
)

type albumView struct {
	Album struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Count int    `json:"count"`
		Cover *struct {
			ID string `json:"id"`
		} `json:"cover"`
	} `json:"album"`
	Items         []photoRow `json:"items"`
	SkippedSpaces []any      `json:"skipped_spaces"`
	CoverID       *string    `json:"cover_id"`
}

func itemsBody(m *mediaEnv, rows ...photoRow) string {
	var parts []string
	for _, r := range rows {
		parts = append(parts, `{"space_id":"`+m.space.ID+`","id":"`+r.ID+`"}`)
	}
	return `{"items":[` + strings.Join(parts, ",") + `]}`
}

func (m *mediaEnv) album(id string) albumView {
	m.t.Helper()
	rec := m.get("/api/albums/" + id)
	if rec.Code != 200 {
		m.t.Fatalf("GET album: %d %s", rec.Code, rec.Body.String())
	}
	var v albumView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		m.t.Fatal(err)
	}
	return v
}

func names(rows []photoRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return strings.Join(out, ",")
}

func TestVirtualAlbums(t *testing.T) {
	m := newMediaEnv(t, &fakeThumbs{}, 1)
	base := time.Date(2022, 3, 4, 5, 6, 7, 0, time.UTC)
	for i, n := range []string{"a.jpg", "Trips/b.jpg", "c.jpg"} {
		m.write(n, mediatest.JPEG(16, 16, uint8(i), &mediatest.EXIF{Taken: base.Add(time.Duration(i) * time.Hour)}))
	}
	m.write("notes.txt", []byte("x"))
	m.scan()
	byName := map[string]photoRow{}
	for _, r := range m.photoRows("", 3) {
		byName[r.Name] = r
	}
	a, b, c := byName["a.jpg"], byName["b.jpg"], byName["c.jpg"]

	// Create: validation, then an album with first items.
	for _, bad := range []string{`{"name":""}`, `{"name":"   "}`, `{"name":"` + strings.Repeat("x", 201) + `"}`, `{}`, `{"name":"n","extra":1}`} {
		if rec := m.send("POST", "/api/albums", bad); rec.Code != 400 {
			t.Errorf("create %q: %d, want 400", bad, rec.Code)
		}
	}
	rec := m.send("POST", "/api/albums", `{"name":" Summer ","items":`+strings.TrimSuffix(strings.TrimPrefix(itemsBody(m, a, b), `{"items":`), `}`)+`}`)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Name != "Summer" || created.Count != 2 || created.ID == "" {
		t.Fatalf("created = %+v", created)
	}
	id := created.ID
	if rec := m.send("POST", "/api/albums", itemsBody(m, a)); rec.Code != 400 { // no name
		t.Errorf("nameless: %d", rec.Code)
	}
	if rec := m.send("POST", "/api/albums", `{"name":"Bad","items":[{"space_id":"`+m.space.ID+`","id":"nope"}]}`); rec.Code != 404 {
		t.Errorf("unknown item: %d, want 404", rec.Code)
	}

	// Items come back in the order they were added; the first one is the default cover.
	v := m.album(id)
	if names(v.Items) != "a.jpg,b.jpg" || v.Album.Cover == nil || v.Album.Cover.ID != a.ID || v.CoverID != nil {
		t.Fatalf("album = %+v", v)
	}

	// Add: duplicates are skipped, a text file is refused, unknown albums are 404.
	rec = m.send("POST", "/api/albums/"+id+"/items", itemsBody(m, b, c))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"added":1`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	notes := photoRow{ID: m.list()["notes.txt"].ID}
	if rec := m.send("POST", "/api/albums/"+id+"/items", itemsBody(m, notes)); rec.Code != 404 {
		t.Errorf("add text file: %d, want 404", rec.Code)
	}
	if rec := m.send("POST", "/api/albums/nope/items", itemsBody(m, a)); rec.Code != 404 {
		t.Errorf("add to unknown album: %d", rec.Code)
	}
	if rec := m.send("POST", "/api/albums/"+id+"/items", `{"items":[{"space_id":"","id":""}]}`); rec.Code != 400 {
		t.Errorf("add blank ref: %d", rec.Code)
	}
	if got := names(m.album(id).Items); got != "a.jpg,b.jpg,c.jpg" {
		t.Fatalf("after add: %s", got)
	}

	// Reorder: the listed items go first; the others keep their place after them.
	if rec := m.send("PUT", "/api/albums/"+id+"/items/order", itemsBody(m, c, a)); rec.Code != 204 {
		t.Fatalf("reorder: %d %s", rec.Code, rec.Body.String())
	}
	if got := names(m.album(id).Items); got != "c.jpg,a.jpg,b.jpg" {
		t.Errorf("after reorder: %s", got)
	}
	// An item added later goes last.
	m.write("d.jpg", mediatest.JPEG(16, 16, 9, &mediatest.EXIF{Taken: base.Add(10 * time.Hour)}))
	m.scan()
	var d photoRow
	for _, r := range m.photoRows("", 4) {
		if r.Name == "d.jpg" {
			d = r
		}
	}
	m.send("POST", "/api/albums/"+id+"/items", itemsBody(m, d))
	if got := names(m.album(id).Items); got != "c.jpg,a.jpg,b.jpg,d.jpg" {
		t.Errorf("after second add: %s", got)
	}

	// Cover.
	if rec := m.send("PATCH", "/api/albums/"+id, `{"cover":{"space_id":"`+m.space.ID+`","id":"`+b.ID+`"}}`); rec.Code != 200 {
		t.Fatalf("cover: %d %s", rec.Code, rec.Body.String())
	}
	if v := m.album(id); v.CoverID == nil || *v.CoverID != b.ID || v.Album.Cover.ID != b.ID {
		t.Errorf("cover = %+v", v.Album.Cover)
	}
	if rec := m.send("PATCH", "/api/albums/"+id, `{"cover":{"space_id":"`+m.space.ID+`","id":"`+notes.ID+`"}}`); rec.Code != 400 {
		t.Errorf("cover outside the album: %d, want 400", rec.Code)
	}
	if rec := m.send("PATCH", "/api/albums/"+id, `{"clear_cover":true}`); rec.Code != 200 || m.album(id).CoverID != nil {
		t.Errorf("clear cover: %d", rec.Code)
	}

	// The list reports counts and covers; renaming changes the name only.
	if rec := m.send("PATCH", "/api/albums/"+id, `{"name":"Summer 2022"}`); rec.Code != 200 {
		t.Fatalf("rename: %d", rec.Code)
	}
	if rec := m.send("PATCH", "/api/albums/"+id, `{"name":""}`); rec.Code != 400 {
		t.Errorf("empty rename: %d", rec.Code)
	}
	var list struct {
		Items []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Count int    `json:"count"`
			Cover *struct {
				ID string `json:"id"`
			} `json:"cover"`
		} `json:"items"`
	}
	_ = json.Unmarshal(m.get("/api/albums").Body.Bytes(), &list)
	if len(list.Items) != 1 || list.Items[0].Name != "Summer 2022" || list.Items[0].Count != 4 || list.Items[0].Cover == nil || list.Items[0].Cover.ID != c.ID {
		t.Errorf("list = %+v", list.Items)
	}

	// Remove takes the item out of the album, not off the disk.
	if rec := m.send("DELETE", "/api/albums/"+id+"/items", itemsBody(m, a, d)); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	if got := names(m.album(id).Items); got != "c.jpg,b.jpg" {
		t.Errorf("after remove: %s", got)
	}
	if _, err := os.Stat(filepath.Join(m.root, "a.jpg")); err != nil {
		t.Errorf("removing an item deleted the file: %v", err)
	}

	// Vanished items are hidden, not an error, and come back with the file (the row is kept).
	if err := os.Remove(filepath.Join(m.root, "c.jpg")); err != nil {
		t.Fatal(err)
	}
	m.scan()
	v = m.album(id)
	if names(v.Items) != "b.jpg" || v.Album.Count != 2 {
		t.Errorf("after the file vanished: items %s, stored count %d", names(v.Items), v.Album.Count)
	}
	_ = json.Unmarshal(m.get("/api/albums").Body.Bytes(), &list)
	if list.Items[0].Cover == nil || list.Items[0].Cover.ID != b.ID {
		t.Errorf("the cover of the list must skip a vanished item: %+v", list.Items[0].Cover)
	}

	// A file can be in several albums.
	rec = m.send("POST", "/api/albums", `{"name":"Other","items":[{"space_id":"`+m.space.ID+`","id":"`+b.ID+`"}]}`)
	if rec.Code != 201 {
		t.Fatal(rec.Body.String())
	}
	var other struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &other)

	// Delete never touches files.
	if rec := m.send("DELETE", "/api/albums/"+id, ""); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := m.get("/api/albums/" + id); rec.Code != 404 {
		t.Errorf("deleted album: %d", rec.Code)
	}
	if rec := m.send("DELETE", "/api/albums/"+id, ""); rec.Code != 404 {
		t.Errorf("delete twice: %d", rec.Code)
	}
	for _, f := range []string{"a.jpg", "Trips/b.jpg", "d.jpg"} {
		if _, err := os.Stat(filepath.Join(m.root, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if v := m.album(other.ID); names(v.Items) != "b.jpg" {
		t.Errorf("the other album lost its item: %s", names(v.Items))
	}
}
