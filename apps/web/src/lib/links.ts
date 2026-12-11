// Pure helpers of the public links and activity pages.

import type { AuditEvent, LinkStatus, ShareLink } from '../api/types'
import { t } from '../i18n/links'

// The labels are getters: they are read when displayed, so they follow the language.
export const EXPIRY_PRESETS = [1, 7, 30, 90].map((days) => ({
  days,
  get label(): string {
    return t('links.days', { count: days })
  },
}))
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
  get active() {
    return t('links.status.active')
  },
  get expired() {
    return t('links.status.expired')
  },
  get revoked() {
    return t('links.status.revoked')
  },
  get exhausted() {
    return t('links.status.exhausted')
  },
  get broken() {
    return t('links.status.broken')
  },
  get consumed() {
    return t('links.status.consumed')
  },
}

/** "3 of 10 downloads", "3 downloads" (unlimited). */
export function downloadsLabel(l: Pick<ShareLink, 'downloads' | 'max_downloads'>): string {
  return l.max_downloads > 0
    ? t('links.downloadsOf', { count: l.downloads, max: l.max_downloads })
    : t('links.downloads', { count: l.downloads })
}

/** True while the link can still be edited into a working one (not a revoked link, nor one another e-drive consumed). */
export function isEditable(l: Pick<ShareLink, 'status'>): boolean {
  return l.status !== 'revoked' && l.status !== 'consumed'
}

export interface ActionGroup {
  id: string
  label: string
  /** Value of the `action` filter: an exact action or a prefix ending in a dot. */
  action: string
}

const GROUPS = [
  ['all', ''],
  ['auth', 'auth.'],
  ['account', 'account.'],
  ['session', 'session.'],
  ['link', 'link.'],
  ['trash', 'trash.'],
  ['version', 'version.'],
  ['space', 'space.'],
  ['settings', 'settings.'],
  ['storage', 'storage.'],
] as const

// The labels are getters: they are read when displayed, so they follow the language.
export const ACTION_GROUPS: readonly ActionGroup[] = GROUPS.map(([id, action]) => ({
  id,
  get label(): string {
    return t(`links.group.${id}`)
  },
  action,
}))

const KNOWN_ACTIONS = [
  'auth.login',
  'auth.logout',
  'auth.setup_start',
  'auth.setup',
  'account.password_change',
  'account.recovery_codes_regenerate',
  'account.totp_start',
  'account.totp_replace',
  'session.revoke',
  'session.revoke_others',
  'account.profile_update',
  'settings.update',
  'storage.clear_thumbnails',
  'storage.cleanup_thumbnails',
  'photos.exclude',
  'photos.include',
  'space.create',
  'space.settings',
  'trash.move',
  'trash.restore',
  'trash.purge',
  'trash.empty',
  'version.restore',
  'version.delete',
  'link.create',
  'link.update',
  'link.revoke',
  'link.rotate',
  'link.access',
  'link.unlock',
  'link.password_failure',
  'link.download',
  'fed.claim',
  'fed.upload',
  'fed.mkdir',
  'fed.rename',
  'fed.delete',
  'fed.release',
  'fed.revoke',
  'remote.add',
  'remote.remove',
] as const
type KnownAction = (typeof KNOWN_ACTIONS)[number]

/** Readable name of an audit action; unknown ones are shown as they are. */
export function actionLabel(action: string): string {
  return (KNOWN_ACTIONS as readonly string[]).includes(action) ? t(`links.action.${action as KnownAction}`) : action
}

/** "Owner", "Anonymous", "Public link" for the actor column. */
export function actorLabel(actor: string): string {
  if (actor === 'owner') return t('links.actorYou')
  if (actor === 'system') return t('links.actorSystem')
  if (actor === 'anonymous') return t('links.actorAnonymous')
  if (actor.startsWith('link:')) return t('links.actorLink')
  if (actor.startsWith('peer:')) return t('links.actorPeer')
  return actor
}

/** One-line summary of what an event concerns (target path, then notable details). */
export function eventSubject(e: AuditEvent): string {
  const parts: string[] = []
  if (e.path) parts.push(e.path)
  const d = e.details
  if (typeof d.name === 'string' && d.name !== '' && !e.path.endsWith(d.name)) parts.push(d.name)
  if (typeof d.key === 'string' && 'new' in d) parts.push(`${d.key}: ${String(d.old)} -> ${String(d.new)}`)
  if (typeof d.changed === 'string') parts.push(t('links.changed', { value: d.changed }))
  if (d.locked === true) parts.push(t('links.lockedOut'))
  return parts.join(' · ')
}
