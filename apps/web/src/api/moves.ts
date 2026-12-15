// Moves of files and folders to another space: a background job on the server (see `startMoveJob` in the API).

import { request } from './client'
import type { Schemas } from './schema'

export type MoveJob = Schemas['MoveJob']

export type MoveState = MoveJob['state']

export interface StartMoveBody {
  /** Source space. */
  space_id: string
  /** Paths of the files and folders to move. */
  paths: string[]
  dest_space_id: string
  /** Destination folder (`/` is the root of the space). */
  dest_path: string
}

export function startMoveJob(body: StartMoveBody): Promise<MoveJob> {
  return request<MoveJob>('/api/move-jobs', { method: 'POST', json: body })
}

export function getMoveJob(id: string, signal?: AbortSignal): Promise<MoveJob> {
  return request<MoveJob>(`/api/move-jobs/${encodeURIComponent(id)}`, signal ? { signal } : {})
}

export function cancelMoveJob(id: string): Promise<MoveJob> {
  return request<MoveJob>(`/api/move-jobs/${encodeURIComponent(id)}/cancel`, { method: 'POST' })
}
