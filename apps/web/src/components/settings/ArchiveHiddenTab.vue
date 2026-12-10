<script setup lang="ts">
import { t } from '../../i18n/settings'
import ArchiveSection from './ArchiveSection.vue'
import HiddenSection from './HiddenSection.vue'
import TabHeader from './TabHeader.vue'

// Archive & hidden tab: the pictures kept out of Photos and the files hidden from the drive views, to bring back.
</script>

<template>
  <TabHeader :title="t('tab.archive.label')" :description="t('tab.archive.description')" />
  <ArchiveSection />
  <HiddenSection />
</template>
