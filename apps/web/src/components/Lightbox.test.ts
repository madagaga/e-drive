import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import * as spacesApi from '../api/spaces'
import * as photosApi from '../api/photos'
import * as duplicatesApi from '../api/duplicates'
import type { MediaDetail, SimilarPhoto } from '../api/types'
import { clearLightboxContext, lightboxClosedByUrl, openLightbox, setLightboxContext, type LightboxChange } from '../composables/useLightbox'
import type { LightboxItem } from '../lib/lightbox'
import { navigate } from '../router/useRoute'
import Lightbox from './Lightbox.vue'

const getMediaDetail = vi.spyOn(spacesApi, 'getMediaDetail') as unknown as MockInstance<() => Promise<MediaDetail>>
const addFavorite = vi.spyOn(spacesApi, 'addFavorite') as unknown as MockInstance<() => Promise<void>>

function video(i: number, over: Partial<LightboxItem> = {}): LightboxItem {
  return {
    space_id: 's1',
    id: `n${i}`,
    name: `clip${i}.mp4`,
    path: `/clip${i}.mp4`,
    kind: 'video',
    mime: 'video/mp4',
    taken_at: new Date(2026, 11, 7, 12 - i).toISOString(),
    width: 1280,
    height: 720,
    duration_ms: 7000,
    has_thumb: false,
    thumb_key: null,
    thumb_status: 'pending',
    favorite: false,
    rotation: 0,
    ...over,
  }
}

const detail = (i: number): MediaDetail => ({
  kind: 'video',
  mime: 'video/mp4',
  taken_at: new Date(2026, 11, 7, 12 - i).toISOString(),
  taken_source: 'exif',
  width: 1280,
  height: 720,
  duration_ms: 7000,
  has_thumb: false,
  thumb_status: 'pending',
  thumb_key: null,
  rotation: 0,
  id: `n${i}`,
  space_id: 's1',
  space_name: 'Photos',
  name: `clip${i}.mp4`,
  path: `/Trips/clip${i}.mp4`,
  folder_path: '/Trips',
  size: 2048,
  mtime: '2026-12-07T00:00:00Z',
  camera_make: 'Canon',
  camera_model: 'Canon EOS R',
  favorite: false,
  albums: [{ id: 'a1', name: 'Summer' }],
})

describe('Lightbox', () => {
  let token: symbol
  const changes: LightboxChange[] = []

  beforeEach(() => {
    changes.length = 0
    lightboxClosedByUrl()
    getMediaDetail.mockImplementation(() => Promise.resolve(detail(1)))
    addFavorite.mockResolvedValue(undefined)
    token = setLightboxContext({ items: [video(0), video(1), video(2)], onChange: (e) => changes.push(e) })
    navigate('/photos')
  })
  afterEach(() => {
    clearLightboxContext(token)
    navigate('/photos')
    getMediaDetail.mockReset()
    addFavorite.mockReset()
  })

  it('is closed without ?view=', async () => {
    const w = mount(Lightbox)
    await flushPromises()
    expect(w.find('[role="dialog"]').exists()).toBe(false)
    w.unmount()
  })

  it('opens on the picture named by the URL, with its position and details', async () => {
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n1' })
    await flushPromises()
    expect(w.find('[role="dialog"]').exists()).toBe(true)
    expect(w.find('.sub').text()).toBe('clip1.mp4 · 2 of 3')
    expect(w.find('video').exists()).toBe(true)
    expect(w.findAll('.frame')).toHaveLength(3)
    // the information panel: camera, folder, albums
    expect(w.text()).toContain('Canon EOS R')
    expect(w.text()).toContain('Photos › Trips')
    expect(w.text()).toContain('Summer')
    w.unmount()
  })

  it('walks with the arrow keys without adding history entries, and stops at the ends', async () => {
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n1' })
    await flushPromises()
    const depth = window.history.length
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
    await flushPromises()
    expect(window.location.search).toBe('?view=s1%3An2')
    expect(w.find('.sub').text()).toBe('clip2.mp4 · 3 of 3')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
    await flushPromises()
    expect(window.location.search).toBe('?view=s1%3An2')
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft' }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft' }))
    await flushPromises()
    expect(window.location.search).toBe('?view=s1%3An0')
    expect(window.history.length).toBe(depth) // replaced, not pushed: Back closes the lightbox in one step
    expect(w.find('.nav.prev').exists()).toBe(false)
    w.unmount()
  })

  it('closes with Escape and the close button, dropping the parameter', async () => {
    const w = mount(Lightbox)
    navigate('/photos?tab=albums&view=s1%3An1')
    await flushPromises()
    expect(w.find('[role="dialog"]').exists()).toBe(true)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(window.location.search).toBe('?tab=albums')
    expect(w.find('[role="dialog"]').exists()).toBe(false)
    navigate('/photos?view=s1%3An0')
    await flushPromises()
    await w.find('button[aria-label="Close (Esc)"]').trigger('click')
    await flushPromises()
    expect(window.location.search).toBe('')
    w.unmount()
  })

  it('favourites through the API and tells the view', async () => {
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n1' })
    await flushPromises()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f' }))
    await flushPromises()
    expect(addFavorite).toHaveBeenCalledTimes(1)
    expect(changes).toEqual([{ type: 'favorite', item: expect.objectContaining({ id: 'n1' }), value: true }])
    w.unmount()
  })

  it('archives only when the view allows it, through the API, and tells the view', async () => {
    const archive = vi.spyOn(duplicatesApi, 'archiveNodes').mockResolvedValue({ updated: 1 })
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n1' })
    await flushPromises()
    expect(w.find('button[aria-label^="Archive"]').exists()).toBe(false)
    clearLightboxContext(token)
    token = setLightboxContext({ items: [video(0), video(1), video(2)], onChange: (e) => changes.push(e), canArchive: true })
    await flushPromises()
    await w.find('button[aria-label^="Archive"]').trigger('click')
    await flushPromises()
    expect(archive).toHaveBeenCalledWith([{ space_id: 's1', node_id: 'n1' }])
    expect(changes).toEqual([{ type: 'archive', item: expect.objectContaining({ id: 'n1' }) }])
    archive.mockRestore()
    w.unmount()
  })

  it('loads a picture that the view does not list, alone', async () => {
    clearLightboxContext(token)
    getMediaDetail.mockImplementation(() => Promise.resolve(detail(7)))
    const w = mount(Lightbox)
    navigate('/photos?view=s1%3An7')
    await flushPromises()
    expect(w.find('.sub').text()).toBe('clip7.mp4')
    expect(w.find('.nav').exists()).toBe(false)
    expect(w.findAll('.frame')).toHaveLength(0)
    w.unmount()
  })

  it('says so when a video cannot be played', async () => {
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n1' })
    await flushPromises()
    await w.find('video').trigger('error')
    expect(w.text()).toContain('This format can’t be played in this browser.')
    expect(w.text()).toContain('Download')
    w.unmount()
  })

  it('reports a video whose codec the browser cannot play without loading it', async () => {
    clearLightboxContext(token)
    token = setLightboxContext({ items: [video(0, { codec: 'hvc1' })] })
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n0' })
    await flushPromises()
    // jsdom's canPlayType answers "" for everything: a known codec is refused, up front.
    expect(w.find('video').exists()).toBe(false)
    expect(w.text()).toContain('This format can’t be played in this browser.')
    w.unmount()
  })

  it('offers the video of a Live Photo behind a LIVE badge and the similar photos in the panel', async () => {
    const still = { ...video(0), kind: 'image' as const, mime: 'image/jpeg', name: 'IMG_0.jpg', path: '/IMG_0.jpg', live_video: 'v9' }
    clearLightboxContext(token)
    token = setLightboxContext({ items: [still] })
    getMediaDetail.mockImplementation(() => Promise.resolve({ ...detail(0), id: 'v9', path: '/IMG_0.mov' }))
    const similar = vi.spyOn(photosApi, 'getSimilarPhotos').mockResolvedValue({
      items: [{ ...photo('s2'), distance: 2 }],
      pending: false,
      skipped_spaces: [],
    })
    const w = mount(Lightbox)
    openLightbox({ space_id: 's1', id: 'n0' })
    await flushPromises()
    expect(w.find('.live-video').exists()).toBe(false)
    const badge = w.find('.live-badge')
    expect(badge.exists()).toBe(true)
    await badge.trigger('click')
    await flushPromises()
    const v = w.find('video.live-video')
    expect(v.exists()).toBe(true)
    expect(v.attributes('src')).toContain('IMG_0.mov')
    await v.trigger('ended')
    expect(w.find('video.live-video').exists()).toBe(false)
    // similar photos
    expect(similar).toHaveBeenCalledWith('s1', 'n0', { limit: 30 })
    expect(w.find('.similar h3').text()).toBe('Similar photos (1)')
    await w.find('.sim').trigger('click')
    expect(window.location.search).toBe('?view=s1%3As2')
    similar.mockRestore()
    w.unmount()
  })

  it('stops probing the large version of pictures the user moved away from', async () => {
    vi.useFakeTimers()
    const counts = new Map<string, number>()
    const fetchMock = vi.fn((input: RequestInfo | URL) => {
      const url = String(input)
      counts.set(url, (counts.get(url) ?? 0) + 1)
      return Promise.resolve(new Response(null, { status: 202 }))
    })
    vi.stubGlobal('fetch', fetchMock)
    const images = Array.from({ length: 8 }, (_, i) =>
      video(i, { kind: 'image', mime: 'image/jpeg', name: `p${i}.jpg`, path: `/p${i}.jpg`, has_thumb: true, thumb_key: `k${i}`, thumb_status: 'done' }),
    )
    const tk = setLightboxContext({ items: images, onChange: () => undefined })
    const w = mount(Lightbox)
    try {
      openLightbox({ space_id: 's1', id: 'n0' })
      await vi.advanceTimersByTimeAsync(0)
      const forFirst = () => [...counts].filter(([u]) => u.includes('k0')).reduce((a, [, n]) => a + n, 0)
      expect(forFirst()).toBe(1)
      // Jump far away: n0 leaves the preload window, its retry loop must stop.
      openLightbox({ space_id: 's1', id: 'n7' })
      await vi.advanceTimersByTimeAsync(0)
      const before = forFirst()
      await vi.advanceTimersByTimeAsync(30_000)
      expect(forFirst()).toBe(before)
      // The picture on screen keeps being probed.
      const forLast = [...counts].filter(([u]) => u.includes('k7')).reduce((a, [, n]) => a + n, 0)
      expect(forLast).toBeGreaterThan(1)
    } finally {
      w.unmount()
      clearLightboxContext(tk)
      vi.unstubAllGlobals()
      vi.useRealTimers()
    }
  })
})

function photo(id: string): SimilarPhoto {
  return {
    space_id: 's1', id, name: `${id}.jpg`, path: `/${id}.jpg`, kind: 'image', mime: 'image/jpeg', taken_at: '2026-12-07T10:00:00Z', taken_source: 'exif',
    width: 10, height: 10, duration_ms: null, has_thumb: true, thumb_status: 'done', thumb_key: `k${id}`, rotation: 0, favorite: false, distance: 0,
  }
}
