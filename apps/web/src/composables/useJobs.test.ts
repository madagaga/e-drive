import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as api from '../api/jobs'
import type { Job } from '../api/jobs'
import { POLL_MS } from '../lib/jobs'
import { awaitJob, installJobs, onJobFinished, stopJobs, trackJob } from './useJobs'
import { useToasts } from './useToasts'

function job(id: string, status: Job['status'], done = 0): Job {
  return {
    id,
    kind: 'trash.purge',
    status,
    progress: { done, total: 4, bytes_done: 0, bytes_total: 0 },
    result: { done, groups: 0, bytes: 0, failed: 0, failures: [], skipped_spaces: [], has_undo: false, undo_truncated: false },
    created_at: '2026-01-01T00:00:00Z',
    started_at: null,
    finished_at: status === 'done' ? '2026-01-01T00:01:00Z' : null,
  }
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  stopJobs()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('useJobs', () => {
  it('polls only while a job is active, announces its end once, and stops', async () => {
    const list = vi
      .spyOn(api, 'listJobs')
      .mockResolvedValueOnce([job('a', 'running', 1)])
      .mockResolvedValueOnce([job('a', 'running', 3)])
      .mockResolvedValue([job('a', 'done', 4)])
    const ended: string[] = []
    const off = onJobFinished((j) => ended.push(j.id))
    installJobs()
    await vi.advanceTimersByTimeAsync(0)
    expect(list).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(list).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(list).toHaveBeenCalledTimes(3)
    expect(ended).toEqual(['a'])
    expect(useToasts().toasts.value.some((t) => t.message.includes('4'))).toBe(true)
    // Nothing is active any more: no further request.
    await vi.advanceTimersByTimeAsync(POLL_MS * 5)
    expect(list).toHaveBeenCalledTimes(3)
    expect(ended).toEqual(['a'])
    off()
  })

  it('does not announce a job that was already finished when the page opened', async () => {
    vi.spyOn(api, 'listJobs').mockResolvedValue([job('old', 'done', 4)])
    const ended: string[] = []
    const off = onJobFinished((j) => ended.push(j.id))
    installJobs()
    await vi.advanceTimersByTimeAsync(POLL_MS * 2)
    expect(ended).toEqual([])
    off()
  })

  it('resolves awaitJob when the job ends, without a toast', async () => {
    vi.spyOn(api, 'listJobs').mockResolvedValue([job('b', 'done', 4)])
    const before = useToasts().toasts.value.length
    const p = awaitJob(job('b', 'queued'))
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect((await p).status).toBe('done')
    expect(useToasts().toasts.value.length).toBe(before)
  })

  it('starts polling when a job is tracked', async () => {
    const list = vi.spyOn(api, 'listJobs').mockResolvedValue([job('c', 'done', 4)])
    trackJob(job('c', 'queued'))
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(list).toHaveBeenCalledTimes(1)
  })
})
