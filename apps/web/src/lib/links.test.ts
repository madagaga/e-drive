import { describe, expect, it } from 'vitest'
import type { AuditEvent } from '../api/types'
import {
  ACTION_GROUPS,
  actionLabel,
  actorLabel,
  downloadsLabel,
  endOfDay,
  eventSubject,
  expiryIn,
  isEditable,
  localDay,
  startOfDay,
} from './links'

describe('expiry helpers', () => {
  it('computes an RFC 3339 date in the future', () => {
    const now = Date.UTC(2030, 0, 1)
    expect(expiryIn(7, now)).toBe('2030-01-08T00:00:00.000Z')
  })
  it('builds the bounds of a local day', () => {
    const s = new Date(startOfDay('2030-03-05') as string)
    const e = new Date(endOfDay('2030-03-05') as string)
    expect([s.getFullYear(), s.getMonth(), s.getDate(), s.getHours()]).toEqual([2030, 2, 5, 0])
    expect([e.getFullYear(), e.getMonth(), e.getDate(), e.getHours(), e.getMinutes()]).toEqual([2030, 2, 5, 23, 59])
    expect(localDay(e.toISOString())).toBe('2030-03-05')
  })
  it('rejects malformed days', () => {
    for (const bad of ['', '5/3/2030', '2030-3-5', 'tomorrow']) {
      expect(endOfDay(bad)).toBeNull()
      expect(startOfDay(bad)).toBeNull()
    }
    expect(localDay('nope')).toBe('')
  })
})

describe('link labels', () => {
  it('counts downloads against the limit', () => {
    expect(downloadsLabel({ downloads: 1, max_downloads: 0 })).toBe('1 download')
    expect(downloadsLabel({ downloads: 3, max_downloads: 0 })).toBe('3 downloads')
    expect(downloadsLabel({ downloads: 3, max_downloads: 10 })).toBe('3 of 10 downloads')
  })
  it('only a revoked link is not editable', () => {
    expect(isEditable({ status: 'revoked' })).toBe(false)
    for (const s of ['active', 'expired', 'exhausted', 'broken'] as const) expect(isEditable({ status: s })).toBe(true)
  })
})

describe('audit labels', () => {
  const ev = (over: Partial<AuditEvent>): AuditEvent => ({
    id: 1, at: '2030-01-01T00:00:00Z', actor: 'owner', ip: '', action: 'link.create', space_id: '', node_id: '', path: '', details: {}, result: 'ok', ...over,
  })
  it('names known actions and keeps unknown ones readable', () => {
    expect(actionLabel('link.download')).toBe('Link download')
    expect(actionLabel('future.thing')).toBe('future.thing')
  })
  it('never shows a link id as the actor', () => {
    expect(actorLabel('owner')).toBe('You')
    expect(actorLabel('anonymous')).toBe('Not signed in')
    expect(actorLabel('link:3f2a')).toBe('Link visitor')
  })
  it('summarises the subject', () => {
    expect(eventSubject(ev({ path: '/docs/a.txt', details: { name: 'a.txt', changed: 'password,expires_at' } }))).toBe(
      '/docs/a.txt · changed: password,expires_at',
    )
    expect(eventSubject(ev({ details: { locked: true } }))).toBe('locked out')
    expect(eventSubject(ev({ details: { key: 'link_max_days', old: '90', new: '30' } }))).toBe('link_max_days: 90 -> 30')
  })
  it('has a filter group per action prefix', () => {
    const prefixes = ACTION_GROUPS.map((g) => g.action).filter((a) => a !== '')
    expect(prefixes.every((p) => p.endsWith('.'))).toBe(true)
    expect(new Set(prefixes).size).toBe(prefixes.length)
  })
})
