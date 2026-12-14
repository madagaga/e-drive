// Pure helpers of the sharing between e-drive instances (shares given, remote disks, copies).

import type { CopyJob, GrantState, PeerGrant, RemoteDisk, RemoteEntry } from '../api/federation'
import type { LinkRole } from '../api/types'
import { t } from '../i18n/federation'
import { copyErrorText } from './serverReasons'

// The labels are getters: they are read when displayed, so they follow the language.
export const grantStateLabels: Record<GrantState, string> = {
  get active() {
    return t('fed.state.active')
  },
  get inactive() {
    return t('fed.state.inactive')
  },
  get released() {
    return t('fed.state.released')
  },
  get revoked() {
    return t('fed.state.revoked')
  },
  get expired() {
    return t('fed.state.expired')
  },
}

export function roleLabel(role: LinkRole): string {
  return role === 'editor' ? t('fed.roleShort.editor') : t('fed.roleShort.viewer')
}

/** True while the owner can still revoke the grant (it has not ended). */
export function canRevoke(g: Pick<PeerGrant, 'state'>): boolean {
  return g.state === 'active' || g.state === 'inactive'
}

/** An ended grant can be dropped from the history. */
export function canRemoveGrant(g: Pick<PeerGrant, 'state'>): boolean {
  return !canRevoke(g)
}

/** True when a remote disk can be written to: an editor role on a share that is still there. */
export function canWrite(d: Pick<RemoteDisk, 'role' | 'state'>): boolean {
  return d.role === 'editor' && d.state === 'active'
}

/** Folders first, then files, each by name (case-insensitive, numbers in order). */
export function sortEntries(entries: readonly RemoteEntry[]): RemoteEntry[] {
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
  return [...entries].sort((a, b) => {
    if (a.kind !== b.kind) return a.kind === 'folder' ? -1 : 1
    return collator.compare(a.name, b.name)
  })
}

/** The folder that contains a path of a share ("" for the share itself). */
export function parentOf(path: string): string {
  const i = path.lastIndexOf('/')
  return i < 0 ? '' : path.slice(0, i)
}

export interface Crumb {
  name: string
  path: string
}

/** The folders from the share down to `path`: the first crumb is the share itself, named `root`. */
export function crumbsOf(root: string, path: string): Crumb[] {
  const out: Crumb[] = [{ name: root, path: '' }]
  let acc = ''
  for (const seg of path.split('/').filter((s) => s !== '')) {
    acc = acc === '' ? seg : `${acc}/${seg}`
    out.push({ name: seg, path: acc })
  }
  return out
}

/** A copy job that will not change any more. */
export function isFinished(j: Pick<CopyJob, 'state'>): boolean {
  return j.state !== 'running'
}

/** One line telling where a copy job stands. */
export function copyStatusText(j: CopyJob): string {
  const params = { files: j.files, skipped: j.skipped, error: copyErrorText(j) }
  switch (j.state) {
    case 'running':
      return t('fed.copy.running', params)
    case 'done':
      return t('fed.copy.done', params)
    case 'canceled':
      return t('fed.copy.canceled', params)
    case 'failed':
      return t('fed.copy.failed', params)
  }
}

/** Where a pasted address leads once added: the remote disk. */
export function looksLikeShareLink(raw: string): boolean {
  try {
    const u = new URL(raw.trim())
    const segs = u.pathname.split('/').filter((s) => s !== '')
    return (u.protocol === 'https:' || u.protocol === 'http:') && segs.length >= 2 && segs[segs.length - 2] === 'p' && (segs[segs.length - 1] ?? '').length === 32
  } catch {
    return false
  }
}
