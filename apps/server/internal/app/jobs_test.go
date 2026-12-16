package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"e-drive/internal/domain"
	"e-drive/internal/jobs"
)

func waitJob(t *testing.T, core *Core, id string) domain.Job {
	t.Helper()
	for range 1000 {
		j, err := core.Jobs.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Finished() {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return domain.Job{}
}

func jobResult(t *testing.T, j domain.Job) jobs.Result {
	t.Helper()
	var r jobs.Result
	if err := json.Unmarshal(j.Result, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestApplySuggestionsJobTrashesEveryGroupAndCarriesTheUndo(t *testing.T) {
	d := newDedupEnv(t)
	files := map[string]string{}
	// More groups than the 100 of the old synchronous call, to show the job takes them all.
	const groups = 120
	for i := range groups {
		files["a"+string(rune('a'+i%26))+string(rune('a'+i/26))+".dat"] = blob(int64(i+1), 2000)
		files["copy-of-a-longer-name-"+string(rune('a'+i%26))+string(rune('a'+i/26))+".dat"] = blob(int64(i+1), 2000)
	}
	d.space("a", files)
	d.refresh()

	j, err := d.core.Jobs.Submit(d.ctx, jobs.KindDuplicatesApply, jobs.ApplyParams{})
	if err != nil {
		t.Fatal(err)
	}
	j = waitJob(t, d.core, j.ID)
	res := jobResult(t, j)
	if j.Status != domain.JobDone || res.Groups != groups || res.Done != groups || res.Failed != 0 || len(res.Undo) != groups {
		t.Fatalf("job = %s %+v", j.Status, res)
	}
	if j.Total != groups || j.Done != groups || j.BytesTotal != int64(groups)*2000 || j.BytesDone != j.BytesTotal {
		t.Fatalf("progress = %d/%d bytes %d/%d", j.Done, j.Total, j.BytesDone, j.BytesTotal)
	}
	if len(d.groups(domain.DupExact)) != 0 {
		t.Fatal("exact groups remain")
	}

	// The undo list restores every trashed copy through a restore job.
	p := jobs.TrashParams{}
	for _, u := range res.Undo {
		p.Items = append(p.Items, u)
	}
	rj, err := d.core.Jobs.Submit(d.ctx, jobs.KindTrashRestore, p)
	if err != nil {
		t.Fatal(err)
	}
	rj = waitJob(t, d.core, rj.ID)
	if r := jobResult(t, rj); rj.Status != domain.JobDone || r.Done != groups || r.Failed != 0 {
		t.Fatalf("restore job = %s %+v", rj.Status, r)
	}
	items, _ := d.core.Spaces.ListAllTrash(d.ctx, "", "", 0, "")
	if len(items.Items) != 0 {
		t.Fatalf("%d items left in the trash", len(items.Items))
	}
}

func TestPurgeAndEmptyJobsReportProgress(t *testing.T) {
	d := newDedupEnv(t)
	sp := d.space("a", map[string]string{"x.dat": blob(1, 3000), "y.dat": blob(2, 3000), "z.dat": blob(3, 3000)})
	var refs []jobs.TrashRef
	for _, n := range []string{"/x.dat", "/y.dat", "/z.dat"} {
		it, err := d.core.Spaces.Trash(d.ctx, sp.ID, n)
		if err != nil {
			t.Fatal(err)
		}
		refs = append(refs, jobs.TrashRef{SpaceID: sp.ID, TrashID: it.ID})
	}
	j, _ := d.core.Jobs.Submit(d.ctx, jobs.KindTrashPurge, jobs.TrashParams{Items: refs[:1]})
	if j = waitJob(t, d.core, j.ID); j.Status != domain.JobDone || jobResult(t, j).Done != 1 {
		t.Fatalf("purge job = %s %s", j.Status, j.Result)
	}
	j, _ = d.core.Jobs.Submit(d.ctx, jobs.KindTrashEmpty, jobs.EmptyParams{})
	j = waitJob(t, d.core, j.ID)
	if j.Status != domain.JobDone || jobResult(t, j).Done != 2 || j.Total != 2 || j.Done != 2 || j.BytesTotal != 6000 || j.BytesDone != 6000 {
		t.Fatalf("empty job = %s %d/%d %d/%d %s", j.Status, j.Done, j.Total, j.BytesDone, j.BytesTotal, j.Result)
	}
}
