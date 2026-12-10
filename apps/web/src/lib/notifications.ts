import type { AppNotification } from '../api/notifications'
import { formatDateStyle } from '../i18n'
import { t } from '../i18n/shell'
import { translateServer } from '../i18n/server'

// Pure helpers of the notification center.

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

/** "just now", "5 min ago", "3 h ago", "2 d ago" (in the language of the interface), then the date; '' for an invalid date. */
export function relativeTime(iso: string, now = Date.now()): string {
  const ts = Date.parse(iso)
  if (Number.isNaN(ts)) return ''
  const d = now - ts
  if (d < MINUTE) return t('time.justNow') // also covers a clock a little ahead of the server
  if (d < HOUR) return t('time.minutesAgo', { count: Math.floor(d / MINUTE) })
  if (d < DAY) return t('time.hoursAgo', { count: Math.floor(d / HOUR) })
  if (d < 7 * DAY) return t('time.daysAgo', { count: Math.floor(d / DAY) })
  return formatDateStyle(ts, { dateStyle: 'medium' })
}

/** The count shown on the bell: nothing for 0, "99+" beyond 99. */
export function badgeLabel(unread: number): string {
  if (!(unread > 0)) return ''
  return unread > 99 ? '99+' : String(Math.floor(unread))
}

/** Accessible name of the bell. */
export function bellLabel(unread: number): string {
  if (!(unread > 0)) return t('notif.bell')
  return t('notif.bellUnread', { count: unread })
}

export interface NotificationGroup {
  label: string
  items: AppNotification[]
}

function dayStart(t: number): number {
  const d = new Date(t)
  d.setHours(0, 0, 0, 0)
  return d.getTime()
}

/** Splits notifications (already newest first) by local calendar day; empty groups are left out. */
export function groupByDay(items: readonly AppNotification[], now = Date.now()): NotificationGroup[] {
  const today = dayStart(now)
  const yesterday = dayStart(today - 1)
  const groups: NotificationGroup[] = [
    { label: t('notif.today'), items: [] },
    { label: t('notif.yesterday'), items: [] },
    { label: t('notif.earlier'), items: [] },
  ]
  for (const n of items) {
    const t = Date.parse(n.created_at)
    const g = Number.isNaN(t) || t < yesterday ? 2 : t < today ? 1 : 0
    groups[g]!.items.push(n)
  }
  return groups.filter((g) => g.items.length > 0)
}

/**
 * The unread notifications that the user has not been told about: new ones, and repeated events that the server
 * refreshed (same id, later time). `seen` maps an id to the `created_at` that was last announced; it is updated.
 * The first call, with `seen === null`, only records the baseline and announces nothing.
 */
export function findArrivals(items: readonly AppNotification[], seen: Map<number, string> | null): { arrivals: AppNotification[]; seen: Map<number, string> } {
  const next = seen ?? new Map<number, string>()
  const arrivals: AppNotification[] = []
  for (const n of items) {
    if (seen !== null && n.read_at === null && next.get(n.id) !== n.created_at) arrivals.push(n)
    next.set(n.id, n.created_at)
  }
  return { arrivals: arrivals.reverse(), seen: next } // oldest first, as they happened
}

/** The title in the language of the interface; the English text of the server when the code is not known. */
export function notificationTitle(n: Pick<AppNotification, 'code' | 'params' | 'title'>): string {
  return n.code ? translateServer(`notif.${n.code}.title`, n.params, n.title) : n.title
}

/** The body in the language of the interface; the English text of the server when the code has no translated body. */
export function notificationBody(n: Pick<AppNotification, 'code' | 'params' | 'body'>): string {
  return n.code ? translateServer(`notif.${n.code}.body`, n.params, n.body) : n.body
}

/** Only app-relative paths are followed. */
export function isAppLink(link: string): boolean {
  return link.startsWith('/') && !link.startsWith('//')
}

/** Removes a notification from a list, and says how many unread ones that took away (0 or 1). */
export function withoutNotification(items: readonly AppNotification[], id: number): { items: AppNotification[]; unreadDelta: number } {
  const hit = items.find((n) => n.id === id)
  return { items: items.filter((n) => n.id !== id), unreadDelta: hit && hit.read_at === null ? 1 : 0 }
}