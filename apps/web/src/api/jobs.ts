// Background jobs on the server: bulk duplicate decisions, bulk trash operations. The starting routes answer 202
// with the job; this module starts the trash ones, and follows and cancels any job.

import { request } from './client'
import type { Schemas } from './schema'
import { chunk, TRASH_BATCH, type TrashRef } from '../lib/trash'

export type Job = Schemas['Job']
export type JobStatus = Job['status']
export type JobResult = Schemas['JobResult']

/** The recent and active jobs, newest first (the results carry `has_undo`, not the undo list). */
export async function listJobs(signal?: AbortSignal): Promise<Job[]> {
  const res = await request<{ items: Job[] }>('/api/jobs', signal ? { signal } : {})
  return res.items
}

/** One job, with `result.undo` (the trash items that put back what it trashed). */
export function getJob(id: string, signal?: AbortSignal): Promise<Job> {
  return request<Job>(`/api/jobs/${encodeURIComponent(id)}`, signal ? { signal } : {})
}

export function cancelJob(id: string): Promise<Job> {
  return request<Job>(`/api/jobs/${encodeURIComponent(id)}/cancel`, { method: 'POST' })
}

/** Starts the jobs that restore or delete trashed items, from any space: one job per 5000 items. */
export async function startTrashJobs(op: 'restore' | 'purge', refs: readonly TrashRef[]): Promise<Job[]> {
  const jobs: Job[] = []
  for (const part of chunk(refs, TRASH_BATCH)) {
    jobs.push(await request<Job>(`/api/trash/${op}`, { method: 'POST', json: { items: part } }))
  }
  return jobs
}

/** Starts the job that empties the trash of every space, or of `spaceId` only. */
export function startEmptyTrash(spaceId?: string): Promise<Job> {
  return request<Job>('/api/trash/empty', { method: 'POST', json: spaceId ? { space_id: spaceId } : {} })
}
