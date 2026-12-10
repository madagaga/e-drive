<script setup lang="ts">
import { computed } from 'vue'
import type { ImportProgress } from '../../api/imports'
import { t } from '../../i18n/import'
import { progressLine, progressPercent } from '../../lib/imports'
import Icon from '../Icon.vue'

// The live progress of the running job: one line and a bar (indeterminate while the total is unknown).
// Without figures yet (the job has just been accepted) it says so.
const props = defineProps<{ progress: ImportProgress | null }>()

const percent = computed(() => (props.progress ? progressPercent(props.progress) : null))
</script>

<template>
  <div class="progress" role="status" aria-live="polite">
    <div class="line">
      <Icon name="refresh" :size="16" />
      <span>{{ progress ? progressLine(progress) : t('importProgress.starting') }}</span>
    </div>
    <div class="bar" :class="{ indeterminate: percent === null }" aria-hidden="true">
      <span :style="percent === null ? undefined : { width: `${percent}%` }" />
    </div>
  </div>
</template>

<style scoped>
.progress {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-size: 13px;
}
.line {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-wrap: anywhere;
}
.bar {
  height: 4px;
  overflow: hidden;
  border-radius: 2px;
  background: color-mix(in srgb, currentColor 20%, transparent);
}
.bar span {
  display: block;
  height: 100%;
  border-radius: 2px;
  background: currentColor;
  transition: width var(--transition);
}
.bar.indeterminate span {
  width: 35%;
  animation: slide 1.4s ease-in-out infinite;
}
@keyframes slide {
  from {
    transform: translateX(-100%);
  }
  to {
    transform: translateX(300%);
  }
}
@media (prefers-reduced-motion: reduce) {
  .bar.indeterminate span {
    animation: none;
  }
}
</style>
