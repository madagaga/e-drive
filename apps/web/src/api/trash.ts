import { describeError, request } from './client'
import { startTrashJobs } from './jobs'
import type { Schemas } from './schema'
import { purgeTrashItem, restoreTrashItem } from './spaces'
import { awaitJob } from '../composables/useJobs'
import { SYNC_MAX, type TrashRef } from '../lib/trash'

/** A trashed item with the space it belongs to. */
export type TrashEntry = Schemas['TrashEntry']
export type TrashPage = Schemas['TrashPage']
export type TrashFailure = Schemas['TrashFailure']
export type SkippedSpace = Schemas['SkippedSpace']

/** The outcome of a restore or a purge of several items. */
export interface TrashBatchResult {
  done: number
  failed: TrashFailure[]
}

export interface TrashQuery {
  /** Only the trash of this space. */
  space?: string
  /** Only the items whose name contains every word of this text. */
  q?: string
  cursor?: string
  limit?: number
}

/** One page of the trash of every space (or of one), most recently trashed first. */
export function listAllTrash(q: TrashQuery = {}, signal?: AbortSignal): Promise<TrashPage> {
  const params = new URLSearchParams()
  if (q.space) params.set('space', q.space)
  if (q.q) params.set('q', q.q)
  if (q.cursor) params.set('cursor', q.cursor)
  if (q.limit) params.set('limit', String(q.limit))
  const qs = params.toString()
  return request<TrashPage>(`/api/trash${qs ? `?${qs}` : ''}`, signal ? { signal } : {})
}

// A few items go through the one-item routes and answer at once. More are a background job on the server, which is
// awaited here (the Activity panel shows it meanwhile): the callers that need the outcome of a small undo keep
// working, and the views that handle big selections start the job themselves (see startTrashJobs) and move on.
async function apply(op: 'restore' | 'purge', refs: readonly TrashRef[]): Promise<TrashBatchResult> {
  const out: TrashBatchResult = { done: 0, failed: [] }
  if (refs.length <= SYNC_MAX) {
    for (const r of refs) {
      try {
        await (op === 'restore' ? restoreTrashItem(r.space_id, r.trash_id) : purgeTrashItem(r.space_id, r.trash_id))
        out.done++
      } catch (e) {
        out.failed.push({ space_id: r.space_id, trash_id: r.trash_id, error: describeError(e) })
      }
    }
    return out
  }
  try {
    for (const started of await startTrashJobs(op, refs)) {
      const job = await awaitJob(started)
      out.done += job.result.done
      out.failed.push(...job.result.failures)
      // A job that did not go through its list (canceled, failed, interrupted) leaves the rest undone.
      if (job.status !== 'done') out.failed.push({ space_id: refs[0]?.space_id ?? '', error: job.error || job.status })
    }
  } catch (e) {
    out.failed.push({ space_id: refs[0]?.space_id ?? '', error: describeError(e) })
  }
  return out
}

/** Restores trashed items, from any space. */
export function restoreTrashItems(refs: readonly TrashRef[]): Promise<TrashBatchResult> {
  return apply('restore', refs)
}

/** Deletes trashed items for good, from any space. */
export function purgeTrashItems(refs: readonly TrashRef[]): Promise<TrashBatchResult> {
  return apply('purge', refs)
}
