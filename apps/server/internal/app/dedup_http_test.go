package app

import (
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"e-drive/internal/domain"
)

func TestDuplicatesEndpoints(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{
		"x.dat": blob(1, 5000), "y.dat": blob(1, 5000), "p.dat": blob(2, 6000), "q-copy.dat": blob(2, 6000), "z.dat": blob(3, 4000),
	})
	d.refresh()
	h, err := d.core.Handler("test", nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) { _, _ = io.WriteString(w, "spa") }))
	if err != nil {
		t.Fatal(err)
	}
	h = withTestSession(t, d.core, h)
	call := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	type member struct {
		SpaceID    string  `json:"space_id"`
		ID         string  `json:"id"`
		Path       string  `json:"path"`
		Size       int64   `json:"size"`
		Suggested  bool    `json:"suggested"`
		Reason     *string `json:"reason"`
		ReasonCode *string `json:"reason_code"`
	}
	type group struct {
		ID               string   `json:"id"`
		Kind             string   `json:"kind"`
		ReclaimableBytes int64    `json:"reclaimable_bytes"`
		SuggestedID      string   `json:"suggested_id"`
		Members          []member `json:"members"`
	}
	type page struct {
		Items      []group `json:"items"`
		NextCursor *string `json:"next_cursor"`
		Total      int     `json:"total"`
	}
	list := func(q string) page {
		t.Helper()
		rec := call("GET", "/api/duplicates"+q, "")
		if rec.Code != 200 {
			t.Fatalf("GET /api/duplicates%s: %d %s", q, rec.Code, rec.Body.String())
		}
		var p page
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	var sum struct {
		Groups           int   `json:"groups"`
		ExactGroups      int   `json:"exact_groups"`
		ReclaimableBytes int64 `json:"reclaimable_bytes"`
	}
	rec := call("GET", "/api/duplicates/summary", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &sum); err != nil || rec.Code != 200 || sum.Groups != 2 || sum.ReclaimableBytes != 11000 {
		t.Fatalf("summary: %d %s", rec.Code, rec.Body.String())
	}

	// Paging: biggest gain first, a cursor continues.
	one := list("?kind=exact&limit=1")
	if one.Total != 2 || len(one.Items) != 1 || one.NextCursor == nil || one.Items[0].ReclaimableBytes != 6000 {
		t.Fatalf("first page = %+v", one)
	}
	rest := list("?kind=exact&limit=1&cursor=" + url.QueryEscape(*one.NextCursor))
	if len(rest.Items) != 1 || rest.Items[0].ReclaimableBytes != 5000 || rest.NextCursor != nil {
		t.Fatalf("second page = %+v", rest)
	}
	g := one.Items[0]
	if g.SuggestedID == "" || len(g.Members) != 2 {
		t.Fatalf("group = %+v", g)
	}
	for _, m := range g.Members {
		if m.Suggested != (m.ID == g.SuggestedID) || m.Suggested && (m.Reason == nil || m.Path != "/p.dat") {
			t.Errorf("member %+v: the shortest path should be suggested", m)
		}
		if m.Suggested && (m.ReasonCode == nil || *m.ReasonCode != "shortPath") {
			t.Errorf("member %+v: the reason should carry the code shortPath", m)
		}
		if !m.Suggested && m.ReasonCode != nil {
			t.Errorf("member %+v: only the suggested member has a reason code", m)
		}
	}
	if list("?type=photos").Total != 0 || list("?type=all").Total != 2 {
		t.Error("the type filter does not apply")
	}
	for _, bad := range []string{"?kind=nope", "?type=nope", "?limit=0", "?cursor=zzz"} {
		if rec := call("GET", "/api/duplicates"+bad, ""); rec.Code != 400 {
			t.Errorf("%s: status %d, want 400", bad, rec.Code)
		}
	}

	// Hide one copy of the other group: it leaves the groups at once, and the hidden list shows it.
	other := rest.Items[0]
	body := `{"items":[{"space_id":"` + sp.ID + `","node_id":"` + other.Members[0].ID + `"}]}`
	if rec := call("POST", "/api/nodes/mask", body); rec.Code != 200 {
		t.Fatalf("mask: %d %s", rec.Code, rec.Body.String())
	}
	if list("").Total != 1 {
		t.Error("the hidden file is still in a group")
	}
	rec = call("GET", "/api/hidden", "")
	var hidden struct {
		Items []struct{ ID, Path string } `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &hidden); err != nil || len(hidden.Items) != 1 || hidden.Items[0].ID != other.Members[0].ID {
		t.Fatalf("hidden: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("POST", "/api/nodes/unmask", body); rec.Code != 200 {
		t.Fatalf("unmask: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("POST", "/api/nodes/mask", `{"items":[]}`); rec.Code != 400 {
		t.Errorf("empty mask: %d", rec.Code)
	}
	if rec := call("POST", "/api/nodes/archive", `{"items":[{"space_id":"`+sp.ID+`","node_id":"nope"}]}`); rec.Code != 404 {
		t.Errorf("archive of an unknown node: %d", rec.Code)
	}

	// Keep one: the other goes to the trash, the response says where for the undo.
	keep := `{"keep":[{"space_id":"` + sp.ID + `","node_id":"` + g.SuggestedID + `"}]}`
	rec = call("POST", "/api/duplicates/"+g.ID+"/keep", keep)
	var kr struct {
		Trashed []struct {
			SpaceID string `json:"space_id"`
			TrashID string `json:"trash_id"`
			Path    string `json:"path"`
		} `json:"trashed"`
		FreedBytes int64 `json:"freed_bytes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &kr); err != nil || rec.Code != 200 || len(kr.Trashed) != 1 || kr.FreedBytes != 6000 || kr.Trashed[0].Path != "/q-copy.dat" {
		t.Fatalf("keep: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call("POST", "/api/spaces/"+kr.Trashed[0].SpaceID+"/trash/"+kr.Trashed[0].TrashID+"/restore", ""); rec.Code != 200 {
		t.Fatalf("undo: %d %s", rec.Code, rec.Body.String())
	}
	mustScan(t, d.core, sp.ID, domain.ScanRequest{Recursive: true})
	d.refresh() // the restored copy is a group again
	if rec := call("POST", "/api/duplicates/"+g.ID+"/keep", `{"keep":[]}`); rec.Code != 400 {
		t.Errorf("keep nothing: %d", rec.Code)
	}
	if rec := call("POST", "/api/duplicates/e-none/trash", ""); rec.Code != 404 {
		t.Errorf("trash unknown group: %d", rec.Code)
	}
	if rec := call("POST", "/api/duplicates/e-none/dismiss", ""); rec.Code != 404 {
		t.Errorf("dismiss unknown: %d", rec.Code)
	}
	if rec := call("POST", "/api/duplicates/"+other.ID+"/dismiss", ""); rec.Code != 204 {
		t.Errorf("dismiss: %d %s", rec.Code, rec.Body.String())
	}
	if list("").Total != 1 {
		t.Error("the dismissed group is still listed")
	}

	// Batch preview.
	rec = call("POST", "/api/duplicates/apply-suggestions", `{"dry_run":true}`)
	var br struct {
		Groups int   `json:"groups"`
		Files  int   `json:"files"`
		Bytes  int64 `json:"bytes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &br); err != nil || rec.Code != 200 || br.Groups != 1 || br.Files != 1 || br.Bytes != 6000 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}

	// Trash every copy of the remaining group (explicit route, nothing kept).
	if rec := call("POST", "/api/duplicates/"+g.ID+"/trash", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "freed_bytes") {
		t.Fatalf("trash all: %d %s", rec.Code, rec.Body.String())
	}
	if list("").Total != 0 {
		t.Error("the group is still listed after trashing every copy")
	}
}
