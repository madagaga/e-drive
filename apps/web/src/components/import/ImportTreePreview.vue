<script setup lang="ts">
import { computed, ref } from 'vue'
import type { ImportReport } from '../../api/imports'
import { t } from '../../i18n/import'
import { buildTree } from '../../lib/imports'
import ImportTreeFolder from './ImportTreeFolder.vue'

// A collapsible preview of the folders a simulation would create, so the destination can be changed first.
const props = defineProps<{ report: Pick<ImportReport, 'tree' | 'tree_truncated'> }>()
const open = ref(false)
const roots = computed(() => buildTree(props.report.tree ?? []))
</script>

<template>
  <section v-if="roots.length" class="preview">
    <button type="button" class="head" :aria-expanded="open" aria-controls="import-tree" @click="open = !open">
      <span class="chev" aria-hidden="true">{{ open ? '▾' : '▸' }}</span>
      {{ t('importTree.preview') }}
    </button>
    <div v-if="open" id="import-tree">
      <ul class="tree">
        <ImportTreeFolder v-for="r in roots" :key="r.id" :folder="r" open />
      </ul>
      <p v-if="report.tree_truncated" class="note">{{ t('importTree.truncated') }}</p>
    </div>
  </section>
</template>

<style scoped>
.preview {
  font-size: 13px;
}
.head {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  font-weight: 700;
  cursor: pointer;
}
.head:focus-visible {
  outline: 2px solid var(--color-accent, currentColor);
  outline-offset: 2px;
}
.chev {
  width: 12px;
}
.tree {
  margin: 4px 0 0;
  padding: 0;
  max-height: 320px;
  overflow: auto;
}
.note {
  margin: 4px 0 0;
  color: var(--color-text-muted);
  font-size: 12px;
}
</style>
