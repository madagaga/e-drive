import { describe, expect, it } from 'vitest'
import {
  applyClick,
  emptySelection,
  focusOnly,
  moveFocus,
  prune,
  selectAll,
  type Selection,
} from './selection'

const order = ['a', 'b', 'c', 'd', 'e']
const ids = (s: Selection) => [...s.ids].sort()

describe('applyClick', () => {
  it('plain click selects only that item', () => {
    let s = applyClick(emptySelection, order, 'b')
    s = applyClick(s, order, 'c')
    expect(ids(s)).toEqual(['c'])
    expect(s.anchor).toBe('c')
    expect(s.focus).toBe('c')
  })

  it('ctrl click toggles without touching the others', () => {
    let s = applyClick(emptySelection, order, 'a')
    s = applyClick(s, order, 'c', { ctrl: true })
    expect(ids(s)).toEqual(['a', 'c'])
    s = applyClick(s, order, 'a', { ctrl: true })
    expect(ids(s)).toEqual(['c'])
  })

  it('shift click selects the range from the anchor, in both directions', () => {
    let s = applyClick(emptySelection, order, 'b')
    s = applyClick(s, order, 'd', { shift: true })
    expect(ids(s)).toEqual(['b', 'c', 'd'])
    expect(s.anchor).toBe('b')
    s = applyClick(s, order, 'a', { shift: true })
    expect(ids(s)).toEqual(['a', 'b'])
  })

  it('ctrl+shift click adds the range to the existing selection', () => {
    let s = applyClick(emptySelection, order, 'a')
    s = applyClick(s, order, 'c', { ctrl: true }) // anchor c
    s = applyClick(s, order, 'e', { ctrl: true, shift: true })
    expect(ids(s)).toEqual(['a', 'c', 'd', 'e'])
  })

  it('shift click without anchor behaves like a plain click', () => {
    const s = applyClick(emptySelection, order, 'c', { shift: true })
    expect(ids(s)).toEqual(['c'])
  })

  it('never mutates the previous selection', () => {
    const s1 = applyClick(emptySelection, order, 'a')
    const s2 = applyClick(s1, order, 'b', { ctrl: true })
    expect(ids(s1)).toEqual(['a'])
    expect(ids(s2)).toEqual(['a', 'b'])
  })
})

describe('keyboard helpers', () => {
  it('selectAll selects every id', () => {
    expect(ids(selectAll(order))).toEqual(order)
  })

  it('moveFocus replaces the selection, or extends it with shift', () => {
    let s = applyClick(emptySelection, order, 'b')
    s = moveFocus(s, order, 'c', false)
    expect(ids(s)).toEqual(['c'])
    s = moveFocus(s, order, 'e', true)
    expect(ids(s)).toEqual(['c', 'd', 'e'])
    expect(s.focus).toBe('e')
    s = moveFocus(s, order, 'd', true)
    expect(ids(s)).toEqual(['c', 'd'])
  })

  it('focusOnly keeps the selection', () => {
    const s = focusOnly(applyClick(emptySelection, order, 'a'), 'd')
    expect(ids(s)).toEqual(['a'])
    expect(s.focus).toBe('d')
  })
})

describe('prune', () => {
  it('drops ids that disappeared and keeps the same object when nothing changed', () => {
    const s = selectAll(order)
    expect(prune(s, new Set(order))).toBe(s)
    const p = prune(s, new Set(['a', 'b']))
    expect(ids(p)).toEqual(['a', 'b'])
    expect(p.focus).toBeNull()
  })
})

describe('large folders', () => {
  it('handles a 5,000 item range quickly', () => {
    const big = Array.from({ length: 5000 }, (_, i) => `id${i}`)
    const t = performance.now()
    let s = applyClick(emptySelection, big, 'id0')
    s = applyClick(s, big, 'id4999', { shift: true })
    expect(s.ids.size).toBe(5000)
    expect(performance.now() - t).toBeLessThan(500)
  })
})
