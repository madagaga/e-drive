import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import { nextTick } from 'vue'
import type { FsNode, ListNodesResponse } from '../api/types'
import { viewMode } from '../composables/usePrefs'
import DriveView from './DriveView.vue'

import * as spacesApi from '../api/spaces'

const listNodes = vi.spyOn(spacesApi, 'listNodes') as unknown as MockInstance<(s: string, p: string) => Promise<ListNodesResponse>>

// jsdom has no layout: give the scroller a 440 px viewport and the grids a 1000 px width.
const VIEWPORT = 440
let width = 1000
const clientHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientHeight')
const clientWidth = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientWidth')
const scrollTopDesc = Object.getOwnPropertyDescriptor(Element.prototype, 'scrollTop')
const scrollTops = new WeakMap<Element, number>()
const rectOf = HTMLElement.prototype.getBoundingClientRect

const COUNT = 10_000
const pad = (i: number): string => String(i).padStart(5, '0')
const id = (i: number): string => `n${pad(i)}`

function files(count: number): FsNode[] {
  return Array.from({ length: count }, (_, i) => ({
    id: id(i),
    name: `file-${pad(i)}.txt`,
    path: `/docs/file-${pad(i)}.txt`,
    kind: 'file' as const,
    size: 10,
    mtime: '2026-01-01T00:00:00Z',
    favorite: false,
  }))
}

async function mountDrive(items: FsNode[]): Promise<VueWrapper> {
  listNodes.mockResolvedValue({ path: '/docs', items, space_status: 'active', refreshed: false })
  const w = mount(DriveView, { props: { spaceId: 's1', path: '/docs' }, attachTo: document.body })
  await flushPromises()
  return w
}

const options = (w: VueWrapper) => w.findAll('[role="option"]')
const scroller = (w: VueWrapper): HTMLElement => w.find('.scroll').element as HTMLElement

async function scrollTo(w: VueWrapper, top: number): Promise<void> {
  const el = scroller(w)
  el.scrollTop = top
  el.dispatchEvent(new Event('scroll'))
  await nextTick()
}

async function key(w: VueWrapper, k: string, init: KeyboardEventInit = {}): Promise<void> {
  await w.find('[role="listbox"]').trigger('keydown', { key: k, ...init })
  await nextTick()
  await nextTick()
}

describe('DriveView with a 10,000-file folder', () => {
  beforeEach(() => {
    width = 1000
    window.history.replaceState(null, '', '/d/s1/docs')
    Object.defineProperty(HTMLElement.prototype, 'clientHeight', {
      configurable: true,
      get(this: HTMLElement) {
        return this.classList.contains('scroll') ? VIEWPORT : 0
      },
    })
    // jsdom's scrollTop is read-only in effect: make it a plain stored value.
    Object.defineProperty(Element.prototype, 'scrollTop', {
      configurable: true,
      get(this: Element) {
        return scrollTops.get(this) ?? 0
      },
      set(this: Element, v: number) {
        scrollTops.set(this, v)
      },
    })
    // A grid starts at the top of the scroller's content: it moves up as the scroller scrolls.
    HTMLElement.prototype.getBoundingClientRect = function (this: HTMLElement) {
      const top = this.classList.contains('vg') ? -(scrollTops.get(this.closest('.scroll') as Element) ?? 0) : 0
      return { ...rectOf.call(this), top, bottom: top } as DOMRect
    }
    Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
      configurable: true,
      get(this: HTMLElement) {
        return this.classList.contains('vg') ? width : 0
      },
    })
  })
  afterEach(() => {
    listNodes.mockReset()
    if (clientHeight) Object.defineProperty(HTMLElement.prototype, 'clientHeight', clientHeight)
    if (clientWidth) Object.defineProperty(HTMLElement.prototype, 'clientWidth', clientWidth)
    HTMLElement.prototype.getBoundingClientRect = rectOf
    HTMLElement.prototype.getBoundingClientRect = rectOf
    if (scrollTopDesc) Object.defineProperty(Element.prototype, 'scrollTop', scrollTopDesc)
    viewMode.value = 'grid'
  })

  describe('list', () => {
    beforeEach(() => {
      viewMode.value = 'list'
    })

    it('renders a bounded number of rows and keeps the full height', async () => {
      const w = await mountDrive(files(COUNT))
      const rows = options(w)
      expect(rows.length).toBeGreaterThan(0)
      expect(rows.length).toBeLessThan(30)
      expect(rows[0]!.attributes('id')).toBe(`item-${id(0)}`)
      expect(rows[0]!.attributes('aria-posinset')).toBe('1')
      expect(rows[0]!.attributes('aria-setsize')).toBe(String(COUNT))
      const vg = w.find('.vg').element as HTMLElement
      const rendered = rows.length
      expect(parseFloat(vg.style.paddingTop) + parseFloat(vg.style.paddingBottom) + rendered * 44).toBe(COUNT * 44)
      w.unmount()
    })

    it('renders other rows when scrolled, and drops the ones left behind', async () => {
      const w = await mountDrive(files(COUNT))
      await scrollTo(w, 44 * 5000)
      expect(w.find(`#item-${id(5000)}`).exists()).toBe(true)
      expect(w.find(`#item-${id(5004)}`).attributes('aria-posinset')).toBe('5005')
      expect(w.find(`#item-${id(0)}`).exists()).toBe(false)
      expect(options(w).length).toBeLessThan(30)
      w.unmount()
    })

    it('reaches the last item with End and renders it', async () => {
      const w = await mountDrive(files(COUNT))
      await w.find(`#item-${id(0)}`).trigger('click')
      await key(w, 'End')
      expect(w.find(`#item-${id(COUNT - 1)}`).attributes('aria-selected')).toBe('true')
      expect(w.find('[role="listbox"]').attributes('aria-activedescendant')).toBe(`item-${id(COUNT - 1)}`)
      expect(scroller(w).scrollTop).toBeGreaterThan(44 * (COUNT - 20))
      expect(options(w).length).toBeLessThan(30)
      await key(w, 'Home')
      expect(w.find(`#item-${id(0)}`).attributes('aria-selected')).toBe('true')
      expect(scroller(w).scrollTop).toBe(0)
      w.unmount()
    })

    it('moves by pages and by single rows, scrolling the focus into view', async () => {
      const w = await mountDrive(files(COUNT))
      await w.find(`#item-${id(0)}`).trigger('click')
      await key(w, 'PageDown') // 10 visible rows - 1
      expect(w.find(`#item-${id(9)}`).attributes('aria-selected')).toBe('true')
      for (let i = 0; i < 12; i++) await key(w, 'ArrowDown')
      expect(w.find(`#item-${id(21)}`).attributes('aria-selected')).toBe('true')
      expect(scroller(w).scrollTop).toBeGreaterThan(0)
      await key(w, 'PageUp')
      expect(w.find(`#item-${id(12)}`).attributes('aria-selected')).toBe('true')
      w.unmount()
    })

    it('selects a shift range that covers rows that are not rendered', async () => {
      const w = await mountDrive(files(COUNT))
      await w.find(`#item-${id(2)}`).trigger('click')
      await scrollTo(w, 44 * 5000)
      await w.find(`#item-${id(5000)}`).trigger('click', { shiftKey: true })
      expect(w.find('.bar .count').text()).toBe('4999 selected')
      // ... and rows scrolled back into view show it
      await scrollTo(w, 44 * 2000)
      expect(w.find(`#item-${id(2000)}`).attributes('aria-selected')).toBe('true')
      expect(w.find(`#item-${id(2)}`).exists()).toBe(false)
      await key(w, 'a', { ctrlKey: true })
      expect(w.find('.bar .count').text()).toBe(`${COUNT} selected`)
      w.unmount()
    })
  })

  describe('grid', () => {
    it('renders a bounded number of cards, by row of as many columns as fit', async () => {
      const w = await mountDrive(files(COUNT))
      // 1000 px, 184 px minimum and a gap of 12: 5 columns
      const cards = options(w)
      expect(cards.length).toBe(5 * 6) // 440 px = 3 rows of 190 px + 12, plus 3 rows of overscan
      expect(w.find('.vg-rows').attributes('style')).toContain('repeat(5, minmax(0, 1fr))')
      w.unmount()
    })

    it('recomputes the columns when the container is resized', async () => {
      const w = await mountDrive(files(COUNT))
      width = 600 // 3 columns
      window.dispatchEvent(new Event('resize'))
      await nextTick()
      expect(w.find('.vg-rows').attributes('style')).toContain('repeat(3, minmax(0, 1fr))')
      expect(options(w).length % 3).toBe(0)
      w.unmount()
    })

    it('moves by visual rows and reaches the last card with End', async () => {
      const w = await mountDrive(files(COUNT))
      await w.find(`#item-${id(1)}`).trigger('click')
      await key(w, 'ArrowDown')
      expect(w.find(`#item-${id(6)}`).attributes('aria-selected')).toBe('true')
      await key(w, 'ArrowRight')
      expect(w.find(`#item-${id(7)}`).attributes('aria-selected')).toBe('true')
      await key(w, 'End')
      expect(w.find(`#item-${id(COUNT - 1)}`).attributes('aria-selected')).toBe('true')
      expect(options(w).length).toBeLessThan(80)
      await key(w, 'ArrowUp')
      expect(w.find(`#item-${id(COUNT - 1 - 5)}`).attributes('aria-selected')).toBe('true')
      w.unmount()
    })

    it('has the folders section ahead of the files and numbers the items across both', async () => {
      const items = [...files(30), { id: 'dir', name: 'Zed', path: '/docs/Zed', kind: 'folder' as const, size: 0, mtime: '2026-01-01T00:00:00Z', favorite: false }]
      const w = await mountDrive(items)
      const all = options(w)
      expect(all[0]!.attributes('id')).toBe('item-dir')
      expect(all[0]!.attributes('aria-posinset')).toBe('1')
      expect(all[1]!.attributes('aria-posinset')).toBe('2')
      expect(all[1]!.attributes('aria-setsize')).toBe('31')
      w.unmount()
    })
  })
})
