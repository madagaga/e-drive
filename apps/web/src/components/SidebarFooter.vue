<script setup lang="ts">
import { computed } from 'vue'
import { useInstanceStatus } from '../composables/useInstanceStatus'
import { t } from '../i18n/shell'
import { formatSize } from '../lib/format'
import { gaugePercent } from '../lib/settings'
import { parseRoute, settingsUrl } from '../router/routes'
import { useRoute } from '../router/useRoute'
import Icon from './Icon.vue'

defineProps<{ version: string }>()

const { path, onLinkClick } = useRoute()
const { gauge, hasAlerts, alerts } = useInstanceStatus()

const onSettings = computed(() => parseRoute(path.value).name === 'settings')
const percent = computed(() => (gauge.value ? gaugePercent(gauge.value.used, gauge.value.free) : 0))
const alertTitle = computed(() => t('nav.alerts', { count: alerts.value.length }))
</script>

<template>
  <div class="foot">
    <a
      v-if="gauge && gauge.used + gauge.free > 0"
      :href="settingsUrl('storage')"
      class="gauge"
      @click="onLinkClick($event, settingsUrl('storage'))"
    >
      <div class="meter" role="meter" :aria-valuenow="Math.round(percent)" aria-valuemin="0" aria-valuemax="100" :aria-label="t('nav.storageUsed')">
        <span :class="{ full: percent >= 90 }" :style="{ width: `${percent}%` }" />
      </div>
      <small>{{ t('nav.usedFree', { used: formatSize(gauge.used) || formatSize(0), free: formatSize(gauge.free) || formatSize(0) }) }}</small>
    </a>
    <a
      :href="settingsUrl()"
      class="item"
      :aria-current="onSettings ? 'page' : undefined"
      @click="onLinkClick($event, settingsUrl())"
    >
      <Icon name="settings" />
      <span>{{ t('nav.settings') }}</span>
      <span v-if="hasAlerts" class="dot" role="img" :aria-label="alertTitle" :title="alertTitle" />
    </a>
    <small v-if="version" class="version">{{ t('nav.version', { version }) }}</small>
  </div>
</template>

<style scoped>
.foot {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.gauge {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 6px;
  padding: 8px 12px;
  border-radius: var(--radius);
  color: var(--color-text-muted);
  text-decoration: none;
}
.gauge:hover {
  background: var(--color-hover);
  color: var(--color-text-muted);
}
.meter {
  height: 6px;
  overflow: hidden;
  border-radius: var(--radius-pill);
  background: var(--color-surface-3);
}
.meter span {
  display: block;
  height: 100%;
  border-radius: var(--radius-pill);
  background: var(--color-accent);
}
.meter span.full {
  background: var(--color-warn);
}
small {
  font-size: 12px;
}
.item {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 40px;
  padding: 0 12px;
  border-radius: var(--radius);
  color: var(--color-text-2);
  font-size: 14px;
  font-weight: 500;
  text-decoration: none;
  transition: background var(--transition);
}
.item:hover {
  background: var(--color-hover);
  color: var(--color-text-2);
}
.item[aria-current='page'] {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-weight: 600;
}
.dot {
  width: 9px;
  height: 9px;
  margin-left: auto;
  border-radius: 50%;
  background: var(--color-warn);
}
.version {
  padding: 4px 12px 0;
  color: var(--color-text-muted);
}
</style>
