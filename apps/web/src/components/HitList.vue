<script setup lang="ts">
import { describeError } from '../api/client'
import { addFavorite, removeFavorite } from '../api/spaces'
import type { SearchHit } from '../api/types'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/drive'
import { formatDateTime, formatSize } from '../lib/format'
import { openNode } from '../lib/openNode'
import { hitLocation, snippetParts } from '../lib/search'
import { revealUrl } from '../router/routes'
import { navigate, onLinkClick } from '../router/useRoute'
import FileIcon from './FileIcon.vue'
import Icon from './Icon.vue'

defineProps<{ items: readonly SearchHit[]; label: string }>()
const emit = defineEmits<{ 'favorite-changed': [hit: SearchHit, favorite: boolean] }>()

function key(h: SearchHit): string {
  return `${h.space_id}/${h.node.id}`
}

/** Where a result "lives": its parent folder, with the item selected. */
function reveal(h: SearchHit): string {
  return revealUrl(h.space_id, h.parent_path, h.node.id)
}

async function toggleFavorite(h: SearchHit): Promise<void> {
  const next = !h.node.favorite
  try {
    if (next) await addFavorite(h.space_id, h.node.id)
    else await removeFavorite(h.space_id, h.node.id)
    emit('favorite-changed', h, next)
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}
</script>

<template>
  <ul class="list" :aria-label="label">
    <li v-for="h in items" :key="key(h)" class="row" @dblclick="openNode(h.space_id, h.node)">
      <a class="main" :href="reveal(h)" :title="t('hit.showIn', { location: hitLocation(h) })" @click="onLinkClick($event, reveal(h))">
        <FileIcon :name="h.node.name" :folder="h.node.kind === 'folder'" size="sm" />
        <span class="info">
          <span class="name">{{ h.node.name }}</span>
          <span class="where">{{ hitLocation(h) }}</span>
          <span v-if="h.match === 'content' && h.snippet" class="snippet">
            <span class="in-content">{{ t('hit.inContent') }}</span>
            <template v-for="(p, i) in snippetParts(h.snippet)" :key="i"
              ><mark v-if="p.mark">{{ p.text }}</mark
              ><template v-else>{{ p.text }}</template></template
            >
          </span>
        </span>
      </a>
      <span class="size">{{ h.node.kind === 'folder' ? '' : formatSize(h.node.size) }}</span>
      <span class="date">{{ formatDateTime(h.node.mtime) }}</span>
      <span class="actions">
        <button
          type="button"
          class="icon-btn fav"
          :class="{ on: h.node.favorite }"
          :aria-pressed="h.node.favorite"
          :aria-label="h.node.favorite ? t('hit.removeFavouriteAria', { name: h.node.name }) : t('hit.addFavouriteAria', { name: h.node.name })"
          :title="h.node.favorite ? t('common.removeFavourite') : t('common.addFavourite')"
          @click="toggleFavorite(h)"
        >
          <Icon name="star" :size="18" :filled="h.node.favorite" />
        </button>
        <button
          type="button"
          class="icon-btn"
          :aria-label="h.node.kind === 'folder' ? t('hit.openFolderAria', { name: h.node.name }) : t('hit.openFileAria', { name: h.node.name })"
          :title="h.node.kind === 'folder' ? t('hit.openFolder') : t('hit.openFile')"
          @click="openNode(h.space_id, h.node)"
        >
          <Icon :name="h.node.kind === 'folder' ? 'folder' : 'external'" :size="18" />
        </button>
        <button
          type="button"
          class="icon-btn"
          :aria-label="t('hit.revealAria', { name: h.node.name })"
          :title="t('hit.reveal')"
          @click="navigate(reveal(h))"
        >
          <Icon name="folderMove" :size="18" />
        </button>
      </span>
    </li>
  </ul>
</template>

<style scoped>
.list {
  margin: 0;
  padding: 0 24px 24px;
  list-style: none;
}
.row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 90px 180px auto;
  align-items: center;
  gap: 12px;
  min-height: 56px;
  padding: 4px 8px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.row:hover {
  background: var(--color-hover);
}
.main {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  padding: 6px 0;
  color: inherit;
  text-decoration: none;
}
.info {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.name,
.where,
.snippet {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.snippet {
  color: var(--color-text-muted);
  font-size: 12px;
  /* Two lines so the highlighted term, which sits mid-snippet, stays visible. */
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  white-space: normal;
}
.snippet mark {
  padding: 0 1px;
  border-radius: 2px;
  background: var(--color-warn-bg, rgba(250, 204, 21, 0.35));
  color: var(--color-text);
  font-weight: 600;
}
.in-content {
  margin-right: 6px;
  padding: 0 5px;
  border: 1px solid var(--color-border);
  border-radius: 4px;
  font-size: 10px;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}
.name {
  font-size: 14px;
  font-weight: 600;
}
.where,
.size,
.date {
  color: var(--color-text-muted);
  font-size: 12px;
}
.size {
  text-align: right;
}
.actions {
  display: flex;
  align-items: center;
  gap: 2px;
}
.fav.on {
  color: var(--color-warn);
}
@media (max-width: 900px) {
  .row {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .size,
  .date {
    display: none;
  }
}
</style>
