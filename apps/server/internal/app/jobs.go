package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"e-drive/internal/dedup"
	edhttp "e-drive/internal/http"
	"e-drive/internal/jobs"
	"e-drive/internal/space"
)

// registerJobs gives the job runner the handlers of the long actions: the sequence of items of each one runs in the
// background, one job at a time, instead of inside an HTTP request.
func (c *Core) registerJobs() {
	c.Jobs.Register(jobs.KindDuplicatesApply, c.runApplySuggestions)
	c.Jobs.Register(jobs.KindTrashRestore, c.runTrashItems(func(ctx context.Context, spaceID, trashID string) error {
		_, err := c.Spaces.Restore(ctx, spaceID, trashID)
		return err
	}))
	c.Jobs.Register(jobs.KindTrashPurge, c.runTrashItems(c.Spaces.PurgeTrashItem))
	c.Jobs.Register(jobs.KindTrashEmpty, c.runEmptyTrash)
	c.Jobs.Register(jobs.KindInboxSort, c.runSortInbox)
}

func oneLine(err error) string {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	return msg
}

func (c *Core) runApplySuggestions(ctx context.Context, run *jobs.Run) error {
	var p jobs.ApplyParams
	if err := json.Unmarshal(run.Params(), &p); err != nil {
		return fmt.Errorf("decode params: %w", err)
	}
	res := &jobs.Result{}
	run.SetResult(func() any { return res.Snapshot() })
	// A trash move across volumes reports the bytes it has copied.
	ctx = space.WithProgress(ctx, run.Copied)
	_, err := c.Dedup.ApplySuggestions(ctx, dedup.BatchRequest{
		Type: p.Type, Space: p.Space, Unlimited: true,
		OnTotal: func(groups int, bytes int64) { run.SetTotal(int64(groups), bytes) },
		OnGroup: func(trashed []dedup.Trashed, bytes int64, failed int) {
			res.Groups++
			res.Failed += failed
			for _, t := range trashed {
				res.Done++
				res.Bytes += t.Size
				res.AddUndo(jobs.TrashRef{SpaceID: t.SpaceID, TrashID: t.TrashID})
			}
			run.Advance(1, bytes)
		},
	})
	return err
}

// runTrashItems builds the handler of a job that applies one operation to each trash item it is given.
func (c *Core) runTrashItems(op func(ctx context.Context, spaceID, trashID string) error) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var p jobs.TrashParams
		if err := json.Unmarshal(run.Params(), &p); err != nil {
			return fmt.Errorf("decode params: %w", err)
		}
		res := &jobs.Result{}
		run.SetResult(func() any { return res.Snapshot() })
		run.SetTotal(int64(len(p.Items)), 0)
		for _, it := range p.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := op(ctx, it.SpaceID, it.TrashID); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				res.AddFailure(jobs.Failure{SpaceID: it.SpaceID, TrashID: it.TrashID, Error: oneLine(err), Code: edhttp.ErrorCode(err)})
			} else {
				res.Done++
			}
			run.Advance(1, 0)
		}
		return nil
	}
}

func (c *Core) runSortInbox(ctx context.Context, run *jobs.Run) error {
	var p jobs.SortParams
	if err := json.Unmarshal(run.Params(), &p); err != nil {
		return fmt.Errorf("decode params: %w", err)
	}
	res := &jobs.Result{}
	run.SetResult(func() any { return res.Snapshot() })
	run.SetTotal(int64(len(p.Items)), 0)
	return c.Spaces.SortInbox(ctx, p.Items, space.SortProgress{
		Done: func(n int) {
			res.Done += n
			run.Advance(int64(n), 0)
		},
		Failed: func(spaceID string, err error) {
			res.AddFailure(jobs.Failure{SpaceID: spaceID, Error: oneLine(err), Code: edhttp.ErrorCode(err)})
			run.Advance(1, 0)
		},
	})
}

func (c *Core) runEmptyTrash(ctx context.Context, run *jobs.Run) error {
	var p jobs.EmptyParams
	if err := json.Unmarshal(run.Params(), &p); err != nil {
		return fmt.Errorf("decode params: %w", err)
	}
	res := &jobs.Result{}
	run.SetResult(func() any { return res.Snapshot() })
	out, err := c.Spaces.EmptyAllTrashProgress(ctx, p.SpaceID, space.BulkProgress{
		Total: func(items int, bytes int64) { run.AddTotal(int64(items), bytes) },
		Item: func(size int64) {
			res.Done++
			res.Bytes += size
			run.Advance(1, size)
		},
	})
	for _, f := range out.Failed {
		res.AddFailure(jobs.Failure{SpaceID: f.SpaceID, TrashID: f.TrashID, Error: oneLine(f.Err), Code: edhttp.ErrorCode(f.Err)})
	}
	for _, s := range out.Skipped {
		res.Skipped = append(res.Skipped, jobs.SkippedSpace{SpaceID: s.SpaceID, Name: s.SpaceName, Status: s.Reason})
	}
	return err
}
