// Pure layout of the photo timeline: day grouping and labels, justified rows, the virtual window and the
// scrubber model. Nothing here touches the DOM, so it is unit-tested; per-item work is kept trivial because
// the layout is rebuilt for the whole loaded list (20,000 items) on every page or resize.

import type { PhotoMonthCount } from '../api/types'
import { formatDateStyle, locale } from '../i18n'
import { t } from '../i18n/photos'

export const TILE_GAP = 4
export const DAY_HEADER_H = 40
export const MONTH_HEADER_H = 52
export const SECTION_GAP = 8

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
const DAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

/** Unique key of a photo across spaces. */
export function photoKey(p: { space_id: string; id: string }): string {
  return `${p.space_id}/${p.id}`
}

// ---- Dates ------------------------------------------------------------------------------

const pad2 = (n: number): string => String(n).padStart(2, '0')

/** "2026-12-07" in local time. */
export function dayKey(d: Date): string {
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
}

/** "2026-12" in local time. */
export function monthKey(d: Date): string {
  return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}`
}

const upperFirst = (s: string): string => s.charAt(0).toUpperCase() + s.slice(1)

/** "Today", "Yesterday", else "Sunday 7 December 2026" (local time; other languages: names from Intl). */
export function dayLabel(d: Date, now: Date): string {
  const key = dayKey(d)
  if (key === dayKey(now)) return t('layout.today')
  if (key === dayKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1))) return t('layout.yesterday')
  if (locale.value === 'en') return `${DAYS[d.getDay()]} ${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}`
  return formatDateStyle(d, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })
}

/** "December 2026" for month 1-12. */
export function monthLabel(year: number, month: number): string {
  if (locale.value === 'en') return `${MONTHS[month - 1] ?? ''} ${year}`
  return upperFirst(formatDateStyle(new Date(year, month - 1, 1), { month: 'long', year: 'numeric' }))
}

/** Short month name for the scrubber ("Dec"). */
export function monthShort(month: number): string {
  if (locale.value === 'en') return (MONTHS[month - 1] ?? '').slice(0, 3)
  return upperFirst(formatDateStyle(new Date(2000, month - 1, 1), { month: 'short' }))
}

/** RFC 3339 instant that starts the next month (local time): the `before` parameter that lands on that month. */
export function beforeParam(year: number, month: number): string {
  return new Date(year, month, 1).toISOString() // month is 1-based, so this is the 1st of the next month
}

// ---- Zoom -------------------------------------------------------------------------------

export type PhotoZoom = 'small' | 'medium' | 'large'
export const PHOTO_ZOOMS: readonly PhotoZoom[] = ['small', 'medium', 'large']

/** Narrow containers (phones) get shorter rows. */
export const NARROW_WIDTH = 640

export function rowHeightFor(zoom: PhotoZoom, narrow: boolean): number {
  const desktop = { small: 120, medium: 200, large: 300 } as const
  const phone = { small: 80, medium: 120, large: 180 } as const
  return (narrow ? phone : desktop)[zoom]
}

// ---- Justified rows ---------------------------------------------------------------------

export interface PhotoLike {
  taken_at: string
  width: number | null
  height: number | null
}

/** Aspect ratio (width / height) of a photo, 1 when unknown, clamped so that a panorama or a strip stays readable. */
export function aspectOf(p: Pick<PhotoLike, 'width' | 'height'>): number {
  if (!p.width || !p.height || p.width <= 0 || p.height <= 0) return 1
  return Math.min(3, Math.max(0.5, p.width / p.height))
}

export interface RowSpec {
  /** Index (in the aspects array) of the first tile. */
  first: number
  h: number
  /** Left edge and width of every tile, in pixels. */
  xs: number[]
  ws: number[]
}

/**
 * Splits the aspects in [from, to) into rows of the given width. A row is closed when its tiles, at the target
 * height, fill the width; it is then scaled to fit exactly (whichever of "with" or "without" the overflowing
 * tile gives the height closer to the target wins). A last row that does not fill the width keeps the target
 * height and is left-aligned.
 */
export function justifyRows(aspects: ArrayLike<number>, from: number, to: number, width: number, rowHeight: number, gap = TILE_GAP): RowSpec[] {
  const rows: RowSpec[] = []
  let i = from
  while (i < to) {
    let sum = 0
    let j = i
    let full = false
    while (j < to) {
      sum += aspects[j] as number
      j++
      if (sum * rowHeight + gap * (j - i - 1) >= width) {
        full = true
        break
      }
    }
    if (full && j - i > 1) {
      const last = aspects[j - 1] as number
      const hWith = (width - gap * (j - i - 1)) / sum
      const hWithout = (width - gap * (j - i - 2)) / (sum - last)
      if (hWithout / rowHeight < rowHeight / hWith) {
        sum -= last
        j--
      }
    }
    const n = j - i
    const avail = width - gap * (n - 1)
    const exact = full ? avail / sum : rowHeight
    const xs: number[] = []
    const ws: number[] = []
    let cum = 0
    let edge = 0
    for (let k = 0; k < n; k++) {
      cum += aspects[i + k] as number
      // The tiles of a full row end exactly on the right edge; the others keep their natural width.
      const end = full ? Math.round((cum / sum) * avail) : Math.round(cum * exact)
      xs.push(edge + gap * k)
      ws.push(end - edge)
      edge = end
    }
    rows.push({ first: i, h: Math.max(1, Math.round(exact)), xs, ws })
    i = j
  }
  return rows
}

// ---- Layout of the whole timeline -------------------------------------------------------

export interface Tile {
  /** Index of the photo in the item list. */
  i: number
  x: number
  w: number
}

interface BlockBase {
  y: number
  h: number
  /** Index of the section (day) the block belongs to. */
  sec: number
}
export interface MonthBlock extends BlockBase {
  kind: 'month'
  label: string
}
export interface DayBlock extends BlockBase {
  kind: 'day'
  label: string
  /** Number of photos of the day, null while more of them may still come with the next page. */
  count: number | null
}
export interface RowBlock extends BlockBase {
  kind: 'row'
  first: number
  tiles: Tile[]
}
export type Block = MonthBlock | DayBlock | RowBlock

/** A day of the timeline. */
export interface Section {
  key: string
  label: string
  /** Photo indexes [start, end). */
  start: number
  end: number
  /** y of the day header, and of the month separator above it (-1 when the section does not start a month). */
  y: number
  monthY: number
  year: number
  /** 1-12 */
  month: number
  /** Number of photos of the day, null while more of them may still come with the next page. */
  count: number | null
}

export interface Layout {
  blocks: Block[]
  sections: Section[]
  /** The row blocks, in order (their `first` increases). */
  rows: RowBlock[]
  height: number
}

export const emptyLayout: Layout = { blocks: [], sections: [], rows: [], height: 0 }

export interface LayoutOptions {
  /** Width available to the tiles. */
  width: number
  rowHeight: number
  gap?: number
  now?: Date
  /** True when no more photos will come: the last day's count is then final. */
  complete?: boolean
  /** One run of rows without month or day headers, in the order of the list (albums, which have their own order). */
  flat?: boolean
}

// The capture time of a photo never changes: parse it, and find its day, only once.
interface When {
  ms: number
  day: string
  month: string
  year: number
  monthNo: number
  dayDate: Date
}
const whenCache = new WeakMap<object, When>()

export function whenOf(p: PhotoLike): When {
  let w = whenCache.get(p)
  if (!w) {
    const d = new Date(p.taken_at)
    w = { ms: d.getTime(), day: dayKey(d), month: monthKey(d), year: d.getFullYear(), monthNo: d.getMonth() + 1, dayDate: d }
    whenCache.set(p, w)
  }
  return w
}

export function buildLayout(items: readonly PhotoLike[], opts: LayoutOptions): Layout {
  const n = items.length
  if (n === 0 || opts.width <= 0) return emptyLayout
  const gap = opts.gap ?? TILE_GAP
  const now = opts.now ?? new Date()
  const aspects = new Float32Array(n)
  for (let i = 0; i < n; i++) aspects[i] = aspectOf(items[i] as PhotoLike)

  const blocks: Block[] = []
  const rows: RowBlock[] = []
  const sections: Section[] = []
  let y = 0
  if (opts.flat) {
    for (const r of justifyRows(aspects, 0, n, opts.width, opts.rowHeight, gap)) {
      const tiles: Tile[] = []
      for (let k = 0; k < r.xs.length; k++) tiles.push({ i: r.first + k, x: r.xs[k] as number, w: r.ws[k] as number })
      const row: RowBlock = { kind: 'row', y, h: r.h, sec: 0, first: r.first, tiles }
      blocks.push(row)
      rows.push(row)
      y += r.h + gap
    }
    const w0 = whenOf(items[0] as PhotoLike)
    sections.push({ key: 'all', label: '', start: 0, end: n, y: 0, monthY: -1, year: w0.year, month: w0.monthNo, count: n })
    return { blocks, sections, rows, height: y + SECTION_GAP }
  }
  let prevMonth = ''
  let i = 0
  while (i < n) {
    const w = whenOf(items[i] as PhotoLike)
    let j = i + 1
    while (j < n && whenOf(items[j] as PhotoLike).day === w.day) j++
    const sec = sections.length
    let monthY = -1
    if (w.month !== prevMonth) {
      blocks.push({ kind: 'month', y, h: MONTH_HEADER_H, sec, label: monthLabel(w.year, w.monthNo) })
      monthY = y
      y += MONTH_HEADER_H
      prevMonth = w.month
    }
    const label = dayLabel(w.dayDate, now)
    const headerY = y
    const count = j < n || opts.complete ? j - i : null
    blocks.push({ kind: 'day', y, h: DAY_HEADER_H, sec, label, count })
    y += DAY_HEADER_H
    for (const r of justifyRows(aspects, i, j, opts.width, opts.rowHeight, gap)) {
      const tiles: Tile[] = []
      for (let k = 0; k < r.xs.length; k++) tiles.push({ i: r.first + k, x: r.xs[k] as number, w: r.ws[k] as number })
      const row: RowBlock = { kind: 'row', y, h: r.h, sec, first: r.first, tiles }
      blocks.push(row)
      rows.push(row)
      y += r.h + gap
    }
    y += SECTION_GAP
    sections.push({ key: w.day, label, start: i, end: j, y: headerY, monthY, year: w.year, month: w.monthNo, count })
    i = j
  }
  return { blocks, sections, rows, height: y }
}

// ---- Virtual window ---------------------------------------------------------------------

/** Index of the last element whose key is <= v (0 when there is none, -1 for an empty list). */
function lastAtOrBefore<T>(list: readonly T[], key: (t: T) => number, v: number): number {
  let lo = 0
  let hi = list.length - 1
  let ans = -1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (key(list[mid] as T) <= v) {
      ans = mid
      lo = mid + 1
    } else hi = mid - 1
  }
  return ans < 0 ? Math.min(0, list.length - 1) : ans
}

/** Index of the block that contains y (the last one that starts at or before it). */
export function findBlock(blocks: readonly Block[], y: number): number {
  return lastAtOrBefore(blocks, (b) => b.y, y)
}

/** Inclusive range of block indexes to render for a viewport, with `overscan` pixels around it; {first: 0, last: -1} when empty. */
export function visibleRange(blocks: readonly Block[], scrollTop: number, viewportH: number, overscan: number): { first: number; last: number } {
  if (blocks.length === 0) return { first: 0, last: -1 }
  return {
    first: findBlock(blocks, scrollTop - overscan),
    last: findBlock(blocks, scrollTop + viewportH + overscan),
  }
}

/** Index of the section that contains photo `i`. */
export function sectionOfItem(layout: Layout, i: number): number {
  return lastAtOrBefore(layout.sections, (s) => s.start, i)
}

/** y of the row that holds photo `i`. */
export function rowY(layout: Layout, i: number): number {
  const r = layout.rows[lastAtOrBefore(layout.rows, (b) => b.first, i)]
  return r ? r.y : 0
}

/** Photo index at the top of the viewport (first tile of the row at scrollTop), -1 for an empty layout. */
export function itemAt(layout: Layout, scrollTop: number): number {
  const b = layout.blocks[findBlock(layout.blocks, scrollTop)]
  if (!b) return -1
  if (b.kind === 'row') return b.first
  return layout.sections[b.sec]?.start ?? -1
}

/** y at which a section starts: its month separator when it has one, else its day header (where jumps land). */
export function sectionStart(s: Section): number {
  return s.monthY >= 0 ? s.monthY : s.y
}

/**
 * Index of the section at the top of the viewport: the last one that starts (month separator included) at or
 * above scrollTop, 0 while nothing has scrolled. After a jump to a month, whose separator is placed at the top, it
 * is that month's section, not the one above it.
 */
export function sectionAtTop(layout: Layout, scrollTop: number): number {
  const secs = layout.sections
  let lo = 0
  let hi = secs.length - 1
  let ans = 0
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (sectionStart(secs[mid] as Section) <= scrollTop) {
      ans = mid
      lo = mid + 1
    } else hi = mid - 1
  }
  return ans
}

export interface StickyState {
  label: string
  count: number | null
  /** Negative while the next header pushes this one out of the way. */
  offset: number
  sec: number
}

/**
 * The day whose header is stuck to the top of the viewport; null while the first header has not left the viewport.
 * The offset slides it away as the next section's header (or month separator) arrives.
 */
export function stickyAt(layout: Layout, scrollTop: number): StickyState | null {
  const secs = layout.sections
  const first = secs[0]
  if (!first || scrollTop <= first.y) return null
  const s = lastAtOrBefore(secs, (x) => x.y, scrollTop)
  const sec = secs[s] as Section
  const next = secs[s + 1]
  const nextTop = next ? (next.monthY >= 0 ? next.monthY : next.y) : Infinity
  return { label: sec.label, count: sec.count, offset: Math.min(0, nextTop - scrollTop - DAY_HEADER_H), sec: s }
}

/** y to scroll to so that photo `i`'s day (and the month separator above it, when it starts the month) is at the top. */
export function sectionTop(layout: Layout, i: number): number {
  const s = layout.sections[sectionOfItem(layout, i)]
  return s ? sectionStart(s) : 0
}

// ---- Months: scrubber and jumps ---------------------------------------------------------

/**
 * Index of the newest loaded photo of a calendar month (local time), -1 when none of the loaded photos is in it.
 * The items are in time-descending order, so this is a binary search.
 */
export function firstIndexInMonth(items: readonly PhotoLike[], year: number, month: number): number {
  const start = new Date(year, month - 1, 1).getTime()
  const end = new Date(year, month, 1).getTime()
  let lo = 0
  let hi = items.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (whenOf(items[mid] as PhotoLike).ms >= end) lo = mid + 1
    else hi = mid
  }
  if (lo < items.length && whenOf(items[lo] as PhotoLike).ms >= start) return lo
  return -1
}

export type ScrubEntry =
  | { kind: 'year'; year: number; month: number; count: number }
  | { kind: 'month'; year: number; month: number; count: number }

/**
 * The scrubber: one entry per year (its `month` is the newest month with photos, where a click lands) and,
 * under the expanded year, one entry per month. `months` is newest first.
 */
export function scrubEntries(months: readonly PhotoMonthCount[], expandedYear: number | null): ScrubEntry[] {
  const out: ScrubEntry[] = []
  let i = 0
  while (i < months.length) {
    const year = (months[i] as PhotoMonthCount).year
    let j = i
    let count = 0
    while (j < months.length && (months[j] as PhotoMonthCount).year === year) {
      count += (months[j] as PhotoMonthCount).count
      j++
    }
    out.push({ kind: 'year', year, month: (months[i] as PhotoMonthCount).month, count })
    if (year === expandedYear) {
      for (let k = i; k < j; k++) {
        const m = months[k] as PhotoMonthCount
        out.push({ kind: 'month', year, month: m.month, count: m.count })
      }
    }
    i = j
  }
  return out
}
