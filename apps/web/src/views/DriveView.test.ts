import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import type { FsNode, ListNodesResponse } from '../api/types'
import DriveView from './DriveView.vue'

import * as spacesApi from '../api/spaces'

const listNodes = vi.spyOn(spacesApi, 'listNodes') as unknown as MockInstance<(s: string, p: string) => Promise<ListNodesResponse>>

function node(id: string, name: string): FsNode {
  return { id, name, path: `/docs/${name}`, kind: 'file', size: 10, mtime: '2026-01-01T00:00:00Z', favorite: false }
}

describe('DriveView reveal (?select=)', () => {
  beforeEach(() => {
    window.history.replaceState(null, '', '/d/s1/docs?select=n2')
    Element.prototype.scrollIntoView = vi.fn()
  })
  afterEach(() => {
    listNodes.mockReset()
  })

  it('selects the item once listed, cleans the URL and lists the folder only once', async () => {
    listNodes.mockResolvedValue({
      path: '/docs',
      items: [node('n1', 'a.txt'), node('n2', 'b.txt'), node('n3', 'c.txt')],
      space_status: 'active',
      refreshed: false,
    })
    const w = mount(DriveView, { props: { spaceId: 's1', path: '/docs', select: 'n2' }, attachTo: document.body })
    await flushPromises()

    expect(w.find('#item-n2').attributes('aria-selected')).toBe('true')
    expect(w.find('#item-n1').attributes('aria-selected')).toBe('false')
    expect(window.location.search).toBe('')

    // The router re-renders the view with the cleaned URL: no reset, no reload.
    await w.setProps({ select: undefined })
    await flushPromises()
    expect(w.find('#item-n2').attributes('aria-selected')).toBe('true')
    expect(listNodes).toHaveBeenCalledTimes(1)
    expect(document.activeElement).toBe(w.find('[aria-multiselectable="true"]').element)
    expect(Element.prototype.scrollIntoView).toHaveBeenCalled()
    w.unmount()
  })
})
