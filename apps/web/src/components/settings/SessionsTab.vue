<script setup lang="ts">
import { t } from '../../i18n/settings'
import DevicesSection from './DevicesSection.vue'
import SessionsSection from './SessionsSection.vue'
import TabHeader from './TabHeader.vue'
</script>

<template>
  <TabHeader :title="t('tab.sessions.label')" :description="t('tab.sessions.description')" />
  <DevicesSection />
  <SessionsSection :refresh-key="0" />
</template>
