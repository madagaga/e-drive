// Pure logic of the background jobs: when to poll, how to word the progress and the outcome.

import type { Job } from '../api/jobs'
import { t } from '../i18n/jobs'
import { formatSize } from './format'

/** How often the list of jobs is read while one of them is active. */
export const POLL_MS = 1500
/** How long to wait before trying again after a failed poll. */
export const RETRY_MS = 5000

export function isActive(j: Pick<Job, 'status'>): boolean {
  return j.status === 'queued' || j.status === 'running'
}

/**
 * The delay before the next poll of the list of jobs, or null when nothing needs polling: only active jobs change
 * by themselves, so an idle list is never polled again.
 */
export function pollDelay(jobs: readonly Pick<Job, 'status'>[]): number | null {
  return jobs.some(isActive) ? POLL_MS : null
}

/** A finished job stays in the panel this long. */
export const RECENT_MS = 60 * 60_000

/** The jobs the panel lists: the active ones, and those that ended less than RECENT_MS ago. */
export function visibleJobs(jobs: readonly Job[], now: number): Job[] {
  return jobs.filter((j) => isActive(j) || (j.finished_at !== null && now - Date.parse(j.finished_at) < RECENT_MS))
}

/** Between 0 and 1, or null while the total is not known (the bar is then indeterminate). */
export function progressRatio(j: Job): number | null {
  if (j.status === 'done') return 1
  const p = j.progress
  if (p.total > 0) return Math.min(1, p.done / p.total)
  if (p.bytes_total > 0) return Math.min(1, p.bytes_done / p.bytes_total)
  return null
}

/** The jobs that were active in `before` and are finished in `after`, as seen by the second list. */
export function newlyFinished(before: ReadonlySet<string>, after: readonly Job[]): Job[] {
  return after.filter((j) => !isActive(j) && before.has(j.id))
}

export function jobName(j: Pick<Job, 'kind'>): string {
  const key = `jobs.kind.${j.kind}`
  const known = ['duplicates.apply', 'trash.restore', 'trash.purge', 'trash.empty', 'inbox.sort'].includes(j.kind)
  return known ? t(key as 'jobs.kind.trash.empty') : j.kind
}

/** What a finished job did: "12 items restored", with the failures when there are some. */
export function resultSummary(j: Job): string {
  const n = j.result.done
  let summary: string
  switch (j.kind) {
    case 'duplicates.apply':
      summary = t('jobs.done.duplicates.apply', { count: n })
      break
    case 'trash.restore':
      summary = t('jobs.done.trash.restore', { count: n })
      break
    case 'trash.purge':
      summary = t('jobs.done.trash.purge', { count: n })
      break
    case 'trash.empty':
      summary = t('jobs.done.trash.empty', { count: n })
      break
    case 'inbox.sort':
      summary = t('jobs.done.inbox.sort', { count: n })
      break
    default:
      summary = t('jobs.done.other', { count: n })
  }
  return j.result.failed > 0 ? t('jobs.withFailures', { summary, failed: j.result.failed }) : summary
}

/** The status line of a job in the panel. */
export function statusText(j: Job): string {
  switch (j.status) {
    case 'queued':
      return t('jobs.waiting')
    case 'running': {
      const p = j.progress
      if (p.total <= 0) return p.done > 0 ? t('jobs.progressUnknown', { count: p.done }) : t('jobs.starting')
      if (p.bytes_total > 0) {
        return t('jobs.progressBytes', {
          done: p.done,
          total: p.total,
          bytesDone: formatSize(Math.min(p.bytes_done, p.bytes_total)),
          bytesTotal: formatSize(p.bytes_total),
        })
      }
      return t('jobs.progress', { done: p.done, total: p.total })
    }
    case 'done':
      return resultSummary(j)
    case 'canceled':
      return `${t('jobs.canceled')}. ${resultSummary(j)}`
    case 'interrupted':
      return `${t('jobs.interrupted')}. ${resultSummary(j)}`
    case 'failed':
      return j.error ? t('jobs.failedWith', { error: j.error }) : t('jobs.failed')
  }
}

/** The message of the toast shown when a job ends (the caller adds the Undo action when there is one). */
export function finishToast(j: Job): { message: string; kind: 'success' | 'info' | 'error' } {
  switch (j.status) {
    case 'done':
      return { message: resultSummary(j), kind: j.result.failed > 0 ? 'error' : 'success' }
    case 'canceled':
      return { message: t('jobs.toast.canceled', { name: jobName(j), summary: resultSummary(j) }).trimEnd(), kind: 'info' }
    case 'interrupted':
      return { message: t('jobs.toast.interrupted', { name: jobName(j), summary: resultSummary(j) }).trimEnd(), kind: 'error' }
    default:
      return { message: t('jobs.toast.failed', { name: jobName(j), error: j.error ?? '' }).trimEnd(), kind: 'error' }
  }
}

/** Whether a finished job leaves something to undo (files it moved to the trash, even if it stopped half way). */
export function canUndo(j: Job): boolean {
  return j.result.has_undo
}
