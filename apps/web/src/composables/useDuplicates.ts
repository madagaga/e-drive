import { readonly, ref } from 'vue'
import { getDuplicatesSummary, type DuplicatesSummary } from '../api/duplicates'
import { newGroupsMessage } from '../lib/duplicates'
import { duplicatesUrl } from '../router/routes'
import { navigate } from '../router/useRoute'
import { pushToast } from './useToasts'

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
    if (announce) {
      const msg = newGroupsMessage(readSeen(), s.groups)
      if (msg) {
        markDuplicatesSeen(s.groups)
        pushToast(msg, { action: { label: 'Review', run: () => navigate(duplicatesUrl()) } })
      } else if (readSeen() === null) {
        markDuplicatesSeen(s.groups)
      }
    }
  } catch {
    // the badge is not worth an error message
  }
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
  return { summary: readonly(summary), refreshDuplicates }
}
