import { describe, expect, it } from 'vitest'
import type { AppNotification } from '../api/notifications'
import { badgeLabel, bellLabel, findArrivals, groupByDay, isAppLink, relativeTime, withoutNotification } from './notifications'

const NOW = new Date(2026, 4, 10, 15, 0, 0).getTime()

function n(id: number, createdAt: number, over: Partial<AppNotification> = {}): AppNotification {
  return { id, kind: 'k', severity: 'info', title: `t${id}`, body: '', link: '', created_at: new Date(createdAt).toISOString(), read_at: null, ...over }
}

describe('relativeTime', () => {
  const ago = (ms: number) => new Date(NOW - ms).toISOString()
  it('reads naturally', () => {
    expect(relativeTime(ago(5_000), NOW)).toBe('just now')
    expect(relativeTime(ago(-30_000), NOW)).toBe('just now')
    expect(relativeTime(ago(5 * 60_000), NOW)).toBe('5 min ago')
    expect(relativeTime(ago(3 * 3_600_000 + 1000), NOW)).toBe('3 h ago')
    expect(relativeTime(ago(2 * 86_400_000), NOW)).toBe('2 d ago')
  })
  it('falls back to the date after a week, and to nothing for garbage', () => {
    expect(relativeTime(ago(30 * 86_400_000), NOW)).not.toMatch(/ago/)
    expect(relativeTime(ago(30 * 86_400_000), NOW)).not.toBe('')
    expect(relativeTime('nope', NOW)).toBe('')
  })
})

describe('badge', () => {
  it('shows nothing, the count, or 99+', () => {
    expect(badgeLabel(0)).toBe('')
    expect(badgeLabel(-3)).toBe('')
    expect(badgeLabel(7)).toBe('7')
    expect(badgeLabel(99)).toBe('99')
    expect(badgeLabel(100)).toBe('99+')
  })
  it('names the bell for screen readers', () => {
    expect(bellLabel(0)).toBe('Notifications')
    expect(bellLabel(4)).toBe('Notifications, 4 unread')
  })
})

describe('groupByDay', () => {
  it('splits by local calendar day and drops empty groups', () => {
    const items = [
      n(4, NOW - 3_600_000),
      n(3, new Date(2026, 4, 9, 23, 59).getTime()),
      n(2, new Date(2026, 4, 9, 0, 1).getTime()),
      n(1, new Date(2026, 4, 1).getTime()),
    ]
    const g = groupByDay(items, NOW)
    expect(g.map((x) => x.label)).toEqual(['Today', 'Yesterday', 'Earlier'])
    expect(g.map((x) => x.items.map((i) => i.id))).toEqual([[4], [3, 2], [1]])
    expect(groupByDay([items[0]!], NOW).map((x) => x.label)).toEqual(['Today'])
    expect(groupByDay([], NOW)).toEqual([])
  })
})

describe('findArrivals', () => {
  it('records the baseline without announcing it', () => {
    const r = findArrivals([n(2, NOW), n(1, NOW)], null)
    expect(r.arrivals).toEqual([])
    expect(r.seen.size).toBe(2)
  })
  it('announces new unread ones, oldest first, once', () => {
    const base = findArrivals([n(1, NOW)], null).seen
    const r = findArrivals([n(3, NOW + 2000), n(2, NOW + 1000), n(1, NOW)], base)
    expect(r.arrivals.map((x) => x.id)).toEqual([2, 3])
    expect(findArrivals([n(3, NOW + 2000), n(2, NOW + 1000), n(1, NOW)], r.seen).arrivals).toEqual([])
  })
  it('announces a repeated event that the server refreshed', () => {
    const base = findArrivals([n(1, NOW)], null).seen
    expect(findArrivals([n(1, NOW + 60_000)], base).arrivals.map((x) => x.id)).toEqual([1])
  })
  it('does not announce what is already read', () => {
    const base = findArrivals([], null).seen
    expect(findArrivals([n(5, NOW, { read_at: new Date(NOW).toISOString() })], base).arrivals).toEqual([])
  })
})

describe('helpers', () => {
  it('follows app-relative links only', () => {
    expect(isAppLink('/import')).toBe(true)
    expect(isAppLink('//evil.example')).toBe(false)
    expect(isAppLink('https://evil.example')).toBe(false)
    expect(isAppLink('')).toBe(false)
  })
  it('removes a notification and counts the unread one it took away', () => {
    const items = [n(1, NOW), n(2, NOW, { read_at: 'x' })]
    expect(withoutNotification(items, 1)).toEqual({ items: [items[1]], unreadDelta: 1 })
    expect(withoutNotification(items, 2).unreadDelta).toBe(0)
    expect(withoutNotification(items, 9).items).toHaveLength(2)
  })
})