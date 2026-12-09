import { describe, expect, it } from 'vitest'
import type { FsNode } from '../api/types'
import { sortNodes } from './sorting'

let n = 0
function node(name: string, kind: 'file' | 'folder', size = 0, mtime = '2026-01-01T00:00:00Z'): FsNode {
  return { id: `id${n++}`, name, path: `/${name}`, kind, size, mtime, favorite: false }
}

const names = (list: FsNode[]) => list.map((x) => x.name)

const sample = [
  node('b.txt', 'file', 300, '2026-03-01T00:00:00Z'),
  node('Zeta', 'folder', 0, '2026-02-01T00:00:00Z'),
  node('a.txt', 'file', 100, '2026-05-01T00:00:00Z'),
  node('alpha', 'folder', 0, '2026-04-01T00:00:00Z'),
  node('c.txt', 'file', 200, '2026-01-01T00:00:00Z'),
]

describe('sortNodes', () => {
  it('puts folders first, then sorts by name (case-insensitive)', () => {
    expect(names(sortNodes(sample, 'name', 'asc'))).toEqual(['alpha', 'Zeta', 'a.txt', 'b.txt', 'c.txt'])
  })

  it('keeps folders first when descending', () => {
    expect(names(sortNodes(sample, 'name', 'desc'))).toEqual(['Zeta', 'alpha', 'c.txt', 'b.txt', 'a.txt'])
  })

  it('sorts files by size', () => {
    expect(names(sortNodes(sample, 'size', 'asc')).slice(2)).toEqual(['a.txt', 'c.txt', 'b.txt'])
    expect(names(sortNodes(sample, 'size', 'desc')).slice(2)).toEqual(['b.txt', 'c.txt', 'a.txt'])
  })

  it('sorts by modification date', () => {
    expect(names(sortNodes(sample, 'mtime', 'asc'))).toEqual(['Zeta', 'alpha', 'c.txt', 'b.txt', 'a.txt'])
    expect(names(sortNodes(sample, 'mtime', 'desc'))).toEqual(['alpha', 'Zeta', 'a.txt', 'b.txt', 'c.txt'])
  })

  it('orders numbers naturally', () => {
    const list = [node('file10', 'file'), node('file2', 'file'), node('file1', 'file')]
    expect(names(sortNodes(list, 'name', 'asc'))).toEqual(['file1', 'file2', 'file10'])
  })

  it('falls back to the name on ties and does not mutate the input', () => {
    const list = [node('b', 'file', 5), node('a', 'file', 5)]
    expect(names(sortNodes(list, 'size', 'desc'))).toEqual(['a', 'b'])
    expect(names(list)).toEqual(['b', 'a'])
  })

  it('sorts 5,000 entries quickly', () => {
    const big = Array.from({ length: 5000 }, (_, i) => node(`f${(i * 7919) % 5000}`, i % 10 === 0 ? 'folder' : 'file', i))
    const t = performance.now()
    const out = sortNodes(big, 'mtime', 'desc')
    expect(out).toHaveLength(5000)
    expect(performance.now() - t).toBeLessThan(1000)
  })
})
