<script setup lang="ts">
import type { FsNode } from '../api/types'
import { t } from '../i18n/drive'
import { formatDate, formatDateTime, formatSize } from '../lib/format'
import FileIcon from './FileIcon.vue'
import Icon from './Icon.vue'
import NodeThumb from './NodeThumb.vue'

defineProps<{
  node: FsNode
  /** Space of the node; images and videos show their thumbnail in the grid when it is given. */
  spaceId?: string
  mode: 'grid' | 'list'
  selected: boolean
  focused: boolean
  /** Position (1-based) in the whole list and its size: needed when the items around are not rendered. */
  posinset?: number
  setsize?: number
}>()

const emit = defineEmits<{
  select: [node: FsNode, e: MouseEvent]
  open: [node: FsNode]
  menu: [node: FsNode, e: MouseEvent]
}>()
</script>

<template>
  <div
    :id="`item-${node.id}`"
    :data-id="node.id"
    role="option"
    :aria-selected="selected"
    :aria-posinset="posinset"
    :aria-setsize="setsize"
    class="node"
    :class="[`m-${mode}`, node.kind, { selected, focused, dimmed: node.hidden }]"
    @click="emit('select', node, $event)"
    @dblclick="emit('open', node)"
    @contextmenu.prevent="emit('menu', node, $event)"
  >
    <template v-if="mode === 'list'">
      <span class="c-name">
        <FileIcon :name="node.name" :folder="node.kind === 'folder'" size="sm" />
        <span class="name" :title="node.name">{{ node.name }}</span>
        <span v-if="node.favorite" class="fav" :title="t('common.favourite')"><Icon name="star" :size="14" filled /><span class="visually-hidden">{{ t('common.favourite') }}</span></span>
        <span v-if="node.hidden" class="badge">{{ t('common.hidden') }}</span>
      </span>
      <span class="c-size">{{ node.kind === 'folder' ? '—' : formatSize(node.size) }}</span>
      <span class="c-date">{{ formatDateTime(node.mtime) }}</span>
    </template>

    <template v-else-if="node.kind === 'folder'">
      <FileIcon :name="node.name" folder />
      <span class="stack">
        <span class="name" :title="node.name">{{ node.name }}</span>
        <span class="meta">{{ formatDate(node.mtime) }}</span>
      </span>
      <span v-if="node.hidden" class="badge">{{ t('common.hidden') }}</span>
      <span v-if="node.favorite" class="fav" :title="t('common.favourite')"><Icon name="star" :size="14" filled /><span class="visually-hidden">{{ t('common.favourite') }}</span></span>
    </template>

    <template v-else>
      <span class="well">
        <FileIcon :name="node.name" size="md" />
        <NodeThumb v-if="spaceId && node.media" :space-id="spaceId" :node-id="node.id" :media="node.media" />
      </span>
      <span v-if="node.favorite" class="fav" :title="t('common.favourite')"><Icon name="star" :size="14" filled /><span class="visually-hidden">{{ t('common.favourite') }}</span></span>
      <span class="stack pad">
        <span class="name" :title="node.name">{{ node.name }}</span>
        <span class="meta">{{ formatSize(node.size) }} · {{ formatDate(node.mtime) }}</span>
      </span>
      <span v-if="node.hidden" class="badge badge-corner">{{ t('common.hidden') }}</span>
    </template>

    <span v-if="selected && mode === 'grid'" class="check"><Icon name="check" :size="14" /></span>
  </div>
</template>

<style scoped>
.node {
  position: relative;
  min-width: 0;
  cursor: default;
  user-select: none;
}

/* Grid: folders are pills, files are cards */
.m-grid.folder {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 56px;
  padding: 0 14px;
  border: 2px solid transparent;
  border-radius: 12px;
  background: var(--color-surface-2);
}
.m-grid.file {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
}
.well {
  position: relative;
  display: grid;
  place-items: center;
  height: 124px;
  background: var(--color-surface-2);
}
.stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.stack.pad {
  gap: 2px;
  padding: 10px 12px 12px;
}
.name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.m-grid.folder .name {
  font-size: 14px;
}
.meta {
  font-size: 12px;
  color: var(--color-text-muted);
}
.m-grid.selected {
  border: 2px solid var(--color-accent);
  background: var(--color-accent-softer);
}
.m-grid.selected .well {
  background: var(--color-accent-well);
}
.check {
  position: absolute;
  top: 10px;
  left: 10px;
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: var(--color-accent);
  color: #ffffff;
}
/* Hidden items (flagged, or dotfiles) are dimmed and tagged; the badge itself stays legible. */
.dimmed > :not(.badge) {
  opacity: 0.55;
}
.badge {
  flex: none;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--color-surface-2);
  color: var(--color-text-2);
  font-size: 11px;
  font-weight: 600;
  line-height: 18px;
}
.m-grid.folder .badge {
  margin-left: auto;
}
.m-grid.folder.selected .badge {
  margin-right: 24px;
}
.badge-corner {
  position: absolute;
  top: 10px;
  left: 10px;
  border: 1px solid var(--color-border);
}
.m-grid.file.selected .badge-corner {
  left: 38px;
}
.fav {
  display: inline-grid;
  flex: none;
  place-items: center;
  color: var(--color-warn);
}
.m-grid.folder .fav {
  margin-left: auto;
}
.m-grid.folder.selected .fav {
  margin-right: 24px;
}
.m-grid.file .fav {
  position: absolute;
  top: 10px;
  right: 10px;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--color-surface);
  box-shadow: var(--shadow-1);
}
.m-list .fav {
  margin-left: -4px;
}
.m-grid.folder .check {
  top: 6px;
  left: auto;
  right: 8px;
}

/* List */
.m-list {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 110px 190px;
  align-items: center;
  height: 44px;
  padding: 0 16px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.m-list:hover {
  background: var(--color-hover);
}
.m-list.selected {
  background: var(--color-accent-soft);
}
.c-name {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.c-size,
.c-date {
  font-size: 13px;
  color: var(--color-text-muted);
}
.c-size {
  text-align: right;
  padding-right: 16px;
}

.focused {
  box-shadow: inset 0 0 0 2px var(--color-accent);
}
.m-grid.focused {
  box-shadow: 0 0 0 2px var(--color-surface), 0 0 0 4px var(--color-accent);
}

@media (max-width: 640px) {
  .m-list {
    grid-template-columns: minmax(0, 1fr) 90px;
  }
  .c-date {
    display: none;
  }
}
</style>
