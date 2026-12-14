<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { describeError } from '../api/client'
import { archiveNodes, unarchiveNodes } from '../api/duplicates'
import { addFavorite, fileUrl, getMediaDetail, largeUrl, removeFavorite, restoreTrashItem, setRotation, thumbUrl, trashNode } from '../api/spaces'
import { getSimilarPhotos } from '../api/photos'
import type { MediaDetail, SimilarResult } from '../api/types'
import { closeLightbox, lightboxClosedByUrl, showInLightbox, useLightboxContext } from '../composables/useLightbox'
import { pushToast } from '../composables/useToasts'
import { virtualAlbumUrl } from '../lib/albums'
import { formatDateStyle } from '../i18n'
import { t } from '../i18n/photos'
import { formatSize } from '../lib/format'
import {
  MAX_ZOOM,
  cameraLabel,
  canUseOriginal,
  clampPan,
  distance,
  doubleClickScale,
  filmstripRange,
  fitSize,
  indexOfRef,
  isNativeImage,
  itemKey,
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
  takenSourceLabel,
  turned,
  unzoomed,
  wheelFactor,
  zoomAt,
  type LightboxItem,
  type Size,
  type ZoomView,
} from '../lib/lightbox'
import { canPlayCodec, createLongPress, liveVideoOf, similarityLabel, similarTitle } from '../lib/live'
import { downloadNode } from '../lib/openNode'
import { parentOf } from '../lib/paths'
import { revealUrl } from '../router/routes'
import { navigate, useRoute } from '../router/useRoute'
import AlbumPickerDialog from './AlbumPickerDialog.vue'
import ShareLinkDialog from './ShareLinkDialog.vue'
import Icon from './Icon.vue'

// The full-screen viewer of a picture or a video. The picture that is open is in the URL (?view=<space>:<node>);
// the view that is on screen tells which pictures are around it (useLightboxContext), and is told what changes.
//
// Pictures show their large version (about 1920 px WebP, made on demand: the server answers 202 while it works,
// so it is fetched and polled rather than given to <img>), the next and previous ones are preloaded, and at deep
// zoom the original is loaded over it. Videos play the original with the native controls.

const MAX_ATTEMPTS = 60
const PRELOAD = 2
const CACHE_KEEP = 6
const FILMSTRIP = 15

const { search } = useRoute()
const ctx = useLightboxContext()

const view = computed(() => parseView(search.value))
const items = computed(() => ctx.value.items)
const index = computed(() => (view.value ? indexOfRef(items.value, view.value) : -1))

// A picture that the view does not list (a shared link, a page reload): loaded alone from the server.
const standalone = shallowRef<LightboxItem | null>(null)
const standaloneError = ref<string | null>(null)
const item = computed<LightboxItem | null>(() => (index.value >= 0 ? (items.value[index.value] as LightboxItem) : standalone.value))

const closing = ref(false)
const infoOpen = ref(typeof window !== 'undefined' && window.innerWidth >= 1000)
const picker = ref(false)
const sharing = ref(false)
const busy = ref(false)
// What is shown of the current picture: zoom and pan, the original over the large version, a video that cannot play.
const zoom = ref<ZoomView>(unzoomed)
const originalWanted = ref(false)
const originalLoaded = ref(false)
const videoFailed = ref(false)

const root = ref<HTMLElement | null>(null)
const stageEl = ref<HTMLElement | null>(null)
const stage = ref<Size>({ w: 0, h: 0 })
const videoEl = ref<HTMLVideoElement | null>(null)

let alive = true
let previousFocus: Element | null = null

// ---- Which picture ----------------------------------------------------------------------

const positionLabel = computed(() => (index.value >= 0 ? t('lightbox.position', { index: index.value + 1, total: items.value.length }) : ''))
const hasPrev = computed(() => index.value > 0)
const hasNext = computed(() => index.value >= 0 && index.value < items.value.length - 1)

function go(i: number): void {
  const it = items.value[i]
  if (it) showInLightbox(it)
}
function step(dir: 1 | -1): void {
  if (index.value < 0) return
  const i = stepIndex(index.value, items.value.length, dir)
  if (i !== index.value) go(i)
}

watch(
  view,
  (v, old) => {
    if (v && !old) {
      previousFocus = document.activeElement
      closing.value = false
      void nextTick(() => root.value?.focus({ preventScroll: true }))
    }
    if (!v && old) {
      lightboxClosedByUrl()
      closing.value = false
      standalone.value = null
      resetCache()
      picker.value = false
      sharing.value = false
      const el = previousFocus
      previousFocus = null
      if (el instanceof HTMLElement && document.contains(el)) el.focus({ preventScroll: true })
    }
  },
  { immediate: true },
)

function itemOfDetail(d: MediaDetail): LightboxItem {
  return {
    space_id: d.space_id,
    id: d.id,
    name: d.name,
    path: d.path,
    kind: d.kind,
    mime: d.mime,
    taken_at: d.taken_at,
    width: d.width,
    height: d.height,
    duration_ms: d.duration_ms,
    has_thumb: d.has_thumb,
    thumb_key: d.thumb_key,
    thumb_status: d.thumb_status,
    favorite: d.favorite,
    rotation: d.rotation,
    live_video: d.live_video ?? null,
    codec: d.codec ?? null,
  }
}

watch(
  () => [view.value?.spaceId, view.value?.nodeId, index.value < 0] as const,
  async ([spaceId, nodeId, notListed]) => {
    standaloneError.value = null
    if (!spaceId || !nodeId || !notListed) {
      standalone.value = null
      return
    }
    if (standalone.value && standalone.value.space_id === spaceId && standalone.value.id === nodeId) return
    standalone.value = null
    try {
      const d = await getMediaDetail(spaceId, nodeId)
      if (view.value?.spaceId === spaceId && view.value.nodeId === nodeId) standalone.value = itemOfDetail(d)
    } catch (e) {
      if (view.value?.spaceId === spaceId && view.value.nodeId === nodeId) standaloneError.value = describeError(e)
    }
  },
  { immediate: true },
)

// Near the end of what the view has loaded: ask for more.
watch(index, (i) => {
  if (i >= 0 && ctx.value.hasMore && i >= items.value.length - 12) ctx.value.loadMore?.()
})

// ---- The picture ------------------------------------------------------------------------

const cache = new Map<string, string>() // picture key -> object URL of its large version
const inflight = new Map<string, Promise<string | null>>()
const probes = new Map<string, AbortController>() // aborts the fetch/retry loop of a picture the user moved away from
let generation = 0

const shown = shallowRef<{ key: string; url: string } | null>(null)
const loading = ref(false)
const unsupported = ref(false)
const natural = ref<Size>({ w: 0, h: 0 }) // measured when the picture has no known size
let seq = 0

function cacheKey(it: LightboxItem): string {
  return `${itemKey(it)}@${it.thumb_key ?? ''}`
}

function resetCache(): void {
  generation++
  for (const url of cache.values()) URL.revokeObjectURL(url)
  cache.clear()
  for (const ctl of probes.values()) ctl.abort()
  probes.clear()
  inflight.clear()
  shown.value = null
}

/** The large version as an object URL; null when the server has none (unsupported or failed). */
function ensureLarge(it: LightboxItem): Promise<string | null> {
  const key = cacheKey(it)
  const hit = cache.get(key)
  if (hit) return Promise.resolve(hit)
  const running = inflight.get(key)
  if (running) return running
  const gen = generation
  const ctl = new AbortController()
  probes.set(key, ctl)
  const p = (async (): Promise<string | null> => {
    const url = largeUrl(it.space_id, it.id, it.thumb_key)
    for (let attempt = 0; alive && gen === generation && !ctl.signal.aborted; attempt++) {
      let res: Response
      try {
        res = await fetch(url, { credentials: 'same-origin', signal: ctl.signal })
      } catch {
        return null
      }
      if (res.status === 200) {
        const objectUrl = URL.createObjectURL(await res.blob())
        if (gen !== generation || ctl.signal.aborted) {
          URL.revokeObjectURL(objectUrl)
          return null
        }
        cache.set(key, objectUrl)
        return objectUrl
      }
      if (res.status !== 202 || attempt >= MAX_ATTEMPTS) return null
      await new Promise<void>((resolve) => {
        const t = setTimeout(resolve, largeRetryDelay(attempt))
        ctl.signal.addEventListener('abort', () => { clearTimeout(t); resolve() }, { once: true })
      })
    }
    return null
  })().finally(() => {
    if (gen === generation) {
      inflight.delete(key)
      if (probes.get(key) === ctl) probes.delete(key)
    }
  })
  inflight.set(key, p)
  return p
}

/** Stops the on-demand probes of pictures outside the window around the current one (fast navigation leaves them behind). */
function abortStaleProbes(): void {
  const i = index.value
  const wanted = new Set<string>()
  if (i >= 0) {
    for (const j of [i, ...preloadOrder(i, items.value.length, PRELOAD)]) {
      const it = items.value[j]
      if (it?.kind === 'image') wanted.add(cacheKey(it))
    }
  }
  for (const [k, ctl] of probes) {
    if (wanted.has(k)) continue
    ctl.abort()
    probes.delete(k)
    inflight.delete(k)
  }
}

async function showCurrent(): Promise<void> {
  const it = item.value
  const token = ++seq
  unsupported.value = false
  loading.value = false
  zoom.value = unzoomed
  originalWanted.value = false
  originalLoaded.value = false
  // The codec is known from the file header: a video this browser cannot decode is reported without loading it.
  videoFailed.value = !!it && it.kind === 'video' && !canPlayCodec(it.mime, it.codec, (type) => document.createElement('video').canPlayType(type))
  abortStaleProbes()
  if (!it || it.kind !== 'image') return
  const key = cacheKey(it)
  const hit = cache.get(key)
  if (hit) {
    shown.value = { key, url: hit }
  } else {
    loading.value = true
    const url = await ensureLarge(it)
    if (token !== seq || !alive) return
    loading.value = false
    if (url) shown.value = { key, url }
    else if (isNativeImage(it.mime)) shown.value = { key, url: fileUrl(it.space_id, it.path, true) } // no large version: the browser can show the original
    else unsupported.value = true
  }
  preloadAround()
}

function preloadAround(): void {
  const i = index.value
  if (i < 0) return
  const keep = new Set<string>()
  for (const j of [i, ...preloadOrder(i, items.value.length, CACHE_KEEP)]) {
    const it = items.value[j]
    if (it?.kind === 'image') keep.add(cacheKey(it))
  }
  for (const j of preloadOrder(i, items.value.length, PRELOAD)) {
    const it = items.value[j]
    if (it?.kind === 'image') void ensureLarge(it)
  }
  // Free what is far away (never the picture on screen).
  const current = shown.value?.key
  for (const [k, url] of cache) {
    if (!keep.has(k) && k !== current) {
      URL.revokeObjectURL(url)
      cache.delete(k)
    }
  }
}

watch(() => [item.value ? cacheKey(item.value) : '', item.value?.kind] as const, () => void showCurrent(), { immediate: true })

const placeholder = computed(() => {
  const it = item.value
  return it && it.has_thumb && it.thumb_key ? thumbUrl(it.space_id, it.id, it.thumb_key) : null
})
const isCurrentShown = computed(() => !!item.value && !!shown.value && shown.value.key === cacheKey(item.value))
// While the large version of a rotated picture is made, the previous one stays (dimmed) instead of a blank.
const displaySrc = computed(() => {
  const it = item.value
  if (!it) return null
  if (isCurrentShown.value) return (shown.value as { url: string }).url
  return placeholder.value ?? (shown.value && shown.value.key.startsWith(`${itemKey(it)}@`) ? shown.value.url : null)
})
const isPlaceholder = computed(() => !!item.value && !isCurrentShown.value)

// ---- Zoom and pan -----------------------------------------------------------------------

const known = computed<Size>(() => {
  const it = item.value
  if (it?.width && it.height) return { w: it.width, h: it.height }
  return natural.value
})
const fit = computed(() => fitSize(known.value, stage.value))
const imgStyle = computed(() => ({
  width: `${fit.value.w}px`,
  height: `${fit.value.h}px`,
  transform: `translate(${zoom.value.x}px, ${zoom.value.y}px) scale(${zoom.value.scale})`,
}))

watch(
  () => [zoom.value.scale, item.value] as const,
  () => {
    const it = item.value
    if (originalWanted.value || !it || !canUseOriginal(it) || largeIsOriginal(it)) return
    if (needsOriginal(zoom.value.scale, fit.value.w, loadedWidth(it), window.devicePixelRatio || 1)) originalWanted.value = true
  },
)

function anchorOf(e: { clientX: number; clientY: number }): { x: number; y: number } {
  const r = (stageEl.value as HTMLElement).getBoundingClientRect()
  return { x: e.clientX - (r.left + r.width / 2), y: e.clientY - (r.top + r.height / 2) }
}

function zoomBy(factor: number, anchor = { x: 0, y: 0 }): void {
  if (item.value?.kind !== 'image') return
  zoom.value = zoomAt(zoom.value, factor, anchor, stage.value, fit.value)
}

function onWheel(e: WheelEvent): void {
  if (item.value?.kind !== 'image') return
  e.preventDefault()
  zoomBy(wheelFactor(e.deltaY, e.deltaMode), anchorOf(e))
}

function onDblClick(e: MouseEvent): void {
  if (item.value?.kind !== 'image') return
  const target = doubleClickScale(zoom.value.scale)
  zoom.value = target === 1 ? unzoomed : zoomAt(unzoomed, target, anchorOf(e), stage.value, fit.value)
}

interface Pointer {
  x: number
  y: number
}
type Gesture = { kind: 'none' } | { kind: 'drag'; x: number; y: number; t: number; from: ZoomView } | { kind: 'pinch'; dist: number; scale: number }
const pointers = new Map<number, Pointer>()
let gesture: Gesture = { kind: 'none' }

function onPointerDown(e: PointerEvent): void {
  if (item.value?.kind !== 'image' || e.button !== 0) return
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
  if (e.pointerType !== 'mouse' && pointers.size === 1 && liveId.value && zoom.value.scale <= 1) press.down(e.clientX, e.clientY)
  else press.up()
  if (pointers.size === 2) {
    const [a, b] = [...pointers.values()] as [Pointer, Pointer]
    gesture = { kind: 'pinch', dist: distance(a, b), scale: zoom.value.scale }
  } else if (pointers.size === 1) {
    gesture = { kind: 'drag', x: e.clientX, y: e.clientY, t: performance.now(), from: zoom.value }
  }
}

function onPointerMove(e: PointerEvent): void {
  if (!pointers.has(e.pointerId)) return
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
  press.move(e.clientX, e.clientY)
  if (gesture.kind === 'pinch' && pointers.size >= 2) {
    const [a, b] = [...pointers.values()] as [Pointer, Pointer]
    const target = pinchScale(gesture.scale, gesture.dist, distance(a, b))
    const mid = anchorOf({ clientX: (a.x + b.x) / 2, clientY: (a.y + b.y) / 2 })
    zoomBy(target / zoom.value.scale, mid)
  } else if (gesture.kind === 'drag' && zoom.value.scale > 1) {
    const dx = e.clientX - gesture.x
    const dy = e.clientY - gesture.y
    zoom.value = clampPan({ scale: zoom.value.scale, x: gesture.from.x + dx, y: gesture.from.y + dy }, stage.value, fit.value)
  }
}

function onPointerUp(e: PointerEvent): void {
  if (!pointers.has(e.pointerId)) return
  const g = gesture
  const wasPress = press.active
  press.up()
  pointers.delete(e.pointerId)
  const el = e.currentTarget as HTMLElement
  if (el.hasPointerCapture(e.pointerId)) el.releasePointerCapture(e.pointerId)
  gesture = { kind: 'none' }
  // A one-finger swipe on a picture that is not zoomed goes to the next or previous one (or closes).
  if (g.kind === 'drag' && !wasPress && zoom.value.scale <= 1 && e.type === 'pointerup' && e.pointerType !== 'mouse') {
    const s = swipeOf(e.clientX - g.x, e.clientY - g.y, performance.now() - g.t)
    if (s === 'next') step(1)
    else if (s === 'prev') step(-1)
    else if (s === 'close') close()
  }
}

// ---- Live Photos ------------------------------------------------------------------------

// The video of a Live Photo plays muted, once, over the still: while the pointer is on the LIVE badge (desktop) or a
// finger is held on the picture (touch).
const liveId = computed(() => (item.value ? liveVideoOf(item.value) : null))
const liveSrc = ref<string | null>(null)
const livePaths = new Map<string, string>() // video node id -> its path in the space
let liveToken = 0

async function startLive(): Promise<void> {
  const it = item.value
  const id = liveId.value
  if (!it || !id || liveSrc.value) return
  const token = ++liveToken
  try {
    let p = livePaths.get(`${it.space_id}/${id}`)
    if (!p) {
      p = (await getMediaDetail(it.space_id, id)).path
      livePaths.set(`${it.space_id}/${id}`, p)
    }
    if (token === liveToken && alive) liveSrc.value = fileUrl(it.space_id, p, true)
  } catch {
    // no video to play: the badge simply does nothing
  }
}
function stopLive(): void {
  liveToken++
  liveSrc.value = null
}
const press = createLongPress(() => void startLive(), stopLive)
watch(() => (item.value ? itemKey(item.value) : ''), () => {
  press.up()
  stopLive()
})

// ---- Similar photos ---------------------------------------------------------------------

const SIMILAR_LIMIT = 30
const SIMILAR_RETRIES = 10
const similar = shallowRef<SimilarResult | null>(null)
const similarCount = computed(() => (similar.value && !similar.value.pending ? similar.value.items.length : null))
let similarSeq = 0
let similarTimer: ReturnType<typeof setTimeout> | null = null

async function loadSimilar(attempt = 0): Promise<void> {
  const it = item.value
  const token = ++similarSeq
  if (similarTimer) clearTimeout(similarTimer)
  similarTimer = null
  similar.value = null
  if (!it || it.kind !== 'image' || !infoOpen.value) return
  try {
    const r = await getSimilarPhotos(it.space_id, it.id, { limit: SIMILAR_LIMIT })
    if (token !== similarSeq || !alive) return
    similar.value = r
    // Its hash is still being computed: look again shortly.
    if (r.pending && attempt < SIMILAR_RETRIES) similarTimer = setTimeout(() => void loadSimilar(attempt + 1), 4000)
  } catch {
    // the strip is a bonus: nothing to report
  }
}
watch(() => [item.value ? itemKey(item.value) : '', item.value?.kind, infoOpen.value] as const, () => void loadSimilar(), { immediate: true })

function openSimilar(s: { space_id: string; id: string }): void {
  showInLightbox(s)
}

// ---- Actions ----------------------------------------------------------------------------

function close(): void {
  closing.value = true
  closeLightbox()
}

/** A picture that is not in the view's list is kept here; the others are updated by the view (onChange). */
function patchStandalone(it: LightboxItem, patch: Partial<LightboxItem>): void {
  if (index.value < 0) standalone.value = { ...it, ...patch }
}

async function toggleFavorite(): Promise<void> {
  const it = item.value
  if (!it || busy.value) return
  const add = !it.favorite
  busy.value = true
  try {
    if (add) await addFavorite(it.space_id, it.id)
    else await removeFavorite(it.space_id, it.id)
    patchStandalone(it, { favorite: add })
    ctx.value.onChange?.({ type: 'favorite', item: it, value: add })
    pushToast(add ? t('lightbox.favAdded') : t('lightbox.favRemoved'))
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    busy.value = false
  }
}

async function rotate(dir: 'left' | 'right'): Promise<void> {
  const it = item.value
  if (!it || it.kind !== 'image' || busy.value) return
  busy.value = true
  loading.value = true
  try {
    const m = await setRotation(it.space_id, it.id, turned(it.rotation, dir))
    const patch = { rotation: m.rotation, width: m.width, height: m.height, thumb_key: m.thumb_key }
    patchStandalone(it, patch)
    ctx.value.onChange?.({ type: 'rotate', item: it, patch })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
    loading.value = false
  } finally {
    busy.value = false
  }
}

function download(): void {
  const it = item.value
  if (it) downloadNode(it.space_id, { kind: 'file', name: it.name, path: it.path })
}

function openFolder(): void {
  const it = item.value
  if (!it) return
  navigate(revealUrl(it.space_id, parentOf(it.path), it.id))
}

async function trash(): Promise<void> {
  const it = item.value
  if (!it || busy.value) return
  busy.value = true
  const next = index.value >= 0 ? (items.value[index.value + 1] ?? items.value[index.value - 1] ?? null) : null
  try {
    const trashed = await trashNode(it.space_id, it.path)
    // Move on first, so that the view dropping the picture does not leave the lightbox on one that is gone.
    if (next) showInLightbox(next)
    else close()
    const onChange = ctx.value.onChange
    onChange?.({ type: 'trash', item: it })
    pushToast(t('lightbox.trashed', { name: it.name }), {
      timeout: 10_000,
      action: {
        label: t('common.undo'),
        run: async () => {
          try {
            await restoreTrashItem(it.space_id, trashed.id)
            onChange?.({ type: 'restore', item: it })
            pushToast(t('lightbox.restored'), { kind: 'success' })
          } catch (e) {
            pushToast(t('lightbox.restoreFailed', { error: describeError(e) }), { kind: 'error' })
          }
        },
      },
    })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    busy.value = false
  }
}

/** Takes the picture out of the Photos timeline (it stays in its space); Undo brings it back. */
async function archive(): Promise<void> {
  const it = item.value
  if (!it || busy.value) return
  busy.value = true
  const next = index.value >= 0 ? (items.value[index.value + 1] ?? items.value[index.value - 1] ?? null) : null
  const ref = { space_id: it.space_id, node_id: it.id }
  try {
    await archiveNodes([ref])
    if (next) showInLightbox(next)
    else close()
    const onChange = ctx.value.onChange
    onChange?.({ type: 'archive', item: it })
    pushToast(t('lightbox.archived', { name: it.name }), {
      timeout: 10_000,
      action: {
        label: t('common.undo'),
        run: async () => {
          try {
            await unarchiveNodes([ref])
            onChange?.({ type: 'unarchive', item: it })
          } catch (e) {
            pushToast(t('lightbox.unarchiveFailed', { error: describeError(e) }), { kind: 'error' })
          }
        },
      },
    })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    busy.value = false
  }
}

function onAdded(): void {
  const it = item.value
  if (it) detailCache.delete(itemKey(it))
  void loadDetail()
}

// ---- Info panel -------------------------------------------------------------------------

const detail = shallowRef<MediaDetail | null>(null)
const detailError = ref<string | null>(null)
const detailCache = new Map<string, MediaDetail>()

async function loadDetail(): Promise<void> {
  const it = item.value
  if (!it || !infoOpen.value) return
  const key = itemKey(it)
  const hit = detailCache.get(key)
  if (hit) {
    detail.value = hit
    detailError.value = null
    return
  }
  detail.value = null
  detailError.value = null
  try {
    const d = await getMediaDetail(it.space_id, it.id)
    if (detailCache.size > 50) detailCache.clear()
    detailCache.set(key, d)
    if (item.value && itemKey(item.value) === key) detail.value = d
  } catch (e) {
    if (item.value && itemKey(item.value) === key) detailError.value = describeError(e)
  }
}
// The details are read again after a change that they show (rotation changes the size, an album the chips).
watch(() => [item.value ? itemKey(item.value) : '', infoOpen.value, item.value?.rotation] as const, () => {
  const it = item.value
  if (it && detailCache.get(itemKey(it))?.rotation !== it.rotation) detailCache.delete(itemKey(it))
  void loadDetail()
}, { immediate: true })

const taken = computed(() => {
  const d = item.value?.taken_at ? new Date(item.value.taken_at) : null
  return d && !Number.isNaN(d.getTime()) ? d : null
})
const headline = computed(() => (taken.value ? formatDateStyle(taken.value, { dateStyle: 'medium', timeStyle: 'short' }) : (item.value?.name ?? '')))
const camera = computed(() => cameraLabel(detail.value?.camera_make ?? null, detail.value?.camera_model ?? null))
const dimensions = computed(() => {
  const d = detail.value
  if (!d?.width || !d.height) return ''
  return [`${d.width} × ${d.height}`, megapixels(d.width, d.height), formatSize(d.size)].filter(Boolean).join(' · ')
})
const folderLabel = computed(() => {
  const d = detail.value
  if (!d) return ''
  return [d.space_name, ...d.folder_path.split('/').filter(Boolean)].join(' › ')
})

function plainClick(e: MouseEvent): boolean {
  return e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey
}
function openAlbum(id: string, e: MouseEvent): void {
  if (!plainClick(e)) return
  e.preventDefault()
  navigate(virtualAlbumUrl(id))
}
function openFolderLink(e: MouseEvent): void {
  if (!plainClick(e)) return
  e.preventDefault()
  openFolder()
}

// ---- Filmstrip --------------------------------------------------------------------------

const strip = computed(() => {
  if (index.value < 0) return []
  const [a, b] = filmstripRange(index.value, items.value.length, FILMSTRIP)
  const out: Array<{ i: number; item: LightboxItem }> = []
  for (let i = a; i < b; i++) out.push({ i, item: items.value[i] as LightboxItem })
  return out
})
watch(index, () => {
  void nextTick(() => root.value?.querySelector<HTMLElement>('[data-current="true"]')?.scrollIntoView?.({ inline: 'center', block: 'nearest' }))
})

// ---- Keyboard ---------------------------------------------------------------------------

function typing(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && target.closest('input, textarea, select, [contenteditable="true"], dialog') !== null
}

function onKeydown(e: KeyboardEvent): void {
  if (!view.value || closing.value || e.defaultPrevented) return
  if (typing(e.target)) return
  if (e.key === 'Tab') {
    trapFocus(e)
    return
  }
  if (e.ctrlKey || e.metaKey || e.altKey) return
  switch (e.key) {
    case 'ArrowLeft':
      e.preventDefault()
      step(-1)
      break
    case 'ArrowRight':
      e.preventDefault()
      step(1)
      break
    case 'Escape':
      e.preventDefault()
      if (zoom.value.scale > 1) zoom.value = unzoomed
      else close()
      break
    case ' ': {
      const v = videoEl.value
      if (v) {
        e.preventDefault()
        if (e.target !== v) void (v.paused ? v.play().catch(() => undefined) : v.pause())
      }
      break
    }
    case '+':
    case '=':
      zoomBy(1.4)
      break
    case '-':
      zoomBy(1 / 1.4)
      break
    case '0':
      zoom.value = unzoomed
      break
    case 'i':
      infoOpen.value = !infoOpen.value
      break
    case 'f':
      void toggleFavorite()
      break
    default:
  }
}

function trapFocus(e: KeyboardEvent): void {
  const el = root.value
  if (!el) return
  const focusable = [...el.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], video[controls]')].filter((n) => n.offsetParent !== null)
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  if (!first || !last) return
  const active = document.activeElement
  if (e.shiftKey && (active === first || active === el)) {
    e.preventDefault()
    last.focus()
  } else if (!e.shiftKey && active === last) {
    e.preventDefault()
    first.focus()
  }
}

// ---- Lifecycle --------------------------------------------------------------------------

let observer: ResizeObserver | undefined
function measure(): void {
  const el = stageEl.value
  if (el) stage.value = { w: el.clientWidth, h: el.clientHeight }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
// The stage exists only while a picture is open.
watch(stageEl, (el) => {
  observer?.disconnect()
  if (el && typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver(measure)
    observer.observe(el)
  }
  measure()
})

onBeforeUnmount(() => {
  alive = false
  press.up()
  if (similarTimer) clearTimeout(similarTimer)
  window.removeEventListener('keydown', onKeydown)
  observer?.disconnect()
  resetCache()
})

function onImgLoad(e: Event): void {
  const img = e.target as HTMLImageElement
  natural.value = { w: img.naturalWidth, h: img.naturalHeight }
  if (isCurrentShown.value) loading.value = false
}

const originalUrl = computed(() => (item.value ? fileUrl(item.value.space_id, item.value.path, true) : ''))
const posterUrl = computed(() => (item.value && item.value.has_thumb && item.value.thumb_key ? thumbUrl(item.value.space_id, item.value.id, item.value.thumb_key) : undefined))
const stageClass = computed(() => ({ zoomed: zoom.value.scale > 1, maxed: zoom.value.scale >= MAX_ZOOM }))
</script>

<template>
  <div v-if="view" v-show="!closing" ref="root" class="lb" role="dialog" aria-modal="true" :aria-label="t('lightbox.viewer')" tabindex="-1">
    <!-- Announces the new picture when the arrow keys walk the strip. -->
    <p v-if="item" class="visually-hidden" role="status">{{ item.name }}<template v-if="positionLabel">, {{ positionLabel }}</template></p>
    <section class="main">
      <header class="bar">
        <button type="button" class="lbtn" :aria-label="t('lightbox.closeEsc')" :title="t('lightbox.closeEsc')" @click="close"><Icon name="arrowLeft" :size="22" /></button>
        <div class="title">
          <span class="when">{{ headline }}</span>
          <span v-if="item" class="sub">{{ item.name }}<template v-if="positionLabel"> · {{ positionLabel }}</template></span>
        </div>
        <span class="grow" />
        <template v-if="item">
          <button
            type="button"
            class="lbtn"
            :aria-pressed="item.favorite"
            :aria-label="item.favorite ? t('lightbox.favRemoveKey') : t('lightbox.favAddKey')"
            :title="item.favorite ? t('lightbox.favRemoveKey') : t('lightbox.favAddKey')"
            :disabled="busy"
            @click="toggleFavorite"
          >
            <Icon name="star" :size="22" :filled="item.favorite" />
          </button>
          <template v-if="item.kind === 'image'">
            <button type="button" class="lbtn" :aria-label="t('lightbox.rotateLeft')" :title="t('lightbox.rotateLeft')" :disabled="busy" @click="rotate('left')"><Icon name="rotateLeft" :size="22" /></button>
            <button type="button" class="lbtn" :aria-label="t('lightbox.rotateRight')" :title="t('lightbox.rotateRight')" :disabled="busy" @click="rotate('right')"><Icon name="rotateRight" :size="22" /></button>
          </template>
          <button type="button" class="lbtn" :aria-label="t('lightbox.addToAlbum')" :title="t('lightbox.addToAlbum')" @click="picker = true"><Icon name="albumAdd" :size="22" /></button>
          <button type="button" class="lbtn" :aria-label="t('lightbox.share')" :title="t('lightbox.share')" @click="sharing = true"><Icon name="link" :size="22" /></button>
          <button type="button" class="lbtn" :aria-label="t('lightbox.downloadOriginal')" :title="t('lightbox.downloadOriginal')" @click="download"><Icon name="download" :size="22" /></button>
          <button type="button" class="lbtn" :aria-label="t('lightbox.showInFolder')" :title="t('lightbox.showInFolder')" @click="openFolder"><Icon name="folder" :size="22" /></button>
          <button v-if="ctx.canArchive" type="button" class="lbtn" :aria-label="t('lightbox.archive')" :title="t('lightbox.archive')" :disabled="busy" @click="archive"><Icon name="archive" :size="22" /></button>
          <button type="button" class="lbtn" :aria-label="t('lightbox.trash')" :title="t('lightbox.trash')" :disabled="busy" @click="trash"><Icon name="trash" :size="22" /></button>
          <button type="button" class="lbtn" :class="{ on: infoOpen }" :aria-pressed="infoOpen" :aria-label="t('lightbox.infoKey')" :title="t('lightbox.infoKey')" @click="infoOpen = !infoOpen">
            <Icon name="info" :size="22" />
          </button>
        </template>
      </header>

      <div
        ref="stageEl"
        class="stage"
        :class="stageClass"
        @wheel="onWheel"
        @dblclick="onDblClick"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
      >
        <template v-if="item && item.kind === 'image'">
          <img
            v-if="displaySrc && !unsupported"
            :key="itemKey(item)"
            class="pic"
            :class="{ soft: isPlaceholder }"
            :src="displaySrc"
            :alt="item.name"
            :style="imgStyle"
            draggable="false"
            @load="onImgLoad"
          />
          <img
            v-if="originalWanted && !unsupported"
            class="pic orig"
            :class="{ on: originalLoaded }"
            :src="originalUrl"
            alt=""
            :style="imgStyle"
            draggable="false"
            @load="originalLoaded = true"
          />
          <video
            v-if="liveSrc"
            class="pic live-video"
            :src="liveSrc"
            :muted="true"
            autoplay
            playsinline
            :style="imgStyle"
            @ended="stopLive"
            @error="stopLive"
          />
          <button
            v-if="liveId"
            type="button"
            class="live-badge"
            :class="{ on: !!liveSrc }"
            :aria-label="t('lightbox.liveAria')"
            :title="t('lightbox.liveTitle')"
            @pointerenter="(e: PointerEvent) => e.pointerType === 'mouse' && startLive()"
            @pointerleave="(e: PointerEvent) => e.pointerType === 'mouse' && stopLive()"
            @click.stop="liveSrc ? stopLive() : startLive()"
            @pointerdown.stop
            @dblclick.stop
          >
            <Icon name="play" :size="12" filled />LIVE
          </button>
          <div v-if="loading && !unsupported" class="spin-wrap" role="status" :aria-label="t('lightbox.loadingPicture')"><Icon name="refresh" :size="28" class="spin" /></div>
          <div v-if="unsupported" class="msg" role="alert">
            <Icon name="alert" :size="32" />
            <p>{{ t('lightbox.noPreview') }}</p>
            <button type="button" class="btn" @click="download"><Icon name="download" />{{ t('lightbox.download') }}</button>
          </div>
        </template>
        <template v-else-if="item && item.kind === 'video'">
          <video
            v-if="!videoFailed"
            :key="itemKey(item)"
            ref="videoEl"
            class="video"
            controls
            playsinline
            preload="metadata"
            :src="originalUrl"
            :poster="posterUrl"
            @error="videoFailed = true"
          />
          <div v-else class="msg" role="alert">
            <Icon name="alert" :size="32" />
            <p>{{ t('lightbox.noPlay') }}</p>
            <button type="button" class="btn" @click="download"><Icon name="download" />{{ t('lightbox.download') }}</button>
          </div>
        </template>
        <div v-else-if="standaloneError" class="msg" role="alert">
          <Icon name="alert" :size="32" />
          <p>{{ standaloneError }}</p>
          <button type="button" class="btn" @click="close">{{ t('lightbox.close') }}</button>
        </div>
        <div v-else class="spin-wrap" role="status" :aria-label="t('lightbox.loading')"><Icon name="refresh" :size="28" class="spin" /></div>

        <button v-if="hasPrev" type="button" class="nav prev" :aria-label="t('lightbox.prev')" :title="t('lightbox.prev')" @click.stop="step(-1)" @pointerdown.stop @dblclick.stop>
          <Icon name="chevronLeft" :size="26" />
        </button>
        <button v-if="hasNext" type="button" class="nav next" :aria-label="t('lightbox.next')" :title="t('lightbox.next')" @click.stop="step(1)" @pointerdown.stop @dblclick.stop>
          <Icon name="chevronRight" :size="26" />
        </button>
      </div>

      <div v-if="strip.length > 1" class="strip" role="group" :aria-label="t('lightbox.around')">
        <button
          v-for="s in strip"
          :key="itemKey(s.item)"
          type="button"
          class="frame"
          :class="{ current: s.i === index }"
          :data-current="s.i === index"
          :aria-label="t('lightbox.frame', { name: s.item.name, index: s.i + 1, total: items.length })"
          :aria-current="s.i === index ? 'true' : undefined"
          @click="go(s.i)"
        >
          <img v-if="s.item.has_thumb && s.item.thumb_key" :src="thumbUrl(s.item.space_id, s.item.id, s.item.thumb_key)" alt="" loading="lazy" draggable="false" />
          <Icon v-else :name="s.item.kind === 'video' ? 'play' : 'photos'" :size="16" />
          <span v-if="s.item.kind === 'video'" class="vid"><Icon name="play" :size="10" filled /></span>
        </button>
      </div>
    </section>

    <aside v-if="infoOpen && item" class="info" :aria-label="t('lightbox.info')">
      <h2>{{ t('lightbox.info') }}</h2>
      <p v-if="detailError" class="err" role="alert">{{ detailError }}</p>
      <div v-if="taken" class="row">
        <Icon name="calendar" :size="20" />
        <div>
          <span>{{ formatDateStyle(taken, { dateStyle: 'full' }) }}</span>
          <span class="dim">{{ formatDateStyle(taken, { timeStyle: 'short' }) }}<template v-if="detail?.taken_source"> · {{ takenSourceLabel(detail.taken_source) }}</template></span>
        </div>
      </div>
      <div class="row">
        <Icon name="photos" :size="20" />
        <div>
          <span class="wrap">{{ item.name }}</span>
          <span v-if="dimensions" class="dim">{{ dimensions }}</span>
          <span v-else-if="!detail && !detailError" class="dim">{{ t('lightbox.loadingDots') }}</span>
        </div>
      </div>
      <div v-if="camera" class="row">
        <Icon name="camera" :size="20" />
        <div>
          <span>{{ camera }}</span>
        </div>
      </div>
      <div v-if="detail" class="row">
        <Icon name="folder" :size="20" />
        <div>
          <a :href="revealUrl(detail.space_id, detail.folder_path, detail.id)" @click="openFolderLink">{{ folderLabel }}</a>
          <span class="dim">{{ t('lightbox.space', { name: detail.space_name }) }}</span>
        </div>
      </div>
      <div v-if="detail" class="albums">
        <h3>{{ t('lightbox.albums') }}</h3>
        <div class="chips">
          <a v-for="a in detail.albums" :key="a.id" class="chip" :href="virtualAlbumUrl(a.id)" @click="openAlbum(a.id, $event)">{{ a.name }}</a>
          <button type="button" class="chip add" @click="picker = true">{{ t('lightbox.addChip') }}</button>
        </div>
      </div>
      <div v-if="item.kind === 'image' && similar && similar.items.length > 0" class="similar">
        <h3>{{ similarTitle(similarCount) }}</h3>
        <div class="sim-strip">
          <button
            v-for="s in similar.items"
            :key="s.space_id + '/' + s.id"
            type="button"
            class="sim"
            :title="t('lightbox.similarTitle', { name: s.name, label: similarityLabel(s.distance) })"
            :aria-label="t('lightbox.similarAria', { name: s.name, label: similarityLabel(s.distance).toLowerCase() })"
            @click="openSimilar(s)"
          >
            <img v-if="s.has_thumb && s.thumb_key" :src="thumbUrl(s.space_id, s.id, s.thumb_key)" alt="" loading="lazy" draggable="false" />
            <Icon v-else name="photos" :size="16" />
          </button>
        </div>
      </div>
      <p class="keys"><kbd>←</kbd><kbd>→</kbd> {{ t('lightbox.keyNavigate') }} <kbd>{{ t('lightbox.keySpace') }}</kbd> {{ t('lightbox.keyPlay') }} <kbd>F</kbd> {{ t('lightbox.keyFavourite') }} <kbd>I</kbd> {{ t('lightbox.keyInfo') }} <kbd>{{ t('lightbox.keyEsc') }}</kbd> {{ t('lightbox.keyClose') }}</p>
    </aside>

    <ShareLinkDialog
      v-if="sharing && item"
      :key="item.id"
      :space-id="item.space_id"
      :node="{ id: item.id, name: item.name, kind: 'file' }"
      @close="sharing = false"
    />
    <AlbumPickerDialog v-if="picker && item" :items="[{ space_id: item.space_id, id: item.id }]" @close="picker = false" @added="onAdded" />
  </div>
</template>

<style scoped>
.lb {
  position: fixed;
  inset: 0;
  z-index: 150;
  display: flex;
  flex-wrap: wrap;
  background: #0e0f10;
  color: #ecece9;
  outline: none;
}
.main {
  display: flex;
  flex: 999 1 560px;
  flex-direction: column;
  min-width: 0;
  height: 100%;
}
.bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  padding: 8px 12px;
}
.title {
  display: flex;
  flex-direction: column;
  min-width: 0;
  margin-left: 4px;
}
.when {
  overflow: hidden;
  font-size: 14px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sub {
  overflow: hidden;
  color: #a3a3a0;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.grow {
  flex: 1 1 0;
}
.lbtn {
  display: grid;
  flex: none;
  place-items: center;
  width: 44px;
  height: 44px;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.lbtn:hover:not(:disabled),
.nav:hover {
  background: rgb(255 255 255 / 0.14);
}
.lbtn:focus-visible,
.nav:focus-visible,
.frame:focus-visible,
.chip:focus-visible {
  outline: 2px solid #7fd1c4;
  outline-offset: 2px;
}
.lbtn:disabled {
  opacity: 0.45;
  cursor: default;
}
.lbtn.on {
  background: rgb(127 209 196 / 0.18);
}
.stage {
  position: relative;
  display: grid;
  flex: 1 1 auto;
  place-items: center;
  min-height: 0;
  overflow: hidden;
  touch-action: none;
  user-select: none;
}
.stage.zoomed {
  cursor: grab;
}
.pic {
  grid-area: 1 / 1;
  max-width: none;
  object-fit: contain;
  transition: opacity 0.2s ease;
  will-change: transform;
}
.pic.soft {
  filter: blur(2px);
  opacity: 0.85;
}
.pic.orig {
  opacity: 0;
}
.pic.orig.on {
  opacity: 1;
}
.pic.live-video {
  background: #000;
  pointer-events: none;
}
.live-badge {
  position: absolute;
  top: 12px;
  left: 12px;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 9px;
  border: 0;
  border-radius: 999px;
  background: rgb(0 0 0 / 0.55);
  color: #fff;
  font: inherit;
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.06em;
  cursor: pointer;
}
.live-badge.on,
.live-badge:hover {
  background: rgb(255 255 255 / 0.9);
  color: #111;
}
.live-badge:focus-visible {
  outline: 2px solid #fff;
  outline-offset: 2px;
}
.similar {
  margin-top: 16px;
}
.similar h3 {
  margin: 0 0 8px;
  font-size: 13px;
  font-weight: 600;
}
.sim-strip {
  display: flex;
  gap: 6px;
  padding-bottom: 6px;
  overflow-x: auto;
}
.sim {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
  width: 64px;
  height: 64px;
  padding: 0;
  overflow: hidden;
  border: 0;
  border-radius: 6px;
  background: #1c1d1f;
  color: inherit;
  cursor: pointer;
}
.sim img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.sim:focus-visible {
  outline: 2px solid #8ab4f8;
  outline-offset: 1px;
}
.video {
  grid-area: 1 / 1;
  width: 100%;
  height: 100%;
  background: #000;
  object-fit: contain;
}
.spin-wrap {
  position: absolute;
  top: 16px;
  right: 16px;
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: rgb(0 0 0 / 0.5);
}
.msg {
  grid-area: 1 / 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 24px;
  color: #c9c9c6;
  text-align: center;
}
.msg p {
  margin: 0;
}
.err {
  margin: 0;
  color: #ff9d9d;
  font-size: 13px;
}
.nav {
  position: absolute;
  top: 50%;
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  border: none;
  border-radius: 50%;
  background: rgb(255 255 255 / 0.1);
  color: inherit;
  transform: translateY(-50%);
  cursor: pointer;
}
.nav.prev {
  left: 16px;
}
.nav.next {
  right: 16px;
}
.strip {
  display: flex;
  justify-content: safe center;
  gap: 6px;
  padding: 12px 16px 16px;
  overflow-x: auto;
}
.frame {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 56px;
  height: 42px;
  padding: 0;
  overflow: hidden;
  border: none;
  border-radius: 4px;
  background: #26282b;
  color: #a3a3a0;
  opacity: 0.55;
  cursor: pointer;
}
.frame.current {
  opacity: 1;
  outline: 2px solid #ffffff;
  outline-offset: 2px;
}
.frame img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.vid {
  position: absolute;
  right: 3px;
  bottom: 3px;
  display: grid;
  color: #ffffff;
}
.info {
  display: flex;
  flex: 1 1 340px;
  flex-direction: column;
  gap: 22px;
  box-sizing: border-box;
  max-width: 100%;
  height: 100%;
  padding: 20px 24px;
  overflow: auto;
  background: #17181a;
}
.info h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}
.row {
  display: flex;
  align-items: flex-start;
  gap: 14px;
}
.row > svg {
  margin-top: 2px;
  color: #a3a3a0;
}
.row > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: 14px;
}
.row a {
  color: #7fd1c4;
}
.wrap {
  overflow-wrap: anywhere;
}
.dim {
  color: #a3a3a0;
  font-size: 12px;
}
.albums h3 {
  margin: 0 0 10px;
  color: #a3a3a0;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.chip {
  display: flex;
  align-items: center;
  height: 32px;
  padding: 0 12px;
  border: none;
  border-radius: 999px;
  background: #26282b;
  color: #ecece9;
  font-size: 13px;
  text-decoration: none;
  cursor: pointer;
}
.chip.add {
  border: 1px dashed #4a4c50;
  background: transparent;
  color: #c9c9c6;
}
.keys {
  margin: auto 0 0;
  padding: 12px 14px;
  border-radius: 12px;
  background: #1f2123;
  color: #a3a3a0;
  font-size: 12px;
  line-height: 2;
}
kbd {
  margin: 0 4px;
  padding: 2px 6px;
  border-radius: 5px;
  background: #2e3034;
  color: #ecece9;
  font: 600 11px var(--font-body, sans-serif);
}
@media (max-width: 760px) {
  .info {
    position: absolute;
    inset: auto 0 0;
    z-index: 2;
    flex: none;
    height: auto;
    max-height: 60%;
    border-radius: 16px 16px 0 0;
  }
  .nav {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .pic {
    transition: none;
  }
}
</style>
