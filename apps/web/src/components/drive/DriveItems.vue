<script setup lang="ts">
import { computed, ref } from 'vue'
import type { FsNode } from '../../api/types'
import type { NavSection } from '../../lib/gridNav'
import type { Selection } from '../../lib/selection'
import { t } from '../../i18n/drive'
import NodeItem from '../NodeItem.vue'
import VirtualGrid from '../VirtualGrid.vue'

// The scrollable listing of the Drive view: a grid (folders, then files) or a list, as a listbox. Only the rows in
// view (plus a few) are rendered, so a folder of any size costs a bounded number of elements.

// Fixed row heights of the items (px), matching NodeItem: a folder pill, a file card and a list row.
const FOLDER_ROW = 56
const FILE_ROW = 190
const LIST_ROW = 44
const LIST_HEAD = 36
// Space of a section heading above its first row (title + gap), revealed together with that row.
const GROUP_LEAD = 44

const props = defineProps<{
  spaceId: string
  mode: 'grid' | 'list'
  sorted: readonly FsNode[]
  folders: readonly FsNode[]
  files: readonly FsNode[]
  sel: Selection
  /** Index of each id in sorted. */
  indexById: ReadonlyMap<string, number>
  title: string
  loading: boolean
}>()

const emit = defineEmits<{
  select: [node: FsNode, e: MouseEvent]
  open: [node: FsNode]
  menu: [node: FsNode, e: MouseEvent]
  keydown: [e: KeyboardEvent]
  background: [e: MouseEvent]
  backgroundMenu: [e: MouseEvent]
}>()

interface GridApi {
  columns: number
  visibleRows: number
  range: { start: number; end: number }
  scrollToIndex: (index: number) => void
}

const scrollEl = ref<HTMLElement | null>(null)
const el = ref<HTMLElement | null>(null)
const focused = ref(false)
const foldersGrid = ref<GridApi | null>(null)
const filesGrid = ref<GridApi | null>(null)
const listGrid = ref<GridApi | null>(null)

const nodeKey = (n: FsNode): string => n.id

/** The sections of the sequence of items, with their current column counts (for keyboard navigation). */
function layout(): NavSection[] {
  if (props.mode === 'list') return [{ start: 0, count: props.sorted.length, columns: 1 }]
  return [
    { start: 0, count: props.folders.length, columns: foldersGrid.value?.columns ?? 1 },
    { start: props.folders.length, count: props.files.length, columns: filesGrid.value?.columns ?? 1 },
  ]
}

/** Whole rows of items that fit the viewport (for PageUp/PageDown). */
function pageRows(): number {
  const g = props.mode === 'list' ? listGrid.value : (filesGrid.value ?? foldersGrid.value)
  return g?.visibleRows ?? 1
}

/** Scrolls the item at `index` of the whole sequence into view; it is rendered after the next tick. */
function scrollToIndex(index: number): void {
  if (props.mode === 'list') {
    listGrid.value?.scrollToIndex(index)
  } else if (index < props.folders.length) {
    foldersGrid.value?.scrollToIndex(index)
  } else {
    filesGrid.value?.scrollToIndex(index - props.folders.length)
  }
}

// aria-activedescendant may only name an element that exists.
const activeId = computed(() => {
  const id = props.sel.focus
  const idx = id ? props.indexById.get(id) : undefined
  if (!id || idx === undefined) return undefined
  const within = (g: GridApi | null, start: number): boolean => g !== null && idx >= start + g.range.start && idx < start + g.range.end
  const ok = props.mode === 'list' ? within(listGrid.value, 0) : within(foldersGrid.value, 0) || within(filesGrid.value, props.folders.length)
  return ok ? `item-${id}` : undefined
})
defineExpose({ el, focus: (opts?: FocusOptions) => el.value?.focus(opts), layout, pageRows, scrollToIndex })
</script>

<template>
  <div ref="scrollEl" class="scroll" @click="emit('background', $event)" @contextmenu="emit('backgroundMenu', $event)">
    <div v-if="mode === 'list'" class="list-head" role="presentation">
      <span>{{ t('drive.colName') }}</span>
      <span class="r">{{ t('drive.colSize') }}</span>
      <span class="d">{{ t('drive.colModified') }}</span>
    </div>
    <div
      ref="el"
      class="items"
      :class="mode"
      role="listbox"
      :aria-label="t('drive.contents', { title })"
      aria-multiselectable="true"
      tabindex="0"
      :aria-activedescendant="activeId"
      :aria-busy="loading"
      @keydown="emit('keydown', $event)"
      @focus="focused = true"
      @blur="focused = false"
    >
      <template v-if="mode === 'grid'">
        <div v-if="folders.length > 0" role="presentation" class="group">
          <h2 class="group-title" role="presentation">{{ t('drive.folders') }}</h2>
          <VirtualGrid ref="foldersGrid" :items="folders" :item-key="nodeKey" :scroller="scrollEl" :row-height="FOLDER_ROW" :gap="10" :min-col-width="200" :lead-in="GROUP_LEAD">
            <template #item="{ item, index }">
              <NodeItem
                :node="item"
                :space-id="spaceId"
                mode="grid"
                :selected="sel.ids.has(item.id)"
                :focused="focused && sel.focus === item.id"
                :posinset="index + 1"
                :setsize="sorted.length"
                @select="(node, e) => emit('select', node, e)"
                @open="(node) => emit('open', node)"
                @menu="(node, e) => emit('menu', node, e)"
              />
            </template>
          </VirtualGrid>
        </div>
        <div v-if="files.length > 0" role="presentation" class="group">
          <h2 class="group-title" role="presentation">{{ t('drive.files') }}</h2>
          <VirtualGrid ref="filesGrid" :items="files" :item-key="nodeKey" :scroller="scrollEl" :row-height="FILE_ROW" :gap="12" :min-col-width="184" :lead-in="GROUP_LEAD">
            <template #item="{ item, index }">
              <NodeItem
                :node="item"
                :space-id="spaceId"
                mode="grid"
                :selected="sel.ids.has(item.id)"
                :focused="focused && sel.focus === item.id"
                :posinset="folders.length + index + 1"
                :setsize="sorted.length"
                @select="(node, e) => emit('select', node, e)"
                @open="(node) => emit('open', node)"
                @menu="(node, e) => emit('menu', node, e)"
              />
            </template>
          </VirtualGrid>
        </div>
      </template>
      <VirtualGrid v-else ref="listGrid" :items="sorted" :item-key="nodeKey" :scroller="scrollEl" :row-height="LIST_ROW" :columns="1" :sticky-top="LIST_HEAD">
        <template #item="{ item, index }">
          <NodeItem
            :node="item"
            mode="list"
            :selected="sel.ids.has(item.id)"
            :focused="focused && sel.focus === item.id"
            :posinset="index + 1"
            :setsize="sorted.length"
            @select="(node, e) => emit('select', node, e)"
            @open="(node) => emit('open', node)"
            @menu="(node, e) => emit('menu', node, e)"
          />
        </template>
      </VirtualGrid>
    </div>
  </div>
</template>

<style scoped>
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
  .scroll {
    padding: 0 16px 96px;
  }
}
</style>
