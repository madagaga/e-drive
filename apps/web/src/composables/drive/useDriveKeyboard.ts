import type { ComputedRef } from 'vue'
import type { FsNode } from '../../api/types'
import { moveVertical, type NavSection } from '../../lib/gridNav'
import { applyClick, clearSelection, focusOnly, moveFocus, selectAll } from '../../lib/selection'
import { viewMode } from '../usePrefs'
import type { DriveContext } from './useDriveOperations'

export function modOf(e: MouseEvent | KeyboardEvent): { ctrl: boolean; shift: boolean } {
  return { ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey }
}

/** Keyboard handling of the item list (arrows, Home/End, Ctrl+A, Space, Enter, Delete, F2, context menu keys). */
export function useDriveKeyboard(
  ctx: DriveContext,
  actions: {
    nodeById: ComputedRef<Map<string, FsNode>>
    indexById: ComputedRef<Map<string, number>>
    /** The sections of the displayed sequence with their column counts. */
    layout: () => NavSection[]
    /** Whole rows that fit the viewport. */
    pageRows: () => number
    openNode: (n: FsNode) => void
    trashSelected: () => void
    startRename: () => void
    openMenuForFocus: () => void
  },
) {
  function onListKeydown(e: KeyboardEvent): void {
    const ids = ctx.order.value
    if (ids.length === 0) return
    const sel = ctx.sel
    const cur = sel.value.focus
    const idx = cur ? (actions.indexById.value.get(cur) ?? -1) : -1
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
        target = ids[moveVertical(actions.layout(), idx, 1)]
        break
      case 'ArrowUp':
        target = ids[moveVertical(actions.layout(), idx, -1)]
        break
      case 'PageDown':
        target = ids[moveVertical(actions.layout(), idx, 1, Math.max(1, actions.pageRows() - 1))]
        break
      case 'PageUp':
        target = ids[moveVertical(actions.layout(), idx, -1, Math.max(1, actions.pageRows() - 1))]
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
    void ctx.scrollToFocus()
  }

  return { onListKeydown }
}
