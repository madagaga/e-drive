// Keyboard navigation over a sequence of grid sections (folders, then files; or a one-column list), by index, so it
// works for items that are not in the DOM.

export interface NavSection {
  /** Index in the whole sequence of the section's first item. */
  start: number
  count: number
  columns: number
}

function sectionOf(sections: readonly NavSection[], index: number): number {
  return sections.findIndex((s) => index >= s.start && index < s.start + s.count)
}

function stepRow(sections: readonly NavSection[], index: number, dir: 1 | -1): number {
  const si = sectionOf(sections, index)
  const s = sections[si]
  if (!s) return index
  const cols = Math.max(1, s.columns)
  const local = index - s.start
  const col = local % cols
  const row = Math.floor(local / cols)
  const lastRow = Math.floor((s.count - 1) / cols)
  if (dir > 0) {
    if (row < lastRow) return s.start + Math.min(local + cols, s.count - 1)
    const next = sections[si + 1]
    if (!next) return index
    const ncols = Math.max(1, next.columns)
    const nc = Math.min(ncols - 1, Math.floor(((col + 0.5) / cols) * ncols))
    return next.start + Math.min(nc, next.count - 1)
  }
  if (row > 0) return s.start + local - cols
  const prev = sections[si - 1]
  if (!prev) return index
  const pcols = Math.max(1, prev.columns)
  const pc = Math.min(pcols - 1, Math.floor(((col + 0.5) / cols) * pcols))
  const prevLastRow = Math.floor((prev.count - 1) / pcols)
  return prev.start + Math.min(prevLastRow * pcols + pc, prev.count - 1)
}

/**
 * The index `rows` visual rows below (dir 1) or above (dir -1) `index`, keeping the column (proportionally when it
 * crosses into a section with another column count) and stopping at the first or last row.
 */
export function moveVertical(sections: readonly NavSection[], index: number, dir: 1 | -1, rows = 1): number {
  const live = sections.filter((s) => s.count > 0)
  if (live.length === 0) return -1
  if (index < 0) return dir > 0 ? 0 : live[0]!.start
  let cur = index
  for (let i = 0; i < rows; i++) {
    const next = stepRow(live, cur, dir)
    if (next === cur) break
    cur = next
  }
  return cur
}
