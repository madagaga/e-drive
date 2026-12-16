import { describe, expect, it } from 'vitest'
import type { Job } from '../api/jobs'
import { canUndo, finishToast, isActive, jobName, newlyFinished, pollDelay, POLL_MS, progressRatio, resultSummary, statusText, visibleJobs } from './jobs'

type Over = Partial<Omit<Job, 'progress' | 'result'>> & { progress?: Partial<Job['progress']>; result?: Partial<Job['result']> }

function job(over: Over = {}): Job {
  const { progress, result, ...rest } = over
  return {
    id: 'j1',
    kind: 'trash.restore',
    status: 'running',
    progress: { done: 0, total: 0, bytes_done: 0, bytes_total: 0, ...progress },
    result: { done: 0, groups: 0, bytes: 0, failed: 0, failures: [], skipped_spaces: [], has_undo: false, undo_truncated: false, ...result },
    created_at: '2026-01-01T00:00:00Z',
    started_at: null,
    finished_at: null,
    ...rest,
  }
}

describe('polling decision', () => {
  it('polls while a job is queued or running, and stops when none is', () => {
    expect(pollDelay([])).toBeNull()
    expect(pollDelay([job({ status: 'done' }), job({ status: 'failed' })])).toBeNull()
    expect(pollDelay([job({ status: 'done' }), job({ status: 'queued' })])).toBe(POLL_MS)
    expect(pollDelay([job({ status: 'running' })])).toBe(POLL_MS)
    expect(pollDelay([job({ status: 'canceled' }), job({ status: 'interrupted' })])).toBeNull()
  })
  it('knows which statuses are active', () => {
    expect(isActive({ status: 'queued' })).toBe(true)
    expect(isActive({ status: 'running' })).toBe(true)
    expect(isActive({ status: 'done' })).toBe(false)
  })
})

describe('newlyFinished', () => {
  it('reports only the jobs that were seen active and are over now', () => {
    const list = [job({ id: 'a', status: 'done' }), job({ id: 'b', status: 'running' }), job({ id: 'c', status: 'failed' })]
    expect(newlyFinished(new Set(['a', 'b']), list).map((j) => j.id)).toEqual(['a'])
    expect(newlyFinished(new Set(), list)).toEqual([])
  })
})

describe('visibleJobs', () => {
  it('keeps the active jobs and the ones that ended less than an hour ago', () => {
    const now = Date.parse('2026-01-01T12:00:00Z')
    const list = [
      job({ id: 'run', status: 'running' }),
      job({ id: 'fresh', status: 'done', finished_at: '2026-01-01T11:30:00Z' }),
      job({ id: 'old', status: 'done', finished_at: '2026-01-01T09:00:00Z' }),
    ]
    expect(visibleJobs(list, now).map((j) => j.id)).toEqual(['run', 'fresh'])
  })
})

describe('progress', () => {
  it('is a ratio of items, else of bytes, else unknown', () => {
    expect(progressRatio(job({ progress: { done: 1, total: 4 } }))).toBe(0.25)
    expect(progressRatio(job({ progress: { bytes_done: 50, bytes_total: 200 } }))).toBe(0.25)
    expect(progressRatio(job())).toBeNull()
    expect(progressRatio(job({ progress: { done: 9, total: 4 } }))).toBe(1)
    expect(progressRatio(job({ status: 'done' }))).toBe(1)
  })
  it('words the status of a running job', () => {
    expect(statusText(job({ status: 'queued' }))).toBe('Waiting')
    expect(statusText(job())).toBe('Starting')
    expect(statusText(job({ progress: { done: 3 } }))).toBe('3 items done')
    expect(statusText(job({ progress: { done: 3, total: 10 } }))).toBe('3 of 10')
    expect(statusText(job({ progress: { done: 3, total: 10, bytes_done: 1024, bytes_total: 4096 } }))).toContain('3 of 10')
    expect(statusText(job({ progress: { done: 3, total: 10, bytes_done: 1024, bytes_total: 4096 } }))).toContain('4')
  })
})

describe('outcome', () => {
  it('summarizes by kind, with the failures', () => {
    expect(resultSummary(job({ status: 'done', result: { done: 1 } }))).toBe('1 item restored')
    expect(resultSummary(job({ kind: 'duplicates.apply', status: 'done', result: { done: 12 } }))).toBe('12 copies moved to the trash')
    expect(resultSummary(job({ kind: 'trash.empty', status: 'done', result: { done: 2, failed: 1 } }))).toBe('2 items deleted, 1 failed')
  })
  it('words the end of a job that did not complete', () => {
    expect(statusText(job({ status: 'failed', error: 'disk on fire' }))).toBe('Failed: disk on fire')
    expect(statusText(job({ status: 'canceled', result: { done: 2 } }))).toBe('Canceled. 2 items restored')
    expect(statusText(job({ status: 'interrupted' }))).toContain('Interrupted by a restart')
    expect(finishToast(job({ status: 'done', result: { done: 2 } }))).toEqual({ message: '2 items restored', kind: 'success' })
    expect(finishToast(job({ status: 'done', result: { done: 2, failed: 1 } })).kind).toBe('error')
    expect(finishToast(job({ status: 'failed', error: 'boom' })).message).toBe('Restore from the trash failed: boom')
  })
  it('names the kinds, and offers an undo only when something was trashed', () => {
    expect(jobName({ kind: 'trash.empty' })).toBe('Empty the trash')
    expect(jobName({ kind: 'something.new' })).toBe('something.new')
    expect(canUndo(job({ status: 'done', result: { has_undo: true } }))).toBe(true)
    expect(canUndo(job({ status: 'canceled', result: { has_undo: true } }))).toBe(true)
    expect(canUndo(job({ status: 'failed', result: { has_undo: true } }))).toBe(true)
    expect(canUndo(job({ status: 'done' }))).toBe(false)
  })
})
