import { readonly, ref } from 'vue'
import { getDuplicatesSummary, type DuplicatesSummary } from '../api/duplicates'
import { newGroupsMessage } from '../lib/duplicates'

// Summary of the duplicates (the badge of the sidebar and the header of the page) and the notification when a
// scan finds new groups: the server recomputes after scans, so the summary is polled while the app is open.

const POLL_MS = 60_000
const SEEN_KEY = 'e-drive.duplicatesSeen'

const summary = ref<DuplicatesSummary | null>(null)
let seq = 0
let timer: ReturnType<typeof setInterval> | undefined

function readSeen(): number | null {
  try {
    const v = localStorage.getItem(SEEN_KEY)
    return v === null ? null : Number(v)
  } catch {
    return null
  }
}

/** Remembers how many groups the user has seen: only groups beyond that are announced. */
export function markDuplicatesSeen(n: number): void {
  try {
    localStorage.setItem(SEEN_KEY, String(n))
  } catch {
    // private mode: the notification may repeat, nothing worse
  }
}

/** Asks the server for the summary; `announce` shows a toast when new groups have appeared since the last visit. */
export async function refreshDuplicates(announce = false): Promise<void> {
  const mine = ++seq
  try {
    const s = await getDuplicatesSummary()
    if (mine !== seq) return
    summary.value = s
    // New groups are announced by the server's notifications (the bell); only the seen count is kept here.
    if (announce && (readSeen() === null || newGroupsMessage(readSeen(), s.groups))) markDuplicatesSeen(s.groups)
  } catch {
    // the badge is not worth an error message
  }
}

/**
 * Counts a group the user has just resolved straight away (header, tab counts, sidebar badge), then asks the server
 * for the real numbers: they win, but the page never shows stale counters while it waits for them.
 */
export function noteGroupResolved(kind: 'exact' | 'similar', reclaimableBytes: number): void {
  seq++ // an answer to a request sent before the decision is out of date
  const s = summary.value
  if (s) {
    const exact = kind === 'exact'
    const exactGroups = Math.max(0, s.exact_groups - (exact ? 1 : 0))
    const similarGroups = Math.max(0, s.similar_groups - (exact ? 0 : 1))
    summary.value = {
      ...s,
      exact_groups: exactGroups,
      similar_groups: similarGroups,
      groups: exactGroups + similarGroups,
      reclaimable_bytes: exact ? Math.max(0, s.reclaimable_bytes - reclaimableBytes) : s.reclaimable_bytes,
      similar_bytes: exact ? s.similar_bytes : Math.max(0, s.similar_bytes - reclaimableBytes),
    }
  }
  void refreshDuplicates()
}

/** Starts polling (idempotent); stop it with stopDuplicatesPolling when the user signs out. */
export function installDuplicatesPolling(): void {
  if (timer !== undefined) return
  void refreshDuplicates(true)
  timer = setInterval(() => {
    if (typeof document === 'undefined' || document.visibilityState === 'visible') void refreshDuplicates(true)
  }, POLL_MS)
}

export function stopDuplicatesPolling(): void {
  if (timer !== undefined) clearInterval(timer)
  timer = undefined
  summary.value = null
}

export function useDuplicates() {
  return { summary: readonly(summary), refreshDuplicates, noteGroupResolved }
}
