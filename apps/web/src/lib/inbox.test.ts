import { describe, expect, it } from 'vitest'
import type { InboxItem } from '../api/types'
import { acceptable, inboxKey, inboxSubtitle, itemOrigin, originDescription, relativeTime, sourceVerb } from './inbox'

const NOW = Date.parse('2026-06-10T12:00:00Z')

function item(over: Partial<InboxItem> = {}): InboxItem {
  return {
    space_id: 's1',
    space_name: 'Docs',
    read_only: false,
    node: { id: 'n1', name: 'a.pdf', path: '/a.pdf', kind: 'file', size: 1, mtime: '2026-06-10T11:00:00Z', favorite: false },
    source: 'upload',
    added_at: '2026-06-10T11:55:00Z',
    suggestion: null,
    ...over,
  }
}

describe('inboxSubtitle', () => {
  it('counts the files', () => {
    expect(inboxSubtitle(3)).toBe('3 files to sort · every move can be undone')
    expect(inboxSubtitle(1)).toBe('1 file to sort · every move can be undone')
    expect(inboxSubtitle(0)).toBe('Nothing to sort')
  })
})

describe('relativeTime', () => {
  const ago = (ms: number) => new Date(NOW - ms).toISOString()
  it('uses coarse units', () => {
    expect(relativeTime(ago(10_000), NOW)).toBe('just now')
    expect(relativeTime(ago(5 * 60_000), NOW)).toBe('5 min ago')
    expect(relativeTime(ago(3 * 3_600_000), NOW)).toBe('3 h ago')
    expect(relativeTime(ago(30 * 3_600_000), NOW)).toBe('yesterday')
    expect(relativeTime(ago(4 * 86_400_000), NOW)).toBe('4 days ago')
  })
  it('never shows a negative age and tolerates bad input', () => {
    expect(relativeTime(new Date(NOW + 60_000).toISOString(), NOW)).toBe('just now')
    expect(relativeTime('nope', NOW)).toBe('')
  })
})

describe('origin labels', () => {
  it('says uploaded or detected', () => {
    expect(sourceVerb('upload')).toBe('uploaded')
    expect(sourceVerb('scan')).toBe('detected')
    expect(itemOrigin(item(), NOW)).toBe('Docs · uploaded 5 min ago')
    expect(itemOrigin(item({ source: 'scan' }), NOW)).toBe('Docs · detected 5 min ago')
    expect(originDescription('scan')).toMatch(/scan/)
  })
})

describe('acceptable', () => {
  it('keeps the undecided items that have a suggestion', () => {
    const sug = { path: '/Admin', reason: 'r', reason_code: 'folderName', reason_params: { folder: 'Admin' } }
    const a = item({ suggestion: sug })
    const b = item({ node: { ...item().node, id: 'n2' }, suggestion: sug })
    const c = item({ node: { ...item().node, id: 'n3' } })
    expect(inboxKey(a)).toBe('s1/n1')
    expect(acceptable([a, b, c], new Set(['s1/n2']))).toEqual([a])
  })
  it('skips the items of read-only spaces', () => {
    const sug = { path: '/Admin', reason: 'r', reason_code: 'folderName', reason_params: { folder: 'Admin' } }
    expect(acceptable([item({ suggestion: sug, read_only: true })], new Set())).toEqual([])
  })
})
