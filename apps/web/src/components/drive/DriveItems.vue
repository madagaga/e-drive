<script setup lang="ts">
import { ref } from 'vue'
import type { FsNode } from '../../api/types'
import type { Selection } from '../../lib/selection'
import { t } from '../../i18n/drive'
import NodeItem from '../NodeItem.vue'

// The scrollable listing of the Drive view: a grid (folders, then files) or a list, as a listbox.

defineProps<{
  spaceId: string
  mode: 'grid' | 'list'
  sorted: readonly FsNode[]
  folders: readonly FsNode[]
  files: readonly FsNode[]
  sel: Selection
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

const el = ref<HTMLElement | null>(null)
const focused = ref(false)

defineExpose({ el, focus: (opts?: FocusOptions) => el.value?.focus(opts) })
</script>

<template>
  <div class="scroll" @click="emit('background', $event)" @contextmenu="emit('backgroundMenu', $event)">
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
      :aria-activedescendant="sel.focus ? `item-${sel.focus}` : undefined"
      :aria-busy="loading"
      @keydown="emit('keydown', $event)"
      @focus="focused = true"
      @blur="focused = false"
    >
      <template v-if="mode === 'grid'">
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
              :focused="focused && sel.focus === n.id"
              @select="(node, e) => emit('select', node, e)"
              @open="(node) => emit('open', node)"
              @menu="(node, e) => emit('menu', node, e)"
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
              :focused="focused && sel.focus === n.id"
              @select="(node, e) => emit('select', node, e)"
              @open="(node) => emit('open', node)"
              @menu="(node, e) => emit('menu', node, e)"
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
          :focused="focused && sel.focus === n.id"
          @select="(node, e) => emit('select', node, e)"
          @open="(node) => emit('open', node)"
          @menu="(node, e) => emit('menu', node, e)"
        />
      </template>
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
