import { nextTick, type ComputedRef } from 'vue'
import type { FsNode } from '../../api/types'
import { applyClick, clearSelection, focusOnly, moveFocus, selectAll } from '../../lib/selection'
import { viewMode } from '../usePrefs'
import type { DriveContext } from './useDriveOperations'

export function modOf(e: MouseEvent | KeyboardEvent): { ctrl: boolean; shift: boolean } {
  return { ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey }
}

/** Scrolls the item holding the keyboard focus into view (after the next render). */
export function scrollToFocus(ctx: Pick<DriveContext, 'sel'>): void {
  void nextTick(() => {
    const id = ctx.sel.value.focus
    if (id) document.getElementById(`item-${id}`)?.scrollIntoView({ block: 'nearest' })
  })
}

/** Keyboard handling of the item list (arrows, Home/End, Ctrl+A, Space, Enter, Delete, F2, context menu keys). */
export function useDriveKeyboard(
  ctx: DriveContext,
  actions: {
    nodeById: ComputedRef<Map<string, FsNode>>
    itemsEl: () => HTMLElement | null
    openNode: (n: FsNode) => void
    trashSelected: () => void
    startRename: () => void
    openMenuForFocus: () => void
  },
) {
  /** Neighbour in a visual direction, from the on-screen positions (works for grid and list). */
  function verticalTarget(fromId: string, dir: 1 | -1): string | null {
    const els = Array.from(actions.itemsEl()?.querySelectorAll<HTMLElement>('[data-id]') ?? [])
    const cur = els.find((e) => e.dataset.id === fromId)
    if (!cur) return els[0]?.dataset.id ?? null
    const cr = cur.getBoundingClientRect()
    const cx = cr.left + cr.width / 2
    const cands: Array<{ id: string; delta: number; dx: number }> = []
    let minDelta = Infinity
    for (const e of els) {
      if (e === cur) continue
      const r = e.getBoundingClientRect()
      const delta = dir > 0 ? r.top - cr.top : cr.top - r.top
      const beyond = dir > 0 ? r.top >= cr.bottom - 1 : r.bottom <= cr.top + 1
      if (!beyond) continue
      cands.push({ id: e.dataset.id as string, delta, dx: Math.abs(r.left + r.width / 2 - cx) })
      if (delta < minDelta) minDelta = delta
    }
    let best: { id: string; dx: number } | null = null
    for (const c of cands) {
      if (c.delta > minDelta + 2) continue
      if (!best || c.dx < best.dx) best = c
    }
    return best?.id ?? null
  }

  function onListKeydown(e: KeyboardEvent): void {
    const ids = ctx.order.value
    if (ids.length === 0) return
    const sel = ctx.sel
    const cur = sel.value.focus
    const idx = cur ? ids.indexOf(cur) : -1
    const mod = modOf(e)
    let target: string | null | undefined

    switch (e.key) {
      case 'ArrowRight':
        target = viewMode.value === 'grid' ? ids[Math.min(ids.length - 1, idx + 1)] : undefined
        break
      case 'ArrowLeft':
        target = viewMode.value === 'grid' ? ids[Math.max(0, idx - 1)] : undefined
        break
      case 'ArrowDown':
        target = viewMode.value === 'list' ? ids[Math.min(ids.length - 1, idx + 1)] : cur ? verticalTarget(cur, 1) : ids[0]
        break
      case 'ArrowUp':
        target = viewMode.value === 'list' ? ids[Math.max(0, idx - 1)] : cur ? verticalTarget(cur, -1) : ids[0]
        break
      case 'Home':
        target = ids[0]
        break
      case 'End':
        target = ids[ids.length - 1]
        break
      case 'a':
      case 'A':
        if (mod.ctrl) {
          e.preventDefault()
          sel.value = selectAll(ids)
        }
        return
      case ' ':
        if (cur) {
          e.preventDefault()
          sel.value = applyClick(sel.value, ids, cur, { ctrl: true })
        }
        return
      case 'Enter': {
        const n = cur ? actions.nodeById.value.get(cur) : undefined
        if (n) {
          e.preventDefault()
          actions.openNode(n)
        }
        return
      }
      case 'Delete':
        e.preventDefault()
        actions.trashSelected()
        return
      case 'F2':
        e.preventDefault()
        actions.startRename()
        return
      case 'Escape':
        if (sel.value.ids.size > 0) {
          e.preventDefault()
          sel.value = clearSelection()
        }
        return
      case 'ContextMenu':
        e.preventDefault()
        actions.openMenuForFocus()
        return
      case 'F10':
        if (e.shiftKey) {
          e.preventDefault()
          actions.openMenuForFocus()
        }
        return
      default:
        return
    }

    e.preventDefault()
    if (target === undefined || target === null) return
    if (mod.ctrl && !mod.shift) sel.value = focusOnly(sel.value, target)
    else sel.value = moveFocus(sel.value, ids, target, mod.shift)
    ctx.scrollToFocus()
  }

  return { onListKeydown }
}
