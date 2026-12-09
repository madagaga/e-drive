import { describe, expect, it } from 'vitest'
import {
  TILE_GAP,
  aspectOf,
  beforeParam,
  buildLayout,
  dayKey,
  dayLabel,
  findBlock,
  firstIndexInMonth,
  itemAt,
  justifyRows,
  monthLabel,
  rowHeightFor,
  rowY,
  scrubEntries,
  sectionAtTop,
  sectionOfItem,
  sectionTop,
  stickyAt,
  visibleRange,
  type PhotoLike,
} from './photoLayout'

const at = (y: number, mo: number, d: number, h = 12, min = 0): Date => new Date(y, mo - 1, d, h, min, 0)
const photo = (when: Date, width: number | null = 400, height: number | null = 300): PhotoLike => ({
  taken_at: when.toISOString(),
  width,
  height,
})

describe('dates', () => {
  const now = at(2026, 12, 7, 15)

  it('labels today, yesterday and older days', () => {
    expect(dayLabel(at(2026, 12, 7, 1), now)).toBe('Today')
    expect(dayLabel(at(2026, 12, 6, 23), now)).toBe('Yesterday')
    expect(dayLabel(at(2026, 12, 5), now)).toBe('Saturday 5 December 2026')
    expect(dayLabel(at(2025, 1, 31), now)).toBe('Friday 31 January 2025')
  })

  it('knows yesterday across a month boundary', () => {
    expect(dayLabel(at(2026, 11, 30), at(2026, 12, 1, 8))).toBe('Yesterday')
  })

  it('formats keys and month labels', () => {
    expect(dayKey(at(2026, 3, 4))).toBe('2026-03-04')
    expect(monthLabel(2026, 12)).toBe('December 2026')
  })

  it('computes the before parameter that lands on a month', () => {
    // the 1st of the next month, local time
    expect(new Date(beforeParam(2026, 12)).getTime()).toBe(new Date(2027, 0, 1).getTime())
    expect(new Date(beforeParam(2026, 3)).getTime()).toBe(new Date(2026, 3, 1).getTime())
  })
})

describe('aspectOf', () => {
  it('falls back to a square when the size is unknown', () => {
    expect(aspectOf({ width: null, height: null })).toBe(1)
    expect(aspectOf({ width: 100, height: 0 })).toBe(1)
  })
  it('clamps extreme ratios', () => {
    expect(aspectOf({ width: 4000, height: 100 })).toBe(3)
    expect(aspectOf({ width: 100, height: 4000 })).toBe(0.5)
    expect(aspectOf({ width: 400, height: 300 })).toBeCloseTo(4 / 3)
  })
})

describe('justifyRows', () => {
  const W = 1000
  const H = 200

  it('fills full rows exactly and keeps every tile in order', () => {
    const aspects = [1.5, 0.75, 1.33, 1.78, 1, 1.5, 1.5, 0.75, 1.2, 1.33, 1.78, 1]
    const rows = justifyRows(aspects, 0, aspects.length, W, H)
    let next = 0
    for (const [k, r] of rows.entries()) {
      expect(r.first).toBe(next)
      next += r.ws.length
      const last = r.ws.length - 1
      const isLastRow = k === rows.length - 1
      if (!isLastRow) expect((r.xs[last] as number) + (r.ws[last] as number)).toBe(W)
      for (let t = 1; t <= last; t++) expect(r.xs[t]).toBe((r.xs[t - 1] as number) + (r.ws[t - 1] as number) + TILE_GAP)
      // rows are scaled, not distorted: tile height stays near the target
      if (!isLastRow) expect(r.h).toBeGreaterThan(H * 0.55)
      if (!isLastRow) expect(r.h).toBeLessThan(H * 1.8)
    }
    expect(next).toBe(aspects.length)
  })

  it('keeps the target height for a last row that does not fill the width, left-aligned', () => {
    const rows = justifyRows([1, 1], 0, 2, W, H)
    expect(rows).toHaveLength(1)
    expect(rows[0]?.h).toBe(H)
    expect(rows[0]?.xs[0]).toBe(0)
    expect(rows[0]?.ws).toEqual([200, 200])
  })

  it('puts a single very wide photo alone on a row scaled to the width', () => {
    const rows = justifyRows([3, 1], 0, 2, 400, H)
    expect(rows[0]?.ws).toHaveLength(1)
    expect(rows[0]?.ws[0]).toBe(400)
    expect(rows[0]?.h).toBe(Math.round(400 / 3))
  })

  it('drops the overflowing tile when that keeps the row closer to the target height', () => {
    // 3 + 1 tiles: with the 4th the row would be squeezed to ~0.52 of the target; without it, stretched by ~1.2
    const rows = justifyRows([1.5, 1.5, 1.5, 1.5], 0, 4, 780, 200, 4)
    expect(rows[0]?.ws).toHaveLength(3)
    expect(rows[1]?.first).toBe(3)
  })

  it('handles a sub-range and empty input', () => {
    expect(justifyRows([1, 1, 1], 1, 1, W, H)).toEqual([])
    expect(justifyRows([1, 1, 1], 1, 3, W, H)[0]?.first).toBe(1)
  })
})

describe('buildLayout', () => {
  const now = at(2026, 12, 7, 15)
  // Newest first: 2 today, 1 yesterday, 3 on 20 Nov, 1 on 5 Oct 2025.
  const items = [
    photo(at(2026, 12, 7, 14)),
    photo(at(2026, 12, 7, 9)),
    photo(at(2026, 12, 6, 20)),
    photo(at(2026, 11, 20, 18)),
    photo(at(2026, 11, 20, 12)),
    photo(at(2026, 11, 20, 8)),
    photo(at(2025, 10, 5, 8)),
  ]

  it('groups by local day with month separators and day counts', () => {
    const l = buildLayout(items, { width: 800, rowHeight: 200, now, complete: true })
    expect(l.sections.map((s) => [s.label, s.start, s.end, s.count])).toEqual([
      ['Today', 0, 2, 2],
      ['Yesterday', 2, 3, 1],
      ['Friday 20 November 2026', 3, 6, 3],
      ['Sunday 5 October 2025', 6, 7, 1],
    ])
    const months = l.blocks.filter((b) => b.kind === 'month').map((b) => (b.kind === 'month' ? b.label : ''))
    expect(months).toEqual(['December 2026', 'November 2026', 'October 2025'])
    // November starts its own month separator, Yesterday does not
    expect(l.sections.map((s) => s.monthY >= 0)).toEqual([true, false, true, true])
  })

  it('does not count the last day while more photos may come', () => {
    const l = buildLayout(items, { width: 800, rowHeight: 200, now, complete: false })
    expect(l.sections.at(-1)?.count).toBeNull()
    expect(l.sections[0]?.count).toBe(2)
  })

  it('stacks blocks without overlap and covers every photo exactly once', () => {
    const l = buildLayout(items, { width: 800, rowHeight: 200, now })
    let y = 0
    for (const b of l.blocks) {
      expect(b.y).toBeGreaterThanOrEqual(y)
      y = b.y + b.h
    }
    expect(l.height).toBeGreaterThanOrEqual(y)
    const seen = l.rows.flatMap((r) => r.tiles.map((t) => t.i))
    expect(seen).toEqual([0, 1, 2, 3, 4, 5, 6])
    for (const r of l.rows) for (const t of r.tiles) expect(t.x + t.w).toBeLessThanOrEqual(800)
  })

  it('is empty without items or width', () => {
    expect(buildLayout([], { width: 800, rowHeight: 200 }).height).toBe(0)
    expect(buildLayout(items, { width: 0, rowHeight: 200 }).blocks).toEqual([])
  })

  it('uses a square when the size is unknown', () => {
    const l = buildLayout([photo(now, null, null)], { width: 800, rowHeight: 200, now })
    expect(l.rows[0]?.tiles[0]?.w).toBe(200)
  })

  it('locates photos and sections', () => {
    const l = buildLayout(items, { width: 800, rowHeight: 200, now })
    expect(sectionOfItem(l, 0)).toBe(0)
    expect(sectionOfItem(l, 1)).toBe(0)
    expect(sectionOfItem(l, 4)).toBe(2)
    expect(sectionOfItem(l, 6)).toBe(3)
    expect(rowY(l, 0)).toBe(l.rows[0]?.y)
    expect(sectionTop(l, 0)).toBe(0) // first section starts with its month separator
    expect(sectionTop(l, 2)).toBe(l.sections[1]?.y) // Yesterday: no month separator
    expect(sectionTop(l, 3)).toBe(l.sections[2]?.monthY)
    expect(itemAt(l, 0)).toBe(0)
    expect(itemAt(l, l.rows[2]?.y ?? 0)).toBe(l.rows[2]?.first)
  })
})

describe('virtual window', () => {
  // 1000 photos, one per hour: a few days of rows
  const items = Array.from({ length: 1000 }, (_, i) => photo(new Date(2026, 11, 7, 12 - i)))
  const l = buildLayout(items, { width: 900, rowHeight: 200, now: at(2026, 12, 7) })

  it('finds the block that contains a y', () => {
    for (const y of [0, 1, 500, 12345, l.height - 1]) {
      const b = l.blocks[findBlock(l.blocks, y)]
      expect(b).toBeDefined()
      expect((b?.y ?? 0) <= y).toBe(true)
      const next = l.blocks[findBlock(l.blocks, y) + 1]
      if (next) expect(next.y > y).toBe(true)
    }
    expect(findBlock([], 10)).toBe(-1)
  })

  it('renders only the blocks near the viewport', () => {
    const { first, last } = visibleRange(l.blocks, 5000, 800, 400)
    const count = last - first + 1
    expect(count).toBeGreaterThan(0)
    expect(count).toBeLessThan(40)
    expect((l.blocks[first]?.y ?? 0) <= 4600).toBe(true)
    const lb = l.blocks[last]
    expect((lb?.y ?? 0) <= 6200 && (lb?.y ?? 0) + (lb?.h ?? 0) >= 6200 - 1).toBe(true)
    // every block that intersects the viewport is inside the range
    for (const [i, b] of l.blocks.entries()) {
      if (b.y + b.h > 5000 && b.y < 5800) expect(i >= first && i <= last).toBe(true)
    }
  })

  it('clamps at both ends and handles an empty list', () => {
    expect(visibleRange(l.blocks, -100, 800, 400).first).toBe(0)
    expect(visibleRange(l.blocks, l.height + 5000, 800, 400).last).toBe(l.blocks.length - 1)
    expect(visibleRange([], 0, 800, 400)).toEqual({ first: 0, last: -1 })
  })
})

describe('stickyAt', () => {
  const now = at(2026, 12, 7, 15)
  const items = Array.from({ length: 40 }, (_, i) => photo(at(2026, 12, 7 - Math.floor(i / 8), 20 - (i % 8))))
  const l = buildLayout(items, { width: 800, rowHeight: 200, now, complete: true })

  it('is hidden until the first day header has left the viewport', () => {
    expect(stickyAt(l, 0)).toBeNull()
    expect(stickyAt(l, l.sections[0]?.y ?? 0)).toBeNull()
  })

  it('shows the day under the top edge', () => {
    const s1 = l.sections[1]
    const t = (s1?.y ?? 0) + 1
    expect(stickyAt(l, t)?.label).toBe('Yesterday')
    expect(stickyAt(l, t)?.sec).toBe(1)
    expect(stickyAt(l, t)?.count).toBe(8)
  })

  it('is pushed away by the next header', () => {
    const next = l.sections[2]
    const nextTop = next?.monthY !== undefined && next.monthY >= 0 ? next.monthY : (next?.y ?? 0)
    const st = stickyAt(l, nextTop - 10)
    expect(st?.sec).toBe(1)
    expect(st?.offset).toBeLessThan(0)
    expect(stickyAt(l, nextTop - 1000)?.offset).toBe(0)
  })
})

describe('months', () => {
  // newest first
  const items = [photo(at(2026, 12, 7)), photo(at(2026, 12, 1, 0, 30)), photo(at(2026, 10, 20)), photo(at(2025, 2, 3))]

  it('finds the newest loaded photo of a month', () => {
    expect(firstIndexInMonth(items, 2026, 12)).toBe(0)
    expect(firstIndexInMonth(items, 2026, 10)).toBe(2)
    expect(firstIndexInMonth(items, 2025, 2)).toBe(3)
    expect(firstIndexInMonth(items, 2026, 11)).toBe(-1)
    expect(firstIndexInMonth(items, 2027, 1)).toBe(-1)
    expect(firstIndexInMonth([], 2026, 1)).toBe(-1)
  })

  it('builds the scrubber, expanding one year', () => {
    const months = [
      { year: 2026, month: 12, count: 3 },
      { year: 2026, month: 10, count: 2 },
      { year: 2025, month: 2, count: 5 },
    ]
    expect(scrubEntries(months, null)).toEqual([
      { kind: 'year', year: 2026, month: 12, count: 5 },
      { kind: 'year', year: 2025, month: 2, count: 5 },
    ])
    expect(scrubEntries(months, 2026).map((e) => `${e.kind}:${e.year}-${e.month}`)).toEqual([
      'year:2026-12',
      'month:2026-12',
      'month:2026-10',
      'year:2025-2',
    ])
    expect(scrubEntries([], 2026)).toEqual([])
  })
})

describe('zoom', () => {
  it('has three increasing densities, shorter on narrow screens', () => {
    const d = (['small', 'medium', 'large'] as const).map((z) => rowHeightFor(z, false))
    const n = (['small', 'medium', 'large'] as const).map((z) => rowHeightFor(z, true))
    expect(d).toEqual([120, 200, 300])
    expect(n).toEqual([80, 120, 180])
  })
})

describe('20,000 photos', () => {
  it('lays out quickly', () => {
    const items = Array.from({ length: 20000 }, (_, i) => photo(new Date(2020, 0, 1, 0, 0, 0, 0 - i * 3_600_000 * 0.7), 3000 + (i % 7) * 100, 2000))
    const t0 = performance.now()
    const l = buildLayout(items, { width: 1200, rowHeight: 200, now: new Date() })
    const first = performance.now() - t0
    const t1 = performance.now()
    buildLayout(items, { width: 1100, rowHeight: 200, now: new Date() }) // dates are cached now
    const again = performance.now() - t1
    expect(l.rows.reduce((n, r) => n + r.tiles.length, 0)).toBe(20000)
    expect(first).toBeLessThan(1500)
    expect(again).toBeLessThan(500)
    console.info(`layout of 20000 photos: ${first.toFixed(0)} ms first, ${again.toFixed(0)} ms cached`)
  })
})

describe('section at the top of the viewport', () => {
  // 2025 December, 2025 January, 2024 December: the month separators sit above the day headers.
  const items = [photo(at(2025, 12, 20)), photo(at(2025, 12, 19)), photo(at(2025, 1, 5)), photo(at(2024, 12, 2)), photo(at(2024, 12, 1))]
  const layout = buildLayout(items, { width: 800, rowHeight: 200, now: at(2026, 6, 1) })

  it('is the first section while nothing has scrolled', () => {
    expect(sectionAtTop(layout, 0)).toBe(0)
    expect(sectionAtTop(layout, -50)).toBe(0)
  })

  it('is the target month after a jump (the month separator is above the day header)', () => {
    // Jumping to December 2024 scrolls to the separator of that month, which is above its first day header.
    const target = sectionTop(layout, 3)
    const section = layout.sections[sectionOfItem(layout, 3)]
    expect(target).toBeLessThan(section?.y ?? 0)
    expect(sectionAtTop(layout, target)).toBe(sectionOfItem(layout, 3))
    const sec = layout.sections[sectionAtTop(layout, target)]
    expect([sec?.year, sec?.month]).toEqual([2024, 12]) // not January 2025, the section above
  })

  it('lands on every section when jumping to it', () => {
    for (let i = 0; i < items.length; i++) expect(sectionAtTop(layout, sectionTop(layout, i))).toBe(sectionOfItem(layout, i))
  })
})

describe('flat layout', () => {
  it('has no headers and keeps the order of the list', () => {
    const items = [photo(at(2020, 1, 1)), photo(at(2025, 6, 6)), photo(at(2022, 3, 3)), photo(at(2025, 6, 7))]
    const l = buildLayout(items, { width: 800, rowHeight: 200, flat: true })
    expect(l.blocks.every((b) => b.kind === 'row')).toBe(true)
    const order = l.rows.flatMap((r) => r.tiles.map((t) => t.i))
    expect(order).toEqual([0, 1, 2, 3])
    expect(l.rows[0]?.y).toBe(0)
    expect(l.sections).toHaveLength(1)
    expect(l.sections[0]?.end).toBe(4)
    expect(l.height).toBeGreaterThan(0)
  })
})