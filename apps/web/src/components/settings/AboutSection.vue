<script setup lang="ts">
import { ref } from 'vue'
import { getVersion } from '../../api/client'
import type { VersionInfo } from '../../api/types'
import { t } from '../../i18n/settings'
import SettingsCard from './SettingsCard.vue'

const info = ref<VersionInfo | null>(null)
const failed = ref(false)

getVersion()
  .then((v) => (info.value = v))
  .catch(() => (failed.value = true))
</script>

<template>
  <SettingsCard :title="t('about.title')">
    <dl class="about">
      <dt>{{ t('about.version') }}</dt>
      <dd>{{ info ? info.version : failed ? t('about.unavailable') : '…' }}</dd>
      <template v-if="info">
        <dt>{{ t('about.instance') }}</dt>
        <dd class="mono">{{ info.instance_id }}</dd>
      </template>
    </dl>
  </SettingsCard>
</template>

<style scoped>
.about {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 6px 16px;
  margin: 0;
  font-size: 13px;
}
dt {
  color: var(--color-text-muted);
}
dd {
  margin: 0;
  min-width: 0;
  overflow-wrap: anywhere;
}
.mono {
  font-family: var(--font-mono);
}
</style>
