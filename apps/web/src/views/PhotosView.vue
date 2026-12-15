<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, provide, ref, shallowRef, watch } from 'vue'
import { deleteAlbum, getAlbum, getAlbumApply, removeFromAlbum, renameAlbum, reorderAlbum, setAlbumCover, undoAlbumApply } from '../api/albums'
import { describeError } from '../api/client'
import { archiveNodes, unarchiveNodes } from '../api/duplicates'
import { listPhotos, getPhotosSummary } from '../api/photos'
import { addFavorite, removeFavorite, trashNode } from '../api/spaces'
import { restoreTrashItems } from '../api/trash'
import type { AlbumApplied, AlbumApplyJob, AlbumView, PhotoItem, PhotosSummary, SkippedSpace, TrashItem } from '../api/types'
import AlbumApplyDialog from '../components/AlbumApplyDialog.vue'
import AlbumPickerDialog from '../components/AlbumPickerDialog.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Icon from '../components/Icon.vue'
import NameDialog from '../components/NameDialog.vue'
import PhotoTile from '../components/PhotoTile.vue'
import PhotosFilterBar from '../components/PhotosFilterBar.vue'
import { photosStateKey } from '../components/photosState'
import PhotosAlbums from '../components/PhotosAlbums.vue'
import PhotosScrubber from '../components/PhotosScrubber.vue'
import PhotosSticky from '../components/PhotosSticky.vue'
import SkippedNotice from '../components/SkippedNotice.vue'
import { clearLightboxContext, openLightbox, setLightboxContext, type LightboxChange } from '../composables/useLightbox'
import { photoZoom } from '../composables/usePrefs'
import { pushToast } from '../composables/useToasts'
import { albumsTabUrl, dropOn, folderAlbumUrl, orderPayload, parsePhotosSource, refOf, sameOrder, sourceKey, timelineUrl } from '../lib/albums'
import { BATCH_CONCURRENCY, mapLimit } from '../lib/mapLimit'
import { parseView } from '../lib/lightbox'
import { activeFilterCount, filtersKey, parsePhotoFilters, patchFilters, photosUrl, toApiFilter, type PhotoFilters } from '../lib/photoFilters'
import { downloadNode } from '../lib/openNode'
import { Pager } from '../lib/pager'
import {
  NARROW_WIDTH,
  PHOTO_ZOOMS,
  beforeParam,
  buildLayout,
  findBlock,
  firstIndexInMonth,
  itemAt,
  photoKey,
  rowHeightFor,
  rowY,
  sectionTop,
  type PhotoZoom,
} from '../lib/photoLayout'
import { t as ta } from '../i18n/albumApply'
import { t } from '../i18n/photos'
import { formatDateTime } from '../lib/format'
import { folderPathOf, waitForApply } from '../lib/albumApply'
import { applyClick, clearSelection, emptySelection, type Selection } from '../lib/selection'
import { navigate, useRoute } from '../router/useRoute'
import { importUrl } from '../router/routes'

// The photo timeline of every space: justified rows grouped by day, virtualised (only the rows near the
// viewport are in the DOM, positioned with transforms from a layout computed in lib/photoLayout), loaded page
// by page with a cursor, with a date rail to jump around. The same layout shows the photos of a folder album
// (also by date) and of a virtual album (in the order of the album, which can be changed by dragging); the
// "Albums" tab lists them all. What is shown comes from the URL (lib/albums parsePhotosSource).

const OVERSCAN = 600 // px rendered above and below the viewport
const PAGE_LIMIT = 300
const zoomLabel = (z: PhotoZoom): string => (z === 'small' ? t('photos.zoomSmall') : z === 'medium' ? t('photos.zoomMedium') : t('photos.zoomLarge'))

const { search } = useRoute()
const source = computed(() => parsePhotosSource(search.value))
const filters = computed(() => parsePhotoFilters(search.value))
const filtersOn = computed(() => activeFilterCount(filters.value) > 0 || filters.value.q !== '')
// The filters apply to the timeline and to a folder album, not to a virtual album (its content is the album).
const sKey = computed(() => (source.value.kind === 'album' ? sourceKey(source.value) : `${sourceKey(source.value)}|${filtersKey(filters.value)}`))
const showsAlbums = computed(() => source.value.kind === 'albums')
const isAlbum = computed(() => source.value.kind === 'album')
const isFolder = computed(() => source.value.kind === 'folder')

const scroller = ref<HTMLElement | null>(null)
const scrollTop = ref(0)
const viewportH = ref(800)
const rawWidth = ref(0)

const items = shallowRef<PhotoItem[]>([])
const done = ref(false)
const busy = ref(true) // the first page of the list is not there yet
const jumping = ref(false)
const loadError = ref<string | null>(null)
const skipped = shallowRef<SkippedSpace[]>([])
const summary = shallowRef<PhotosSummary | null>(null)
const albumView = shallowRef<AlbumView | null>(null)
const fromDate = ref(false) // the list starts at a date picked in the rail, not at the newest photo
const loadedTotal = ref<number | null>(null)
const sel = shallowRef<Selection>(emptySelection)
const dialog = ref<'rename' | 'delete' | 'addToAlbum' | 'apply' | null>(null)
const applied = shallowRef<AlbumApplied | null>(null)
const undoing = ref(false)
const now = new Date()
let alive = true

// ---- Data ---------------------------------------------------------------------------------

const pager = new Pager<PhotoItem>(
  async (p, signal) => {
    const s = source.value
    if (s.kind === 'album') {
      const res = await getAlbum(s.id, signal)
      albumView.value = res
      skipped.value = res.skipped_spaces
      return { items: res.items, next_cursor: null }
    }
    const res = await listPhotos({ ...p, ...apiFilter(), limit: PAGE_LIMIT }, signal)
    skipped.value = res.skipped_spaces
    return res
  },
  photoKey,
  () => {
    items.value = pager.items
    done.value = pager.done
    loadError.value = pager.error ? describeError(pager.error) : null
  },
)

const tzOffset = (): number => -new Date().getTimezoneOffset()
let pollTimer: ReturnType<typeof setTimeout> | undefined
let reloadSeq = 0

/** What the URL narrows the timeline to: the space or folder album and the filters. */
function apiFilter() {
  return toApiFilter(filters.value)
}

function onFilter(patch: Partial<PhotoFilters>): void {
  navigate(photosUrl(patchFilters(filters.value, patch)))
}

async function loadSummary(): Promise<void> {
  if (isAlbum.value) return
  const key = sKey.value
  try {
    const res = await getPhotosSummary(tzOffset(), apiFilter())
    if (key === sKey.value) summary.value = res
  } catch {
    // keep the previous counts; the list itself reports errors
  }
  clearTimeout(pollTimer)
  // While the media are being processed, keep an eye on the counts.
  if (alive && (summary.value?.pending ?? 0) > 0) pollTimer = setTimeout(() => void loadSummary(), 4000)
}

/** (Re)loads the list from the newest photo, or from the newest one taken before `before`. */
async function reload(before?: string): Promise<void> {
  clearTimeout(jumpTimer)
  const seq = ++reloadSeq
  if (before === undefined) sel.value = clearSelection()
  fromDate.value = before !== undefined
  jumping.value = !busy.value
  pager.reset(before)
  await pager.loadNext()
  if (seq !== reloadSeq || !alive) return // a newer reload took over
  jumping.value = false
  busy.value = false
  if (scroller.value) scroller.value.scrollTop = 0
  scrollTop.value = 0
  if (before !== undefined && items.value.length === 0 && !loadError.value) return reload() // nothing that old
  if (before === undefined || summary.value === null) {
    await loadSummary()
    if (before === undefined) loadedTotal.value = summary.value?.total ?? null
  }
}

/** Loads what the URL says: the timeline (from a year, when asked), a folder album or a virtual album. */
async function start(): Promise<void> {
  const s = source.value
  if (s.kind === 'albums') return
  clearTimeout(pollTimer)
  sel.value = clearSelection()
  items.value = []
  done.value = false
  summary.value = null
  albumView.value = null
  loadedTotal.value = null
  loadError.value = null
  busy.value = true
  await reload(s.kind === 'timeline' && s.year !== null ? beforeParam(s.year, 12) : undefined)
}

const stale = computed(() => summary.value !== null && loadedTotal.value !== null && summary.value.total !== loadedTotal.value)

// ---- Layout and virtual window --------------------------------------------------------------

const narrow = computed(() => rawWidth.value > 0 && rawWidth.value < NARROW_WIDTH)
const pad = computed(() => (narrow.value ? 12 : 24))
const layoutWidth = computed(() => Math.max(0, rawWidth.value - 2 * pad.value))
const rowHeight = computed(() => rowHeightFor(photoZoom.value, narrow.value))
const layout = computed(() => buildLayout(items.value, { width: layoutWidth.value, rowHeight: rowHeight.value, now, complete: done.value, flat: isAlbum.value }))
// Two numbers, so that the list of rendered blocks (and the view) only changes when a row enters or leaves.
const firstBlock = computed(() => findBlock(layout.value.blocks, scrollTop.value - OVERSCAN))
const lastBlock = computed(() => findBlock(layout.value.blocks, scrollTop.value + viewportH.value + OVERSCAN))
const visible = computed(() => layout.value.blocks.slice(firstBlock.value, lastBlock.value + 1))
const canvasHeight = computed(() => layout.value.height + (done.value ? 24 : 72))

provide(photosStateKey, { scrollTop, layout, items })

let raf = 0
function onScroll(): void {
  if (raf) return
  raf = requestAnimationFrame(() => {
    raf = 0
    if (scroller.value) scrollTop.value = scroller.value.scrollTop
    maybeLoadMore()
  })
}

function maybeLoadMore(): void {
  if (pager.done || pager.loading || pager.error) return
  if (layout.value.height - (scrollTop.value + viewportH.value) < viewportH.value * 2) void pager.loadNext()
}

/** Runs `change`, then puts the photo that was at the top of the viewport back at the top (the layout changed). */
function keepAnchor(change: () => void): void {
  const top = scrollTop.value
  const anchor = top > 0 ? itemAt(layout.value, top) : -1
  change()
  if (anchor < 0) return
  void nextTick(() => {
    if (scroller.value) scroller.value.scrollTop = rowY(layout.value, anchor)
  })
}

function setZoom(z: PhotoZoom): void {
  if (z !== photoZoom.value) keepAnchor(() => (photoZoom.value = z))
}

let resizeTimer: ReturnType<typeof setTimeout> | undefined
let observer: ResizeObserver | undefined
function measure(): void {
  const el = scroller.value
  if (!el || el.clientWidth === 0) return // hidden (the Albums tab is showing): keep the layout it had
  viewportH.value = el.clientHeight
  if (rawWidth.value === 0) {
    rawWidth.value = el.clientWidth
    return
  }
  // The width drives the whole layout: wait until a window resize settles.
  clearTimeout(resizeTimer)
  resizeTimer = setTimeout(() => keepAnchor(() => (rawWidth.value = el.clientWidth)), 120)
}

// ---- Jumping ------------------------------------------------------------------------------

let jumpTimer: ReturnType<typeof setTimeout> | undefined

function onJump(year: number, month: number): void {
  clearTimeout(jumpTimer)
  const idx = firstIndexInMonth(items.value, year, month)
  if (idx >= 0) {
    if (scroller.value) scroller.value.scrollTop = sectionTop(layout.value, idx)
    return
  }
  // Not loaded: start the list there. Dragging along the rail asks for many months: only the last one loads.
  jumpTimer = setTimeout(() => void reload(beforeParam(year, month)), 150)
}

// ---- Selection and actions ----------------------------------------------------------------

const selecting = computed(() => sel.value.ids.size > 0)

function select(it: PhotoItem, e: MouseEvent | KeyboardEvent, toggle: boolean): void {
  const mod = { ctrl: e.ctrlKey || e.metaKey || toggle, shift: e.shiftKey }
  sel.value = applyClick(sel.value, items.value.map(photoKey), photoKey(it), mod)
}

function onActivate(it: PhotoItem, e: MouseEvent | KeyboardEvent): void {
  const modified = e.ctrlKey || e.metaKey || e.shiftKey
  if (modified || selecting.value) {
    select(it, e, !modified)
    return
  }
  openLightbox(it)
}

function selectDay(sec: number): void {
  const s = layout.value.sections[sec]
  if (!s) return
  const ids = new Set(sel.value.ids)
  for (let i = s.start; i < s.end; i++) ids.add(photoKey(items.value[i] as PhotoItem))
  sel.value = { ids, anchor: photoKey(items.value[s.start] as PhotoItem), focus: null }
}

function selectedItems(): PhotoItem[] {
  const ids = sel.value.ids
  return items.value.filter((it) => ids.has(photoKey(it)))
}

const allFavorite = computed(() => {
  const ids = sel.value.ids
  if (ids.size === 0) return false
  let n = 0
  for (const it of items.value) {
    if (!ids.has(photoKey(it))) continue
    if (!it.favorite) return false
    n++
  }
  return n > 0
})

async function toggleFavorite(): Promise<void> {
  const targets = selectedItems()
  if (targets.length === 0) return
  const add = !targets.every((it) => it.favorite)
  const changed = new Set<string>()
  let firstError: unknown = null
  const todo = targets.filter((it) => it.favorite !== add)
  const results = await mapLimit(todo, BATCH_CONCURRENCY, (it) => (add ? addFavorite(it.space_id, it.id) : removeFavorite(it.space_id, it.id)))
  results.forEach((r, i) => {
    if (r.status === 'fulfilled') changed.add(photoKey(todo[i]!))
    else firstError ??= r.reason
  })
  if (changed.size > 0) pager.update((all) => all.map((it) => (changed.has(photoKey(it)) ? { ...it, favorite: add } : it)))
  if (firstError !== null) pushToast(describeError(firstError), { kind: 'error' })
  else if (changed.size > 0) pushToast(add ? t('photos.favAdded', { count: changed.size }) : t('photos.favRemoved'))
}

function downloadSelected(): void {
  for (const it of selectedItems()) downloadNode(it.space_id, { kind: 'file', name: it.name, path: it.path })
}

async function trashSelected(): Promise<void> {
  const targets = selectedItems()
  if (targets.length === 0) return
  const trashed: Array<{ spaceId: string; item: TrashItem }> = []
  const gone = new Set<string>()
  let firstError: unknown = null
  const results = await mapLimit(targets, BATCH_CONCURRENCY, (it) => trashNode(it.space_id, it.path))
  results.forEach((r, i) => {
    const it = targets[i]!
    if (r.status === 'fulfilled') {
      trashed.push({ spaceId: it.space_id, item: r.value })
      gone.add(photoKey(it))
    } else firstError ??= r.reason
  })
  sel.value = clearSelection()
  if (gone.size > 0) pager.update((all) => all.filter((it) => !gone.has(photoKey(it))))
  if (trashed.length > 0) {
    pushToast(trashed.length === 1 ? t('photos.trashed', { name: trashed[0]?.item.name ?? '' }) : t('photos.trashedMany', { count: trashed.length }), {
      timeout: 10_000,
      action: { label: t('common.undo'), run: () => undoTrash(trashed) },
    })
    void loadSummary()
  }
  if (firstError !== null) {
    pushToast(t('photos.trashFailed', { count: targets.length - trashed.length, error: describeError(firstError) }), { kind: 'error' })
  }
}

/** Takes the selected photos out of the timeline (they stay in their space; Settings > Archive & hidden brings them back). */
async function archiveSelected(): Promise<void> {
  const targets = selectedItems()
  if (targets.length === 0) return
  const refs = targets.map((it) => ({ space_id: it.space_id, node_id: it.id }))
  try {
    await archiveNodes(refs)
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
    return
  }
  const gone = new Set(targets.map(photoKey))
  sel.value = clearSelection()
  pager.update((all) => all.filter((it) => !gone.has(photoKey(it))))
  void loadSummary()
  pushToast(t('photos.archived', { count: targets.length }), {
    timeout: 10_000,
    action: {
      label: t('common.undo'),
      run: async () => {
        try {
          await unarchiveNodes(refs)
          if (alive) await reload()
        } catch (e) {
          pushToast(t('photos.unarchiveFailed', { error: describeError(e) }), { kind: 'error' })
        }
      },
    },
  })
}

async function undoTrash(trashed: Array<{ spaceId: string; item: TrashItem }>): Promise<void> {
  // One bulk request per 1000 items instead of one per item.
  const res = await restoreTrashItems(trashed.map((e) => ({ space_id: e.spaceId, trash_id: e.item.id })))
  if (alive && res.done > 0) await reload()
  if (res.failed.length > 0) pushToast(t('photos.restoreFailed', { error: res.failed[0]?.error ?? '' }), { kind: 'error' })
  else pushToast(t('photos.restored', { count: res.done }), { kind: 'success' })
}

// ---- Albums -------------------------------------------------------------------------------

const albumId = computed(() => (source.value.kind === 'album' ? source.value.id : ''))
const albumName = computed(() => albumView.value?.album.name ?? '')
const folderName = computed(() => {
  const s = source.value
  if (s.kind !== 'folder') return ''
  const segs = s.path.split('/').filter(Boolean)
  return segs[segs.length - 1] ?? t('photos.folder')
})
const title = computed(() => (isAlbum.value ? albumName.value || t('photos.album') : isFolder.value ? folderName.value : t('photos.title')))
const single = computed(() => (sel.value.ids.size === 1 ? (selectedItems()[0] ?? null) : null))

async function removeSelectedFromAlbum(): Promise<void> {
  const targets = selectedItems()
  if (targets.length === 0) return
  try {
    await removeFromAlbum(albumId.value, targets.map(refOf))
    const gone = new Set(targets.map(photoKey))
    sel.value = clearSelection()
    pager.update((all) => all.filter((it) => !gone.has(photoKey(it))))
    pushToast(t('photos.removedFromAlbum', { count: targets.length }))
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}

async function makeCover(): Promise<void> {
  const it = single.value
  if (!it) return
  try {
    await setAlbumCover(albumId.value, refOf(it))
    if (albumView.value) albumView.value = { ...albumView.value, cover_id: it.id }
    sel.value = clearSelection()
    pushToast(t('photos.coverChanged'), { kind: 'success' })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}

async function rename(name: string): Promise<void> {
  const a = await renameAlbum(albumId.value, name)
  if (albumView.value) albumView.value = { ...albumView.value, album: { ...albumView.value.album, name: a.name } }
}

// "Apply as folder": the album stays a virtual album; the last application is shown with a link to the folder
// and can be undone while the files are still where it put them.
async function loadApplied(): Promise<void> {
  const id = albumId.value
  if (!id) {
    applied.value = null
    return
  }
  try {
    const st = await getAlbumApply(id)
    if (id === albumId.value) applied.value = st.applied && st.applied.undone_at === null ? st.applied : null
    if (st.job?.status === 'running') void watchApply(id)
  } catch {
    // the banner is an extra: the album itself reports its errors
  }
}

async function watchApply(id: string): Promise<void> {
  const st = await waitForApply(id, () => {}, applyAbort.signal).catch(() => null)
  if (st?.job && id === albumId.value) await onApplyDone(st.job)
}

const applyAbort = new AbortController()

async function onApplyDone(job: AlbumApplyJob): Promise<void> {
  await loadApplied()
  if (job.moved === 0) {
    pushToast(ta('apply.toastNothing'))
    return
  }
  void reload()
  pushToast(ta('apply.toastDone', { count: job.moved, path: `/${job.path}` }), {
    kind: 'success',
    action: { label: ta('apply.undo'), run: undoApply },
  })
}

async function undoApply(): Promise<void> {
  if (undoing.value || !albumId.value) return
  undoing.value = true
  try {
    const res = await undoAlbumApply(albumId.value)
    pushToast(ta('apply.toastUndone', { count: res.restored }), { kind: 'success' })
    if (res.conflicts.length > 0) pushToast(ta('apply.toastConflicts', { count: res.conflicts.length }), { kind: 'error' })
    await loadApplied()
    void reload()
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    undoing.value = false
  }
}

watch(albumId, () => void loadApplied(), { immediate: true })

async function removeAlbum(): Promise<void> {
  await deleteAlbum(albumId.value)
  pushToast(t('photos.albumDeleted'))
  navigate(albumsTabUrl())
}

// Reordering by dragging (virtual albums): the dragged photo takes the place of the one it is dropped on.
let dragKey: string | null = null
const dropKey = ref<string | null>(null)

function onDragStart(it: PhotoItem, e: DragEvent): void {
  dragKey = photoKey(it)
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', it.name)
  }
}
function onDragOver(it: PhotoItem, e: DragEvent): void {
  if (dragKey === null) return
  e.preventDefault()
  dropKey.value = photoKey(it)
}
function onDragEnd(): void {
  dragKey = null
  dropKey.value = null
}
async function onDrop(it: PhotoItem, e: DragEvent): Promise<void> {
  e.preventDefault()
  const from = dragKey
  onDragEnd()
  if (from === null) return
  const next = dropOn(items.value, photoKey, from, photoKey(it))
  if (sameOrder(next, items.value, photoKey)) return
  pager.update(() => next)
  try {
    await reorderAlbum(albumId.value, orderPayload(next))
  } catch (err) {
    pushToast(t('photos.orderFailed', { error: describeError(err) }), { kind: 'error' })
    void reload()
  }
}

function onKeydown(e: KeyboardEvent): void {
  if (parseView(search.value)) return // the lightbox is open: Escape closes it
  if (e.key === 'Escape' && selecting.value) sel.value = clearSelection()
}

// ---- Lightbox -----------------------------------------------------------------------------

const lightboxToken = Symbol('photos')

function onLightboxChange(e: LightboxChange): void {
  const key = photoKey(e.item)
  switch (e.type) {
    case 'favorite':
      pager.update((all) => all.map((it) => (photoKey(it) === key ? { ...it, favorite: e.value } : it)))
      break
    case 'rotate':
      pager.update((all) => all.map((it) => (photoKey(it) === key ? { ...it, ...e.patch } : it)))
      break
    case 'trash':
      pager.update((all) => all.filter((it) => photoKey(it) !== key))
      void loadSummary()
      break
    case 'archive':
      pager.update((all) => all.filter((it) => photoKey(it) !== key))
      void loadSummary()
      break
    case 'restore':
    case 'unarchive':
      if (alive) void reload()
      break
  }
}

function syncLightbox(): void {
  if (showsAlbums.value) return
  setLightboxContext({ items: items.value, onChange: onLightboxChange, loadMore: () => void pager.loadNext(), hasMore: !done.value, canArchive: true, label: title.value }, lightboxToken)
}
watch([items, done, showsAlbums], syncLightbox)

// ---- Lifecycle ----------------------------------------------------------------------------

onMounted(() => {
  measure()
  if (typeof ResizeObserver !== 'undefined' && scroller.value) {
    observer = new ResizeObserver(measure)
    observer.observe(scroller.value)
  }
  window.addEventListener('keydown', onKeydown)
  syncLightbox()
  void start()
})

watch(sKey, () => void start())

onBeforeUnmount(() => {
  applyAbort.abort()
  alive = false
  observer?.disconnect()
  window.removeEventListener('keydown', onKeydown)
  cancelAnimationFrame(raf)
  clearTimeout(resizeTimer)
  clearTimeout(jumpTimer)
  clearTimeout(pollTimer)
  pager.reset() // aborts the request in flight
  clearLightboxContext(lightboxToken)
})

const indexing = computed(() => summary.value?.indexing ?? 0)
const thumbsPending = computed(() => summary.value?.thumbnails_pending ?? 0)
const empty = computed(() => {
  if (busy.value || items.value.length > 0 || loadError.value) return false
  return isAlbum.value ? true : summary.value !== null && summary.value.total === 0
})
</script>

<template>
  <section class="view" :style="{ '--photos-pad': `${pad}px` }">
    <header class="head" :class="{ selecting }">
      <template v-if="selecting">
        <button type="button" class="icon-btn" :aria-label="t('photos.clearSelection')" :title="t('photos.clearSelectionEsc')" @click="sel = clearSelection()">
          <Icon name="x" />
        </button>
        <span class="count" role="status">{{ t('photos.selected', { count: sel.ids.size }) }}</span>
        <span class="grow" />
        <button type="button" class="btn" :aria-pressed="allFavorite" @click="toggleFavorite">
          <Icon name="star" :filled="allFavorite" />{{ allFavorite ? t('photos.unfavourite') : t('photos.favourite') }}
        </button>
        <button type="button" class="btn" @click="dialog = 'addToAlbum'"><Icon name="albumAdd" />{{ t('photos.addToAlbum') }}</button>
        <button v-if="isAlbum && single" type="button" class="btn" @click="makeCover">{{ t('photos.useAsCover') }}</button>
        <button v-if="isAlbum" type="button" class="btn" @click="removeSelectedFromAlbum"><Icon name="x" />{{ t('photos.removeFromAlbum') }}</button>
        <button type="button" class="btn" @click="downloadSelected"><Icon name="download" />{{ t('photos.download') }}</button>
        <button type="button" class="btn" @click="archiveSelected"><Icon name="archive" />{{ t('photos.archive') }}</button>
        <button type="button" class="btn" @click="trashSelected"><Icon name="trash" />{{ t('photos.trash') }}</button>
      </template>
      <template v-else>
        <a v-if="isAlbum || isFolder" class="back" :href="albumsTabUrl()" :aria-label="t('photos.backToAlbums')" :title="t('photos.backToAlbums')" @click.prevent="navigate(albumsTabUrl())">
          <Icon name="arrowLeft" />
        </a>
        <h1>{{ title }}</h1>
        <div v-if="!isAlbum && !isFolder" class="tabs" role="tablist" :aria-label="t('photos.title')">
          <button type="button" role="tab" :aria-selected="!showsAlbums" @click="navigate(timelineUrl())">{{ t('photos.timeline') }}</button>
          <button type="button" role="tab" :aria-selected="showsAlbums" @click="navigate(albumsTabUrl())">{{ t('photos.albums') }}</button>
        </div>
        <span v-if="!showsAlbums && items.length > 0 && indexing > 0" class="note" role="status">
          <Icon name="refresh" :size="14" class="spin" />{{ t('photos.indexing', { count: indexing }) }}
        </span>
        <span v-else-if="!showsAlbums && items.length > 0 && thumbsPending > 0" class="note" role="status">
          <Icon name="refresh" :size="14" class="spin" />{{ t('photos.thumbsLeft', { count: thumbsPending }) }}
        </span>
        <span class="grow" />
        <template v-if="isAlbum && albumView">
          <button type="button" class="btn" @click="dialog = 'apply'"><Icon name="folder" />{{ ta('apply.action') }}</button>
          <button type="button" class="btn" @click="dialog = 'rename'"><Icon name="pencil" />{{ t('photos.rename') }}</button>
          <button type="button" class="btn" @click="dialog = 'delete'"><Icon name="trash" />{{ t('photos.deleteAlbum') }}</button>
        </template>
        <button v-if="fromDate && !showsAlbums" type="button" class="btn" @click="reload()"><Icon name="arrowUp" />{{ t('photos.jumpNewest') }}</button>
        <div v-if="!showsAlbums" class="zoom" role="group" :aria-label="t('photos.zoomGroup')">
          <button v-for="z in PHOTO_ZOOMS" :key="z" type="button" :aria-pressed="photoZoom === z" @click="setZoom(z)">
            {{ zoomLabel(z) }}
          </button>
        </div>
      </template>
    </header>

    <PhotosAlbums v-if="showsAlbums" />

    <PhotosFilterBar v-if="!showsAlbums && !isAlbum" :filters="filters" @change="onFilter" @clear="navigate(timelineUrl())" />
    <SkippedNotice v-if="!showsAlbums" :spaces="skipped" />
    <div v-if="isAlbum && applied" class="alert alert-info applied" role="status">
      <Icon name="folder" :size="16" />
      <span v-if="applied.folder_exists">
        {{ ta('apply.bannerApplied') }}
        <a :href="folderAlbumUrl(applied.space_id, folderPathOf(applied.path))" @click.prevent="navigate(folderAlbumUrl(applied.space_id, folderPathOf(applied.path)))">{{ folderPathOf(applied.path) }}</a>.
        {{ ta('apply.bannerDetail', { count: applied.moved, when: formatDateTime(applied.applied_at) }) }}
      </span>
      <span v-else>{{ ta('apply.bannerGone', { path: folderPathOf(applied.path) }) }}</span>
      <button v-if="applied.can_undo" type="button" class="btn" :disabled="undoing" @click="undoApply">
        {{ undoing ? ta('apply.undoing') : ta('apply.undo') }}
      </button>
    </div>
    <div v-if="stale && !showsAlbums" class="alert alert-info fresh" role="status">
      <Icon name="photos" :size="16" />
      <span>{{ t('photos.fresh') }}</span>
      <button type="button" class="btn" @click="reload()">{{ t('photos.refresh') }}</button>
    </div>

    <div v-show="!showsAlbums" class="body">
      <div ref="scroller" class="scroller" :class="{ dim: jumping }" @scroll.passive="onScroll">
        <PhotosSticky v-if="!isAlbum" />
        <div class="canvas" :style="{ height: `${canvasHeight}px`, margin: `0 ${pad}px` }">
          <template v-for="(b, k) in visible" :key="firstBlock + k">
            <div v-if="b.kind === 'row'" class="blk" :style="{ transform: `translateY(${b.y}px)`, height: `${b.h}px` }">
              <PhotoTile
                v-for="tile in b.tiles"
                :key="photoKey(items[tile.i] as PhotoItem)"
                :item="items[tile.i] as PhotoItem"
                :x="tile.x"
                :w="tile.w"
                :h="b.h"
                :selected="sel.ids.has(photoKey(items[tile.i] as PhotoItem))"
                :selecting="selecting"
                :draggable="isAlbum"
                :dropping="dropKey === photoKey(items[tile.i] as PhotoItem)"
                @activate="onActivate(items[tile.i] as PhotoItem, $event)"
                @check="select(items[tile.i] as PhotoItem, $event, true)"
                @dragstart="onDragStart(items[tile.i] as PhotoItem, $event)"
                @dragover="onDragOver(items[tile.i] as PhotoItem, $event)"
                @dragend="onDragEnd"
                @drop="onDrop(items[tile.i] as PhotoItem, $event)"
              />
            </div>
            <div v-else-if="b.kind === 'day'" class="blk day" :style="{ transform: `translateY(${b.y}px)`, height: `${b.h}px` }">
              <h2>{{ b.label }}</h2>
              <span v-if="b.count !== null" class="muted">{{ t('photos.items', { count: b.count }) }}</span>
              <button type="button" class="pick" :aria-label="t('photos.selectDayAria', { label: b.label })" @click="selectDay(b.sec)">{{ t('photos.selectDay') }}</button>
            </div>
            <div v-else class="blk month" :style="{ transform: `translateY(${b.y}px)`, height: `${b.h}px` }">
              <h2>{{ b.label }}</h2>
            </div>
          </template>
          <div v-if="!done && items.length > 0" class="more" :style="{ transform: `translateY(${layout.height}px)` }">
            <template v-if="loadError">
              <span>{{ loadError }}</span>
              <button type="button" class="btn" @click="pager.loadNext()">{{ t('photos.tryAgain') }}</button>
            </template>
            <Icon v-else name="refresh" :size="20" class="spin" />
          </div>
        </div>
      </div>

      <div v-if="busy" class="state" aria-busy="true">
        <Icon name="refresh" :size="28" class="spin" />
        <p>{{ t('photos.loading') }}</p>
      </div>
      <div v-else-if="loadError && items.length === 0" class="state" role="alert">
        <Icon name="alert" :size="32" />
        <p>{{ loadError }}</p>
        <button type="button" class="btn" @click="reload()">{{ t('photos.tryAgain') }}</button>
      </div>
      <div v-else-if="empty && !isAlbum && indexing > 0" class="state">
        <Icon name="refresh" :size="36" class="spin" />
        <p class="big">{{ t('photos.indexingTitle') }}</p>
        <p>{{ t('photos.indexingBody', { count: indexing }) }}</p>
      </div>
      <div v-else-if="empty && !isAlbum && thumbsPending > 0" class="state">
        <Icon name="refresh" :size="36" class="spin" />
        <p class="big">{{ t('photos.thumbsTitle') }}</p>
        <p>{{ t('photos.thumbsBody', { count: thumbsPending }) }}</p>
      </div>
      <div v-else-if="empty && isAlbum" class="state">
        <Icon name="album" :size="40" />
        <p class="big">{{ t('photos.albumEmpty') }}</p>
        <p>{{ t('photos.albumEmptyHint') }}</p>
      </div>
      <div v-else-if="empty && filtersOn" class="state">
        <Icon name="photos" :size="40" />
        <p class="big">{{ t('filters.noMatch') }}</p>
        <button type="button" class="btn" @click="navigate(timelineUrl())">{{ t('filters.clearAll') }}</button>
      </div>
      <div v-else-if="empty && isFolder" class="state">
        <Icon name="photos" :size="40" />
        <p class="big">{{ t('photos.folderEmpty') }}</p>
      </div>
      <div v-else-if="empty" class="state">
        <Icon name="photos" :size="40" />
        <p class="big">{{ t('photos.none') }}</p>
        <a class="btn" :href="importUrl()" @click.prevent="navigate(importUrl())"><Icon name="download" :size="16" />{{ t('photos.importTakeout') }}</a>
      </div>

      <PhotosScrubber v-if="summary && summary.months.length > 0 && !isAlbum" :months="summary.months" @jump="onJump" />
    </div>

    <AlbumApplyDialog v-if="dialog === 'apply'" :album-id="albumId" :album-name="albumName" @close="dialog = null" @done="onApplyDone" @background="watchApply(albumId)" />
    <AlbumPickerDialog v-if="dialog === 'addToAlbum'" :items="selectedItems().map(refOf)" @close="dialog = null" @added="sel = clearSelection()" />
    <NameDialog v-if="dialog === 'rename'" :title="t('photos.renameAlbum')" :label="t('photos.albumName')" :confirm="t('photos.rename')" :initial="albumName" :action="rename" @close="dialog = null" />
    <ConfirmDialog v-if="dialog === 'delete'" :title="t('photos.deleteAsk')" :confirm="t('photos.deleteAlbum')" :action="removeAlbum" @close="dialog = null">
      <p>{{ t('photos.deleteMsg', { name: albumName }) }}</p>
    </ConfirmDialog>
  </section>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  min-height: 64px;
  padding: 12px var(--photos-pad) 8px;
}
.head.selecting {
  background: var(--color-accent-softer);
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.back {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  color: var(--color-text);
}
.back:hover {
  background: var(--color-hover);
}
.grow {
  flex: 1 1 0;
}
.count {
  font-size: 15px;
  font-weight: 600;
}
.note {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.zoom,
.tabs {
  display: flex;
  padding: 3px;
  border-radius: var(--radius-input);
  background: var(--color-surface-2);
}
.zoom button,
.tabs button {
  height: 30px;
  padding: 0 12px;
  border: none;
  border-radius: 9px;
  background: transparent;
  color: var(--color-text-muted);
  font-size: 13px;
  font-weight: 600;
}
.zoom button[aria-pressed='true'],
.tabs button[aria-selected='true'] {
  background: var(--color-surface);
  color: var(--color-text);
  box-shadow: var(--shadow-1);
}
.fresh {
  align-items: center;
  margin: 0 var(--photos-pad) 8px;
}
.applied {
  align-items: center;
  margin: 0 var(--photos-pad) 8px;
}
.applied .btn {
  height: 28px;
  margin-left: auto;
}
.fresh .btn {
  height: 28px;
  margin-left: auto;
}
.body {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
}
.scroller {
  position: relative;
  flex: 1;
  min-width: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
}
.scroller.dim {
  opacity: 0.5;
  transition: opacity var(--transition);
}
.canvas {
  position: relative;
}
.blk {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  contain: layout style;
}
.day,
.month {
  display: flex;
  align-items: flex-end;
  gap: 10px;
  padding-bottom: 8px;
}
.day h2 {
  font-size: 16px;
  font-weight: 600;
}
.month h2 {
  font-family: var(--font-display);
  font-size: 20px;
  font-weight: 600;
}
.muted {
  color: var(--color-text-muted);
  font-size: 13px;
}
.pick {
  height: 28px;
  margin-left: auto;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-muted);
  font-size: 12px;
  opacity: 0;
  transition: opacity var(--transition);
}
.day:hover .pick,
.pick:focus-visible {
  opacity: 1;
}
.pick:hover {
  background: var(--color-hover);
}
.more {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  height: 72px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.state {
  position: absolute;
  inset: 0 64px 0 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  background: var(--color-surface);
  color: var(--color-text-muted);
  text-align: center;
}
.state p {
  margin: 0;
}
.state .big {
  color: var(--color-text);
  font-size: 16px;
  font-weight: 600;
}
@media (max-width: 640px) {
  .state {
    right: 48px;
  }
}
</style>
