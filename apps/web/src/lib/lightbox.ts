// Pure helpers of the lightbox: URL state, neighbours, zoom and swipe maths. Nothing here touches the DOM.

import type { FsNode, MediaInfo } from '../api/types'
import { formatNumber } from '../i18n'
import { t } from '../i18n/photos'

/** The rotation of a picture in degrees clockwise (the spec lists these four values). */
export type Rotation = MediaInfo['rotation']

/** What the lightbox needs to know about a picture or video; PhotoItem fits, FsNode converts with itemFromNode(). */
export interface LightboxItem {
  space_id: string
  id: string
  name: string
  /** Path of the file in its space. */
  path: string
  kind: 'image' | 'video'
  mime: string
  taken_at: string | null
  width: number | null
  height: number | null
  duration_ms: number | null
  has_thumb: boolean
  thumb_key: string | null
  thumb_status: MediaInfo['thumb_status']
  favorite: boolean
  rotation: Rotation
  /** Live Photo: node id of the video that goes with this still. */
  live_video?: string | null
  /** Video codec (four-character code), when the server knows it. */
  codec?: string | null
}

export function itemKey(it: { space_id: string; id: string }): string {
  return `${it.space_id}/${it.id}`
}

/** The lightbox item of a media file of a folder listing; null for anything that is not an image or a video. */
export function itemFromNode(spaceId: string, n: FsNode): LightboxItem | null {
  const m = n.media
  if (n.kind !== 'file' || !m) return null
  return {
    space_id: spaceId,
    id: n.id,
    name: n.name,
    path: n.path,
    kind: m.kind,
    mime: m.mime,
    taken_at: m.taken_at,
    width: m.width,
    height: m.height,
    duration_ms: m.duration_ms,
    has_thumb: m.has_thumb,
    thumb_key: m.thumb_key,
    thumb_status: m.thumb_status,
    favorite: n.favorite,
    rotation: m.rotation,
    live_video: m.live_video ?? null,
    codec: m.codec ?? null,
  }
}

// ---- URL state ---------------------------------------------------------------------------

export interface ViewRef {
  spaceId: string
  nodeId: string
}

/** Name of the query parameter that holds the open picture: ?view=<space>:<node>. */
export const VIEW_PARAM = 'view'

/** "space:node" */
export function formatView(r: ViewRef): string {
  return `${r.spaceId}:${r.nodeId}`
}

/** Reads ?view=<space>:<node> from a location search string; null when absent or malformed. */
export function parseView(search: string): ViewRef | null {
  const v = new URLSearchParams(search).get(VIEW_PARAM)
  if (!v) return null
  const i = v.indexOf(':')
  if (i <= 0 || i === v.length - 1) return null
  return { spaceId: v.slice(0, i), nodeId: v.slice(i + 1) }
}

/** The search string with ?view= set to `r`, or removed when r is null; the other parameters are kept. */
export function withView(search: string, r: ViewRef | null): string {
  const p = new URLSearchParams(search)
  if (r) p.set(VIEW_PARAM, formatView(r))
  else p.delete(VIEW_PARAM)
  const s = p.toString()
  return s ? `?${s}` : ''
}

// ---- Neighbours --------------------------------------------------------------------------

/** Index of the item that `ref` names, -1 when it is not in the list. */
export function indexOfRef(items: readonly { space_id: string; id: string }[], r: ViewRef): number {
  return items.findIndex((it) => it.space_id === r.spaceId && it.id === r.nodeId)
}

/** The index one step away; stays on the ends (no wrap), -1 for an empty list. */
export function stepIndex(i: number, n: number, dir: 1 | -1): number {
  if (n <= 0) return -1
  return Math.min(n - 1, Math.max(0, i + dir))
}

/**
 * Indexes to preload around `i`, nearest first and the next picture before the previous one at equal distance:
 * [i+1, i-1, i+2, i-2, ...] within `radius`, clipped to the list.
 */
export function preloadOrder(i: number, n: number, radius: number): number[] {
  const out: number[] = []
  for (let d = 1; d <= radius; d++) {
    if (i + d < n) out.push(i + d)
    if (i - d >= 0) out.push(i - d)
  }
  return out
}

/** Window [start, end) of at most `size` thumbnails of the filmstrip, centred on `i` as far as the list allows. */
export function filmstripRange(i: number, n: number, size: number): [number, number] {
  if (n <= size) return [0, n]
  const start = Math.min(n - size, Math.max(0, i - Math.floor(size / 2)))
  return [start, start + size]
}

// ---- Large version and original ----------------------------------------------------------

/** Formats every browser renders: their original can be shown as it is. */
export const NATIVE_IMAGE_MIMES: readonly string[] = ['image/jpeg', 'image/png', 'image/webp', 'image/gif', 'image/avif']

/** The longest side, in pixels, of the large derivative the server makes. */
export const LARGE_SIDE = 1920

export function isNativeImage(mime: string): boolean {
  return NATIVE_IMAGE_MIMES.includes(mime)
}

/** True when the original can be shown in place of the large derivative at deep zoom: a native picture, not rotated. */
export function canUseOriginal(it: Pick<LightboxItem, 'kind' | 'mime' | 'rotation'>): boolean {
  return it.kind === 'image' && it.rotation === 0 && isNativeImage(it.mime)
}

/** True when the server serves the original itself as the large version (native, not rotated, no bigger than the large size). */
export function largeIsOriginal(it: Pick<LightboxItem, 'kind' | 'mime' | 'rotation' | 'width' | 'height'>): boolean {
  return canUseOriginal(it) && !!it.width && !!it.height && Math.max(it.width, it.height) <= LARGE_SIDE
}

/** Width in pixels of what is loaded once the large version is there (the picture is never enlarged). */
export function loadedWidth(it: Pick<LightboxItem, 'width' | 'height'>): number {
  if (!it.width || !it.height) return 0
  return it.width * Math.min(1, LARGE_SIDE / Math.max(it.width, it.height))
}

/** Delay before asking again for a large version that is being generated (HTTP 202): 0.3 s growing to 2 s. */
export function largeRetryDelay(attempt: number): number {
  return Math.min(2000, Math.round(300 * 1.5 ** attempt))
}

// ---- Rotation ----------------------------------------------------------------------------

/** The rotation after turning a quarter turn to the left or right (degrees clockwise, 0-270). */
export function turned(current: number, dir: 'left' | 'right'): Rotation {
  return ((((current + (dir === 'right' ? 90 : -90)) % 360) + 360) % 360) as Rotation
}

// ---- Zoom --------------------------------------------------------------------------------

export const MIN_ZOOM = 1
export const MAX_ZOOM = 8

export interface Size {
  w: number
  h: number
}

/** Zoom state: the picture, fitted in the stage, is scaled by `scale` about its centre, then moved by (x, y) pixels. */
export interface ZoomView {
  scale: number
  x: number
  y: number
}

export const unzoomed: ZoomView = { scale: 1, x: 0, y: 0 }

export function clampScale(s: number): number {
  return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, s))
}

/** Size of a picture of natural size `img` fitted (never enlarged beyond `maxUpscale`) in a stage. */
export function fitSize(img: Size, stage: Size, maxUpscale = 1): Size {
  if (img.w <= 0 || img.h <= 0 || stage.w <= 0 || stage.h <= 0) return { w: 0, h: 0 }
  const k = Math.min(stage.w / img.w, stage.h / img.h, maxUpscale)
  return { w: img.w * k, h: img.h * k }
}

/** Keeps the zoomed picture covering the stage (centred along an axis where it is smaller than the stage). */
export function clampPan(v: ZoomView, stage: Size, fit: Size): ZoomView {
  const limit = (stageLen: number, fitLen: number): number => Math.max(0, (fitLen * v.scale - stageLen) / 2)
  const lx = limit(stage.w, fit.w)
  const ly = limit(stage.h, fit.h)
  return { scale: v.scale, x: Math.min(lx, Math.max(-lx, v.x)), y: Math.min(ly, Math.max(-ly, v.y)) }
}

/**
 * Multiplies the scale by `factor` keeping the point under `anchor` (relative to the stage centre) fixed.
 * Returns the unzoomed view when the scale falls back to the minimum.
 */
export function zoomAt(v: ZoomView, factor: number, anchor: { x: number; y: number }, stage: Size, fit: Size): ZoomView {
  const scale = clampScale(v.scale * factor)
  if (scale === v.scale) return v
  if (scale <= MIN_ZOOM) return unzoomed
  const k = scale / v.scale
  return clampPan({ scale, x: anchor.x - (anchor.x - v.x) * k, y: anchor.y - (anchor.y - v.y) * k }, stage, fit)
}

/** Zoom factor of one wheel event (a notch of 100 is about 22 %); pinch gestures of trackpads arrive as ctrl+wheel. */
export function wheelFactor(deltaY: number, deltaMode = 0): number {
  const px = deltaMode === 1 ? deltaY * 16 : deltaMode === 2 ? deltaY * 400 : deltaY
  return Math.exp(-px * 0.002)
}

export function distance(a: { x: number; y: number }, b: { x: number; y: number }): number {
  return Math.hypot(a.x - b.x, a.y - b.y)
}

/** Scale after a pinch whose fingers moved from `startDist` apart to `dist` apart, from `startScale`. */
export function pinchScale(startScale: number, startDist: number, dist: number): number {
  if (startDist <= 0) return startScale
  return clampScale(startScale * (dist / startDist))
}

/** Scale of a double click: zoom in to 2.5x, or back to the fit when already zoomed. */
export function doubleClickScale(current: number): number {
  return current > 1.05 ? MIN_ZOOM : 2.5
}

/**
 * True when the picture is zoomed so far that the large derivative no longer has enough pixels: the displayed
 * width, in device pixels, exceeds the width of what is loaded by 25 %. Then the original is loaded.
 */
export function needsOriginal(scale: number, fitWidth: number, loadedWidth: number, devicePixelRatio = 1): boolean {
  if (loadedWidth <= 0) return false
  return scale * fitWidth * devicePixelRatio > loadedWidth * 1.25
}

// ---- Swipe -------------------------------------------------------------------------------

export type Swipe = 'next' | 'prev' | 'close' | null

/**
 * Meaning of a one-finger drag: a mostly horizontal drag of 50 px (or a quick flick of 24 px within 300 ms) goes
 * to the next picture (leftwards) or the previous one; a mostly vertical drag downwards of 100 px closes.
 */
export function swipeOf(dx: number, dy: number, ms: number): Swipe {
  const ax = Math.abs(dx)
  const ay = Math.abs(dy)
  if (ax > ay * 1.5) {
    if (ax >= 50 || (ax >= 24 && ms <= 300)) return dx < 0 ? 'next' : 'prev'
    return null
  }
  if (ay > ax * 1.5 && dy >= 100) return 'close'
  return null
}

// ---- Texts -------------------------------------------------------------------------------

/** "12.2 MP" for a picture size; "" when unknown. */
export function megapixels(w: number | null, h: number | null): string {
  if (!w || !h) return ''
  const mp = (w * h) / 1_000_000
  const digits = mp >= 10 ? 0 : 1
  return t('lightbox.megapixels', { value: formatNumber(mp, { minimumFractionDigits: digits, maximumFractionDigits: digits }) })
}

/** Label of a source of a capture time. */
export function takenSourceLabel(src: 'exif' | 'sidecar' | 'file' | 'upload' | null): string {
  switch (src) {
    case 'exif':
      return t('lightbox.takenExif')
    case 'sidecar':
      return t('lightbox.takenSidecar')
    case 'file':
      return t('lightbox.takenFile')
    case 'upload':
      return t('lightbox.takenUpload')
    default:
      return ''
  }
}

/** "Camera make model" without repeating the make when the model starts with it ("Canon" + "Canon EOS R"). */
export function cameraLabel(make: string | null, model: string | null): string {
  const mk = (make ?? '').trim()
  const md = (model ?? '').trim()
  if (!mk) return md
  if (!md) return mk
  return md.toLowerCase().startsWith(mk.toLowerCase()) ? md : `${mk} ${md}`
}

/** Whether the browser says it can play this MIME type ("probably" or "maybe"); true when there is no video element to ask. */
export function canPlayNatively(video: HTMLVideoElement | null, mime: string): boolean {
  if (!video) return true
  return video.canPlayType(mime) !== ''
}