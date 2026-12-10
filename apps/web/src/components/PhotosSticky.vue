<script setup lang="ts">
import { computed, inject } from 'vue'
import { t } from '../i18n/photos'
import { stickyAt } from '../lib/photoLayout'
import { photosStateKey } from './photosState'

// The date header that stays at the top of the timeline. The virtual list only renders the rows near the
// viewport, so a CSS `position: sticky` on the in-flow headers is not possible: this one overlay follows the
// scroll position instead (it reads the scroll ref itself, so the rest of the view does not re-render per frame).

const state = inject(photosStateKey)
const sticky = computed(() => (state ? stickyAt(state.layout.value, state.scrollTop.value) : null))
</script>

<template>
  <div class="anchor" aria-hidden="true">
    <div v-if="sticky" class="bar" :style="{ transform: `translateY(${sticky.offset}px)` }">
      <h2>{{ sticky.label }}</h2>
      <span v-if="sticky.count !== null" class="count">{{ t('photos.items', { count: sticky.count }) }}</span>
    </div>
  </div>
</template>

<style scoped>
.anchor {
  position: sticky;
  top: 0;
  z-index: 3;
  height: 0;
  pointer-events: none;
}
.bar {
  position: absolute;
  inset: 0 0 auto;
  display: flex;
  align-items: baseline;
  gap: 10px;
  height: 40px;
  padding: 10px var(--photos-pad, 24px) 0;
  background: var(--color-surface);
  will-change: transform;
}
h2 {
  font-size: 16px;
  font-weight: 600;
}
.count {
  color: var(--color-text-muted);
  font-size: 13px;
}
</style>
