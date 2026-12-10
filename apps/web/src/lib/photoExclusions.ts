// Which folders the owner left out of Photos: a pure matcher over the list the server returns.

import type { PhotoExclusion } from '../api/types'
import { isSameOrDescendant, normalizePath } from './paths'

/**
 * `self` when the folder itself is excluded (it can be put back), `inherited` when only a parent folder (or the whole
 * space) is (the folder follows it), null when nothing leaves it out.
 */
export type ExclusionState = 'self' | 'inherited' | null

export function exclusionState(list: readonly PhotoExclusion[], spaceId: string, path: string): ExclusionState {
  const p = normalizePath(path)
  let state: ExclusionState = null
  for (const e of list) {
    if (e.space_id !== spaceId) continue
    const ep = normalizePath(e.path)
    if (ep === p) return 'self'
    if (isSameOrDescendant(p, ep)) state = 'inherited'
  }
  return state
}