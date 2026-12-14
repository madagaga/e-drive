import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick, ref } from 'vue'
import { fireIntersection, installIntersectionObserver, liveObservers, MockIntersectionObserver, removeIntersectionObserver } from '../test/intersectionObserver'
import { useInfiniteScroll, type InfiniteScrollOptions } from './useInfiniteScroll'

function host(opts: InfiniteScrollOptions) {
  let api!: ReturnType<typeof useInfiniteScroll>
  const C = defineComponent({
    setup() {
      api = useInfiniteScroll(opts)
      return () => h('div', [h('div', { ref: api.sentinel, class: 'sentinel' })])
    },
  })
  const w = mount(C, { attachTo: document.body })
  return { w, api: () => api }
}

describe('useInfiniteScroll', () => {
  beforeEach(() => installIntersectionObserver())
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.replaceChildren()
  })

  it('observes the sentinel with the root and margin, and loads when it intersects', async () => {
    const root = document.createElement('div')
    const loadMore = vi.fn(async () => {})
    const { w } = host({ loadMore, done: () => false, root: () => root, rootMargin: '300px 0px' })
    await nextTick()
    const [io] = liveObservers()
    expect(io!.options).toMatchObject({ root, rootMargin: '300px 0px' })
    expect(io!.elements).toEqual([w.find('.sentinel').element])
    fireIntersection(false)
    expect(loadMore).not.toHaveBeenCalled()
    fireIntersection(true)
    await flushPromises()
    expect(loadMore).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('does not run two loads at once', async () => {
    let finish!: () => void
    const loadMore = vi.fn(() => new Promise<void>((r) => (finish = r)))
    const { w } = host({ loadMore, done: () => false })
    await nextTick()
    fireIntersection(true)
    fireIntersection(true)
    fireIntersection(true)
    expect(loadMore).toHaveBeenCalledTimes(1)
    finish()
    await flushPromises()
    w.unmount()
  })

  it('observes again after a load, and loads again while the sentinel stays visible', async () => {
    let n = 0
    const loadMore = vi.fn(async () => {
      n++
    })
    const { w } = host({ loadMore, done: () => n >= 3 })
    await nextTick()
    const created = MockIntersectionObserver.created
    fireIntersection(true)
    await flushPromises()
    // A fresh observer was started after the load; it reports the sentinel as still visible.
    expect(MockIntersectionObserver.created).toBeGreaterThan(created)
    fireIntersection(true)
    await flushPromises()
    fireIntersection(true)
    await flushPromises()
    expect(loadMore).toHaveBeenCalledTimes(3)
    // done: nothing observes any more, and a stray report loads nothing.
    expect(liveObservers()).toHaveLength(0)
    w.unmount()
  })

  it('does not observe, and does not load, when done', async () => {
    const loadMore = vi.fn()
    const { w, api } = host({ loadMore, done: () => true })
    await nextTick()
    expect(liveObservers()).toHaveLength(0)
    await api().loadMore()
    expect(loadMore).not.toHaveBeenCalled()
    w.unmount()
  })

  it('starts again when done goes back to false', async () => {
    const done = ref(true)
    const loadMore = vi.fn(async () => {})
    const { w } = host({ loadMore, done: () => done.value })
    await nextTick()
    expect(liveObservers()).toHaveLength(0)
    done.value = false
    await nextTick()
    expect(liveObservers()).toHaveLength(1)
    w.unmount()
  })

  it('stops the automatic loading after a failure', async () => {
    const loadMore = vi.fn(async () => {
      throw new Error('boom')
    })
    const { w, api } = host({ loadMore, done: () => false })
    await nextTick()
    const created = MockIntersectionObserver.created
    fireIntersection(true)
    await flushPromises()
    expect(loadMore).toHaveBeenCalledTimes(1)
    expect(MockIntersectionObserver.created).toBe(created)
    expect(api().loading.value).toBe(false)
    w.unmount()
  })

  it('disconnects on unmount', async () => {
    const { w } = host({ loadMore: async () => {}, done: () => false })
    await nextTick()
    expect(liveObservers()).toHaveLength(1)
    w.unmount()
    expect(liveObservers()).toHaveLength(0)
  })

  it('reports it is unsupported without IntersectionObserver, and loadMore still works by hand', async () => {
    removeIntersectionObserver()
    const loadMore = vi.fn(async () => {})
    const { w, api } = host({ loadMore, done: () => false })
    await nextTick()
    expect(api().supported).toBe(false)
    expect(MockIntersectionObserver.created).toBe(0)
    await api().loadMore()
    expect(loadMore).toHaveBeenCalledTimes(1)
    w.unmount()
  })
})
