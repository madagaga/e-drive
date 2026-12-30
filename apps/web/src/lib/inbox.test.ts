import { describe, expect, it } from 'vitest'
import type { InboxItem } from '../api/types'
import { acceptable, inboxKey, inboxSubtitle, isUnit, itemOrigin, landsInReceiving, relativeTime, relativeToFolder } from './inbox'

const NOW = Date.parse('2026-06-10T12:00:00Z')

function item(over: Partial<InboxItem> = {}): InboxItem {
  return {
    space_id: 's1',
    space_name: 'Docs',
    read_only: false,
    node: { id: 'n1', name: 'a.pdf', path: '/To sort/a.pdf', kind: 'file', size: 1, mtime: '2026-06-10T11:00:00Z', favorite: false },
    children: 0,
    added_at: '2026-06-10T11:55:00Z',
    suggestion: null,
    ...over,
  }
}

const sug = { space_id: 's1', space_name: 'Docs', path: '/Admin', new_folder: false, reason: 'r', reason_code: 'folderName', reason_params: { folder: 'Admin' } }

describe('inboxSubtitle', () => {
  it('counts the items', () => {
    expect(inboxSubtitle(3)).toBe('3 items to sort · moves within a space can be undone')
    expect(inboxSubtitle(1)).toBe('1 item to sort · moves within a space can be undone')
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

describe('origin and units', () => {
  it('says where and when an item arrived', () => {
    expect(itemOrigin(item(), NOW)).toBe('Docs · received 5 min ago')
  })
  it('tells a unit (a subfolder) from a loose file', () => {
    expect(isUnit(item())).toBe(false)
    expect(isUnit(item({ node: { ...item().node, kind: 'folder' } }))).toBe(true)
  })
})

describe('relativeToFolder', () => {
  it('gives the listing parent of an expanded unit', () => {
    expect(relativeToFolder('/To sort/Holiday', '/To sort')).toBe('Holiday')
    expect(relativeToFolder('/To sort/Holiday/Day 1', '/To sort/')).toBe('Holiday/Day 1')
    expect(relativeToFolder('/Holiday', '/')).toBe('Holiday')
  })
})

describe('acceptable', () => {
  it('keeps the undecided items that have a suggestion', () => {
    const a = item({ suggestion: sug })
    const b = item({ node: { ...item().node, id: 'n2' }, suggestion: sug })
    const c = item({ node: { ...item().node, id: 'n3' } })
    expect(inboxKey(a)).toBe('s1/n1')
    expect(acceptable([a, b, c], new Set(['s1/n2']))).toEqual([a])
  })
  it('skips the items of read-only spaces', () => {
    expect(acceptable([item({ suggestion: sug, read_only: true })], new Set())).toEqual([])
  })
})

describe('landsInReceiving', () => {
  const folder = { space_id: 's1', path: '/To sort' }
  it('matches the folder and its subfolders of the same space', () => {
    expect(landsInReceiving({ spaceId: 's1', parentPath: '/To sort' }, folder)).toBe(true)
    expect(landsInReceiving({ spaceId: 's1', parentPath: '/To sort/Trip/2024' }, folder)).toBe(true)
  })
  it('rejects other spaces, siblings and lookalike names', () => {
    expect(landsInReceiving({ spaceId: 's2', parentPath: '/To sort' }, folder)).toBe(false)
    expect(landsInReceiving({ spaceId: 's1', parentPath: '/To sort 2' }, folder)).toBe(false)
    expect(landsInReceiving({ spaceId: 's1', parentPath: '/' }, folder)).toBe(false)
  })
  it('accepts everything of the space when the folder is its root', () => {
    expect(landsInReceiving({ spaceId: 's1', parentPath: '/a/b' }, { space_id: 's1', path: '/' })).toBe(true)
  })
})
