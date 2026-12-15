// Pure geometry of a virtualized grid of fixed-height rows (a list is a grid with one column).
// Positions are in px; `scrollTop` is relative to the top of the grid (negative while the grid is still below the
// top of the viewport).

export interface GridGeometry {
  /** Number of items. */
  count: number
  columns: number
  rowHeight: number
  /** Space between rows (and, in the layout, between columns). */
  gap: number
}

export interface VirtualRange {
  /** Rows [startRow, endRow) are rendered. */
  startRow: number
  endRow: number
  /** Items [start, end) are rendered. */
  start: number
  end: number
  /** Space standing in for the rows before and after the rendered ones, so the grid keeps its full height. */
  padTop: number
  padBottom: number
}

/** Columns that fit in `width` when each needs at least `minColWidth` (like `repeat(auto-fill, minmax(min, 1fr))`). */
export function columnsFor(width: number, minColWidth: number, gap: number): number {
  if (!(width > 0) || !(minColWidth > 0)) return 1
  return Math.max(1, Math.floor((width + gap) / (minColWidth + gap)))
}

export function rowCount(g: Pick<GridGeometry, 'count' | 'columns'>): number {
  return g.count === 0 ? 0 : Math.ceil(g.count / Math.max(1, g.columns))
}

export function rowOf(index: number, columns: number): number {
  return Math.floor(index / Math.max(1, columns))
}

/** Distance between the tops of two consecutive rows. */
export function stride(g: Pick<GridGeometry, 'rowHeight' | 'gap'>): number {
  return g.rowHeight + g.gap
}

export function totalHeight(g: GridGeometry): number {
  const rows = rowCount(g)
  return rows === 0 ? 0 : rows * stride(g) - g.gap
}

/** Rows to render for a viewport of `viewport` px showing the grid from `scrollTop`, plus `overscan` rows each side. */
export function computeRange(g: GridGeometry, scrollTop: number, viewport: number, overscan: number): VirtualRange {
  const rows = rowCount(g)
  const s = stride(g)
  const columns = Math.max(1, g.columns)
  let startRow = Math.floor(scrollTop / s) - overscan
  let endRow = Math.ceil((scrollTop + Math.max(0, viewport)) / s) + overscan
  startRow = Math.min(rows, Math.max(0, startRow))
  endRow = Math.min(rows, Math.max(startRow, endRow))
  const start = startRow * columns
  const end = Math.min(g.count, endRow * columns)
  const padTop = startRow * s
  const inner = endRow > startRow ? (endRow - startRow) * s - g.gap : 0
  const padBottom = Math.max(0, totalHeight(g) - padTop - inner)
  return { startRow, endRow, start, end, padTop, padBottom }
}

/**
 * The scroll position (in the scroller's own coordinates) that brings `index` fully into view with the least movement.
 * `gridTop` is where the grid starts inside the scroller's content, `inset` the height of a sticky header covering the
 * top of the viewport. The first row also reveals `leadIn` px above it (a section heading).
 */
export function scrollTopToReveal(g: GridGeometry, index: number, gridTop: number, scrollTop: number, viewport: number, inset = 0, leadIn = 0): number {
  const row = rowOf(index, g.columns)
  const top = gridTop + row * stride(g) - (row === 0 ? leadIn : 0)
  const bottom = gridTop + row * stride(g) + g.rowHeight
  if (top < scrollTop + inset) return Math.max(0, top - inset)
  if (bottom > scrollTop + viewport) return Math.max(0, bottom - viewport)
  return scrollTop
}
