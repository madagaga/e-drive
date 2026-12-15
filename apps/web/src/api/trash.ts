import { describeError, request } from './client'
import type { Schemas } from './schema'
import { chunk, TRASH_BATCH, type TrashRef } from '../lib/trash'

/** A trashed item with the space it belongs to. */
export type TrashEntry = Schemas['TrashEntry']
export type TrashPage = Schemas['TrashPage']
export type TrashFailure = Schemas['TrashFailure']
export type TrashBatchResult = Schemas['TrashBatchResult']
export type SkippedSpace = Schemas['SkippedSpace']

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

// The server takes at most TRASH_BATCH items per request: a bigger selection goes in chunks. A request that fails
// as a whole (network, server) turns into one failure per item of its chunk, so the caller always gets an outcome.
async function inChunks(url: string, refs: readonly TrashRef[]): Promise<TrashBatchResult> {
  const out: TrashBatchResult = { done: 0, failed: [] }
  for (const part of chunk(refs, TRASH_BATCH)) {
    try {
      const res = await request<TrashBatchResult>(url, { method: 'POST', json: { items: part } })
      out.done += res.done
      out.failed.push(...res.failed)
    } catch (e) {
      const error = describeError(e)
      for (const r of part) out.failed.push({ space_id: r.space_id, trash_id: r.trash_id, error })
    }
  }
  return out
}

/** Restores trashed items, from any space; one request per 1000 items. */
export function restoreTrashItems(refs: readonly TrashRef[]): Promise<TrashBatchResult> {
  return inChunks('/api/trash/restore', refs)
}

/** Deletes trashed items for good, from any space; one request per 1000 items. */
export function purgeTrashItems(refs: readonly TrashRef[]): Promise<TrashBatchResult> {
  return inChunks('/api/trash/purge', refs)
}

export interface EmptyAllResult {
  purged: number
  failed: TrashFailure[]
  skipped_spaces: SkippedSpace[]
}

/** Empties the trash of every space, or of `spaceId` only. */
export function emptyAllTrash(spaceId?: string): Promise<EmptyAllResult> {
  return request<EmptyAllResult>('/api/trash/empty', { method: 'POST', json: spaceId ? { space_id: spaceId } : {} })
}