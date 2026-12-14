import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireIntersection, installIntersectionObserver, liveObservers, removeIntersectionObserver } from '../test/intersectionObserver'
import InfiniteLoader from './InfiniteLoader.vue'

const props = { label: 'Load more', loadingLabel: 'Loading…' }

describe('InfiniteLoader', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.replaceChildren()
  })

  describe('with IntersectionObserver', () => {
    beforeEach(() => installIntersectionObserver())

    it('loads when the sentinel is visible, observing the nearest scrolling ancestor, and has no button', async () => {
      const load = vi.fn(async () => {})
      const scroller = document.createElement('div')
      scroller.style.overflowY = 'auto'
      document.body.append(scroller)
      const w = mount(InfiniteLoader, { props: { ...props, load, done: false }, attachTo: scroller })
      await flushPromises()
      expect(liveObservers()[0]!.options?.root).toBe(scroller)
      expect(w.find('button').exists()).toBe(false)
      fireIntersection(true)
      await flushPromises()
      expect(load).toHaveBeenCalledTimes(1)
      w.unmount()
    })

    it('announces loading in a polite status and renders nothing when done', async () => {
      let finish!: () => void
      const load = vi.fn(() => new Promise<void>((r) => (finish = r)))
      const w = mount(InfiniteLoader, { props: { ...props, load, done: false, info: 'Showing 1 of 9' }, attachTo: document.body })
      await flushPromises()
      expect(w.find('[role=status]').text()).toBe('Showing 1 of 9')
      fireIntersection(true)
      await flushPromises()
      expect(w.find('[role=status]').text()).toBe('Loading…')
      finish()
      await flushPromises()
      await w.setProps({ done: true })
      expect(w.find('.infinite').exists()).toBe(false)
      w.unmount()
    })
  })

  it('shows a Load more button without IntersectionObserver', async () => {
    removeIntersectionObserver()
    const load = vi.fn(async () => {})
    const w = mount(InfiniteLoader, { props: { ...props, load, done: false }, attachTo: document.body })
    const button = w.find('button')
    expect(button.text()).toBe('Load more')
    await button.trigger('click')
    expect(load).toHaveBeenCalledTimes(1)
    w.unmount()
  })
})
