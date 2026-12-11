<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { ApiError, describeError } from '../api/client'
import { addFavorite, createFolder, listNodes, moveNode, removeFavorite, restoreTrashItem, scanSpace, trashNode } from '../api/spaces'
import type { FsNode, SpaceStatus, TrashItem } from '../api/types'
import ConflictDialog from '../components/ConflictDialog.vue'
import ContextMenu from '../components/ContextMenu.vue'
import Icon from '../components/Icon.vue'
import MoveDialog from '../components/MoveDialog.vue'
import NameDialog from '../components/NameDialog.vue'
import NodeItem from '../components/NodeItem.vue'
import ShareLinkDialog from '../components/ShareLinkDialog.vue'
import VersionsDialog from '../components/VersionsDialog.vue'
import { clearLightboxContext, openLightbox, setLightboxContext, type LightboxChange } from '../composables/useLightbox'
import { loadPhotoExclusions, setPhotoExcluded, usePhotoExclusions } from '../composables/usePhotoExclusions'
import { sortDir, sortKey, viewMode } from '../composables/usePrefs'
import { useMenu, type MenuItem } from '../composables/useMenu'
import { pushToast } from '../composables/useToasts'
import { addUploads, onUploadDone } from '../composables/useUploads'
import { setSpaceStatus, useSpaces } from '../composables/useSpaces'
import { planConflicts, type ConflictChoice } from '../lib/conflicts'
import { itemFromNode, type LightboxItem } from '../lib/lightbox'
import { opensInline } from '../lib/fileTypes'
import { BATCH_CONCURRENCY, mapLimit } from '../lib/mapLimit'
import { downloadNode as downloadFile, openNode as openFile } from '../lib/openNode'
import { exclusionState } from '../lib/photoExclusions'
import { crumbs, joinPath, parentOf } from '../lib/paths'
import {
  applyClick,
  clearSelection,
  emptySelection,
  focusOnly,
  moveFocus,
  prune,
  selectAll,
  type Selection,
} from '../lib/selection'
import { sortNodes, type SortKey } from '../lib/sorting'
import { t } from '../i18n/drive'
import { allSpacesUrl, driveUrl } from '../router/routes'
import { navigate, onLinkClick } from '../router/useRoute'

const props = defineProps<{ spaceId: string; path: string; select?: string }>()

const { byId, spaces } = useSpaces()
const space = computed(() => byId.value.get(props.spaceId))

// ---- Data ------------------------------------------------------------------------------

const sel = shallowRef<Selection>(emptySelection)
const listEl = ref<HTMLElement | null>(null)
const listFocused = ref(false)

const nodes = shallowRef<FsNode[]>([])
const listedStatus = ref<SpaceStatus | null>(null)
const loading = ref(true)
const loadError = ref<{ message: string; notFound: boolean } | null>(null)
let loadCtrl: AbortController | null = null
// Item to select once the folder is listed (set when arriving from a search result or a favourite).
let pendingSelect: string | undefined

const status = computed<SpaceStatus>(() => listedStatus.value ?? space.value?.status ?? 'active')
const canWrite = computed(() => space.value !== undefined && !space.value.read_only && status.value === 'active')

async function load(silent = false): Promise<void> {
  loadCtrl?.abort()
  const mine = new AbortController()
  loadCtrl = mine
  if (!silent) loading.value = true
  try {
    const res = await listNodes(props.spaceId, props.path, mine.signal)
    if (mine.signal.aborted) return
    nodes.value = res.items
    listedStatus.value = res.space_status
    setSpaceStatus(props.spaceId, res.space_status)
    loadError.value = null
    sel.value = prune(sel.value, new Set(res.items.map((n) => n.id)))
    applyPendingSelect()
  } catch (e) {
    if (mine.signal.aborted) return
    nodes.value = []
    loadError.value = { message: describeError(e), notFound: e instanceof ApiError && e.status === 404 }
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

/** Selects (and scrolls to) the item named by ?select=, then drops the parameter from the URL. */
function applyPendingSelect(): void {
  const id = pendingSelect
  if (id === undefined) return
  pendingSelect = undefined
  if (!nodes.value.some((n) => n.id === id)) {
    navigate(driveUrl(props.spaceId, props.path), { replace: true })
    return
  }
  sel.value = applyClick(emptySelection, order.value, id)
  navigate(driveUrl(props.spaceId, props.path), { replace: true })
  // After the render, so the list element exists even when this runs just before `loading` flips off.
  void nextTick(() => {
    scrollToFocus()
    listEl.value?.focus({ preventScroll: true })
  })
}

watch(
  () => [props.spaceId, props.path] as const,
  ([id], old) => {
    pendingSelect = props.select
    sel.value = emptySelection
    if (id !== old?.[0]) listedStatus.value = null
    void load()
  },
  { immediate: true },
)

// ?select= changing on its own (a new reveal into the folder already shown) selects without reloading.
// Going back to undefined is our own URL cleanup in applyPendingSelect(): it must not reset or reload anything.
watch(
  () => props.select,
  (select) => {
    if (select === undefined) return
    pendingSelect = select
    if (!loading.value) applyPendingSelect()
  },
)

// Reload (debounced) when an upload into the folder being displayed completes.
let reloadTimer: ReturnType<typeof setTimeout> | null = null
const offUpload = onUploadDone((item) => {
  if (item.spaceId !== props.spaceId || item.parentPath !== props.path) return
  if (reloadTimer) clearTimeout(reloadTimer)
  reloadTimer = setTimeout(() => void load(true), 400)
})
onBeforeUnmount(() => {
  offUpload()
  loadCtrl?.abort()
  if (reloadTimer) clearTimeout(reloadTimer)
})

// ---- Display model ---------------------------------------------------------------------

const sorted = computed(() => sortNodes(nodes.value, sortKey.value, sortDir.value))
const folders = computed(() => sorted.value.filter((n) => n.kind === 'folder'))
const files = computed(() => sorted.value.filter((n) => n.kind === 'file'))
const order = computed(() => sorted.value.map((n) => n.id))
const nodeById = computed(() => new Map(nodes.value.map((n) => [n.id, n])))

const trail = computed(() => crumbs(props.path))
const title = computed(() => trail.value[trail.value.length - 1]?.name ?? space.value?.name ?? t('drive.title'))

function sortLabel(k: SortKey): string {
  return k === 'name' ? t('drive.sortName') : k === 'size' ? t('drive.sortSize') : t('drive.sortModified')
}

// ---- Selection -------------------------------------------------------------------------

const selectedNodes = computed(() => {
  const ids = sel.value.ids
  if (ids.size === 0) return []
  const out: FsNode[] = []
  for (const n of sorted.value) if (ids.has(n.id)) out.push(n)
  return out
})
const single = computed(() => (selectedNodes.value.length === 1 ? (selectedNodes.value[0] as FsNode) : null))

function modOf(e: MouseEvent | KeyboardEvent): { ctrl: boolean; shift: boolean } {
  return { ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey }
}

function onSelect(node: FsNode, e: MouseEvent): void {
  sel.value = applyClick(sel.value, order.value, node.id, modOf(e))
  listEl.value?.focus({ preventScroll: true })
}

function onBackgroundClick(e: MouseEvent): void {
  if (!(e.target as HTMLElement).closest('[data-id]')) sel.value = clearSelection()
}

function scrollToFocus(): void {
  void nextTick(() => {
    const id = sel.value.focus
    if (id) document.getElementById(`item-${id}`)?.scrollIntoView({ block: 'nearest' })
  })
}

/** Neighbour in a visual direction, from the on-screen positions (works for grid and list). */
function verticalTarget(fromId: string, dir: 1 | -1): string | null {
  const els = Array.from(listEl.value?.querySelectorAll<HTMLElement>('[data-id]') ?? [])
  const cur = els.find((e) => e.dataset.id === fromId)
  if (!cur) return els[0]?.dataset.id ?? null
  const cr = cur.getBoundingClientRect()
  const cx = cr.left + cr.width / 2
  const cands: Array<{ id: string; delta: number; dx: number }> = []
  let minDelta = Infinity
  for (const e of els) {
    if (e === cur) continue
    const r = e.getBoundingClientRect()
    const delta = dir > 0 ? r.top - cr.top : cr.top - r.top
    const beyond = dir > 0 ? r.top >= cr.bottom - 1 : r.bottom <= cr.top + 1
    if (!beyond) continue
    cands.push({ id: e.dataset.id as string, delta, dx: Math.abs(r.left + r.width / 2 - cx) })
    if (delta < minDelta) minDelta = delta
  }
  let best: { id: string; dx: number } | null = null
  for (const c of cands) {
    if (c.delta > minDelta + 2) continue
    if (!best || c.dx < best.dx) best = c
  }
  return best?.id ?? null
}

function onListKeydown(e: KeyboardEvent): void {
  const ids = order.value
  if (ids.length === 0) return
  const cur = sel.value.focus
  const idx = cur ? ids.indexOf(cur) : -1
  const mod = modOf(e)
  let target: string | null | undefined

  switch (e.key) {
    case 'ArrowRight':
      target = viewMode.value === 'grid' ? ids[Math.min(ids.length - 1, idx + 1)] : undefined
      break
    case 'ArrowLeft':
      target = viewMode.value === 'grid' ? ids[Math.max(0, idx - 1)] : undefined
      break
    case 'ArrowDown':
      target = viewMode.value === 'list' ? ids[Math.min(ids.length - 1, idx + 1)] : cur ? verticalTarget(cur, 1) : ids[0]
      break
    case 'ArrowUp':
      target = viewMode.value === 'list' ? ids[Math.max(0, idx - 1)] : cur ? verticalTarget(cur, -1) : ids[0]
      break
    case 'Home':
      target = ids[0]
      break
    case 'End':
      target = ids[ids.length - 1]
      break
    case 'a':
    case 'A':
      if (mod.ctrl) {
        e.preventDefault()
        sel.value = selectAll(ids)
      }
      return
    case ' ':
      if (cur) {
        e.preventDefault()
        sel.value = applyClick(sel.value, ids, cur, { ctrl: true })
      }
      return
    case 'Enter': {
      const n = cur ? nodeById.value.get(cur) : undefined
      if (n) {
        e.preventDefault()
        openNode(n)
      }
      return
    }
    case 'Delete':
      e.preventDefault()
      void trashSelected()
      return
    case 'F2':
      e.preventDefault()
      startRename()
      return
    case 'Escape':
      if (sel.value.ids.size > 0) {
        e.preventDefault()
        sel.value = clearSelection()
      }
      return
    case 'ContextMenu':
      e.preventDefault()
      openMenuForFocus()
      return
    case 'F10':
      if (e.shiftKey) {
        e.preventDefault()
        openMenuForFocus()
      }
      return
    default:
      return
  }

  e.preventDefault()
  if (target === undefined || target === null) return
  if (mod.ctrl && !mod.shift) sel.value = focusOnly(sel.value, target)
  else sel.value = moveFocus(sel.value, ids, target, mod.shift)
  scrollToFocus()
}

// ---- Opening and downloading -----------------------------------------------------------

/** Images and videos open in the lightbox (with the other media of the folder around them); the rest as before. */
function openNode(n: FsNode): void {
  if (n.kind === 'file' && n.media) openLightbox({ space_id: props.spaceId, id: n.id })
  else openFile(props.spaceId, n)
}

// The media of the folder, in the order shown, are what the lightbox walks through.
const lightboxToken = Symbol('drive')
function onLightboxChange(e: LightboxChange): void {
  const id = e.item.id
  switch (e.type) {
    case 'favorite':
      nodes.value = nodes.value.map((n) => (n.id === id ? { ...n, favorite: e.value } : n))
      break
    case 'rotate':
      nodes.value = nodes.value.map((n) => (n.id === id && n.media ? { ...n, media: { ...n.media, ...e.patch } } : n))
      break
    case 'trash':
      nodes.value = nodes.value.filter((n) => n.id !== id)
      sel.value = prune(sel.value, new Set(nodes.value.map((x) => x.id)))
      break
    case 'restore':
      void load(true)
      break
  }
}
watch(
  files,
  (list) => {
    const out: LightboxItem[] = []
    for (const n of list) {
      const it = itemFromNode(props.spaceId, n)
      if (it) out.push(it)
    }
    setLightboxContext({ items: out, onChange: onLightboxChange, label: title.value }, lightboxToken)
  },
  { immediate: true },
)
onBeforeUnmount(() => clearLightboxContext(lightboxToken))

function downloadNode(n: FsNode): void {
  downloadFile(props.spaceId, n)
}

// ---- Favourites ------------------------------------------------------------------------

/** True when every target is a favourite: the action then removes them instead of adding. */
function allFavorite(targets: readonly FsNode[]): boolean {
  return targets.length > 0 && targets.every((n) => n.favorite)
}

async function toggleFavorite(): Promise<void> {
  const targets = selectedNodes.value
  if (targets.length === 0) return
  const add = !allFavorite(targets)
  const changed = new Set<string>()
  let firstError: unknown = null
  const todo = targets.filter((n) => n.favorite !== add)
  const results = await mapLimit(todo, BATCH_CONCURRENCY, (n) => (add ? addFavorite(props.spaceId, n.id) : removeFavorite(props.spaceId, n.id)))
  results.forEach((r, i) => {
    if (r.status === 'fulfilled') changed.add(todo[i]!.id)
    else firstError ??= r.reason
  })
  if (changed.size > 0) nodes.value = nodes.value.map((n) => (changed.has(n.id) ? { ...n, favorite: add } : n))
  if (firstError !== null) pushToast(describeError(firstError), { kind: 'error' })
  else if (changed.size > 0) {
    pushToast(add ? t('drive.favAdded', { count: changed.size }) : t('drive.favRemoved'))
  }
}

// ---- Context menu and "New" / sort menus -----------------------------------------------

const { menu, openAtPoint, openBelow, close: closeMenu } = useMenu()

function writeDisabled(): boolean {
  return !canWrite.value
}

const { exclusions: photoExclusions } = usePhotoExclusions()

/** The menu entry that leaves a folder out of Photos, or puts it back (the files stay here in Drive). */
function photosEntry(path: string, background: boolean): MenuItem {
  const state = exclusionState(photoExclusions.value, props.spaceId, path)
  if (state === 'self') return { id: 'photosInclude', label: t('menu.photosInclude'), icon: 'photos', separator: true }
  if (state === 'inherited') return { id: 'photosInherited', label: t('menu.photosInherited'), icon: 'photos', disabled: true, separator: true }
  const label = background ? (path === '/' ? t('menu.photosExcludeSpace') : t('menu.photosExcludeHere')) : t('menu.photosExclude')
  return { id: 'photosExclude', label, icon: 'photos', separator: true }
}

/** The folder the "Photos" menu entries act on: the selected folder, else the one being listed. */
function photosTarget(): { path: string; name: string } {
  const n = single.value
  if (n?.kind === 'folder') return { path: joinPath(props.path, n.name), name: n.name }
  return { path: props.path, name: props.path === '/' ? (space.value?.name ?? '') : (props.path.split('/').pop() ?? '') }
}

async function togglePhotosExclusion(excluded: boolean): Promise<void> {
  const target = photosTarget()
  try {
    await setPhotoExcluded(props.spaceId, target.path, excluded)
    pushToast(excluded ? t('drive.photosExcluded', { name: target.name }) : t('drive.photosIncluded', { name: target.name }), { kind: 'success' })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}

function itemMenu(targets: FsNode[]): MenuItem[] {
  const one = targets.length === 1 ? (targets[0] as FsNode) : null
  const items: MenuItem[] = []
  if (one) {
    if (one.kind === 'folder') items.push({ id: 'open', label: t('menu.open'), icon: 'folder' })
    else if (opensInline(one.name)) {
      items.push({ id: 'open', label: t('menu.openNewTab'), icon: 'external' })
      items.push({ id: 'download', label: t('menu.download'), icon: 'download' })
    } else items.push({ id: 'download', label: t('menu.download'), icon: 'download' })
  }
  const fav = allFavorite(targets)
  items.push({
    id: 'favorite',
    label: fav ? t('common.removeFavourite') : t('common.addFavourite'),
    icon: 'star',
    separator: items.length > 0,
  })
  if (one) items.push({ id: 'share', label: t('menu.share'), icon: 'link' })
  if (one?.kind === 'file') items.push({ id: 'versions', label: t('menu.versions'), icon: 'clock' })
  items.push({ id: 'rename', label: t('menu.rename'), icon: 'pencil', hint: 'F2', disabled: writeDisabled() || !one })
  items.push({ id: 'move', label: t('menu.moveTo'), icon: 'folderMove', disabled: writeDisabled() })
  if (one?.kind === 'folder') items.push(photosEntry(joinPath(props.path, one.name), false))
  items.push({ id: 'trash', label: t('menu.trash'), icon: 'trash', hint: t('menu.keyDelete'), danger: true, disabled: writeDisabled(), separator: true })
  return items
}

function backgroundMenu(): MenuItem[] {
  return [
    { id: 'newFolder', label: t('menu.newFolder'), icon: 'folderPlus', disabled: writeDisabled() },
    { id: 'upload', label: t('menu.upload'), icon: 'upload', disabled: writeDisabled() },
    { id: 'rescan', label: t('menu.rescan'), icon: 'refresh', separator: true },
    photosEntry(props.path, true),
  ]
}

function runAction(id: string): void {
  switch (id) {
    case 'open':
      if (single.value) openNode(single.value)
      break
    case 'download':
      if (single.value) downloadNode(single.value)
      break
    case 'favorite':
      void toggleFavorite()
      break
    case 'versions':
      if (single.value?.kind === 'file') dialog.value = { kind: 'versions', node: single.value }
      break
    case 'share':
      if (single.value) dialog.value = { kind: 'share', node: single.value }
      break
    case 'rename':
      startRename()
      break
    case 'move':
      startMove()
      break
    case 'trash':
      void trashSelected()
      break
    case 'newFolder':
      dialog.value = { kind: 'newFolder' }
      break
    case 'upload':
      fileInput.value?.click()
      break
    case 'rescan':
      void rescan()
      break
    case 'photosExclude':
      void togglePhotosExclusion(true)
      break
    case 'photosInclude':
      void togglePhotosExclusion(false)
      break
  }
}

function onItemMenu(node: FsNode, e: MouseEvent): void {
  if (!sel.value.ids.has(node.id)) sel.value = applyClick(sel.value, order.value, node.id)
  else sel.value = focusOnly(sel.value, node.id)
  openAtPoint(itemMenu(selectedNodes.value), e.clientX, e.clientY, runAction, listEl.value)
}

function onBackgroundMenu(e: MouseEvent): void {
  if ((e.target as HTMLElement).closest('[data-id]')) return
  e.preventDefault()
  sel.value = clearSelection()
  openAtPoint(backgroundMenu(), e.clientX, e.clientY, runAction, listEl.value)
}

function openMenuForFocus(): void {
  const id = sel.value.focus
  const el = id ? document.getElementById(`item-${id}`) : null
  if (!id || !el) {
    const r = listEl.value?.getBoundingClientRect()
    openAtPoint(backgroundMenu(), (r?.left ?? 0) + 24, (r?.top ?? 0) + 24, runAction, listEl.value)
    return
  }
  if (!sel.value.ids.has(id)) sel.value = applyClick(sel.value, order.value, id)
  const r = el.getBoundingClientRect()
  openAtPoint(itemMenu(selectedNodes.value), r.left + 24, r.top + r.height / 2, runAction, listEl.value)
}

function openNewMenu(e: MouseEvent): void {
  openBelow(
    e.currentTarget as HTMLElement,
    [
      { id: 'newFolder', label: t('menu.newFolder'), icon: 'folderPlus' },
      { id: 'upload', label: t('menu.upload'), icon: 'upload' },
    ],
    runAction,
  )
}

function openSortMenu(e: MouseEvent): void {
  const keys: SortKey[] = ['name', 'size', 'mtime']
  const items: MenuItem[] = keys.map((k) => ({ id: `key:${k}`, label: sortLabel(k), checked: sortKey.value === k }))
  items.push({ id: 'dir:asc', label: t('drive.ascending'), checked: sortDir.value === 'asc', separator: true })
  items.push({ id: 'dir:desc', label: t('drive.descending'), checked: sortDir.value === 'desc' })
  openBelow(
    e.currentTarget as HTMLElement,
    items,
    (id) => {
      if (id.startsWith('key:')) sortKey.value = id.slice(4) as SortKey
      else sortDir.value = id.slice(4) as 'asc' | 'desc'
    },
    true,
  )
}

// ---- Dialogs and actions ---------------------------------------------------------------

type DialogState =
  | { kind: 'newFolder' }
  | { kind: 'rename'; node: FsNode }
  | { kind: 'move'; items: FsNode[] }
  | { kind: 'versions'; node: FsNode }
  | { kind: 'share'; node: FsNode }
  | null
const dialog = ref<DialogState>(null)

function startRename(): void {
  const n = single.value
  if (n && canWrite.value) dialog.value = { kind: 'rename', node: n }
}

function startMove(): void {
  if (selectedNodes.value.length > 0 && canWrite.value) dialog.value = { kind: 'move', items: selectedNodes.value }
}

async function doNewFolder(name: string): Promise<void> {
  const created = await createFolder(props.spaceId, props.path, name)
  await load(true)
  sel.value = applyClick(emptySelection, order.value, created.id)
  scrollToFocus()
}

async function doRename(node: FsNode, name: string): Promise<void> {
  const renamed = await moveNode(props.spaceId, { path: node.path, name })
  await load(true)
  sel.value = applyClick(emptySelection, order.value, renamed.id)
  scrollToFocus()
}

async function doMove(items: FsNode[], destination: string): Promise<void> {
  let moved = 0
  let firstError: unknown = null
  const results = await mapLimit(items, BATCH_CONCURRENCY, (n) => moveNode(props.spaceId, { path: n.path, parent_path: destination }))
  for (const r of results) {
    if (r.status === 'fulfilled') moved++
    else firstError ??= r.reason
  }
  await load(true)
  if (moved > 0) {
    pushToast(t('drive.moved', { count: moved, destination }), { kind: 'success' })
  }
  // Stay in the dialog when nothing could be moved; otherwise report the rest and close.
  if (firstError !== null) {
    if (moved === 0) throw firstError
    pushToast(t('drive.moveFailed', { count: items.length - moved, error: describeError(firstError) }), { kind: 'error' })
  }
}

async function trashSelected(): Promise<void> {
  const targets = selectedNodes.value
  if (targets.length === 0 || !canWrite.value) return
  const spaceId = props.spaceId
  const trashed: TrashItem[] = []
  let firstError: unknown = null
  const results = await mapLimit(targets, BATCH_CONCURRENCY, (n) => trashNode(spaceId, n.path))
  for (const r of results) {
    if (r.status === 'fulfilled') trashed.push(r.value)
    else firstError ??= r.reason
  }
  sel.value = clearSelection()
  await load(true)
  if (trashed.length > 0) {
    pushToast(trashed.length === 1 ? t('drive.trashed', { name: trashed[0]?.name ?? '' }) : t('drive.trashedMany', { count: trashed.length }), {
      timeout: 10_000,
      action: { label: t('common.undo'), run: () => undoTrash(spaceId, trashed) },
    })
  }
  if (firstError !== null) {
    pushToast(t('drive.trashFailed', { count: targets.length - trashed.length, error: describeError(firstError) }), {
      kind: 'error',
    })
  }
}

async function undoTrash(spaceId: string, items: TrashItem[]): Promise<void> {
  let restored = 0
  let firstError: unknown = null
  for (const trashedItem of items) {
    try {
      await restoreTrashItem(spaceId, trashedItem.id)
      restored++
    } catch (e) {
      firstError ??= e
    }
  }
  if (props.spaceId === spaceId) await load(true)
  if (firstError !== null) pushToast(t('drive.restoreFailed', { error: describeError(firstError) }), { kind: 'error' })
  else pushToast(t('drive.restored', { count: restored }), { kind: 'success' })
}

// ---- Rescan ----------------------------------------------------------------------------

const scanning = ref(false)

async function rescan(): Promise<void> {
  if (scanning.value) return
  scanning.value = true
  try {
    const st = await scanSpace(props.spaceId, props.path, true)
    const changes = st.added + st.updated + st.removed + st.moved
    pushToast(
      changes === 0 ? t('drive.scanNoChange') : t('drive.scanDone', { added: st.added, updated: st.updated, removed: st.removed }),
      { kind: 'success' },
    )
    await load(true)
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
    if (e instanceof ApiError && e.code === 'offline') setSpaceStatus(props.spaceId, 'offline')
  } finally {
    scanning.value = false
  }
}

// ---- Upload (button and drag & drop) ---------------------------------------------------

const fileInput = ref<HTMLInputElement | null>(null)
const dragging = ref(false)
let dragDepth = 0

// Pending "file already exists" question; the promise resolves with the answer.
const conflict = ref<{ name: string; remaining: number; resolve: (a: { choice: ConflictChoice; all: boolean }) => void } | null>(null)

function askConflict(file: File, remaining: number): Promise<{ choice: ConflictChoice; all: boolean }> {
  return new Promise((resolve) => {
    conflict.value = {
      name: file.name,
      remaining,
      resolve: (a) => {
        conflict.value = null
        resolve(a)
      },
    }
  })
}

async function startUpload(list: readonly File[]): Promise<void> {
  if (list.length === 0) return
  if (!canWrite.value) {
    pushToast(t('drive.uploadBlocked'), { kind: 'error' })
    return
  }
  // The server renames a taken name silently, so files that would collide with a file of the folder
  // being displayed are asked about first (the listing is what the user sees; a race is still renamed).
  const spaceId = props.spaceId
  const path = props.path
  const plan = await planConflicts(list, nodes.value, askConflict)
  if (spaceId !== props.spaceId || path !== props.path) {
    pushToast(t('drive.uploadCanceled'), { kind: 'error' })
    return
  }
  addUploads(spaceId, path, [...plan.plain, ...plan.keep])
  addUploads(spaceId, path, plan.replace, 'replace')
}

function onFilesPicked(e: Event): void {
  const input = e.target as HTMLInputElement
  const picked = Array.from(input.files ?? [])
  input.value = ''
  void startUpload(picked)
}

function hasFiles(e: DragEvent): boolean {
  return Array.from(e.dataTransfer?.types ?? []).includes('Files')
}

function onDragEnter(e: DragEvent): void {
  if (!hasFiles(e)) return
  e.preventDefault()
  dragDepth++
  dragging.value = true
}

function onDragOver(e: DragEvent): void {
  if (!hasFiles(e)) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = canWrite.value ? 'copy' : 'none'
}

function onDragLeave(e: DragEvent): void {
  if (!hasFiles(e)) return
  dragDepth = Math.max(0, dragDepth - 1)
  if (dragDepth === 0) dragging.value = false
}

function onDrop(e: DragEvent): void {
  if (!hasFiles(e)) return
  e.preventDefault()
  dragDepth = 0
  dragging.value = false
  const dropped: File[] = []
  let skippedFolders = 0
  // Items must be read synchronously, during the event.
  const items = Array.from(e.dataTransfer?.items ?? [])
  if (items.length > 0) {
    for (const it of items) {
      if (it.kind !== 'file') continue
      if (it.webkitGetAsEntry?.()?.isDirectory) {
        skippedFolders++
        continue
      }
      const f = it.getAsFile()
      if (f) dropped.push(f)
    }
  } else {
    dropped.push(...Array.from(e.dataTransfer?.files ?? []))
  }
  if (skippedFolders > 0) pushToast(t('drive.foldersSkipped'), { kind: 'error' })
  void startUpload(dropped)
}

onMounted(() => {
  void loadPhotoExclusions().catch(() => undefined) // only labels the "Photos" menu entry
  // Dropping a file outside the drop zone must not make the browser navigate to it.
  const stop = (e: DragEvent) => {
    if (hasFiles(e) && !(e.target as HTMLElement | null)?.closest?.('.view')) e.preventDefault()
  }
  window.addEventListener('dragover', stop)
  window.addEventListener('drop', stop)
  onBeforeUnmount(() => {
    window.removeEventListener('dragover', stop)
    window.removeEventListener('drop', stop)
  })
})
</script>

<template>
  <section
    class="view"
    @dragenter="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <div class="head">
      <div class="titles">
        <nav :aria-label="t('drive.breadcrumb')" class="crumbs">
          <template v-if="spaces.length > 1">
            <a :href="allSpacesUrl()" @click="onLinkClick($event, allSpacesUrl())">{{ t('drive.allSpaces') }}</a>
            <Icon name="chevronRight" :size="14" />
          </template>
          <a :href="driveUrl(spaceId)" @click="onLinkClick($event, driveUrl(spaceId))">{{ space?.name ?? t('drive.space') }}</a>
          <template v-for="(c, i) in trail" :key="c.path">
            <Icon name="chevronRight" :size="14" />
            <span v-if="i === trail.length - 1" aria-current="page">{{ c.name }}</span>
            <a v-else :href="driveUrl(spaceId, c.path)" @click="onLinkClick($event, driveUrl(spaceId, c.path))">{{ c.name }}</a>
          </template>
        </nav>
        <h1>{{ title }}</h1>
      </div>
      <div class="tools">
        <button type="button" class="btn btn-primary" aria-haspopup="menu" :disabled="!canWrite" @click="openNewMenu">
          <Icon name="plus" :size="16" />{{ t('drive.new') }}
        </button>
        <button type="button" class="btn" :disabled="scanning" @click="rescan">
          <Icon name="refresh" :size="16" :class="{ spin: scanning }" />{{ scanning ? t('drive.scanning') : t('drive.rescan') }}
        </button>
        <button type="button" class="btn" aria-haspopup="menu" @click="openSortMenu">
          {{ sortLabel(sortKey) }}
          <Icon :name="sortDir === 'asc' ? 'arrowUp' : 'arrowDown'" :size="14" />
        </button>
        <div class="seg" role="group" :aria-label="t('drive.layout')">
          <button type="button" :aria-label="t('drive.grid')" :aria-pressed="viewMode === 'grid'" @click="viewMode = 'grid'">
            <Icon name="grid" :size="16" />
          </button>
          <button type="button" :aria-label="t('drive.list')" :aria-pressed="viewMode === 'list'" @click="viewMode = 'list'">
            <Icon name="list" :size="16" />
          </button>
        </div>
      </div>
    </div>

    <div v-if="status === 'offline'" class="banner alert alert-warn" role="status">
      <Icon name="alert" :size="16" />
      <span>{{ t('drive.offline') }}</span>
    </div>
    <div v-else-if="status === 'suspended'" class="banner alert alert-warn" role="status">
      <Icon name="alert" :size="16" />
      <span>{{ t('drive.suspended') }}</span>
    </div>
    <div v-else-if="space?.read_only" class="banner alert alert-info" role="status">
      <Icon name="lock" :size="16" />
      <span v-if="space.read_only_reason === 'mount'">{{ t('drive.readOnlyMount') }}</span>
      <span v-else>{{ t('drive.readOnly') }}</span>
    </div>

    <div v-if="loadError" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ loadError.message }}</p>
      <div class="state-actions">
        <a v-if="loadError.notFound && path !== '/'" class="btn" :href="driveUrl(spaceId, parentOf(path))" @click="onLinkClick($event, driveUrl(spaceId, parentOf(path)))">
          {{ t('drive.goParent') }}
        </a>
        <button type="button" class="btn" @click="load()">{{ t('common.tryAgain') }}</button>
      </div>
    </div>
    <div v-else-if="loading && nodes.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('common.loading') }}</p>
    </div>
    <div v-else-if="nodes.length === 0" class="state">
      <Icon name="folder" :size="40" />
      <p class="big">{{ t('drive.emptyFolder') }}</p>
      <p v-if="canWrite">{{ t('drive.emptyHint') }}</p>
      <div v-if="canWrite" class="state-actions">
        <button type="button" class="btn btn-primary" @click="fileInput?.click()"><Icon name="upload" :size="16" />{{ t('drive.uploadFiles') }}</button>
        <button type="button" class="btn" @click="dialog = { kind: 'newFolder' }"><Icon name="folderPlus" :size="16" />{{ t('drive.newFolder') }}</button>
      </div>
    </div>

    <div v-else class="scroll" @click="onBackgroundClick" @contextmenu="onBackgroundMenu">
      <div v-if="viewMode === 'list'" class="list-head" role="presentation">
        <span>{{ t('drive.colName') }}</span>
        <span class="r">{{ t('drive.colSize') }}</span>
        <span class="d">{{ t('drive.colModified') }}</span>
      </div>
      <div
        ref="listEl"
        class="items"
        :class="viewMode"
        role="listbox"
        :aria-label="t('drive.contents', { title })"
        aria-multiselectable="true"
        tabindex="0"
        :aria-activedescendant="sel.focus ? `item-${sel.focus}` : undefined"
        :aria-busy="loading"
        @keydown="onListKeydown"
        @focus="listFocused = true"
        @blur="listFocused = false"
      >
        <template v-if="viewMode === 'grid'">
          <div v-if="folders.length > 0" role="presentation" class="group">
            <h2 class="group-title" role="presentation">{{ t('drive.folders') }}</h2>
            <div class="grid folders" role="presentation">
              <NodeItem
                v-for="n in folders"
                :key="n.id"
                :node="n"
                :space-id="spaceId"
                mode="grid"
                :selected="sel.ids.has(n.id)"
                :focused="listFocused && sel.focus === n.id"
                @select="onSelect"
                @open="openNode"
                @menu="onItemMenu"
              />
            </div>
          </div>
          <div v-if="files.length > 0" role="presentation" class="group">
            <h2 class="group-title" role="presentation">{{ t('drive.files') }}</h2>
            <div class="grid files" role="presentation">
              <NodeItem
                v-for="n in files"
                :key="n.id"
                :node="n"
                :space-id="spaceId"
                mode="grid"
                :selected="sel.ids.has(n.id)"
                :focused="listFocused && sel.focus === n.id"
                @select="onSelect"
                @open="openNode"
                @menu="onItemMenu"
              />
            </div>
          </div>
        </template>
        <template v-else>
          <NodeItem
            v-for="n in sorted"
            :key="n.id"
            :node="n"
            mode="list"
            :selected="sel.ids.has(n.id)"
            :focused="listFocused && sel.focus === n.id"
            @select="onSelect"
            @open="openNode"
            @menu="onItemMenu"
          />
        </template>
      </div>
    </div>

    <div v-if="selectedNodes.length > 0" class="bar" role="toolbar" :aria-label="t('drive.selectionActions')">
      <span class="count">{{ t('drive.selected', { count: selectedNodes.length }) }}</span>
      <button v-if="single && single.kind === 'file'" type="button" :aria-label="t('drive.download')" :title="t('drive.download')" @click="downloadNode(single)">
        <Icon name="download" />
      </button>
      <button
        type="button"
        :aria-label="allFavorite(selectedNodes) ? t('common.removeFavourite') : t('common.addFavourite')"
        :title="allFavorite(selectedNodes) ? t('common.removeFavourite') : t('common.addFavourite')"
        :aria-pressed="allFavorite(selectedNodes)"
        @click="toggleFavorite"
      >
        <Icon name="star" :filled="allFavorite(selectedNodes)" />
      </button>
      <button type="button" :aria-label="t('drive.renameF2')" :title="t('drive.renameF2')" :disabled="!single || !canWrite" @click="startRename">
        <Icon name="pencil" />
      </button>
      <button type="button" :aria-label="t('drive.moveTo')" :title="t('drive.moveTo')" :disabled="!canWrite" @click="startMove">
        <Icon name="folderMove" />
      </button>
      <button type="button" :aria-label="t('drive.trashDelete')" :title="t('drive.trashDelete')" :disabled="!canWrite" @click="trashSelected">
        <Icon name="trash" />
      </button>
      <span class="vsep" />
      <button type="button" :aria-label="t('drive.clearSelection')" :title="t('drive.clearSelection')" @click="sel = clearSelection()">
        <Icon name="x" />
      </button>
    </div>

    <div v-if="dragging" class="drop" aria-hidden="true">
      <Icon name="upload" :size="36" />
      <span>{{ t('drive.dropToUpload', { title }) }}</span>
    </div>

    <input ref="fileInput" class="visually-hidden" type="file" multiple tabindex="-1" aria-hidden="true" @change="onFilesPicked" />

    <ContextMenu v-if="menu" :menu="menu" @close="closeMenu" />

    <NameDialog
      v-if="dialog?.kind === 'newFolder'"
      :title="t('drive.newFolder')"
      :label="t('drive.folderName')"
      :confirm="t('drive.create')"
      :action="doNewFolder"
      @close="dialog = null"
    />
    <NameDialog
      v-else-if="dialog?.kind === 'rename'"
      :key="dialog.node.id"
      :title="t('drive.rename')"
      :label="t('drive.newName')"
      :confirm="t('drive.rename')"
      :initial="dialog.node.name"
      :action="(name) => doRename((dialog as { node: FsNode }).node, name)"
      @close="dialog = null"
    />
    <VersionsDialog
      v-else-if="dialog?.kind === 'versions'"
      :key="dialog.node.id"
      :space-id="spaceId"
      :node="dialog.node"
      :can-write="canWrite"
      @changed="load(true)"
      @close="dialog = null"
    />
    <ShareLinkDialog
      v-else-if="dialog?.kind === 'share'"
      :key="dialog.node.id"
      :space-id="spaceId"
      :node="dialog.node"
      @close="dialog = null"
    />
    <MoveDialog
      v-else-if="dialog?.kind === 'move'"
      :space-id="spaceId"
      :space-name="space?.name ?? t('drive.space')"
      :items="dialog.items"
      :start="path"
      :action="(dest) => doMove((dialog as { items: FsNode[] }).items, dest)"
      @close="dialog = null"
    />
    <ConflictDialog
      v-if="conflict"
      :name="conflict.name"
      :remaining="conflict.remaining"
      @answer="(choice, all) => conflict?.resolve({ choice, all })"
    />
  </section>
</template>

<style scoped>
.view {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100%;
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 12px;
  padding: 20px 24px 12px;
}
.titles {
  display: flex;
  flex: 1 1 260px;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.crumbs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.crumbs a {
  color: var(--color-text-muted);
  text-decoration: none;
}
.crumbs a:hover {
  color: var(--color-text);
  text-decoration: underline;
}
h1 {
  overflow: hidden;
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.seg {
  display: flex;
  overflow: hidden;
  border: 1px solid var(--color-border-ctl);
  border-radius: var(--radius);
}
.seg button {
  display: grid;
  place-items: center;
  width: 40px;
  height: 34px;
  border: none;
  background: var(--color-surface);
  color: var(--color-text-2);
}
.seg button + button {
  border-left: 1px solid var(--color-border-ctl);
}
.seg button[aria-pressed='true'] {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
}
.banner {
  align-items: center;
  margin: 0 24px 8px;
}
.scroll {
  flex: 1;
  min-height: 0;
  padding: 0 24px 96px;
  overflow: auto;
}
.items {
  display: flex;
  flex-direction: column;
  gap: 12px;
  outline: none;
}
.items.list {
  gap: 0;
}
.group {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.group-title {
  margin: 8px 0 0;
  color: var(--color-text-muted);
  font-size: 13px;
  font-weight: 600;
}
.grid {
  display: grid;
  gap: 10px;
}
.grid.folders {
  grid-template-columns: repeat(auto-fill, minmax(min(200px, 100%), 1fr));
}
.grid.files {
  grid-template-columns: repeat(auto-fill, minmax(min(184px, 100%), 1fr));
  gap: 12px;
}
.list-head {
  position: sticky;
  top: 0;
  z-index: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 110px 190px;
  height: 36px;
  align-items: center;
  padding: 0 16px;
  border-bottom: 1px solid var(--color-border);
  background: var(--color-surface);
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 600;
}
.list-head .r {
  padding-right: 16px;
  text-align: right;
}
.state {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  color: var(--color-text-muted);
  text-align: center;
}
.state p {
  margin: 0;
  font-size: 14px;
}
.state .big {
  color: var(--color-text);
  font-size: 16px;
  font-weight: 600;
}
.state-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 8px;
}
.bar {
  position: absolute;
  left: 50%;
  bottom: 20px;
  z-index: 5;
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 6px 6px 6px 16px;
  border-radius: var(--radius-lg);
  background: var(--color-inverse);
  box-shadow: var(--shadow-2);
  color: var(--color-inverse-text);
  white-space: nowrap;
  transform: translateX(-50%);
}
.count {
  margin-right: 10px;
  font-size: 13px;
  font-weight: 600;
}
.bar button {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  border: none;
  border-radius: var(--radius);
  background: transparent;
  color: inherit;
}
.bar button:hover:not(:disabled) {
  background: rgb(127 127 127 / 28%);
}
.bar button:disabled {
  opacity: 0.4;
}
.bar button:focus-visible {
  outline-color: var(--color-inverse-text);
}
.vsep {
  width: 1px;
  height: 22px;
  margin: 0 4px;
  background: var(--color-inverse-border);
}
.drop {
  position: absolute;
  inset: 8px;
  z-index: 20;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  border: 2px dashed var(--color-accent);
  border-radius: var(--radius-xl);
  background: color-mix(in srgb, var(--color-accent-softer) 92%, transparent);
  color: var(--color-accent-text);
  font-size: 16px;
  font-weight: 600;
  pointer-events: none;
}
.list-head .d {
  display: block;
}

@media (max-width: 640px) {
  .list-head {
    grid-template-columns: minmax(0, 1fr) 90px;
  }
  .list-head .d {
    display: none;
  }
  .head {
    padding: 16px 16px 8px;
  }
  .scroll {
    padding: 0 16px 96px;
  }
}
</style>
