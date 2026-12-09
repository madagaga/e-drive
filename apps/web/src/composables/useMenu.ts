import { ref, shallowRef } from 'vue'
import type { IconName } from '../components/icons'

export interface MenuItem {
  id: string
  label: string
  icon?: IconName
  danger?: boolean
  disabled?: boolean
  /** Renders as a radio item (menuitemradio) with this state. */
  checked?: boolean
  /** Visual separator before this item. */
  separator?: boolean
  /** Shortcut hint shown on the right. */
  hint?: string
}

export interface OpenMenu {
  items: MenuItem[]
  x: number
  y: number
  /** The menu's right edge sits at x instead of its left edge. */
  alignRight: boolean
  /** Element to give the focus back to when the menu closes. */
  returnFocus: HTMLElement | null
  onSelect: (id: string) => void
}

/** State of one popup menu (context menu, "New" menu, sort menu...). */
export function useMenu() {
  const menu = shallowRef<OpenMenu | null>(null)
  const open = ref(false)

  function openAtPoint(items: MenuItem[], x: number, y: number, onSelect: (id: string) => void, returnFocus: HTMLElement | null = null, alignRight = false): void {
    menu.value = { items, x, y, onSelect, returnFocus, alignRight }
    open.value = true
  }

  function openBelow(el: HTMLElement, items: MenuItem[], onSelect: (id: string) => void, alignRight = false): void {
    const r = el.getBoundingClientRect()
    openAtPoint(items, alignRight ? r.right : r.left, r.bottom + 4, onSelect, el, alignRight)
  }

  function close(): void {
    menu.value = null
    open.value = false
  }

  return { menu, open, openAtPoint, openBelow, close }
}

