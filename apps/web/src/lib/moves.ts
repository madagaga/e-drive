// Pure helpers of the moves between spaces.

import type { MoveJob } from '../api/moves'
import { translateServer } from '../i18n/server'

/** True once the job is over, whatever the outcome. */
export function isMoveFinished(j: Pick<MoveJob, 'state'>): boolean {
  return j.state === 'done' || j.state === 'failed' || j.state === 'canceled'
}

/** Why a move failed or partly failed ('' when there is nothing to say), in the language of the interface. */
export function moveErrorText(j: Pick<MoveJob, 'error' | 'error_code' | 'error_params'>): string {
  if (!j.error) return ''
  return j.error_code ? translateServer(`moveError.${j.error_code}`, j.error_params, j.error) : j.error
}

/** Whether the job ended with everything moved. */
export function moveSucceeded(j: Pick<MoveJob, 'state' | 'failed'>): boolean {
  return j.state === 'done' && j.failed === 0
}
