// Pure multi-selection logic (click, Ctrl/Cmd+click, Shift+click, keyboard), independent of the DOM.

export interface Selection {
  readonly ids: ReadonlySet<string>
  /** Origin of Shift ranges. */
  readonly anchor: string | null
  /** Item carrying the keyboard focus. */
  readonly focus: string | null
}

export const emptySelection: Selection = { ids: new Set(), anchor: null, focus: null }

export interface ClickModifiers {
  ctrl?: boolean
  shift?: boolean
}

/**
 * Selection after a click on `id`. `order` is the displayed order (needed for ranges).
 * - plain click: only `id`
 * - ctrl click: toggles `id`
 * - shift click: range anchor..id (replaces the selection, or extends it with ctrl)
 */
export function applyClick(sel: Selection, order: readonly string[], id: string, mod: ClickModifiers = {}): Selection {
  if (mod.shift && sel.anchor !== null) {
    const a = order.indexOf(sel.anchor)
    const b = order.indexOf(id)
    if (a >= 0 && b >= 0) {
      const [from, to] = a <= b ? [a, b] : [b, a]
      const ids = mod.ctrl ? new Set(sel.ids) : new Set<string>()
      for (let i = from; i <= to; i++) ids.add(order[i] as string)
      return { ids, anchor: sel.anchor, focus: id }
    }
  }
  if (mod.ctrl) {
    const ids = new Set(sel.ids)
    if (ids.has(id)) ids.delete(id)
    else ids.add(id)
    return { ids, anchor: id, focus: id }
  }
  return { ids: new Set([id]), anchor: id, focus: id }
}

export function selectAll(order: readonly string[]): Selection {
  return { ids: new Set(order), anchor: order[0] ?? null, focus: order[order.length - 1] ?? null }
}

export function clearSelection(): Selection {
  return emptySelection
}

/** Moves the focus to `id`; with `extend` (Shift+arrow) the range from the anchor is selected. */
export function moveFocus(sel: Selection, order: readonly string[], id: string, extend: boolean): Selection {
  if (extend) {
    const anchor = sel.anchor ?? sel.focus ?? id
    return applyClick({ ...sel, anchor }, order, id, { shift: true })
  }
  return { ids: new Set([id]), anchor: id, focus: id }
}

/** Moves only the focus, leaving the selection alone (Ctrl+arrow). */
export function focusOnly(sel: Selection, id: string): Selection {
  return { ...sel, focus: id }
}

/** Drops ids that are no longer displayed (after a reload or a deletion). */
export function prune(sel: Selection, present: ReadonlySet<string>): Selection {
  let changed = false
  const ids = new Set<string>()
  for (const id of sel.ids) {
    if (present.has(id)) ids.add(id)
    else changed = true
  }
  const anchor = sel.anchor !== null && present.has(sel.anchor) ? sel.anchor : null
  const focus = sel.focus !== null && present.has(sel.focus) ? sel.focus : null
  if (!changed && anchor === sel.anchor && focus === sel.focus) return sel
  return { ids, anchor, focus }
}
