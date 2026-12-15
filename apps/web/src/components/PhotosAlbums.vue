<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { createAlbum, listAlbums } from '../api/albums'
import { describeError } from '../api/client'
import { getPhotosSummary, listFolderAlbums } from '../api/photos'
import type { Album, FolderAlbum, SkippedSpace } from '../api/types'
import { t } from '../i18n/photos'
import { formatDate } from '../lib/format'
import { folderAlbumUrl, virtualAlbumUrl, yearUrl, yearsOf } from '../lib/albums'
import { t as ts } from '../i18n/drive'
import { matchesText, normalizeQuery, queryParam } from '../lib/search'
import { navigate, onLinkClick, useRoute } from '../router/useRoute'
import Icon from './Icon.vue'
import NameDialog from './NameDialog.vue'
import NodeThumb from './NodeThumb.vue'
import SkippedNotice from './SkippedNotice.vue'

// The "Albums" tab of Photos: the years of the timeline, the folders that contain photos (real albums, they
// appear by themselves) and the virtual albums made by the user.

const folders = shallowRef<FolderAlbum[] | null>(null)
const albums = shallowRef<Album[] | null>(null)
const years = shallowRef<Array<{ year: number; count: number }>>([])
const skipped = shallowRef<SkippedSpace[]>([])
const error = ref<string | null>(null)
const creating = ref(false)

// The header search box filters the albums by name (the years and the albums are already loaded).
const { search } = useRoute()
const text = computed(() => normalizeQuery(queryParam(search.value, 'q') ?? ''))
const shownAlbums = computed(() => (albums.value ?? []).filter((a) => matchesText(text.value, a.name)))
const shownFolders = computed(() => (folders.value ?? []).filter((f) => matchesText(text.value, f.name, f.space_name)))
const shownYears = computed(() => years.value.filter((y) => matchesText(text.value, String(y.year))))

async function load(): Promise<void> {
  error.value = null
  const tz = -new Date().getTimezoneOffset()
  const [f, a, s] = await Promise.allSettled([listFolderAlbums(), listAlbums(), getPhotosSummary(tz)])
  if (f.status === 'fulfilled') {
    folders.value = f.value.items
    skipped.value = f.value.skipped_spaces
  } else error.value = describeError(f.reason)
  if (a.status === 'fulfilled') albums.value = a.value
  else error.value ??= describeError(a.reason)
  if (s.status === 'fulfilled') years.value = yearsOf(s.value.months)
  folders.value ??= []
  albums.value ??= []
}

onMounted(() => void load())

function range(a: FolderAlbum): string {
  const first = formatDate(a.first_at)
  const last = formatDate(a.last_at)
  return first === last ? last : `${first} – ${last}`
}

function items(n: number): string {
  return t('photos.items', { count: n })
}

async function create(name: string): Promise<void> {
  const a = await createAlbum(name)
  navigate(virtualAlbumUrl(a.id))
}

const empty = computed(() => folders.value?.length === 0 && albums.value?.length === 0 && years.value.length === 0)
</script>

<template>
  <div class="albums">
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" :size="16" /><span>{{ error }}</span>
      <button type="button" class="btn" @click="load">{{ t('photos.tryAgain') }}</button>
    </div>
    <SkippedNotice :spaces="skipped" />
    <p v-if="folders === null" class="state" aria-busy="true"><Icon name="refresh" :size="24" class="spin" />{{ t('photos.loading') }}</p>
    <template v-else>
      <section v-if="shownYears.length > 0" aria-labelledby="by-year">
        <h2 id="by-year">{{ t('albums.byYear') }}</h2>
        <div class="chips">
          <a v-for="y in shownYears" :key="y.year" class="year" :href="yearUrl(y.year)" @click="onLinkClick($event, yearUrl(y.year))">
            <strong>{{ y.year }}</strong><span>{{ items(y.count) }}</span>
          </a>
        </div>
      </section>

      <section aria-labelledby="mine">
        <div class="head">
          <h2 id="mine">{{ t('albums.mine') }}</h2>
          <button type="button" class="btn" @click="creating = true"><Icon name="plus" :size="16" />{{ t('albums.new') }}</button>
        </div>
        <p v-if="albums && albums.length === 0" class="hint">{{ t('albums.mineHint') }}</p>
        <p v-else-if="shownAlbums.length === 0" class="hint">{{ ts('search.noMatches', { query: text }) }}</p>
        <ul v-else class="grid">
          <li v-for="a in shownAlbums" :key="a.id">
            <a class="card" :href="virtualAlbumUrl(a.id)" @click="onLinkClick($event, virtualAlbumUrl(a.id))">
              <span class="cover">
                <NodeThumb v-if="a.cover" :space-id="a.cover.space_id" :node-id="a.cover.id" :media="a.cover" />
                <Icon v-else name="album" :size="32" />
              </span>
              <span class="name">{{ a.name }}</span>
              <span class="meta">{{ items(a.count) }}</span>
            </a>
          </li>
        </ul>
      </section>

      <section aria-labelledby="folders">
        <h2 id="folders">{{ t('albums.folders') }}</h2>
        <p v-if="folders.length === 0" class="hint">{{ t('albums.foldersHint') }}</p>
        <p v-else-if="shownFolders.length === 0" class="hint">{{ ts('search.noMatches', { query: text }) }}</p>
        <ul v-else class="grid">
          <li v-for="f in shownFolders" :key="`${f.space_id}:${f.path}`">
            <a class="card" :href="folderAlbumUrl(f.space_id, f.path)" @click="onLinkClick($event, folderAlbumUrl(f.space_id, f.path))">
              <span class="cover"><NodeThumb :space-id="f.cover.space_id" :node-id="f.cover.id" :media="f.cover" /></span>
              <span class="name">{{ f.name }}</span>
              <span class="meta">{{ items(f.count) }} · {{ range(f) }}</span>
              <span class="meta">{{ f.space_name }}</span>
            </a>
          </li>
        </ul>
      </section>
      <p v-if="empty && !error" class="hint">{{ t('albums.nothing') }}</p>
    </template>

    <NameDialog v-if="creating" :title="t('albums.new')" :label="t('photos.albumName')" :confirm="t('albums.create')" :action="create" @close="creating = false" />
  </div>
</template>

<style scoped>
.albums {
  display: flex;
  flex-direction: column;
  gap: 28px;
  height: 100%;
  padding: 8px var(--photos-pad, 24px) 32px;
  overflow-y: auto;
}
h2 {
  margin: 0 0 12px;
  font-family: var(--font-display);
  font-size: 18px;
  font-weight: 600;
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}
.head h2 {
  margin: 0;
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.year {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 96px;
  padding: 10px 14px;
  border-radius: var(--radius-input);
  background: var(--color-surface-2);
  color: var(--color-text);
  text-decoration: none;
}
.year:hover {
  background: var(--color-hover);
}
.year span {
  color: var(--color-text-muted);
  font-size: 12px;
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(168px, 1fr));
  gap: 16px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.card {
  display: flex;
  flex-direction: column;
  gap: 2px;
  color: var(--color-text);
  text-decoration: none;
}
.cover {
  position: relative;
  display: grid;
  place-items: center;
  aspect-ratio: 4 / 3;
  margin-bottom: 6px;
  overflow: hidden;
  border-radius: var(--radius-md, 12px);
  background: var(--color-surface-3);
  color: var(--color-text-muted);
}
.card:hover .cover {
  box-shadow: var(--shadow-1);
}
.name {
  overflow: hidden;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meta {
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 14px;
}
.state {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--color-text-muted);
}
</style>
