import { describe, expect, it } from 'vitest'
import { columnsFor, computeRange, rowCount, scrollTopToReveal, totalHeight, type GridGeometry } from './virtualRange'

const list = (count: number): GridGeometry => ({ count, columns: 1, rowHeight: 44, gap: 0 })
const grid = (count: number, columns: number): GridGeometry => ({ count, columns, rowHeight: 100, gap: 10 })

describe('columnsFor', () => {
  it('fits as many columns as the minimum width allows, at least one', () => {
    expect(columnsFor(1000, 184, 12)).toBe(5)
    expect(columnsFor(196, 184, 12)).toBe(1)
    expect(columnsFor(100, 184, 12)).toBe(1)
    expect(columnsFor(0, 184, 12)).toBe(1)
  })
  it('counts the gap like repeat(auto-fill, minmax(min, 1fr))', () => {
    // 2 columns need 2*184 + 12 = 380
    expect(columnsFor(379, 184, 12)).toBe(1)
    expect(columnsFor(380, 184, 12)).toBe(2)
  })
})

describe('geometry', () => {
  it('counts rows and the full height', () => {
    expect(rowCount(grid(0, 4))).toBe(0)
    expect(rowCount(grid(10, 4))).toBe(3)
    expect(totalHeight(grid(0, 4))).toBe(0)
    expect(totalHeight(grid(10, 4))).toBe(3 * 110 - 10)
    expect(totalHeight(list(10_000))).toBe(440_000)
  })
})

describe('computeRange', () => {
  it('renders the visible rows plus the overscan, and pads to the full height', () => {
    const g = list(10_000)
    const r = computeRange(g, 0, 440, 3)
    expect(r.start).toBe(0)
    expect(r.end).toBe(13) // 10 visible rows + 3
    expect(r.padTop).toBe(0)
    expect(r.padTop + r.padBottom + (r.end - r.start) * 44).toBe(totalHeight(g))
  })

  it('moves the window with the scroll position', () => {
    const g = list(10_000)
    const r = computeRange(g, 44 * 5000 + 10, 440, 3)
    expect(r.start).toBe(4997)
    expect(r.end).toBe(5014)
    expect(r.padTop).toBe(4997 * 44)
    expect(r.padTop + r.padBottom + (r.end - r.start) * 44).toBe(totalHeight(g))
  })

  it('works in rows of several columns, whole rows at a time', () => {
    const g = grid(1000, 4)
    const r = computeRange(g, 110 * 20, 330, 1)
    expect(r.startRow).toBe(19)
    expect(r.endRow).toBe(24)
    expect(r.start).toBe(19 * 4)
    expect(r.end).toBe(24 * 4)
    expect(r.padTop + r.padBottom + (r.endRow - r.startRow) * 110 - 10).toBe(totalHeight(g))
  })

  it('stops at the last, partial row', () => {
    const g = grid(10, 4)
    const r = computeRange(g, 1000, 300, 2)
    expect(r.end).toBe(10)
    expect(r.padBottom).toBe(0)
  })

  it('renders a few rows before the viewport is measured and none far beyond the content', () => {
    expect(computeRange(list(500), 0, 0, 3).end).toBe(3)
    const past = computeRange(list(10), 5000, 400, 3)
    expect(past.end - past.start).toBe(0)
    expect(past.padTop + past.padBottom).toBe(totalHeight(list(10)))
  })

  it('renders only the overscan of a grid still below the viewport', () => {
    const r = computeRange(list(1000), -2000, 400, 3)
    expect(r.end).toBe(0)
    const near = computeRange(list(1000), -420, 400, 3)
    expect(near.end).toBeGreaterThan(0)
    expect(near.end).toBeLessThanOrEqual(3)
  })

  it('has nothing to render for no items', () => {
    expect(computeRange(list(0), 0, 400, 3)).toEqual({ startRow: 0, endRow: 0, start: 0, end: 0, padTop: 0, padBottom: 0 })
  })

  it('follows a resize: more columns mean fewer rows for the same items', () => {
    const narrow = computeRange(grid(1000, 2), 0, 330, 0)
    const wide = computeRange(grid(1000, 5), 0, 330, 0)
    expect(narrow.end).toBe(2 * 3)
    expect(wide.end).toBe(5 * 3)
    expect(totalHeight(grid(1000, 5))).toBeLessThan(totalHeight(grid(1000, 2)))
  })
})

describe('scrollTopToReveal', () => {
  const g = list(1000)
  it('keeps the position when the row is already visible', () => {
    expect(scrollTopToReveal(g, 3, 0, 0, 440)).toBe(0)
  })
  it('scrolls down just enough to show a row below the viewport', () => {
    expect(scrollTopToReveal(g, 20, 0, 0, 440)).toBe(21 * 44 - 440)
  })
  it('scrolls up to a row above the viewport, below the sticky header', () => {
    expect(scrollTopToReveal(g, 5, 0, 1000, 440, 36)).toBe(5 * 44 - 36)
  })
  it('accounts for the top of the grid inside the scroller and the lead-in of the first row', () => {
    expect(scrollTopToReveal(g, 0, 80, 200, 440, 0, 40)).toBe(40)
    expect(scrollTopToReveal(g, 1, 80, 0, 100)).toBe(80 + 44 + 44 - 100)
  })
  it('never scrolls to a negative position', () => {
    expect(scrollTopToReveal(g, 0, 10, 100, 440, 36, 50)).toBe(0)
  })
})
