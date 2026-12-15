import { computed, onBeforeUnmount, onMounted, ref, watch, type ComputedRef, type Ref } from 'vue'
import { columnsFor, computeRange, scrollTopToReveal, stride, type GridGeometry, type VirtualRange } from '../lib/virtualRange'

export interface VirtualRangeOptions {
  count: () => number
  rowHeight: () => number
  gap: () => number
  /** Minimum width of a column; the grid has as many columns as fit. Ignored when `columns` is given. */
  minColWidth: () => number
  /** A fixed number of columns (1 for a list). */
  columns?: () => number | undefined
  overscan?: () => number
  /** The scrolling ancestor. */
  scroller: () => HTMLElement | null
  /** Height of a sticky header covering the top of the scroller. */
  stickyTop?: () => number
  /** Space above the first row that should be revealed with it (a section heading). */
  leadIn?: () => number
}

export interface VirtualRangeApi {
  /** Bind to the element that is as wide as the grid and starts where the rows start. */
  root: Ref<HTMLElement | null>
  columns: ComputedRef<number>
  range: ComputedRef<VirtualRange>
  /** Whole rows that fit the viewport. */
  visibleRows: ComputedRef<number>
  /** Reads the sizes and the scroll position again (they are followed automatically). */
  measure: () => void
  /** Scrolls the scroller the least needed to show item `index` (which the range then includes after the next tick). */
  scrollToIndex: (index: number) => void
}

/**
 * Which rows of a long grid to render: those in the scroller's viewport plus an overscan. The element bound to `root`
 * keeps the full height (padding stands in for the rows left out), so the scrollbar is the real one.
 */
export function useVirtualRange(opts: VirtualRangeOptions): VirtualRangeApi {
  const root = ref<HTMLElement | null>(null)
  const width = ref(0)
  const viewport = ref(0)
  const scrollTop = ref(0) // relative to the top of the grid
  let gridTop = 0 // top of the grid in the scroller's content

  const columns = computed(() => {
    const fixed = opts.columns?.()
    return fixed !== undefined ? Math.max(1, fixed) : columnsFor(width.value, opts.minColWidth(), opts.gap())
  })
  const geometry = computed<GridGeometry>(() => ({ count: opts.count(), columns: columns.value, rowHeight: opts.rowHeight(), gap: opts.gap() }))
  const range = computed(() => computeRange(geometry.value, scrollTop.value, viewport.value, opts.overscan?.() ?? 3))
  const visibleRows = computed(() => Math.max(1, Math.floor((viewport.value + opts.gap()) / stride(geometry.value))))

  function measure(): void {
    const sc = opts.scroller()
    const el = root.value
    if (!sc || !el) return
    width.value = el.clientWidth
    viewport.value = sc.clientHeight
    gridTop = el.getBoundingClientRect().top - sc.getBoundingClientRect().top + sc.scrollTop
    scrollTop.value = sc.scrollTop - gridTop
  }

  function scrollToIndex(index: number): void {
    const sc = opts.scroller()
    if (!sc || root.value === null) return
    measure()
    const next = scrollTopToReveal(geometry.value, index, gridTop, sc.scrollTop, sc.clientHeight, opts.stickyTop?.() ?? 0, opts.leadIn?.() ?? 0)
    if (next !== sc.scrollTop) {
      sc.scrollTop = next
      measure()
    }
  }

  let observer: ResizeObserver | undefined
  let attached: HTMLElement | null = null
  const onScroll = (): void => measure()

  function detach(): void {
    attached?.removeEventListener('scroll', onScroll)
    attached = null
    observer?.disconnect()
  }

  function attach(sc: HTMLElement | null): void {
    detach()
    if (!sc) return
    attached = sc
    sc.addEventListener('scroll', onScroll, { passive: true })
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(() => measure())
      observer.observe(sc)
      if (root.value) observer.observe(root.value)
    }
    measure()
  }

  const onWindowResize = (): void => measure()
  onMounted(() => {
    if (typeof ResizeObserver === 'undefined') window.addEventListener('resize', onWindowResize)
    watch(() => opts.scroller(), attach, { immediate: true, flush: 'post' })
  })
  // The grid can move inside the scroller when what is above it changes.
  watch(() => opts.count(), measure, { flush: 'post' })
  onBeforeUnmount(() => {
    detach()
    window.removeEventListener('resize', onWindowResize)
  })

  return { root, columns, range, visibleRows, measure, scrollToIndex }
}
