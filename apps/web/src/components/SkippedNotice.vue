<script setup lang="ts">
import { computed } from 'vue'
import type { SkippedSpace } from '../api/types'
import Icon from './Icon.vue'

const props = defineProps<{ spaces: readonly SkippedSpace[] }>()

function describe(s: SkippedSpace): string {
  return s.status === 'error' ? `${s.name} (could not be read)` : `${s.name} (${s.status})`
}

const text = computed(() => props.spaces.map(describe).join(', '))
</script>

<template>
  <div v-if="spaces.length > 0" class="alert alert-warn notice" role="status">
    <Icon name="alert" :size="16" />
    <span>Not included in these results: {{ text }}.</span>
  </div>
</template>

<style scoped>
.notice {
  align-items: center;
  margin: 8px 24px;
}
</style>
