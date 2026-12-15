import { describe, expect, it } from 'vitest'
import type { DuplicateGroup, DuplicateMember } from '../api/duplicates'
import {
  batchPreviewText,
  canArchive,
  choiceOf,
  choiceSummary,
  trashButtonLabel,
  trashesAll,
  dimensionsText,
  groupMeta,
  groupName,
  headerLine,
  initialKeep,
  keepOnly,
  memberKey,
  needsTrashConfirmation,
  newGroupsMessage,  reclaimableText,
  toggleKeep,
  TRASH_CONFIRM_ABOVE,
} from './duplicates'

function member(id: string, over: Partial<DuplicateMember> = {}): DuplicateMember {
  return {
    space_id: 's1', space_name: 'Photos', id, name: `${id}.jpg`, path: `/${id}.jpg`, size: 1024 * 1024, mtime: '2026-01-01T00:00:00Z',
    width: 4000, height: 3000, taken_at: null, camera: null, has_gps: false, media: null, favorite: false, albums: 0,
    suggested: false, reason: null, ...over,
  }
}

function group(over: Partial<DuplicateGroup> = {}): DuplicateGroup {
  return {
    id: 'e-1', kind: 'exact', class: 'photos', size: 1024 * 1024, reclaimable_bytes: 2 * 1024 * 1024, similarity: null, suggested_id: 'b',
    members: [member('a'), member('b', { suggested: true, reason: 'Oldest' }), member('c', { space_id: 's2' })], ...over,
  }
}

describe('selection', () => {
  it('pre-selects the suggested original', () => {
    expect([...initialKeep(group())]).toEqual(['s1/b'])
    const none = group({ members: [member('a'), member('b')] })
    expect([...initialKeep(none)]).toEqual(['s1/a'])
  })

  it('allows deselecting the last kept file: nothing is kept then', () => {
    const one = new Set(['s1/b'])
    expect([...toggleKeep(one, 's1/b')]).toEqual([])
    const two = toggleKeep(one, 's1/a')
    expect([...two].sort()).toEqual(['s1/a', 's1/b'])
    expect([...toggleKeep(two, 's1/b')]).toEqual(['s1/a'])
    expect([...toggleKeep(new Set(), 's1/a')]).toEqual(['s1/a'])
  })

  it('does not mutate the selection it is given', () => {
    const before = new Set(['s1/a', 's1/b'])
    toggleKeep(before, 's1/a')
    expect([...before]).toEqual(['s1/a', 's1/b'])
  })

  it('keepOnly selects a single file', () => {
    expect([...keepOnly('s2/c')]).toEqual(['s2/c'])
  })

  it('keys members by space and node', () => {
    expect(memberKey(member('x', { space_id: 's9' }))).toBe('s9/x')
  })
})

describe('choice', () => {
  it('lists what goes to the trash and how much it frees', () => {
    const c = choiceOf(group(), initialKeep(group()))
    expect(c.kept.map((m) => m.id)).toEqual(['b'])
    expect(c.discarded.map((m) => m.id)).toEqual(['a', 'c'])
    expect(c.bytes).toBe(2 * 1024 * 1024)
    expect(choiceSummary(c)).toBe('1 kept · 2 copies to the trash · 2.0 MB can be freed')
  })

  it('says so when everything is kept', () => {
    const g = group()
    const c = choiceOf(g, new Set(g.members.map(memberKey)))
    expect(c.discarded).toHaveLength(0)
    expect(choiceSummary(c)).toBe('Everything is kept: nothing goes to the trash.')
  })

  it('uses the singular', () => {
    const g = group({ members: [member('a'), member('b', { suggested: true })] })
    expect(choiceSummary(choiceOf(g, initialKeep(g)))).toBe('1 kept · 1 copy to the trash · 1.0 MB can be freed')
  })
})

describe('reclaimable space formatting', () => {
  it('formats what can be freed', () => {
    expect(reclaimableText(Math.round(4.2 * 1024 ** 3))).toBe('4.2 GB can be freed')
    expect(reclaimableText(0)).toBe('Nothing to free')
  })

  it('builds the header line', () => {
    const s = { groups: 37, exact_groups: 29, similar_groups: 8, reclaimable_bytes: Math.round(4.2 * 1024 ** 3), similar_bytes: 0, pending_fingerprints: 0, working: false, updated_at: null }
    expect(headerLine(s)).toBe('37 groups · 4.2 GB can be freed')
    expect(headerLine({ ...s, groups: 1 })).toMatch(/^1 group · /)
    expect(headerLine({ ...s, groups: 0 })).toBe('No duplicates found')
  })

  it('describes the batch preview', () => {
    expect(batchPreviewText({ groups: 29, files: 31, bytes: 1024 ** 3 })).toBe(
      'Keep the suggested original of 29 exact groups and move 31 copies (1.0 GB) to the trash.',
    )
    expect(batchPreviewText({ groups: 1, files: 1, bytes: 2048 })).toContain('1 exact group and move 1 copy')
  })
})

describe('group display', () => {
  it('names a group after its suggested original', () => {
    expect(groupName(group())).toBe('b.jpg')
  })
  it('summarises copies and spaces', () => {
    expect(groupMeta(group())).toBe('3 copies · 2 spaces')
    expect(groupMeta(group({ kind: 'similar', members: [member('a'), member('b')] }))).toBe('2 versions · Photos')
  })
  it('formats dimensions', () => {
    expect(dimensionsText({ width: 4032, height: 3024 })).toBe('4032 × 3024')
    expect(dimensionsText({ width: null, height: null })).toBe('—')
  })
  it('archives only photo groups', () => {
    expect(canArchive(group())).toBe(true)
    expect(canArchive(group({ class: 'documents' }))).toBe(false)
  })
})

describe('newGroupsMessage', () => {
  it('announces only growth after a first look', () => {
    expect(newGroupsMessage(null, 5)).toBeNull()
    expect(newGroupsMessage(5, 5)).toBeNull()
    expect(newGroupsMessage(5, 3)).toBeNull()
    expect(newGroupsMessage(5, 6)).toBe('1 new duplicate group found')
    expect(newGroupsMessage(5, 9)).toBe('4 new duplicate groups found')
  })
})

describe('needsTrashConfirmation', () => {
  it('asks for every similar group and for many files', () => {
    expect(needsTrashConfirmation({ kind: 'similar' }, 1)).toBe(true)
    expect(needsTrashConfirmation({ kind: 'exact' }, 1)).toBe(false)
    expect(needsTrashConfirmation({ kind: 'exact' }, TRASH_CONFIRM_ABOVE)).toBe(false)
    expect(needsTrashConfirmation({ kind: 'exact' }, TRASH_CONFIRM_ABOVE + 1)).toBe(true)
    expect(needsTrashConfirmation({ kind: 'similar' }, 0)).toBe(false)
  })
})

describe('trashing every copy', () => {
  it('is a choice that keeps nothing', () => {
    const g = group()
    const none = choiceOf(g, new Set())
    expect(none.kept).toHaveLength(0)
    expect(none.discarded).toHaveLength(3)
    expect(trashesAll(none)).toBe(true)
    expect(trashesAll(choiceOf(g, initialKeep(g)))).toBe(false)
    expect(trashesAll(choiceOf(g, new Set(g.members.map(memberKey))))).toBe(false)
  })

  it('has its own summary and button labels', () => {
    const g = group()
    const none = choiceOf(g, new Set())
    expect(choiceSummary(none)).toBe('No copy kept · 3 copies to the trash · 3.0 MB can be freed')
    expect(trashButtonLabel(none)).toBe('Move all 3 copies to the trash')
    expect(trashButtonLabel(choiceOf(g, initialKeep(g)))).toBe('Send 2 to the trash')
    expect(trashButtonLabel(choiceOf(g, new Set(g.members.map(memberKey))))).toBe('Nothing to trash')
  })

  it('always asks for a confirmation', () => {
    expect(needsTrashConfirmation({ kind: 'exact' }, 2, 0)).toBe(true)
    expect(needsTrashConfirmation({ kind: 'exact' }, 2, 1)).toBe(false)
    expect(needsTrashConfirmation({ kind: 'exact' }, 0, 0)).toBe(false)
  })
})
