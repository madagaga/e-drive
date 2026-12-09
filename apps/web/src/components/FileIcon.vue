<script setup lang="ts">
import { computed } from 'vue'
import { fileKind } from '../lib/fileTypes'
import Icon from './Icon.vue'

const props = withDefaults(defineProps<{ name: string; folder?: boolean; size?: 'sm' | 'md' | 'lg' }>(), {
  folder: false,
  size: 'md',
})

const kind = computed(() => fileKind(props.name))
</script>

<template>
  <span class="fi" :class="[`fi-${size}`, { 'fi-folder': folder }]" aria-hidden="true">
    <Icon v-if="folder" name="folder" :size="size === 'sm' ? 20 : 22" />
    <span v-else class="doc">
      <i class="line" />
      <i class="line l2" />
      <i class="line l3" />
      <span class="tag" :style="{ background: kind.color }">{{ kind.label }}</span>
    </span>
  </span>
</template>

<style scoped>
.fi {
  display: inline-grid;
  place-items: center;
  flex: none;
}
.fi-folder {
  color: var(--color-accent);
}
.fi-folder :deep(path:first-child) {
  fill: var(--color-folder-fill);
}
.doc {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 36px;
  height: 44px;
  padding: 11px 7px 0;
  border: 1.5px solid var(--color-border-strong);
  border-radius: 5px 11px 5px 5px;
  background: var(--color-surface);
}
.fi-md .doc {
  width: 52px;
  height: 64px;
  gap: 5px;
  padding: 15px 10px 0;
  border-radius: 6px 14px 6px 6px;
}
.fi-lg .doc {
  width: 72px;
  height: 90px;
  gap: 7px;
  padding: 22px 14px 0;
  border-radius: 8px 20px 8px 8px;
}
.fi-sm .doc {
  width: 26px;
  height: 32px;
  gap: 3px;
  padding: 8px 5px 0;
}
.line {
  display: block;
  height: 3px;
  border-radius: 2px;
  background: var(--color-border);
}
.l2 {
  width: 70%;
}
.l3 {
  width: 85%;
}
.tag {
  position: absolute;
  left: -7px;
  bottom: 7px;
  padding: 1px 4px;
  border-radius: 4px;
  color: #ffffff;
  font-size: 9px;
  font-weight: 700;
  letter-spacing: 0.04em;
  line-height: 1.3;
}
.fi-md .tag {
  left: -8px;
  bottom: 9px;
  padding: 2px 6px;
  font-size: 10px;
}
.fi-lg .tag {
  left: -10px;
  bottom: 12px;
  padding: 3px 8px;
  font-size: 12px;
}
.fi-sm .tag {
  left: -5px;
  bottom: 4px;
  font-size: 7px;
  padding: 1px 3px;
}
</style>
