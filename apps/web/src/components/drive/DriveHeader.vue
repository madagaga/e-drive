<script setup lang="ts">
import type { Space, SpaceStatus } from '../../api/types'
import { showHidden, sortDir, sortKey, viewMode } from '../../composables/usePrefs'
import { t } from '../../i18n/drive'
import { sortLabel } from '../../lib/driveSort'
import { allSpacesUrl, driveUrl } from '../../router/routes'
import { onLinkClick } from '../../router/useRoute'
import Icon from '../Icon.vue'

// Breadcrumb, title, toolbar (New, Rescan, Sort, Grid/List) and the status banners of the Drive view.

defineProps<{
  spaceId: string
  space: Space | undefined
  spaceCount: number
  trail: ReadonlyArray<{ name: string; path: string }>
  title: string
  status: SpaceStatus
  canWrite: boolean
  scanning: boolean
}>()

const emit = defineEmits<{
  new: [e: MouseEvent]
  rescan: []
  sort: [e: MouseEvent]
  toggleHidden: []
}>()
</script>

<template>
  <div class="head">
    <div class="titles">
      <nav :aria-label="t('drive.breadcrumb')" class="crumbs">
        <template v-if="spaceCount > 1">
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
      <button type="button" class="btn btn-primary" aria-haspopup="menu" :disabled="!canWrite" @click="emit('new', $event)">
        <Icon name="plus" :size="16" />{{ t('drive.new') }}
      </button>
      <button type="button" class="btn" :disabled="scanning" @click="emit('rescan')">
        <Icon name="refresh" :size="16" :class="{ spin: scanning }" />{{ scanning ? t('drive.scanning') : t('drive.rescan') }}
      </button>
      <button type="button" class="btn" aria-haspopup="menu" @click="emit('sort', $event)">
        {{ sortLabel(sortKey) }}
        <Icon :name="sortDir === 'asc' ? 'arrowUp' : 'arrowDown'" :size="14" />
      </button>
      <button type="button" class="btn" :aria-pressed="showHidden" :class="{ on: showHidden }" @click="emit('toggleHidden')">
        <Icon :name="showHidden ? 'eye' : 'hide'" :size="16" />{{ t('drive.showHidden') }}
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
</template>

<style scoped>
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
.btn.on {
  border-color: var(--color-accent);
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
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

@media (max-width: 640px) {
  .head {
    padding: 16px 16px 8px;
  }
}
</style>
