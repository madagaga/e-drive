import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import type { PhotoItem, PhotosPage, PhotosSummary } from '../api/types'
import { navigate } from '../router/useRoute'
import PhotosView from './PhotosView.vue'

import * as photosApi from '../api/photos'
import * as duplicatesApi from '../api/duplicates'

const listPhotos = vi.spyOn(photosApi, 'listPhotos') as unknown as MockInstance<(q: unknown) => Promise<PhotosPage>>
const getPhotosSummary = vi.spyOn(photosApi, 'getPhotosSummary') as unknown as MockInstance<() => Promise<PhotosSummary>>

function photo(i: number, over: Partial<PhotoItem> = {}): PhotoItem {
  return {
    space_id: 's1',
    id: `n${i}`,
    name: `IMG_${i}.jpg`,
    path: `/IMG_${i}.jpg`,
    kind: 'image',
    mime: 'image/jpeg',
    // Today at noon, then earlier the same day: the first header must read "Today" whatever day the tests run.
    taken_at: new Date(new Date().setHours(12 - i, 0, 0, 0)).toISOString(),
    taken_source: 'exif',
    width: 400,
    height: 300,
    duration_ms: null,
    has_thumb: true,
    thumb_status: 'done',
    thumb_key: `k${i}`,
    rotation: 0,
    favorite: false,
    ...over,
  }
}

const now = new Date()
const summary = (over: Partial<PhotosSummary> = {}): PhotosSummary => ({
  months: [{ year: now.getFullYear(), month: now.getMonth() + 1, count: 3 }],
  total: 3,
  indexing: 0,
  thumbnails_pending: 0,
  pending: 0,
  skipped_spaces: [],
  ...over,
})

describe('PhotosView', () => {
  beforeEach(() => {
    Object.defineProperty(HTMLElement.prototype, 'clientWidth', { configurable: true, get: () => 1000 })
    Object.defineProperty(HTMLElement.prototype, 'clientHeight', { configurable: true, get: () => 700 })
  })
  afterEach(() => {
    listPhotos.mockReset()
    getPhotosSummary.mockReset()
    delete (HTMLElement.prototype as unknown as Record<string, unknown>).clientWidth
    delete (HTMLElement.prototype as unknown as Record<string, unknown>).clientHeight
  })

  it('renders the tiles of the first page under a date header, and the scrubber', async () => {
    listPhotos.mockResolvedValue({ items: [photo(0), photo(1, { favorite: true }), photo(2, { kind: 'video', duration_ms: 7000 })], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary())
    const w = mount(PhotosView)
    await flushPromises()
    expect(w.findAll('button.open[aria-label]')).toHaveLength(3)
    expect(w.text()).toContain('Today')
    expect(w.text()).toContain('3 items')
    expect(w.find('nav[aria-label="Jump to a date"]').exists()).toBe(true)
    expect(w.find('[aria-label="Favourite"]').exists()).toBe(true)
    w.unmount()
  })

  it('shows the empty state', async () => {
    listPhotos.mockResolvedValue({ items: [], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ months: [], total: 0 }))
    const w = mount(PhotosView)
    await flushPromises()
    expect(w.text()).toContain('No photos yet. Add a space containing images or upload some.')
    w.unmount()
  })

  it('shows the generating state while nothing is listed yet', async () => {
    listPhotos.mockResolvedValue({ items: [], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ months: [], total: 0, thumbnails_pending: 12, pending: 12 }))
    const w = mount(PhotosView)
    await flushPromises()
    expect(w.text()).toContain('Thumbnails are being generated')
    expect(w.text()).toContain('12 photos are being processed')
    w.unmount()
  })

  it('says indexing while metadata is pending and thumbnails only for the thumbnails', async () => {
    listPhotos.mockResolvedValue({ items: [], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ months: [], total: 0, indexing: 5, pending: 5 }))
    const w = mount(PhotosView)
    await flushPromises()
    expect(w.text()).toContain('5 photos are being indexed')
    expect(w.text()).not.toContain('Thumbnails are being generated')
    w.unmount()
  })

  it('has a Timeline and an Albums tab', async () => {
    listPhotos.mockResolvedValue({ items: [photo(0)], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ total: 1 }))
    const w = mount(PhotosView)
    await flushPromises()
    const tabs = w.findAll('[role="tab"]')
    expect(tabs.map((t) => t.text())).toEqual(['Timeline', 'Albums'])
    expect(tabs[0]?.attributes('aria-selected')).toBe('true')
    w.unmount()
  })

  it('selects with the check mark and shows the action bar', async () => {
    listPhotos.mockResolvedValue({ items: [photo(0), photo(1)], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ total: 2 }))
    const w = mount(PhotosView)
    await flushPromises()
    await w.find('button[aria-label="Select IMG_0.jpg"]').trigger('click')
    expect(w.text()).toContain('1 selected')
    expect(w.text()).toContain('Move to trash')
    await w.find('button[aria-label="Clear selection"]').trigger('click')
    expect(w.text()).not.toContain('selected')
    w.unmount()
  })

  it('archives the selection: it leaves the timeline at once', async () => {
    const archive = vi.spyOn(duplicatesApi, 'archiveNodes').mockResolvedValue({ updated: 1 })
    listPhotos.mockResolvedValue({ items: [photo(0), photo(1)], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ total: 2 }))
    const w = mount(PhotosView)
    await flushPromises()
    await w.find('button[aria-label="Select IMG_0.jpg"]').trigger('click')
    await w.findAll('button.btn').find((b) => b.text() === 'Archive')!.trigger('click')
    await flushPromises()
    expect(archive).toHaveBeenCalledWith([{ space_id: 's1', node_id: 'n0' }])
    expect(w.find('button[aria-label="Select IMG_0.jpg"]').exists()).toBe(false)
    expect(w.find('button[aria-label="Select IMG_1.jpg"]').exists()).toBe(true)
    archive.mockRestore()
    w.unmount()
  })

  it('reads the filters from the URL and sends them to the API', async () => {
    navigate('/photos?fav=1&kind=video')
    listPhotos.mockResolvedValue({ items: [photo(0)], next_cursor: null, skipped_spaces: [] })
    getPhotosSummary.mockResolvedValue(summary({ total: 1 }))
    const w = mount(PhotosView)
    await flushPromises()
    expect(listPhotos.mock.calls[0]?.[0]).toMatchObject({ favorite: true, kind: 'video' })
    expect((getPhotosSummary.mock.calls[0] as unknown[] | undefined)?.[1]).toMatchObject({ favorite: true, kind: 'video' })
    const fav = w.findAll('button.chip').find((b) => b.text().includes('Favourites'))!
    expect(fav.attributes('aria-pressed')).toBe('true')
    await w.findAll('button').find((b) => b.text() === 'Clear all filters')!.trigger('click')
    expect(window.location.search).toBe('')
    w.unmount()
  })
})