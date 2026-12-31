import { readonly, ref } from 'vue'
import { getMoveJob, type MoveJob } from '../api/moves'
import { t } from '../i18n/dialogs'
import { isMoveFinished, moveErrorText, moveSucceeded } from '../lib/moves'
import { isToastOpen, pushToast } from './useToasts'

// Follows the moves to another space started from this tab: polls each job until it ends, then says how it went.
// `moveFinishedTick` changes each time a job ends, so that a listing can reload.

const tick = ref(0)
export const moveFinishedTick = readonly(tick)

const POLL_MS = 1000

// Moves that end one after the other are one toast per destination, which adds up their files.
const totals = new Map<string, { toast: number; files: number }>()
function announceDone(files: number, space: string): void {
  const last = totals.get(space)
  const count = files + (last && isToastOpen(last.toast) ? last.files : 0)
  totals.set(space, { files: count, toast: pushToast(t('moveSpace.done', { count, space }), { kind: 'success', key: `moves:${space}` }) })
}

/** Polls the job in the background (it outlives the dialog that started it). */
export function trackMoveJob(job: MoveJob, spaceName: string, poll: (id: string) => Promise<MoveJob> = getMoveJob): void {
  const step = async (): Promise<void> => {
    let cur = job
    try {
      cur = await poll(job.id)
    } catch {
      setTimeout(() => void step(), POLL_MS * 3) // the server is unreachable for now: keep trying
      return
    }
    if (!isMoveFinished(cur)) {
      setTimeout(() => void step(), POLL_MS)
      return
    }
    if (cur.state === 'canceled') pushToast(t('moveSpace.canceled'), { kind: 'info' })
    else if (moveSucceeded(cur)) announceDone(cur.files, spaceName)
    else pushToast(t('moveSpace.partial', { count: cur.files, error: moveErrorText(cur) }), { kind: 'error' })
    tick.value++
  }
  setTimeout(() => void step(), POLL_MS)
}
