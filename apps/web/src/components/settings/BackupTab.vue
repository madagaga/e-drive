<script setup lang="ts">
import { onBeforeUnmount, watch } from 'vue'
import { getBackup, type BackupOverview } from '../../api/backup'
import { useLoader } from '../../composables/useLoader'
import Icon from '../Icon.vue'
import BackupDatabases from './BackupDatabases.vue'
import BackupDestination from './BackupDestination.vue'
import BackupSnapshots from './BackupSnapshots.vue'
import BackupStatus from './BackupStatus.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader(getBackup)

function apply(o: BackupOverview): void {
  data.value = o
}

// While an operation runs the figures are read again every two seconds; an idle server is left alone.
let timer: ReturnType<typeof setInterval> | null = null
watch(
  () => data.value?.running != null,
  (running) => {
    if (running && timer === null) timer = setInterval(() => void reload(), 2000)
    if (!running && timer !== null) {
      clearInterval(timer)
      timer = null
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (timer !== null) clearInterval(timer)
})
</script>

<template>
  <TabHeader title="Backup" description="Copies of the databases, and an optional backup to another disk or machine." />

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">Try again</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">Loading…</p>

  <template v-if="data">
    <SettingsCard title="Good to know">
      <ul class="notes">
        <li>A RAID is not a backup: a deleted file, a corrupted one or ransomware is copied to every disk at once. Keep a separate copy.</li>
        <li>Copies are not encrypted. For a destination you do not control, back up with restic on the host instead (see the deployment guide).</li>
        <li>Only a restore you have tried is a backup. Restore a file from a snapshot now and then.</li>
      </ul>
    </SettingsCard>

    <BackupDatabases :overview="data" @update="apply" @changed="reload()" />
    <BackupDestination :overview="data" @update="apply" @changed="reload()" />
    <BackupStatus v-if="data.config.dest !== '' || data.last_run" :overview="data" @changed="reload()" />
    <BackupSnapshots v-if="data.config.dest !== ''" :overview="data" />
  </template>
</template>

<style scoped>
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.alert {
  align-items: center;
}
.alert .btn {
  margin-left: auto;
}
.notes {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding-left: 18px;
  color: var(--color-text-2);
  font-size: 13px;
  line-height: 1.5;
}
</style>
