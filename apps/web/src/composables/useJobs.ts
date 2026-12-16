import { computed, readonly, ref } from 'vue'
import { cancelJob, getJob, listJobs, startTrashJobs, type Job } from '../api/jobs'
import { describeError } from '../api/client'
import { t } from '../i18n/jobs'
import { canUndo, finishToast, isActive, newlyFinished, pollDelay, RETRY_MS, visibleJobs } from '../lib/jobs'
import { pushToast } from './useToasts'

// The background jobs of the server (bulk duplicate decisions, bulk trash operations): the list the Activity panel
// shows, polled every ~1.5 s only while a job is active (and once when the app loads). A job the user started in
// this tab, or that was still running when the page opened, ends with a toast (with Undo when it trashed files) and
// tells the views that care to reload.

const jobs = ref<Job[]>([])
/** Changes each time a job ends, for the views that reload on it. */
const finishedTick = ref(0)
const finishedListeners = new Set<(job: Job) => void>()
// Jobs seen active by this tab: only their end is announced (an old finished job must not toast on every load).
const watched = new Set<string>()
// Jobs whose end the caller reports itself (it awaits them).
const silent = new Set<string>()
// Finished jobs the user cleared from the panel.
const dismissed = new Set<string>()
const waiters = new Map<string, Array<(job: Job) => void>>()
let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0
let installed = false

export const jobFinishedTick = readonly(finishedTick)

/** Calls `fn` each time a job ends, whoever started it; returns the unsubscribe function. */
export function onJobFinished(fn: (job: Job) => void): () => void {
  finishedListeners.add(fn)
  return () => finishedListeners.delete(fn)
}

function schedule(delay: number | null = pollDelay(jobs.value)): void {
  if (timer !== undefined) clearTimeout(timer)
  timer = delay === null ? undefined : setTimeout(() => void refreshJobs(), delay)
}

async function announce(job: Job): Promise<void> {
  const toast = finishToast(job)
  let action: { label: string; run: () => Promise<void> } | undefined
  if (canUndo(job)) {
    try {
      const full = await getJob(job.id)
      const refs = (full.result.undo ?? []).map((u) => ({ space_id: u.space_id, trash_id: u.trash_id }))
      if (refs.length > 0) {
        action = {
          label: t('jobs.toast.undo'),
          run: async () => {
            try {
              for (const j of await startTrashJobs('restore', refs)) trackJob(j)
            } catch (e) {
              pushToast(t('jobs.toast.undoFailed', { error: describeError(e) }), { kind: 'error' })
            }
          },
        }
      }
    } catch {
      // the undo list is a bonus: the toast still says what happened
    }
  }
  pushToast(toast.message, { kind: toast.kind, timeout: action ? 15_000 : undefined, ...(action ? { action } : {}) })
}

function settle(job: Job): void {
  watched.delete(job.id)
  const quiet = silent.delete(job.id)
  finishedTick.value++
  for (const fn of finishedListeners) fn(job)
  for (const w of waiters.get(job.id) ?? []) w(job)
  waiters.delete(job.id)
  if (!quiet) void announce(job)
}

function apply(list: Job[]): void {
  jobs.value = list.filter((j) => !dismissed.has(j.id))
  for (const j of newlyFinished(watched, list)) settle(j)
  for (const j of list) if (isActive(j)) watched.add(j.id)
  schedule()
}

/** Reads the list of jobs (and plans the next poll while one is active). */
export async function refreshJobs(): Promise<void> {
  const mine = ++seq
  try {
    const list = await listJobs()
    if (mine === seq) apply(list)
  } catch {
    // the server is unreachable for now: keep trying while something was running
    if (mine === seq) schedule(jobs.value.some(isActive) ? RETRY_MS : null)
  }
}

/** Follows a job started from this tab: it appears in the panel at once and its end is announced. */
export function trackJob(job: Job, opts: { silent?: boolean } = {}): void {
  seq++ // an older answer must not hide the new job
  jobs.value = [job, ...jobs.value.filter((j) => j.id !== job.id)]
  if (isActive(job)) watched.add(job.id)
  if (opts.silent) silent.add(job.id)
  schedule()
}

/** Resolves with the job once it has ended; the end is then not announced by a toast (the caller reports it). */
export function awaitJob(job: Job): Promise<Job> {
  if (!isActive(job)) return Promise.resolve(job)
  trackJob(job, { silent: true })
  return new Promise((resolve) => {
    waiters.set(job.id, [...(waiters.get(job.id) ?? []), resolve])
  })
}

export async function cancel(id: string): Promise<void> {
  try {
    const j = await cancelJob(id)
    jobs.value = jobs.value.map((x) => (x.id === id ? j : x))
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
  void refreshJobs()
}

/** Removes the finished jobs from the panel (they stay on the server until they expire). */
export function clearFinishedJobs(): void {
  for (const j of jobs.value) if (!isActive(j)) dismissed.add(j.id)
  jobs.value = jobs.value.filter(isActive)
}

/** Starts following the jobs of the server: reads the list once (a job started elsewhere shows up). */
export function installJobs(): void {
  if (installed) return
  installed = true
  void refreshJobs()
}

export function stopJobs(): void {
  installed = false
  seq++
  if (timer !== undefined) clearTimeout(timer)
  timer = undefined
  jobs.value = []
  watched.clear()
  dismissed.clear()
  silent.clear()
  waiters.clear()
}

export function useJobs() {
  return {
    jobs: readonly(jobs),
    visible: computed(() => visibleJobs(jobs.value, Date.now())),
    active: computed(() => jobs.value.filter(isActive).length),
    refreshJobs,
    trackJob,
    cancel,
    clearFinishedJobs,
  }
}
