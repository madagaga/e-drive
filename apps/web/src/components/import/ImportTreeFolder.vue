<script setup lang="ts">
import { ref } from 'vue'
import type { TreeFolder } from '../../lib/imports'
import { treeFolderLine } from '../../lib/imports'

// One folder of the preview and, when it is open, its subfolders (the component calls itself).
const props = defineProps<{ folder: TreeFolder; open?: boolean }>()
const expanded = ref(props.open === true)
</script>

<template>
  <li class="node">
    <button v-if="folder.children.length" type="button" class="row toggle" :aria-expanded="expanded" @click="expanded = !expanded">
      <span class="chev" aria-hidden="true">{{ expanded ? '▾' : '▸' }}</span>
      <span class="name">{{ folder.name }}</span>
      <span class="info">{{ treeFolderLine(folder) }}</span>
    </button>
    <div v-else class="row leaf">
      <span class="chev" aria-hidden="true"></span>
      <span class="name">{{ folder.name }}</span>
      <span class="info">{{ treeFolderLine(folder) }}</span>
    </div>
    <ul v-if="folder.children.length && expanded" class="children">
      <ImportTreeFolder v-for="c in folder.children" :key="c.id" :folder="c" />
    </ul>
  </li>
</template>

<style scoped>
.node {
  list-style: none;
}
.row {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 2px 8px;
  width: 100%;
  padding: 3px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
}
.toggle {
  cursor: pointer;
}
.toggle:focus-visible {
  outline: 2px solid var(--color-accent, currentColor);
  outline-offset: 2px;
}
.chev {
  flex: none;
  width: 12px;
}
.name {
  min-width: 0;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.info {
  color: var(--color-text-muted);
  font-size: 12px;
}
.children {
  margin: 0;
  padding: 0 0 0 14px;
}
</style>
