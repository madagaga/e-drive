import { describe, expect, it } from 'vitest'
import { moveVertical, type NavSection } from './gridNav'

describe('moveVertical in a list', () => {
  const list: NavSection[] = [{ start: 0, count: 100, columns: 1 }]
  it('moves one item, and stops at both ends', () => {
    expect(moveVertical(list, 5, 1)).toBe(6)
    expect(moveVertical(list, 5, -1)).toBe(4)
    expect(moveVertical(list, 99, 1)).toBe(99)
    expect(moveVertical(list, 0, -1)).toBe(0)
  })
  it('pages by several rows and stops at the end', () => {
    expect(moveVertical(list, 5, 1, 10)).toBe(15)
    expect(moveVertical(list, 95, 1, 10)).toBe(99)
    expect(moveVertical(list, 3, -1, 10)).toBe(0)
  })
  it('starts from the first item without a focus', () => {
    expect(moveVertical(list, -1, 1)).toBe(0)
    expect(moveVertical(list, -1, -1)).toBe(0)
  })
})

describe('moveVertical in a grid', () => {
  const grid: NavSection[] = [{ start: 0, count: 10, columns: 4 }]
  it('keeps the column and clamps into a partial last row', () => {
    expect(moveVertical(grid, 1, 1)).toBe(5)
    expect(moveVertical(grid, 5, 1)).toBe(9)
    expect(moveVertical(grid, 6, 1)).toBe(9) // column 2 does not exist in the last row
    expect(moveVertical(grid, 9, 1)).toBe(9)
    expect(moveVertical(grid, 9, -1)).toBe(5)
    expect(moveVertical(grid, 2, -1)).toBe(2)
  })
})

describe('moveVertical across sections', () => {
  // 5 folders in 3 columns (rows of 3 and 2), then 8 files in 4 columns.
  const sections: NavSection[] = [
    { start: 0, count: 5, columns: 3 },
    { start: 5, count: 8, columns: 4 },
  ]
  it('goes from the last folder row to the files at the same horizontal position', () => {
    expect(moveVertical(sections, 3, 1)).toBe(5) // folder column 0 of 3 -> file column 0 of 4
    expect(moveVertical(sections, 4, 1)).toBe(5 + 2) // centre 0.5 -> file column 2
  })
  it('goes back up to the last folder row', () => {
    expect(moveVertical(sections, 5, -1)).toBe(3)
    expect(moveVertical(sections, 8, -1)).toBe(4)
  })
  it('does not go past the first or last row overall', () => {
    expect(moveVertical(sections, 0, -1)).toBe(0)
    expect(moveVertical(sections, 12, 1)).toBe(12)
  })
  it('skips an empty section', () => {
    const s: NavSection[] = [
      { start: 0, count: 0, columns: 3 },
      { start: 0, count: 4, columns: 2 },
    ]
    expect(moveVertical(s, 1, 1)).toBe(3)
  })
})
