<script setup lang="ts">
import { computed } from 'vue'
import type { PhotoItem } from '../api/types'
import { t } from '../i18n/photos'
import Icon from './Icon.vue'
import NodeThumb from './NodeThumb.vue'

// One cell of the timeline. Its size and place come from the layout; the thumbnail (with the video badge)
// is NodeThumb, which fills the cell.

const props = defineProps<{
  item: PhotoItem
  x: number
  w: number
  h: number
  selected: boolean
  /** Some photo is selected: the check mark is always visible and a plain click toggles. */
  selecting: boolean
  /** The tile can be dragged (reordering an album) and dropped on. */
  draggable?: boolean
  /** Something dragged is over this tile. */
  dropping?: boolean
}>()
const emit = defineEmits<{
  activate: [e: MouseEvent | KeyboardEvent]
  check: [e: MouseEvent | KeyboardEvent]
  dragstart: [e: DragEvent]
  dragover: [e: DragEvent]
  dragend: [e: DragEvent]
  drop: [e: DragEvent]
}>()

const label = computed(() => {
  const params = { name: props.item.name }
  if (props.item.kind === 'video') return props.item.favorite ? t('tile.videoFavourite', params) : t('tile.video', params)
  return props.item.favorite ? t('tile.photoFavourite', params) : t('tile.photo', params)
})
</script>

<template>
  <div
    class="tile"
    :class="{ selected, selecting, dropping }"
    :draggable="draggable ? 'true' : undefined"
    :style="{ width: `${w}px`, height: `${h}px`, transform: `translateX(${x}px)` }"
    @dragstart="emit('dragstart', $event)"
    @dragover="emit('dragover', $event)"
    @dragend="emit('dragend', $event)"
    @drop="emit('drop', $event)"
  >
    <span class="ph"><Icon :name="item.kind === 'video' ? 'play' : 'photos'" :size="Math.min(32, Math.round(h / 3))" /></span>
    <NodeThumb :space-id="item.space_id" :node-id="item.id" :media="item" />
    <!-- The cell itself is a button; the check mark is a sibling, never nested in it. -->
    <button
      type="button"
      class="open"
      :draggable="draggable ? 'true' : undefined"
      :aria-label="label"
      :aria-pressed="selecting ? selected : undefined"
      @click="emit('activate', $event)"
      @keydown.space.prevent="emit('check', $event)"
      @keyup.space.prevent
    />
    <button type="button" class="check" :aria-label="selected ? t('tile.deselect', { name: item.name }) : t('tile.select', { name: item.name })" :aria-pressed="selected" @click.stop="emit('check', $event)">
      <Icon name="check" :size="14" />
    </button>
    <span v-if="item.favorite" class="fav" role="img" :aria-label="t('tile.favourite')"><Icon name="star" :size="16" filled /></span>
  </div>
</template>

<style scoped>
.tile {
  position: absolute;
  top: 0;
  left: 0;
  overflow: hidden;
  border-radius: var(--radius-sm);
  background: var(--color-surface-3);
  cursor: pointer;
  contain: strict;
}
.ph {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  color: var(--color-text-muted);
  opacity: 0.45;
}
.tile.dropping {
  outline: 3px dashed var(--color-accent);
  outline-offset: -3px;
}
.tile.selected {
  outline: 3px solid var(--color-accent);
  outline-offset: -3px;
}
.open {
  position: absolute;
  inset: 0;
  z-index: 1;
  padding: 0;
  border: none;
  background: transparent;
  cursor: pointer;
}
.open:focus-visible {
  outline: 3px solid var(--color-accent);
  outline-offset: -3px;
  box-shadow: inset 0 0 0 6px rgb(255 255 255 / 0.9);
}
.check {
  position: absolute;
  z-index: 2;
  top: 8px;
  left: 8px;
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 2px solid #ffffff;
  border-radius: 50%;
  background: rgb(0 0 0 / 0.28);
  color: transparent;
  opacity: 0;
  transition: opacity var(--transition);
}
.tile:hover .check,
.open:focus-visible ~ .check,
.tile.selecting .check {
  opacity: 1;
}
.check:hover {
  background: rgb(0 0 0 / 0.5);
}
.tile.selected .check {
  border-color: var(--color-accent);
  background: var(--color-accent);
  color: #ffffff;
  box-shadow: 0 0 0 2px #ffffff;
  opacity: 1;
}
.fav {
  position: absolute;
  z-index: 2;
  pointer-events: none;
  top: 8px;
  right: 8px;
  display: grid;
  color: #ffffff;
  filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.5));
}
</style>
