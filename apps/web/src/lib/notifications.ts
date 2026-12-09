import type { AppNotification } from '../api/notifications'

// Pure helpers of the notification center.

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const shortDate = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' })

/** "just now", "5 min ago", "3 h ago", "2 d ago", then the date; '' for an invalid date. */
export function relativeTime(iso: string, now = Date.now()): string {
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return ''
  const d = now - t
  if (d < MINUTE) return 'just now' // also covers a clock a little ahead of the server
  if (d < HOUR) return `${Math.floor(d / MINUTE)} min ago`
  if (d < DAY) return `${Math.floor(d / HOUR)} h ago`
  if (d < 7 * DAY) return `${Math.floor(d / DAY)} d ago`
  return shortDate.format(t)
}

/** The count shown on the bell: nothing for 0, "99+" beyond 99. */
export function badgeLabel(unread: number): string {
  if (!(unread > 0)) return ''
  return unread > 99 ? '99+' : String(Math.floor(unread))
}

/** Accessible name of the bell. */
export function bellLabel(unread: number): string {
  if (!(unread > 0)) return 'Notifications'
  return `Notifications, ${unread} unread`
}

export interface NotificationGroup {
  label: 'Today' | 'Yesterday' | 'Earlier'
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
    { label: 'Today', items: [] },
    { label: 'Yesterday', items: [] },
    { label: 'Earlier', items: [] },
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

/** Only app-relative paths are followed. */
export function isAppLink(link: string): boolean {
  return link.startsWith('/') && !link.startsWith('//')
}

/** Removes a notification from a list, and says how many unread ones that took away (0 or 1). */
export function withoutNotification(items: readonly AppNotification[], id: number): { items: AppNotification[]; unreadDelta: number } {
  const hit = items.find((n) => n.id === id)
  return { items: items.filter((n) => n.id !== id), unreadDelta: hit && hit.read_at === null ? 1 : 0 }
}