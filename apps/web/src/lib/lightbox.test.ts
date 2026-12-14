import { describe, expect, it } from 'vitest'
import type { FsNode } from '../api/types'
import {
  MAX_ZOOM,
  cameraLabel,
  canUseOriginal,
  clampPan,
  clampScale,
  distance,
  doubleClickScale,
  filmstripRange,
  fitSize,
  formatView,
  indexOfRef,
  itemFromNode,
  largeIsOriginal,
  largeRetryDelay,
  loadedWidth,
  megapixels,
  needsOriginal,
  parseView,
  pinchScale,
  preloadOrder,
  stepIndex,
  swipeOf,
  turned,
  unzoomed,
  wheelFactor,
  withView,
  zoomAt,
  type Rotation,
} from './lightbox'

describe('URL state', () => {
  it('formats and parses ?view=<space>:<node>', () => {
    expect(formatView({ spaceId: 's1', nodeId: 'n-2' })).toBe('s1:n-2')
    expect(parseView('?view=s1:n-2')).toEqual({ spaceId: 's1', nodeId: 'n-2' })
    expect(parseView('?x=1&view=s1%3An-2')).toEqual({ spaceId: 's1', nodeId: 'n-2' })
  })

  it('keeps everything after the first colon as the node id', () => {
    expect(parseView('?view=s:a:b')).toEqual({ spaceId: 's', nodeId: 'a:b' })
  })

  it('rejects an absent or malformed value', () => {
    for (const s of ['', '?', '?view=', '?view=abc', '?view=:n', '?view=s:', '?other=s:n']) expect(parseView(s)).toBeNull()
  })

  it('sets and removes the parameter without touching the others', () => {
    expect(withView('', { spaceId: 's', nodeId: 'n' })).toBe('?view=s%3An')
    expect(withView('?tab=albums', { spaceId: 's', nodeId: 'n' })).toBe('?tab=albums&view=s%3An')
    expect(withView('?view=s%3Aold&tab=albums', { spaceId: 's', nodeId: 'new' })).toBe('?view=s%3Anew&tab=albums')
    expect(withView('?view=s%3An&tab=albums', null)).toBe('?tab=albums')
    expect(withView('?view=s%3An', null)).toBe('')
    expect(parseView(withView('', { spaceId: 'a b', nodeId: 'c/d' }))).toEqual({ spaceId: 'a b', nodeId: 'c/d' })
  })
})

describe('neighbours', () => {
  const items = [
    { space_id: 'a', id: '1' },
    { space_id: 'a', id: '2' },
    { space_id: 'b', id: '1' },
  ]

  it('finds an item by space and id', () => {
    expect(indexOfRef(items, { spaceId: 'b', nodeId: '1' })).toBe(2)
    expect(indexOfRef(items, { spaceId: 'b', nodeId: '2' })).toBe(-1)
  })

  it('steps without wrapping', () => {
    expect(stepIndex(0, 3, 1)).toBe(1)
    expect(stepIndex(2, 3, 1)).toBe(2)
    expect(stepIndex(0, 3, -1)).toBe(0)
    expect(stepIndex(1, 3, -1)).toBe(0)
    expect(stepIndex(0, 0, 1)).toBe(-1)
  })

  it('orders the preloads nearest first, next before previous', () => {
    expect(preloadOrder(5, 10, 2)).toEqual([6, 4, 7, 3])
    expect(preloadOrder(0, 10, 2)).toEqual([1, 2])
    expect(preloadOrder(9, 10, 2)).toEqual([8, 7])
    expect(preloadOrder(0, 1, 3)).toEqual([])
  })

  it('windows the filmstrip around the current picture', () => {
    expect(filmstripRange(0, 5, 9)).toEqual([0, 5])
    expect(filmstripRange(0, 100, 9)).toEqual([0, 9])
    expect(filmstripRange(50, 100, 9)).toEqual([46, 55])
    expect(filmstripRange(99, 100, 9)).toEqual([91, 100])
  })

  it('turns a quarter turn either way', () => {
    expect(turned(0, 'right')).toBe(90)
    expect(turned(270, 'right')).toBe(0)
    expect(turned(0, 'left')).toBe(270)
    expect(turned(90, 'left')).toBe(0)
    expect(turned(180, 'left')).toBe(90)
  })
})

describe('itemFromNode', () => {
  const node = (over: Partial<FsNode>): FsNode => ({
    id: 'n1',
    name: 'a.jpg',
    path: '/Trips/a.jpg',
    kind: 'file',
    size: 10,
    mtime: '2024-01-01T00:00:00Z',
    favorite: true,
    media: {
      kind: 'image',
      mime: 'image/jpeg',
      taken_at: '2024-01-01T00:00:00Z',
      taken_source: 'exif',
      width: 40,
      height: 30,
      duration_ms: null,
      has_thumb: true,
      thumb_status: 'done',
      thumb_key: 'k',
      rotation: 90,
    },
    ...over,
  })

  it('maps a media file of a listing', () => {
    expect(itemFromNode('s', node({}))).toMatchObject({ space_id: 's', id: 'n1', path: '/Trips/a.jpg', favorite: true, rotation: 90, thumb_key: 'k', kind: 'image' })
  })

  it('ignores folders and files without media', () => {
    expect(itemFromNode('s', node({ kind: 'folder' }))).toBeNull()
    expect(itemFromNode('s', node({ media: null }))).toBeNull()
  })
})

describe('zoom', () => {
  const stage = { w: 1000, h: 600 }
  const fit = fitSize({ w: 2000, h: 1000 }, stage) // 1000 x 500

  it('fits without enlarging past the limit', () => {
    expect(fit).toEqual({ w: 1000, h: 500 })
    expect(fitSize({ w: 100, h: 50 }, stage)).toEqual({ w: 100, h: 50 })
    expect(fitSize({ w: 100, h: 50 }, stage, 4)).toEqual({ w: 400, h: 200 })
    expect(fitSize({ w: 0, h: 50 }, stage)).toEqual({ w: 0, h: 0 })
  })

  it('clamps the scale', () => {
    expect(clampScale(0.2)).toBe(1)
    expect(clampScale(100)).toBe(MAX_ZOOM)
  })

  it('zooms about a point and keeps it fixed on screen', () => {
    const v = zoomAt(unzoomed, 2, { x: 200, y: 0 }, stage, fit)
    expect(v.scale).toBe(2)
    // the point at +200 stays at +200: x = 200 - 200 * 2 = -200
    expect(v.x).toBe(-200)
    expect(v.y).toBe(0)
  })

  it('stops at the edges of the picture', () => {
    const v = zoomAt(unzoomed, 2, { x: 500, y: 300 }, stage, fit)
    // The picture is 2000 x 1000 zoomed: at most 500 px of pan horizontally, 200 px vertically (stage 600).
    expect(v).toEqual({ scale: 2, x: -500, y: -200 })
    expect(clampPan({ scale: 2, x: 9999, y: -9999 }, stage, fit)).toEqual({ scale: 2, x: 500, y: -200 })
  })

  it('centres a picture that is smaller than the stage', () => {
    expect(clampPan({ scale: 1.2, x: 50, y: 50 }, stage, { w: 500, h: 300 })).toEqual({ scale: 1.2, x: 0, y: 0 })
  })

  it('returns to the fit when zooming out to the minimum', () => {
    const z = zoomAt(unzoomed, 2, { x: 0, y: 0 }, stage, fit)
    expect(zoomAt(z, 0.5, { x: 0, y: 0 }, stage, fit)).toEqual(unzoomed)
    expect(zoomAt(unzoomed, 0.5, { x: 0, y: 0 }, stage, fit)).toBe(unzoomed)
  })

  it('does not exceed the maximum', () => {
    const z = zoomAt(unzoomed, 100, { x: 0, y: 0 }, stage, fit)
    expect(z.scale).toBe(MAX_ZOOM)
    expect(zoomAt(z, 2, { x: 0, y: 0 }, stage, fit)).toBe(z)
  })

  it('turns wheel deltas into factors', () => {
    expect(wheelFactor(0)).toBe(1)
    expect(wheelFactor(-100)).toBeGreaterThan(1)
    expect(wheelFactor(100)).toBeLessThan(1)
    expect(wheelFactor(-100) * wheelFactor(100)).toBeCloseTo(1)
    expect(wheelFactor(-3, 1)).toBeCloseTo(wheelFactor(-48, 0))
  })

  it('scales a pinch', () => {
    expect(distance({ x: 0, y: 0 }, { x: 3, y: 4 })).toBe(5)
    expect(pinchScale(1, 100, 250)).toBe(2.5)
    expect(pinchScale(2, 100, 10)).toBe(1)
    expect(pinchScale(2, 0, 10)).toBe(2)
  })

  it('toggles on double click', () => {
    expect(doubleClickScale(1)).toBe(2.5)
    expect(doubleClickScale(2.5)).toBe(1)
  })

  it('asks for the original when the large version runs out of pixels', () => {
    // 1000 px wide on screen, 1920 px loaded, 1x screen: fine until zoomed to about 2.4x
    expect(needsOriginal(1, 1000, 1920)).toBe(false)
    expect(needsOriginal(2, 1000, 1920)).toBe(false)
    expect(needsOriginal(3, 1000, 1920)).toBe(true)
    // a 2x screen needs it sooner
    expect(needsOriginal(1.5, 1000, 1920, 2)).toBe(true)
    expect(needsOriginal(8, 1000, 0)).toBe(false)
  })
})

describe('swipe', () => {
  it('goes left to the next picture and right to the previous one', () => {
    expect(swipeOf(-80, 5, 500)).toBe('next')
    expect(swipeOf(80, -5, 500)).toBe('prev')
  })

  it('accepts a short quick flick but not a short slow drag', () => {
    expect(swipeOf(-30, 0, 120)).toBe('next')
    expect(swipeOf(-30, 0, 600)).toBeNull()
    expect(swipeOf(-10, 0, 50)).toBeNull()
  })

  it('ignores diagonal drags and closes on a long drag down', () => {
    expect(swipeOf(-80, 70, 400)).toBeNull()
    expect(swipeOf(5, 140, 400)).toBe('close')
    expect(swipeOf(5, -140, 400)).toBeNull()
    expect(swipeOf(5, 60, 400)).toBeNull()
  })
})

describe('texts', () => {
  it('formats megapixels', () => {
    expect(megapixels(4032, 3024)).toBe('12 MP')
    expect(megapixels(1600, 1200)).toBe('1.9 MP')
    expect(megapixels(null, 10)).toBe('')
  })

  it('does not repeat the make in the model', () => {
    expect(cameraLabel('Canon', 'Canon EOS R')).toBe('Canon EOS R')
    expect(cameraLabel('Google', 'Pixel 8')).toBe('Google Pixel 8')
    expect(cameraLabel(null, 'Pixel 8')).toBe('Pixel 8')
    expect(cameraLabel('Canon', null)).toBe('Canon')
    expect(cameraLabel(null, null)).toBe('')
  })
})
describe('large version', () => {
  const img = { kind: 'image' as const, mime: 'image/jpeg', rotation: 0 as Rotation, width: 1600, height: 900 }

  it('serves a small native picture as it is', () => {
    expect(largeIsOriginal(img)).toBe(true)
    expect(largeIsOriginal({ ...img, width: 1920, height: 1080 })).toBe(true)
    expect(largeIsOriginal({ ...img, width: 4000, height: 3000 })).toBe(false)
    expect(largeIsOriginal({ ...img, width: null, height: null })).toBe(false)
    expect(largeIsOriginal({ ...img, rotation: 90 as const })).toBe(false)
    expect(largeIsOriginal({ ...img, mime: 'image/heic' })).toBe(false)
    expect(largeIsOriginal({ ...img, kind: 'video' as never })).toBe(false)
  })

  it('shows the original at deep zoom only when the browser can render it and it is not rotated', () => {
    expect(canUseOriginal(img)).toBe(true)
    expect(canUseOriginal({ ...img, mime: 'image/tiff' })).toBe(false)
    expect(canUseOriginal({ ...img, rotation: 180 as const })).toBe(false)
  })

  it('knows how many pixels are loaded', () => {
    expect(loadedWidth({ width: 4000, height: 2000 })).toBe(1920)
    expect(loadedWidth({ width: 3000, height: 6000 })).toBe(960)
    expect(loadedWidth({ width: 800, height: 600 })).toBe(800)
    expect(loadedWidth({ width: null, height: 600 })).toBe(0)
  })

  it('polls quickly at first, then slowly', () => {
    expect(largeRetryDelay(0)).toBe(300)
    expect(largeRetryDelay(1)).toBe(450)
    expect(largeRetryDelay(30)).toBe(2000)
  })
})