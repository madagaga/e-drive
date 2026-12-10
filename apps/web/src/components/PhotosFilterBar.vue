<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { listAlbums } from '../api/albums'
import { listFolderAlbums, listPhotoCameras } from '../api/photos'
import type { Album, FolderAlbum, PhotoCamera } from '../api/types'
import { useSpaces } from '../composables/useSpaces'
import { t } from '../i18n/photos'
import { activeFilterCount, type PhotoFilters, type PhotoKind } from '../lib/photoFilters'
import Icon from './Icon.vue'

// The filter bar of the timeline: quick chips for the common cases (favourites, videos), the active filters as
// removable chips, and a panel with a labelled control for each filter (native selects and date fields, so the
// keyboard and the screen readers work without help). It only edits the filters; the URL is the owner of the state.

const props = defineProps<{ filters: PhotoFilters }>()
const emit = defineEmits<{ change: [patch: Partial<PhotoFilters>]; clear: [] }>()

const { spaces } = useSpaces()
const open = ref(false)
const panelId = `photos-filters-${Math.random().toString(36).slice(2, 8)}`
const count = computed(() => activeFilterCount(props.filters))

const cameras = shallowRef<PhotoCamera[]>([])
const albums = shallowRef<Album[]>([])
const folders = shallowRef<FolderAlbum[]>([])
const lookupsLoaded = ref(false)

/** The lists the selects offer are fetched when the panel is first opened (or a filter needs a label). */
async function loadLookups(): Promise<void> {
  if (lookupsLoaded.value) return
  lookupsLoaded.value = true
  const [c, a, f] = await Promise.allSettled([listPhotoCameras(), listAlbums(), listFolderAlbums()])
  if (c.status === 'fulfilled') cameras.value = c.value.items
  if (a.status === 'fulfilled') albums.value = a.value
  if (f.status === 'fulfilled') folders.value = f.value.items
}
watch(
  [open, () => props.filters.album, () => props.filters.camera],
  ([isOpen, album, camera]) => {
    if (isOpen || album || camera) void loadLookups()
  },
  { immediate: true },
)

const foldersOfSpace = computed(() => folders.value.filter((f) => props.filters.space === '' || f.space_id === props.filters.space))
const folderValue = computed(() => (props.filters.folder === null ? '' : `${props.filters.space}\n${props.filters.folder}`))

function onFolder(value: string): void {
  if (value === '') emit('change', { folder: null })
  else {
    const [space, ...rest] = value.split('\n')
    emit('change', { space: space ?? '', folder: rest.join('\n') })
  }
}

const spaceName = (id: string): string => spaces.value.find((s) => s.id === id)?.name ?? id
const albumName = (id: string): string => albums.value.find((a) => a.id === id)?.name ?? t('filters.thisAlbum')
const folderName = (path: string): string => path.split('/').filter(Boolean).pop() ?? t('photos.folder')

function periodLabel(f: PhotoFilters): string {
  if (f.from && f.to) return f.from === f.to ? f.from : t('filters.periodRange', { from: f.from, to: f.to })
  return f.from ? t('filters.periodFrom', { date: f.from }) : t('filters.periodUntil', { date: f.to })
}

/** The filters that are on, as removable chips (favourites and videos have their own toggles). */
const chips = computed(() => {
  const f = props.filters
  const out: Array<{ id: string; label: string; patch: Partial<PhotoFilters> }> = []
  if (f.kind === 'image') out.push({ id: 'kind', label: t('filters.kindImage'), patch: { kind: '' } })
  if (f.camera) out.push({ id: 'camera', label: f.camera, patch: { camera: '' } })
  if (f.album) out.push({ id: 'album', label: t('filters.albumChip', { name: albumName(f.album) }), patch: { album: '' } })
  if (f.from || f.to) out.push({ id: 'period', label: periodLabel(f), patch: { from: '', to: '' } })
  if (f.space && f.folder === null) out.push({ id: 'space', label: spaceName(f.space), patch: { space: '' } })
  if (f.folder !== null) out.push({ id: 'folder', label: `${spaceName(f.space)} / ${f.folder === '/' ? t('filters.rootFolder') : folderName(f.folder)}`, patch: { space: '', folder: null } })
  return out
})

function setKind(value: string): void {
  emit('change', { kind: value === 'image' || value === 'video' ? (value as PhotoKind) : '' })
}
</script>

<template>
  <div class="filters" role="group" :aria-label="t('filters.group')" @keydown.esc="open = false">
    <div class="row">
      <button type="button" class="chip" :aria-expanded="open" :aria-controls="panelId" @click="open = !open">
        <Icon name="sliders" :size="16" />{{ t('filters.title') }}
        <span v-if="count > 0" class="badge" :aria-label="t('filters.activeCount', { count })">{{ count }}</span>
      </button>
      <button type="button" class="chip" :class="{ on: filters.favorite }" :aria-pressed="filters.favorite" @click="emit('change', { favorite: !filters.favorite })">
        <Icon name="star" :size="16" :filled="filters.favorite" />{{ t('filters.favorites') }}
      </button>
      <button type="button" class="chip" :class="{ on: filters.kind === 'video' }" :aria-pressed="filters.kind === 'video'" @click="setKind(filters.kind === 'video' ? '' : 'video')">
        {{ t('filters.videos') }}
      </button>
      <button v-for="c in chips" :key="c.id" type="button" class="chip on" :aria-label="t('filters.remove', { label: c.label })" :title="t('filters.removeTitle')" @click="emit('change', c.patch)">
        <span class="label">{{ c.label }}</span><Icon name="x" :size="14" />
      </button>
      <button v-if="count > 0" type="button" class="clear" @click="emit('clear')">{{ t('filters.clearAll') }}</button>
    </div>

    <div v-if="open" :id="panelId" class="panel">
      <label>
        <span>{{ t('filters.type') }}</span>
        <select :value="filters.kind" @change="setKind(($event.target as HTMLSelectElement).value)">
          <option value="">{{ t('filters.kindAll') }}</option>
          <option value="image">{{ t('filters.kindImage') }}</option>
          <option value="video">{{ t('filters.kindVideo') }}</option>
        </select>
      </label>
      <label v-if="cameras.length > 0 || filters.camera">
        <span>{{ t('filters.camera') }}</span>
        <select :value="filters.camera" @change="emit('change', { camera: ($event.target as HTMLSelectElement).value })">
          <option value="">{{ t('filters.cameraAny') }}</option>
          <option v-if="filters.camera && !cameras.some((c) => c.name === filters.camera)" :value="filters.camera">{{ filters.camera }}</option>
          <option v-for="c in cameras" :key="c.name" :value="c.name">{{ c.name }} ({{ c.count }})</option>
        </select>
      </label>
      <label v-if="albums.length > 0 || filters.album">
        <span>{{ t('filters.album') }}</span>
        <select :value="filters.album" @change="emit('change', { album: ($event.target as HTMLSelectElement).value })">
          <option value="">{{ t('filters.albumAny') }}</option>
          <option v-for="a in albums" :key="a.id" :value="a.id">{{ a.name }}</option>
        </select>
      </label>
      <label v-if="spaces.length > 1 || filters.space">
        <span>{{ t('filters.space') }}</span>
        <select :value="filters.space" @change="emit('change', { space: ($event.target as HTMLSelectElement).value })">
          <option value="">{{ t('filters.spaceAny') }}</option>
          <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
      </label>
      <label v-if="foldersOfSpace.length > 0 || filters.folder !== null">
        <span>{{ t('filters.folder') }}</span>
        <select :value="folderValue" @change="onFolder(($event.target as HTMLSelectElement).value)">
          <option value="">{{ t('filters.folderAny') }}</option>
          <option v-for="f in foldersOfSpace" :key="`${f.space_id}\n${f.path}`" :value="`${f.space_id}\n${f.path}`">
            {{ spaces.length > 1 && filters.space === '' ? `${f.space_name} / ` : '' }}{{ f.path === '/' ? t('filters.rootFolder') : f.path }}
          </option>
        </select>
      </label>
      <label>
        <span>{{ t('filters.from') }}</span>
        <input type="date" :value="filters.from" :max="filters.to || undefined" @change="emit('change', { from: ($event.target as HTMLInputElement).value })" />
      </label>
      <label>
        <span>{{ t('filters.to') }}</span>
        <input type="date" :value="filters.to" :min="filters.from || undefined" @change="emit('change', { to: ($event.target as HTMLInputElement).value })" />
      </label>
    </div>
  </div>
</template>

<style scoped>
.filters {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 0 var(--photos-pad) 8px;
}
.row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-pill);
  background: var(--color-surface);
  color: var(--color-text);
  font-size: 13px;
  font-weight: 600;
}
.chip:hover {
  background: var(--color-hover);
}
.chip.on {
  border-color: var(--color-accent);
  background: var(--color-accent-softer);
}
.chip .label {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.badge {
  display: inline-grid;
  place-items: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: var(--radius-pill);
  background: var(--color-accent);
  color: var(--color-on-accent, #fff);
  font-size: 11px;
}
.clear {
  height: 32px;
  padding: 0 8px;
  border: none;
  background: transparent;
  color: var(--color-accent);
  font-size: 13px;
  font-weight: 600;
}
.clear:hover {
  text-decoration: underline;
}
.panel {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 12px;
  padding: 14px 16px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
}
.panel label {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-muted);
}
.panel select,
.panel input {
  height: 34px;
  min-width: 0;
  padding: 0 8px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-input);
  background: var(--color-surface);
  color: var(--color-text);
  font-size: 14px;
  font-weight: 400;
}
</style>
