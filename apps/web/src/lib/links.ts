// Pure helpers of the public links and activity pages.

import type { AuditEvent, LinkStatus, ShareLink } from '../api/types'

export const EXPIRY_PRESETS = [
  { days: 1, label: '1 day' },
  { days: 7, label: '7 days' },
  { days: 30, label: '30 days' },
  { days: 90, label: '90 days' },
] as const

/** RFC 3339 date-time `days` days after `now`. */
export function expiryIn(days: number, now = Date.now()): string {
  return new Date(now + days * 86_400_000).toISOString()
}

/** End of the local day of a yyyy-mm-dd value, as RFC 3339; null for an invalid value. */
export function endOfDay(day: string): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day)
  if (!m) return null
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), 23, 59, 59)
  return Number.isNaN(d.getTime()) ? null : d.toISOString()
}

/** Start of the local day of a yyyy-mm-dd value, as RFC 3339; null for an invalid value. */
export function startOfDay(day: string): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day)
  if (!m) return null
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), 0, 0, 0)
  return Number.isNaN(d.getTime()) ? null : d.toISOString()
}

/** yyyy-mm-dd of the local day of an RFC 3339 value (for a date input). */
export function localDay(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

export const statusLabels: Record<LinkStatus, string> = {
  active: 'Active',
  expired: 'Expired',
  revoked: 'Revoked',
  exhausted: 'Download limit reached',
  broken: 'Item missing',
}

/** "3 of 10 downloads", "3 downloads" (unlimited). */
export function downloadsLabel(l: Pick<ShareLink, 'downloads' | 'max_downloads'>): string {
  const n = l.downloads === 1 ? '1 download' : `${l.downloads} downloads`
  return l.max_downloads > 0 ? `${l.downloads} of ${l.max_downloads} downloads` : n
}

/** True while the link can still be edited into a working one (everything but a revoked link). */
export function isEditable(l: Pick<ShareLink, 'status'>): boolean {
  return l.status !== 'revoked'
}

export interface ActionGroup {
  id: string
  label: string
  /** Value of the `action` filter: an exact action or a prefix ending in a dot. */
  action: string
}

export const ACTION_GROUPS: readonly ActionGroup[] = [
  { id: 'all', label: 'All activity', action: '' },
  { id: 'auth', label: 'Sign-ins', action: 'auth.' },
  { id: 'account', label: 'Account and sessions', action: 'account.' },
  { id: 'session', label: 'Session revocations', action: 'session.' },
  { id: 'link', label: 'Public links', action: 'link.' },
  { id: 'trash', label: 'Trash and deletions', action: 'trash.' },
  { id: 'version', label: 'File versions', action: 'version.' },
  { id: 'space', label: 'Spaces', action: 'space.' },
  { id: 'settings', label: 'Instance settings', action: 'settings.' },
  { id: 'storage', label: 'Storage', action: 'storage.' },
]

const ACTION_LABELS: Record<string, string> = {
  'auth.login': 'Sign in',
  'auth.logout': 'Sign out',
  'auth.setup_start': 'First-run setup started',
  'auth.setup': 'Account created',
  'account.password_change': 'Password changed',
  'account.recovery_codes_regenerate': 'Recovery codes regenerated',
  'account.totp_start': 'Authenticator change started',
  'account.totp_replace': 'Authenticator replaced',
  'session.revoke': 'Session revoked',
  'session.revoke_others': 'Other sessions revoked',
  'account.profile_update': 'Profile changed',
  'settings.update': 'Setting changed',
  'storage.clear_thumbnails': 'Thumbnail cache cleared',
  'space.create': 'Space created',
  'space.settings': 'Space settings changed',
  'trash.move': 'Moved to trash',
  'trash.restore': 'Restored from trash',
  'trash.purge': 'Deleted permanently',
  'trash.empty': 'Trash emptied',
  'version.restore': 'Version restored',
  'version.delete': 'Version deleted',
  'link.create': 'Link created',
  'link.update': 'Link changed',
  'link.revoke': 'Link revoked',
  'link.rotate': 'Link address replaced',
  'link.access': 'Link opened',
  'link.unlock': 'Link password accepted',
  'link.password_failure': 'Wrong link password',
  'link.download': 'Link download',
}

/** Readable name of an audit action; unknown ones are shown as they are. */
export function actionLabel(action: string): string {
  return ACTION_LABELS[action] ?? action
}

/** "Owner", "Anonymous", "Public link" for the actor column. */
export function actorLabel(actor: string): string {
  if (actor === 'owner') return 'You'
  if (actor === 'system') return 'System'
  if (actor === 'anonymous') return 'Not signed in'
  if (actor.startsWith('link:')) return 'Link visitor'
  return actor
}

/** One-line summary of what an event concerns (target path, then notable details). */
export function eventSubject(e: AuditEvent): string {
  const parts: string[] = []
  if (e.path) parts.push(e.path)
  const d = e.details
  if (typeof d.name === 'string' && d.name !== '' && !e.path.endsWith(d.name)) parts.push(d.name)
  if (typeof d.key === 'string' && 'new' in d) parts.push(`${d.key}: ${String(d.old)} -> ${String(d.new)}`)
  if (typeof d.changed === 'string') parts.push(`changed: ${d.changed}`)
  if (d.locked === true) parts.push('locked out')
  return parts.join(' · ')
}
