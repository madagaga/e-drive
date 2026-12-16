package app

import (
	"context"
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/space"
)

// unifiedEnv returns a core with two scanned spaces and a clock the test drives.
func unifiedEnv(t *testing.T) (core *Core, s1, s2 domain.Space, root1, root2 string, setNow func(sec int)) {
	t.Helper()
	var clock atomic.Int64
	setNow = func(sec int) { clock.Store(int64(sec)) }
	setNow(1)
	e, core, s1, root1 := scanned(t, WithClock(func() time.Time { return time.Unix(clock.Load(), 0).UTC() }))
	root2 = filepath.Join(e.data, "second")
	for _, n := range []string{"g0.txt", "g1.txt", "g2.txt"} {
		writeFile(t, root2, n, "g "+n)
	}
	var err error
	if s2, err = core.Spaces.Create(context.Background(), "second", root2); err != nil {
		t.Fatal(err)
	}
	mustScan(t, core, s2.ID, domain.ScanRequest{Recursive: true})
	return core, s1, s2, root1, root2, setNow
}

func trashAt(t *testing.T, core *Core, setNow func(int), sec int, spaceID, p string) domain.TrashItem {
	t.Helper()
	setNow(sec)
	it, err := core.Spaces.Trash(context.Background(), spaceID, p)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestUnifiedTrashMergesSpacesInDateOrderWithPagination(t *testing.T) {
	ctx := context.Background()
	core, s1, s2, _, _, setNow := unifiedEnv(t)
	f0 := trashAt(t, core, setNow, 10, s1.ID, "/f0.txt")
	g0 := trashAt(t, core, setNow, 20, s2.ID, "/g0.txt")
	f1 := trashAt(t, core, setNow, 30, s1.ID, "/f1.txt")
	g1 := trashAt(t, core, setNow, 40, s2.ID, "/g1.txt")
	// Same instant in both spaces: the order falls back on the id and no item may be lost or repeated.
	f2 := trashAt(t, core, setNow, 50, s1.ID, "/f2.txt")
	g2 := trashAt(t, core, setNow, 50, s2.ID, "/g2.txt")

	page, err := core.Spaces.ListAllTrash(ctx, "", "", 0, "")
	if err != nil || len(page.Items) != 6 || page.Next != "" || len(page.Skipped) != 0 {
		t.Fatalf("full page: %+v, %v", page, err)
	}
	tied := []string{f2.ID, g2.ID}
	if tied[0] > tied[1] {
		tied[0], tied[1] = tied[1], tied[0]
	}
	want := append(append([]string{}, tied...), g1.ID, f1.ID, g0.ID, f0.ID)
	for i, e := range page.Items {
		if e.Item.ID != want[i] {
			t.Fatalf("item %d = %s (%s), want %s", i, e.Item.ID, e.Item.Name, want[i])
		}
		if (e.SpaceID == s1.ID) != strings.HasPrefix(e.Item.Name, "f") || e.SpaceName == "" {
			t.Fatalf("space of %+v", e)
		}
	}

	// Page by page, every page size walks the same list exactly once.
	for _, size := range []int{1, 2, 4, 5} {
		var got []string
		cursor := ""
		for pages := 0; ; pages++ {
			if pages > 20 {
				t.Fatalf("limit %d: does not terminate", size)
			}
			p, err := core.Spaces.ListAllTrash(ctx, "", cursor, size, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Items) > size {
				t.Fatalf("limit %d: page of %d", size, len(p.Items))
			}
			for _, e := range p.Items {
				got = append(got, e.Item.ID)
			}
			if cursor = p.Next; cursor == "" {
				break
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("limit %d: got %v want %v", size, got, want)
		}
	}

	// A space filter, and an invalid cursor.
	p, err := core.Spaces.ListAllTrash(ctx, s2.ID, "", 0, "")
	if err != nil || len(p.Items) != 3 || p.Items[0].SpaceID != s2.ID {
		t.Fatalf("filter: %+v, %v", p, err)
	}
	if _, err := core.Spaces.ListAllTrash(ctx, "", "garbage!", 0, ""); err == nil {
		t.Fatal("invalid cursor must fail")
	}
	if _, err := core.Spaces.ListAllTrash(ctx, "nope", "", 0, ""); err == nil {
		t.Fatal("unknown space must fail")
	}

	// An offline space is reported, not an error.
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	p, err = core.Spaces.ListAllTrash(ctx, "", "", 0, "")
	if err != nil || len(p.Items) != 3 || len(p.Skipped) != 1 || p.Skipped[0].SpaceID != s2.ID || p.Skipped[0].Reason != domain.SpaceOffline {
		t.Fatalf("offline: %+v, %v", p, err)
	}
}

func TestUnifiedTrashBulkRestoreAndPurgeReportPartialFailures(t *testing.T) {
	ctx := context.Background()
	core, s1, s2, root1, root2, setNow := unifiedEnv(t)
	f0 := trashAt(t, core, setNow, 10, s1.ID, "/f0.txt")
	f1 := trashAt(t, core, setNow, 11, s1.ID, "/f1.txt")
	g0 := trashAt(t, core, setNow, 12, s2.ID, "/g0.txt")
	g1 := trashAt(t, core, setNow, 13, s2.ID, "/g1.txt")

	failed, err := core.Spaces.RestoreTrashItems(ctx, []space.TrashRef{
		{SpaceID: s1.ID, TrashID: f0.ID}, {SpaceID: s2.ID, TrashID: "missing"}, {SpaceID: s2.ID, TrashID: g0.ID}, {SpaceID: "nope", TrashID: f1.ID},
	})
	if err != nil || len(failed) != 2 || failed[0].TrashID != "missing" || failed[1].SpaceID != "nope" {
		t.Fatalf("restore: %+v, %v", failed, err)
	}
	if !exists(root1, "f0.txt") || !exists(root2, "g0.txt") {
		t.Fatal("valid items not restored")
	}

	failed, err = core.Spaces.PurgeTrashItems(ctx, []space.TrashRef{
		{SpaceID: s1.ID, TrashID: f1.ID}, {SpaceID: s1.ID, TrashID: f0.ID}, // f0 is already restored
		{SpaceID: s2.ID, TrashID: g1.ID},
	})
	if err != nil || len(failed) != 1 || failed[0].TrashID != f0.ID {
		t.Fatalf("purge: %+v, %v", failed, err)
	}
	if p, _ := core.Spaces.ListAllTrash(ctx, "", "", 0, ""); len(p.Items) != 0 {
		t.Fatalf("trash not empty: %+v", p.Items)
	}

	if _, err := core.Spaces.RestoreTrashItems(ctx, nil); err == nil {
		t.Fatal("an empty batch must be refused")
	}
	big := make([]space.TrashRef, space.MaxTrashBatch+1)
	if _, err := core.Spaces.PurgeTrashItems(ctx, big); err == nil {
		t.Fatal("an oversized batch must be refused")
	}
}

func TestUnifiedTrashEmptyAllAndOneSpace(t *testing.T) {
	ctx := context.Background()
	core, s1, s2, _, _, setNow := unifiedEnv(t)
	trashAt(t, core, setNow, 10, s1.ID, "/f0.txt")
	trashAt(t, core, setNow, 11, s1.ID, "/f1.txt")
	trashAt(t, core, setNow, 12, s2.ID, "/g0.txt")
	trashAt(t, core, setNow, 13, s2.ID, "/g1.txt")

	res, err := core.Spaces.EmptyAllTrash(ctx, s1.ID)
	if err != nil || res.Purged != 2 || len(res.Failed) != 0 {
		t.Fatalf("one space: %+v, %v", res, err)
	}
	if p, _ := core.Spaces.ListAllTrash(ctx, "", "", 0, ""); len(p.Items) != 2 || p.Items[0].SpaceID != s2.ID {
		t.Fatalf("after emptying one space: %+v", p.Items)
	}

	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceOffline); err != nil {
		t.Fatal(err)
	}
	res, err = core.Spaces.EmptyAllTrash(ctx, "")
	if err != nil || res.Purged != 0 || len(res.Skipped) != 1 {
		t.Fatalf("offline: %+v, %v", res, err)
	}
	if err := core.Store.SetSpaceStatus(ctx, s2.ID, domain.SpaceActive); err != nil {
		t.Fatal(err)
	}
	res, err = core.Spaces.EmptyAllTrash(ctx, "")
	if err != nil || res.Purged != 2 || len(res.Skipped) != 0 {
		t.Fatalf("all: %+v, %v", res, err)
	}
	if p, _ := core.Spaces.ListAllTrash(ctx, "", "", 0, ""); len(p.Items) != 0 {
		t.Fatalf("still items: %+v", p.Items)
	}
}

func TestUnifiedTrashRoutesOverHTTP(t *testing.T) {
	core, s1, s2, root1, _, setNow := unifiedEnv(t)
	f0 := trashAt(t, core, setNow, 10, s1.ID, "/f0.txt")
	g0 := trashAt(t, core, setNow, 20, s2.ID, "/g0.txt")
	h, err := core.Handler("test", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(withTestSession(t, core, h))
	defer srv.Close()
	do := func(method, url, body string) (int, map[string]any) {
		t.Helper()
		req, _ := nethttp.NewRequest(method, srv.URL+url, strings.NewReader(body))
		resp, err := nethttp.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return resp.StatusCode, out
	}

	c, out := do("GET", "/api/trash?limit=1", "")
	items, _ := out["items"].([]any)
	if c != 200 || len(items) != 1 || out["next_cursor"] == "" {
		t.Fatalf("list: %d %v", c, out)
	}
	if c, out := do("GET", "/api/trash?q=f0", ""); c != 200 || len(out["items"].([]any)) != 1 || out["items"].([]any)[0].(map[string]any)["id"] != f0.ID {
		t.Fatalf("filtered list: %d %v", c, out)
	}
	first := items[0].(map[string]any)
	if first["id"] != g0.ID || first["space_id"] != s2.ID || first["space_name"] != "second" {
		t.Fatalf("first item: %v", first)
	}
	if c, _ = do("GET", "/api/trash?limit=0", ""); c != 400 {
		t.Fatalf("limit=0: %d", c)
	}

	// The bulk operations are jobs: 202 with the job, then the outcome once it is done.
	wait := func(job map[string]any) map[string]any {
		t.Helper()
		var j map[string]any
		for range 500 {
			_, j = do("GET", "/api/jobs/"+job["id"].(string), "")
			if st := j["status"]; st != "queued" && st != "running" {
				return j
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("job did not finish: %v", j)
		return nil
	}
	c, out = do("POST", "/api/trash/restore", `{"items":[{"space_id":"`+s1.ID+`","trash_id":"`+f0.ID+`"},{"space_id":"`+s1.ID+`","trash_id":"zzz"}]}`)
	if c != 202 || out["kind"] != "trash.restore" {
		t.Fatalf("restore: %d %v", c, out)
	}
	j := wait(out)
	res := j["result"].(map[string]any)
	if j["status"] != "done" || res["done"] != float64(1) || res["failed"] != float64(1) || !exists(root1, "f0.txt") {
		t.Fatalf("restore job: %v", j)
	}
	if fs := res["failures"].([]any); len(fs) != 1 || fs[0].(map[string]any)["code"] != "not_found" {
		t.Fatalf("failures: %v", res["failures"])
	}
	if prog := j["progress"].(map[string]any); prog["done"] != float64(2) || prog["total"] != float64(2) {
		t.Fatalf("progress: %v", prog)
	}
	if c, _ = do("POST", "/api/trash/purge", `{"items":[]}`); c != 400 {
		t.Fatalf("empty purge: %d", c)
	}
	c, out = do("POST", "/api/trash/empty", `{"space_id":"`+s2.ID+`"}`)
	if c != 202 {
		t.Fatalf("empty: %d %v", c, out)
	}
	if j = wait(out); j["status"] != "done" || j["result"].(map[string]any)["done"] != float64(1) {
		t.Fatalf("empty job: %v", j)
	}
	c, out = do("POST", "/api/trash/empty", ``)
	if c != 202 {
		t.Fatalf("empty all, no body: %d %v", c, out)
	}
	if j = wait(out); j["status"] != "done" || j["result"].(map[string]any)["done"] != float64(0) {
		t.Fatalf("empty all job: %v", j)
	}
	if c, out = do("GET", "/api/jobs", ""); c != 200 || len(out["items"].([]any)) != 3 {
		t.Fatalf("list jobs: %d %v", c, out)
	}
	if c, _ = do("GET", "/api/jobs/missing", ""); c != 404 {
		t.Fatalf("missing job: %d", c)
	}
	if c, _ = do("POST", "/api/jobs/"+j["id"].(string)+"/cancel", ""); c != 409 {
		t.Fatalf("cancel of a finished job: %d", c)
	}
}

func TestUnifiedTrashTextFilter(t *testing.T) {
	ctx := context.Background()
	core, s1, s2, _, _, setNow := unifiedEnv(t)
	f0 := trashAt(t, core, setNow, 10, s1.ID, "/f0.txt")
	trashAt(t, core, setNow, 20, s2.ID, "/g0.txt")
	f1 := trashAt(t, core, setNow, 30, s1.ID, "/f1.txt")
	g1 := trashAt(t, core, setNow, 40, s2.ID, "/g1.txt")

	ids := func(p space.TrashPage) []string {
		var out []string
		for _, e := range p.Items {
			out = append(out, e.Item.ID)
		}
		return out
	}
	p, err := core.Spaces.ListAllTrash(ctx, "", "", 0, "F")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(p), []string{f1.ID, f0.ID}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("q=F = %v; want %v", got, want)
	}
	// Words combine with AND and match inside the name; the space filter still applies.
	if p, _ = core.Spaces.ListAllTrash(ctx, "", "", 0, "g1 txt"); strings.Join(ids(p), ",") != g1.ID {
		t.Errorf("q=g1 txt = %v", ids(p))
	}
	if p, _ = core.Spaces.ListAllTrash(ctx, s1.ID, "", 0, "g"); len(p.Items) != 0 {
		t.Errorf("q=g in space 1 = %v", ids(p))
	}
	if p, _ = core.Spaces.ListAllTrash(ctx, "", "", 0, "zzz"); len(p.Items) != 0 || p.Next != "" {
		t.Errorf("q=zzz = %v", ids(p))
	}
	// A filtered page keeps paging: one item per page, in order, nothing lost.
	var got []string
	cursor := ""
	for range 5 {
		p, err := core.Spaces.ListAllTrash(ctx, "", cursor, 1, "txt")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ids(p)...)
		if cursor = p.Next; cursor == "" {
			break
		}
	}
	if len(got) != 4 {
		t.Errorf("paged q=txt = %v; want 4 items", got)
	}
}