<script setup lang="ts">
import { computed } from 'vue'
import type { FsNode } from '../../api/types'
import { allFavorite } from '../../composables/drive/useDriveOperations'
import { t } from '../../i18n/drive'
import Icon from '../Icon.vue'

// The floating action bar shown while something is selected.

const props = defineProps<{ selected: readonly FsNode[]; single: FsNode | null; canWrite: boolean }>()

const emit = defineEmits<{
  download: [node: FsNode]
  favorite: []
  rename: []
  move: []
  trash: []
  clear: []
}>()

const fav = computed(() => allFavorite(props.selected))
</script>

<template>
  <div v-if="selected.length > 0" class="bar" role="toolbar" :aria-label="t('drive.selectionActions')">
    <span class="count">{{ t('drive.selected', { count: selected.length }) }}</span>
    <button v-if="single && single.kind === 'file'" type="button" :aria-label="t('drive.download')" :title="t('drive.download')" @click="emit('download', single)">
      <Icon name="download" />
    </button>
    <button
      type="button"
      :aria-label="fav ? t('common.removeFavourite') : t('common.addFavourite')"
      :title="fav ? t('common.removeFavourite') : t('common.addFavourite')"
      :aria-pressed="fav"
      @click="emit('favorite')"
    >
      <Icon name="star" :filled="fav" />
    </button>
    <button type="button" :aria-label="t('drive.renameF2')" :title="t('drive.renameF2')" :disabled="!single || !canWrite" @click="emit('rename')">
      <Icon name="pencil" />
    </button>
    <button type="button" :aria-label="t('drive.moveTo')" :title="t('drive.moveTo')" :disabled="!canWrite" @click="emit('move')">
      <Icon name="folderMove" />
    </button>
    <button type="button" :aria-label="t('drive.trashDelete')" :title="t('drive.trashDelete')" :disabled="!canWrite" @click="emit('trash')">
      <Icon name="trash" />
    </button>
    <span class="vsep" />
    <button type="button" :aria-label="t('drive.clearSelection')" :title="t('drive.clearSelection')" @click="emit('clear')">
      <Icon name="x" />
    </button>
  </div>
</template>

<style scoped>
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
</style>
