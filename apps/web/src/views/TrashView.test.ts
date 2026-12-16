import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import * as api from '../api/trash'
import type { TrashEntry } from '../api/trash'
import * as spacesApi from '../api/spaces'
import { navigate } from '../router/useRoute'
import { installIntersectionObserver, removeIntersectionObserver } from '../test/intersectionObserver'
import TrashView from './TrashView.vue'

beforeAll(() => {
  // jsdom has no <dialog> modal support.
  const proto = HTMLDialogElement.prototype as unknown as { showModal?: () => void; close?: () => void }
  proto.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  proto.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

afterEach(() => {
  vi.restoreAllMocks()
  removeIntersectionObserver()
})

function entry(i: number, space = 's1'): TrashEntry {
  return {
    id: `t${i}`, node_id: `n${i}`, original_path: `/dir/file-${i}.txt`, name: `file-${i}.txt`, is_dir: false, size: 10,
    trashed_at: '2026-01-01T00:00:00Z', purge_after: '2026-01-31T00:00:00Z', space_id: space, space_name: space === 's1' ? 'Docs' : 'Photos',
  }
}

describe('TrashView', () => {
  it('lists the trash of every space with the space name and restores a selection in bulk', async () => {
    installIntersectionObserver()
    vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([])
    const list = vi.spyOn(api, 'listAllTrash').mockResolvedValue({ items: [entry(1), entry(2, 's2')], next_cursor: '', skipped_spaces: [{ id: 's3', name: 'Offline disk', status: 'offline' }] })
    const restore = vi.spyOn(api, 'restoreTrashItems').mockResolvedValue({ done: 1, failed: [] })
    const w = mount(TrashView)
    await flushPromises()
    expect(list).toHaveBeenCalledWith({ space: undefined, cursor: undefined, limit: 200 }, expect.anything())
    expect(w.text()).toContain('Docs')
    expect(w.text()).toContain('Photos')
    expect(w.text()).toContain('Offline disk')
    w.find('input[aria-label="Select file-2.txt"]').setValue(true)
    await flushPromises()
    const btn = w.findAll('button').find((b) => b.text().includes('Restore') && !b.classes().includes('row-btn') && b.element.closest('.bar'))
    expect(btn).toBeTruthy()
    await btn!.trigger('click')
    await flushPromises()
    expect(restore).toHaveBeenCalledWith([{ space_id: 's2', trash_id: 't2' }])
  })

  it('filters by the name typed in the header search box (?q=) and cannot empty a filtered list', async () => {
    installIntersectionObserver()
    vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([])
    const list = vi.spyOn(api, 'listAllTrash').mockResolvedValue({ items: [entry(1)], next_cursor: '', skipped_spaces: [] })
    navigate('/trash?q=file%20%201', { replace: true })
    const w = mount(TrashView)
    await flushPromises()
    expect(list).toHaveBeenCalledWith({ space: undefined, q: 'file 1', cursor: undefined, limit: 200 }, expect.anything())
    const empty = w.findAll('button').find((b) => b.text().includes('Empty trash'))
    expect(empty?.attributes('disabled')).toBeDefined()
    // The text changes (the box rewrites the URL): the list is loaded again.
    navigate('/trash?q=zzz', { replace: true })
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith({ space: undefined, q: 'zzz', cursor: undefined, limit: 200 }, expect.anything())
    navigate('/', { replace: true })
  })
})