<script setup lang="ts">
import { computed } from 'vue'
import type { Alert } from '../../api/settings'
import { alertMessage } from '../../lib/alerts'
import Icon from '../Icon.vue'

// The instance alerts that point to the Settings tab being shown, at the top of that tab.
const props = defineProps<{ tab: string; alerts: readonly Alert[] }>()

const mine = computed(() => props.alerts.filter((a) => a.tab === props.tab))
</script>

<template>
  <ul v-if="mine.length > 0" class="alerts" role="status">
    <li v-for="(a, i) in mine" :key="a.id ?? i" :class="a.severity">
      <Icon name="alert" :size="18" />
      <span>{{ alertMessage(a) }}</span>
    </li>
  </ul>
</template>

<style scoped>
.alerts {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.alerts li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius);
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
  font-size: 13px;
}
.alerts li.critical {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}
</style>
