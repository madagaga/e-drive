<script setup lang="ts">
import { t } from '../../i18n/inbox'
import ReceivingFolderSetup from '../ReceivingFolderSetup.vue'
import SettingsCard from './SettingsCard.vue'

// The "To sort" receiving folder, in the settings of the spaces: where it is, whether it is on, subfolders.
</script>

<template>
  <SettingsCard :title="t('receiving.title')">
    <ReceivingFolderSetup />
  </SettingsCard>
</template>
