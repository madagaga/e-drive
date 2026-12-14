import { nextTick, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'

// Progressive loading: a sentinel element at the end of a list is observed, and `loadMore` is called while it is
// (nearly) visible. One load at a time; after each load the sentinel is observed again, so a page that did not fill
// the viewport is followed by the next one. Without IntersectionObserver nothing loads by itself: `supported` is
// false and the owner shows a button that calls `loadMore()`.

export interface InfiniteScrollOptions {
  /** Loads the next chunk. A rejection stops the automatic loading until `retry()` or the next `done` change. */
  loadMore: () => Promise<void> | void
  /** True when there is nothing more to load (or loading should be paused, for example after an error). */
  done: () => boolean
  /** The scroll container; null (the default) is the viewport. */
  root?: () => Element | null
  /** How far before the sentinel is visible the next chunk is requested. */
  rootMargin?: string
}

export interface InfiniteScroll {
  /** Bind to the sentinel element with `ref="sentinel"`. */
  sentinel: Ref<HTMLElement | null>
  loading: Ref<boolean>
  /** False when IntersectionObserver is missing: show a "Load more" button wired to `loadMore`. */
  supported: boolean
  /** Loads the next chunk now (the button); does nothing while loading or when done. */
  loadMore: () => Promise<void>
}

export function useInfiniteScroll(opts: InfiniteScrollOptions): InfiniteScroll {
  const sentinel = ref<HTMLElement | null>(null)
  const loading = ref(false)
  const supported = typeof IntersectionObserver !== 'undefined'
  let io: IntersectionObserver | null = null
  let alive = true
  let failed = false

  async function loadMore(): Promise<void> {
    if (loading.value || opts.done()) return
    loading.value = true
    failed = false
    try {
      await opts.loadMore()
    } catch {
      failed = true
    } finally {
      loading.value = false
    }
    if (!alive || failed) return
    // Let the new items render, then ask for a fresh visibility report: if the sentinel is still in view, go on.
    await nextTick()
    observe()
  }

  function onIntersect(entries: IntersectionObserverEntry[]): void {
    if (entries.some((e) => e.isIntersecting)) void loadMore()
  }

  function disconnect(): void {
    io?.disconnect()
    io = null
  }

  // (Re)starts the observation: a new observer reports the current state at once, even if it did not change.
  function observe(): void {
    disconnect()
    const el = sentinel.value
    if (!alive || !supported || !el || opts.done()) return
    io = new IntersectionObserver(onIntersect, { root: opts.root?.() ?? null, rootMargin: opts.rootMargin ?? '400px 0px' })
    io.observe(el)
  }

  onMounted(observe)
  watch([sentinel, opts.done], () => {
    failed = false
    observe()
  }, { flush: 'post' })
  onBeforeUnmount(() => {
    alive = false
    disconnect()
  })

  return { sentinel, loading, supported, loadMore }
}
