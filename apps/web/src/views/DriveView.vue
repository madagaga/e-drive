<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import type { FsNode } from '../api/types'
import ContextMenu from '../components/ContextMenu.vue'
import DriveDialogs from '../components/drive/DriveDialogs.vue'
import DriveHeader from '../components/drive/DriveHeader.vue'
import DriveItems from '../components/drive/DriveItems.vue'
import DriveSelectionBar from '../components/drive/DriveSelectionBar.vue'
import Icon from '../components/Icon.vue'
import { useDriveKeyboard, modOf } from '../composables/drive/useDriveKeyboard'
import { useDriveMenus } from '../composables/drive/useDriveMenus'
import { useDriveOperations, type DriveContext } from '../composables/drive/useDriveOperations'
import { useDriveUpload } from '../composables/drive/useDriveUpload'
import { useFolderListing } from '../composables/drive/useFolderListing'
import { clearLightboxContext, openLightbox, setLightboxContext, type LightboxChange } from '../composables/useLightbox'
import { jobFinishedTick } from '../composables/useJobs'
import { moveFinishedTick } from '../composables/useMoveJobs'
import { loadPhotoExclusions } from '../composables/usePhotoExclusions'
import { showHidden, sortDir, sortKey, viewMode } from '../composables/usePrefs'
import { useSpaces } from '../composables/useSpaces'
import { itemFromNode, type LightboxItem } from '../lib/lightbox'
import { downloadNode as downloadFile, openNode as openFile } from '../lib/openNode'
import { crumbs, parentOf } from '../lib/paths'
import { applyClick, clearSelection, emptySelection, prune, type Selection } from '../lib/selection'
import { sortNodes } from '../lib/sorting'
import { t } from '../i18n/drive'
import { driveUrl } from '../router/routes'
import { navigate, onLinkClick } from '../router/useRoute'

const props = defineProps<{ spaceId: string; path: string; select?: string }>()

const { byId, spaces } = useSpaces()
const space = computed(() => byId.value.get(props.spaceId))

// ---- Data ------------------------------------------------------------------------------

const sel = shallowRef<Selection>(emptySelection)
const itemsRef = ref<InstanceType<typeof DriveItems> | null>(null)
const itemsEl = (): HTMLElement | null => itemsRef.value?.el ?? null

// Item to select once the folder is listed (set when arriving from a search result or a favourite).
let pendingSelect: string | undefined

const { nodes, listedStatus, loading, loadError, load } = useFolderListing(
  () => props.spaceId,
  () => props.path,
  (items) => {
    sel.value = prune(sel.value, new Set(items.map((n) => n.id)))
    applyPendingSelect()
  },
  () => showHidden.value,
)

const status = computed(() => listedStatus.value ?? space.value?.status ?? 'active')
const canWrite = computed(() => space.value !== undefined && !space.value.read_only && status.value === 'active')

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
    void scrollToFocus()
    itemsRef.value?.focus({ preventScroll: true })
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

// The "Show hidden items" toggle changes what the server lists.
watch(showHidden, () => void load(true))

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

// ---- Display model and selection -------------------------------------------------------

const sorted = computed(() => sortNodes(nodes.value, sortKey.value, sortDir.value))
const folders = computed(() => sorted.value.filter((n) => n.kind === 'folder'))
const files = computed(() => sorted.value.filter((n) => n.kind === 'file'))
const order = computed(() => sorted.value.map((n) => n.id))
const nodeById = computed(() => new Map(nodes.value.map((n) => [n.id, n])))
const indexById = computed(() => new Map(order.value.map((id, i) => [id, i])))

const trail = computed(() => crumbs(props.path))
const title = computed(() => trail.value[trail.value.length - 1]?.name ?? space.value?.name ?? t('drive.title'))

const selectedNodes = computed(() => {
  const ids = sel.value.ids
  if (ids.size === 0) return []
  const out: FsNode[] = []
  for (const n of sorted.value) if (ids.has(n.id)) out.push(n)
  return out
})
const single = computed(() => (selectedNodes.value.length === 1 ? (selectedNodes.value[0] as FsNode) : null))

/** Scrolls the focused item into view, rendering it first when it is outside the visible rows. */
async function scrollToFocus(): Promise<void> {
  await nextTick() // the new selection and sort order are applied
  const id = sel.value.focus
  const idx = id ? indexById.value.get(id) : undefined
  if (idx === undefined) return
  itemsRef.value?.scrollToIndex(idx)
  await nextTick() // the rows around the target are rendered
}

function onSelect(node: FsNode, e: MouseEvent): void {
  sel.value = applyClick(sel.value, order.value, node.id, modOf(e))
  itemsRef.value?.focus({ preventScroll: true })
}

function onBackgroundClick(e: MouseEvent): void {
  if (!(e.target as HTMLElement).closest('[data-id]')) sel.value = clearSelection()
}

// ---- Opening, downloading and the lightbox ---------------------------------------------

/** Images and videos open in the lightbox (with the other media of the folder around them); the rest as before. */
function openNode(n: FsNode): void {
  if (n.kind === 'file' && n.media) openLightbox({ space_id: props.spaceId, id: n.id })
  else openFile(props.spaceId, n)
}

function downloadNode(n: FsNode): void {
  downloadFile(props.spaceId, n)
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

// ---- Actions, menus, keyboard, upload --------------------------------------------------

const ctx: DriveContext = {
  spaceId: () => props.spaceId,
  path: () => props.path,
  canWrite,
  nodes,
  sel,
  order,
  selectedNodes,
  single,
  load,
  scrollToFocus,
}

const ops = useDriveOperations(ctx)
const { dialog, scanning } = ops

// A move to another space ends in the background: reload the folder then.
watch(moveFinishedTick, () => void load(true))
// A background job that moved files to or from the trash (duplicates, bulk restore) changes the folder.
watch(jobFinishedTick, () => void load(true))

const upload = useDriveUpload({ spaceId: () => props.spaceId, path: () => props.path, nodes: () => nodes.value, canWrite: () => canWrite.value, reload: () => void load(true) })
const { fileInput, folderInput, dragging, conflict } = upload

const menus = useDriveMenus(
  ctx,
  {
    openNode,
    downloadNode,
    toggleFavorite: () => void ops.toggleFavorite(),
    toggleHidden: () => void ops.toggleHidden(),
    startRename: ops.startRename,
    startMove: ops.startMove,
    trashSelected: () => void ops.trashSelected(),
    rescan: () => void ops.rescan(),
    setDialog: (d) => (dialog.value = d),
    pickFiles: () => fileInput.value?.click(),
    pickFolder: () => folderInput.value?.click(),
  },
  { spaceName: () => space.value?.name ?? '', itemsEl, elementOf: (id) => document.getElementById(`item-${id}`) },
)

const { onListKeydown } = useDriveKeyboard(ctx, {
  nodeById,
  indexById,
  layout: () => itemsRef.value?.layout() ?? [],
  pageRows: () => itemsRef.value?.pageRows() ?? 1,
  openNode,
  trashSelected: () => void ops.trashSelected(),
  startRename: ops.startRename,
  openMenuForFocus: menus.openMenuForFocus,
})

onMounted(() => {
  void loadPhotoExclusions().catch(() => undefined) // only labels the "Photos" menu entry
})
</script>

<template>
  <section class="view" v-on="upload.zoneHandlers">
    <DriveHeader
      :space-id="spaceId"
      :space="space"
      :space-count="spaces.length"
      :trail="trail"
      :title="title"
      :status="status"
      :can-write="canWrite"
      :scanning="scanning"
      @new="menus.openNewMenu"
      @rescan="ops.rescan"
      @sort="menus.openSortMenu"
      @toggle-hidden="showHidden = !showHidden"
    />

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
        <button type="button" class="btn" @click="folderInput?.click()"><Icon name="upload" :size="16" />{{ t('drive.uploadFolder') }}</button>
        <button type="button" class="btn" @click="dialog = { kind: 'newFolder' }"><Icon name="folderPlus" :size="16" />{{ t('drive.newFolder') }}</button>
      </div>
    </div>

    <DriveItems
      v-else
      ref="itemsRef"
      :space-id="spaceId"
      :mode="viewMode"
      :sorted="sorted"
      :folders="folders"
      :files="files"
      :sel="sel"
      :index-by-id="indexById"
      :title="title"
      :loading="loading"
      @select="onSelect"
      @open="openNode"
      @menu="menus.onItemMenu"
      @keydown="onListKeydown"
      @background="onBackgroundClick"
      @background-menu="menus.onBackgroundMenu"
    />

    <DriveSelectionBar
      :selected="selectedNodes"
      :single="single"
      :can-write="canWrite"
      @download="downloadNode"
      @favorite="ops.toggleFavorite"
      @rename="ops.startRename"
      @move="ops.startMove"
      @trash="ops.trashSelected"
      @clear="sel = clearSelection()"
    />

    <div v-if="dragging" class="drop" aria-hidden="true">
      <Icon name="upload" :size="36" />
      <span>{{ t('drive.dropToUpload', { title }) }}</span>
    </div>

    <input ref="fileInput" class="visually-hidden" type="file" multiple tabindex="-1" aria-hidden="true" @change="upload.onFilesPicked" />
    <input ref="folderInput" class="visually-hidden" type="file" webkitdirectory tabindex="-1" aria-hidden="true" @change="upload.onFolderPicked" />

    <ContextMenu v-if="menus.menu.value" :menu="menus.menu.value" @close="menus.closeMenu" />

    <DriveDialogs
      :dialog="dialog"
      :conflict="conflict"
      :space-id="spaceId"
      :space-name="space?.name ?? t('drive.space')"
      :path="path"
      :can-write="canWrite"
      :new-folder="ops.doNewFolder"
      :rename="ops.doRename"
      :move="ops.doMove"
      @close="dialog = null"
      @changed="load(true)"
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
</style>
