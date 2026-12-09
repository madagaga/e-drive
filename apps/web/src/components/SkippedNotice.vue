<script setup lang="ts">
import { computed } from 'vue'
import type { SkippedSpace } from '../api/types'
import { t } from '../i18n/dialogs'
import Icon from './Icon.vue'

const props = defineProps<{ spaces: readonly SkippedSpace[] }>()

function describe(s: SkippedSpace): string {
  if (s.status === 'error') return t('skipped.error', { name: s.name })
  if (s.status === 'offline') return t('skipped.offline', { name: s.name })
  if (s.status === 'suspended') return t('skipped.suspended', { name: s.name })
  return t('skipped.other', { name: s.name, status: s.status })
}

const text = computed(() => props.spaces.map(describe).join(', '))
</script>

<template>
  <div v-if="spaces.length > 0" class="alert alert-warn notice" role="status">
    <Icon name="alert" :size="16" />
    <span>{{ t('skipped.notice', { list: text }) }}</span>
  </div>
</template>

<style scoped>
.notice {
  align-items: center;
  margin: 8px 24px;
}
</style>
