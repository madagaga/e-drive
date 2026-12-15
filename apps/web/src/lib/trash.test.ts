import { describe, expect, it } from 'vitest'
import { afterBatch, appendUnique, chunk, pruneSelection, skippedNames, toggleAll, toggleSelected, toRefs, trashKey } from './trash'

const e = (space: string, id: string) => ({ space_id: space, id })

describe('chunk', () => {
  it('splits into chunks of at most the size', () => {
    expect(chunk([1, 2, 3, 4, 5], 2)).toEqual([[1, 2], [3, 4], [5]])
    expect(chunk([], 2)).toEqual([])
  })
  it('defaults to the server limit', () => {
    const parts = chunk(Array.from({ length: 12000 }, (_, i) => i))
    expect(parts.map((p) => p.length)).toEqual([5000, 5000, 2000])
  })
})

describe('keys and refs', () => {
  it('tells apart the same id in two spaces', () => {
    expect(trashKey(e('a', '1'))).not.toBe(trashKey(e('b', '1')))
  })
  it('builds the refs of the API', () => {
    expect(toRefs([e('a', '1')])).toEqual([{ space_id: 'a', trash_id: '1' }])
  })
})

describe('selection', () => {
  it('toggles without mutating', () => {
    const s = new Set(['a/1'])
    expect([...toggleSelected(s, 'a/2')].sort()).toEqual(['a/1', 'a/2'])
    expect([...toggleSelected(s, 'a/1')]).toEqual([])
    expect([...s]).toEqual(['a/1'])
  })
  it('selects all, then none', () => {
    const items = [e('a', '1'), e('b', '2')]
    const all = toggleAll(items, new Set())
    expect(all.size).toBe(2)
    expect(toggleAll(items, all).size).toBe(0)
    expect(toggleAll(items, new Set(['a/1'])).size).toBe(2)
    expect(toggleAll([], new Set()).size).toBe(0)
  })
  it('drops what is not listed any more', () => {
    expect([...pruneSelection([e('a', '1')], new Set(['a/1', 'a/2']))]).toEqual(['a/1'])
  })
})

describe('afterBatch', () => {
  it('removes the processed items and keeps the failed ones', () => {
    const items = [e('a', '1'), e('a', '2'), e('b', '3')]
    const left = afterBatch(items, [items[0]!, items[1]!], [{ space_id: 'a', trash_id: '2' }])
    expect(left.map(trashKey)).toEqual(['a/2', 'b/3'])
  })
})

describe('appendUnique and skippedNames', () => {
  it('does not repeat an item', () => {
    expect(appendUnique([e('a', '1')], [e('a', '1'), e('a', '2')]).map(trashKey)).toEqual(['a/1', 'a/2'])
  })
  it('lists the skipped spaces', () => {
    expect(skippedNames([{ name: 'Photos' }, { name: 'Docs' }])).toBe('Photos, Docs')
  })
})