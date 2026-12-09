import { describe, expect, it, vi } from 'vitest'
import { Pager, type PageParams, type PageResult } from './pager'

interface Item {
  id: string
}
const item = (id: string): Item => ({ id })

function scripted(pages: PageResult<Item>[]) {
  const calls: PageParams[] = []
  let n = 0
  const fetchPage = vi.fn((p: PageParams): Promise<PageResult<Item>> => {
    calls.push({ ...p })
    const page = pages[n++]
    return page ? Promise.resolve(page) : Promise.reject(new Error('no more pages'))
  })
  return { fetchPage, calls }
}

describe('Pager', () => {
  it('walks the cursors until the last page', async () => {
    const { fetchPage, calls } = scripted([
      { items: [item('a'), item('b')], next_cursor: 'c1' },
      { items: [item('c')], next_cursor: null },
    ])
    const changes = vi.fn()
    const p = new Pager(fetchPage, (t) => t.id, changes)
    await p.loadNext()
    expect(p.items.map((i) => i.id)).toEqual(['a', 'b'])
    expect(p.done).toBe(false)
    await p.loadNext()
    expect(p.items.map((i) => i.id)).toEqual(['a', 'b', 'c'])
    expect(p.done).toBe(true)
    await p.loadNext() // nothing left: no request
    expect(fetchPage).toHaveBeenCalledTimes(2)
    expect(calls).toEqual([{}, { cursor: 'c1' }])
    expect(changes).toHaveBeenCalledTimes(2)
  })

  it('shares one request between concurrent calls', async () => {
    const { fetchPage } = scripted([{ items: [item('a')], next_cursor: null }])
    const p = new Pager(fetchPage, (t) => t.id)
    await Promise.all([p.loadNext(), p.loadNext(), p.loadNext()])
    expect(fetchPage).toHaveBeenCalledTimes(1)
  })

  it('produces a new array for every page, so that the owner can detect the change', async () => {
    const { fetchPage } = scripted([
      { items: [item('a')], next_cursor: 'x' },
      { items: [item('b')], next_cursor: null },
    ])
    const p = new Pager(fetchPage, (t) => t.id)
    await p.loadNext()
    const first = p.items
    await p.loadNext()
    expect(p.items).not.toBe(first)
    expect(first).toHaveLength(1)
  })

  it('drops duplicates that a page repeats', async () => {
    const { fetchPage } = scripted([
      { items: [item('a'), item('b')], next_cursor: 'x' },
      { items: [item('b'), item('c')], next_cursor: null },
    ])
    const p = new Pager(fetchPage, (t) => t.id)
    await p.loadNext()
    await p.loadNext()
    expect(p.items.map((i) => i.id)).toEqual(['a', 'b', 'c'])
  })

  it('starts from a date after reset(before), and uses the cursor from then on', async () => {
    const { fetchPage, calls } = scripted([
      { items: [item('a')], next_cursor: 'c1' },
      { items: [item('z')], next_cursor: 'c2' },
      { items: [item('y')], next_cursor: null },
    ])
    const p = new Pager(fetchPage, (t) => t.id)
    await p.loadNext()
    p.reset('2026-01-01T00:00:00Z')
    expect(p.items.map((i) => i.id)).toEqual(['a']) // kept until the first page of the new list arrives
    await p.loadNext()
    expect(p.items.map((i) => i.id)).toEqual(['z'])
    await p.loadNext()
    expect(p.items.map((i) => i.id)).toEqual(['z', 'y'])
    expect(calls).toEqual([{}, { before: '2026-01-01T00:00:00Z' }, { cursor: 'c2' }])
  })

  it('ignores the answer of a request that a reset made obsolete', async () => {
    let resolveOld: (r: PageResult<Item>) => void = () => {}
    const fetchPage = vi
      .fn<(p: PageParams) => Promise<PageResult<Item>>>()
      .mockImplementationOnce(() => new Promise((r) => (resolveOld = r)))
      .mockImplementationOnce(() => Promise.resolve({ items: [item('new')], next_cursor: null }))
    const p = new Pager(fetchPage, (t) => t.id)
    const old = p.loadNext()
    p.reset('2020-01-01T00:00:00Z')
    await p.loadNext()
    resolveOld({ items: [item('old')], next_cursor: 'late' })
    await old
    expect(p.items.map((i) => i.id)).toEqual(['new'])
    expect(p.done).toBe(true)
  })

  it('keeps local edits when the next page is appended', async () => {
    const { fetchPage } = scripted([
      { items: [item('a'), item('b')], next_cursor: 'x' },
      { items: [item('c')], next_cursor: null },
    ])
    const changes = vi.fn()
    const p = new Pager(fetchPage, (t) => t.id, changes)
    await p.loadNext()
    p.update((items) => items.filter((i) => i.id !== 'a'))
    expect(changes).toHaveBeenCalledTimes(2)
    await p.loadNext()
    expect(p.items.map((i) => i.id)).toEqual(['b', 'c'])
  })

  it('records an error without rejecting, and retries from the same cursor', async () => {
    const calls: PageParams[] = []
    const fetchPage = vi
      .fn<(p: PageParams) => Promise<PageResult<Item>>>()
      .mockImplementationOnce((p) => (calls.push({ ...p }), Promise.resolve({ items: [item('a')], next_cursor: 'c1' })))
      .mockImplementationOnce((p) => (calls.push({ ...p }), Promise.reject(new Error('offline'))))
      .mockImplementationOnce((p) => (calls.push({ ...p }), Promise.resolve({ items: [item('b')], next_cursor: null })))
    const p = new Pager(fetchPage, (t) => t.id)
    await p.loadNext()
    await p.loadNext()
    expect(p.error).toBeInstanceOf(Error)
    expect(p.loading).toBe(false)
    expect(p.items.map((i) => i.id)).toEqual(['a'])
    await p.loadNext()
    expect(p.error).toBeNull()
    expect(p.items.map((i) => i.id)).toEqual(['a', 'b'])
    expect(calls).toEqual([{}, { cursor: 'c1' }, { cursor: 'c1' }])
  })
})
