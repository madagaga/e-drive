import { getAlbumApply } from '../api/albums'
import type { AlbumApplyJob, AlbumApplyState } from '../api/types'

// Helpers of "Apply as folder": the destination path and the polling of the job.

/** API path (no leading slash, "" for the root) of a new or existing folder named `name` under `cwd`. */
export function destinationPath(cwd: string, name: string): string {
  const parts = [...cwd.split('/'), ...name.trim().split('/')].filter((s) => s !== '')
  return parts.join('/')
}

/** Among `candidates`, the space id found most often in `itemSpaceIds` (the first candidate on a tie); null when none is. */
export function busiestSpaceId(itemSpaceIds: string[], candidates: string[]): string | null {
  const counts = new Map<string, number>()
  for (const id of itemSpaceIds) counts.set(id, (counts.get(id) ?? 0) + 1)
  let best: string | null = null
  let bestCount = 0
  for (const id of candidates) {
    const n = counts.get(id) ?? 0
    if (n > bestCount) {
      best = id
      bestCount = n
    }
  }
  return best
}

/** Reason why `name` cannot be the name of a new folder, as a catalog key; null when it is fine (or empty). */
export function newFolderNameProblem(name: string): 'slash' | 'dots' | 'control' | null {
  const n = name.trim()
  if (n === '') return null
  if (/[/\\]/.test(n)) return 'slash'
  if (n === '.' || n === '..') return 'dots'
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(n)) return 'control'
  return null
}

/** URL of the folder album of a folder of the album's destination. */
export function folderPathOf(applyPath: string): string {
  return '/' + applyPath.replace(/^\/+/, '')
}

/** Share of the job done, 0..1 (1 when there was nothing to move). */
export function jobFraction(job: Pick<AlbumApplyJob, 'total' | 'done'>): number {
  return job.total <= 0 ? 1 : Math.min(1, job.done / job.total)
}

function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const id = setTimeout(resolve, ms)
    signal?.addEventListener('abort', () => {
      clearTimeout(id)
      resolve()
    })
  })
}

/**
 * Polls the apply state of an album until its job is done (or `signal` aborts, which resolves to null),
 * reporting the progress on the way. Network errors while polling are retried a few times.
 */
export async function waitForApply(
  albumId: string,
  onProgress: (job: AlbumApplyJob) => void,
  signal?: AbortSignal,
  intervalMs = 700,
): Promise<AlbumApplyState | null> {
  let failures = 0
  while (!signal?.aborted) {
    try {
      const st = await getAlbumApply(albumId, signal)
      failures = 0
      if (st.job) {
        onProgress(st.job)
        if (st.job.status === 'done') return st
      }
    } catch (e) {
      if (signal?.aborted) return null
      if (++failures >= 5) throw e
    }
    await sleep(intervalMs, signal)
  }
  return null
}
