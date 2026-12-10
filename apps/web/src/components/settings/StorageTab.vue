<script setup lang="ts">
import { computed, ref } from 'vue'
import { cleanupThumbnailCache, clearThumbnailCache, getStorage, type SpaceDisk } from '../../api/settings'
import { describeError } from '../../api/client'
import { refreshInstanceStatus } from '../../composables/useInstanceStatus'
import { useLoader } from '../../composables/useLoader'
import { pushToast } from '../../composables/useToasts'
import { t } from '../../i18n/settings'
import { formatDateTime, formatSize } from '../../lib/format'
import { gaugePercent } from '../../lib/settings'
import ConfirmDialog from '../ConfirmDialog.vue'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader((signal) => getStorage(true, signal))
const confirming = ref(false)
const cleaning = ref(false)

const own = computed(() => {
  const s = data.value?.state
  if (!s) return []
  return [
    { label: t('storage.databases'), hint: t('storage.databasesHint'), bytes: s.databases },
    { label: t('storage.thumbnails'), hint: t('storage.thumbnailsHint'), bytes: s.thumbnails },
    { label: t('storage.trash'), hint: t('storage.trashHint'), bytes: s.trash },
    { label: t('storage.versions'), hint: t('storage.versionsHint'), bytes: s.versions },
    { label: t('storage.temp'), hint: t('storage.tempHint'), bytes: s.other },
  ]
})

/** A size, or "0 B" when it cannot be formatted. */
function size(bytes: number): string {
  return formatSize(bytes) || t('storage.zero')
}

async function clearCache(): Promise<void> {
  const res = await clearThumbnailCache()
  pushToast(t('storage.cleared', { count: res.files, size: size(res.bytes) }), {
    kind: 'success',
  })
  void reload()
  void refreshInstanceStatus()
}

/** What the space holds against what it holds plus what is free on its disk. */
function gauge(s: SpaceDisk): number {
  return Math.round(gaugePercent(s.used_bytes ?? 0, s.disk?.free ?? 0))
}

/** Deletes the thumbnails that no file needs any more (the nightly job, on demand). */
async function cleanUp(): Promise<void> {
  if (cleaning.value) return
  cleaning.value = true
  try {
    const res = await cleanupThumbnailCache()
    pushToast(res.files === 0 ? t('storage.cleanedNothing') : t('storage.cleanedUp', { count: res.files, size: size(res.bytes) }), { kind: 'success' })
    void reload()
    void refreshInstanceStatus()
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    cleaning.value = false
  }
}
</script>

<template>
  <TabHeader :title="t('tab.storage.label')" :description="t('tab.storage.description')" />

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">{{ t('common.tryAgain') }}</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">{{ t('common.loading') }}</p>

  <template v-if="data">
    <SettingsCard :title="t('storage.disks')" :description="data.spaces.length === 0 ? t('storage.noSpaces') : t('storage.usedFree', { used: size(data.used_bytes), free: size(data.free_bytes) })">
      <p v-if="data.spaces.length > 0" class="note">{{ t('storage.usedFreeHint') }}</p>
      <ul v-if="data.spaces.length > 0" class="disks">
        <li v-for="s in data.spaces" :key="s.space_id">
          <div class="head">
            <strong>{{ s.name }}</strong>
            <span v-if="s.used_bytes !== null" class="note">{{ t('storage.spaceUsed', { used: size(s.used_bytes) }) }}</span>
            <span v-else class="note bad">{{ t('storage.indexUnknown') }}</span>
          </div>
          <div v-if="s.used_bytes !== null && s.disk" class="meter" role="meter" :aria-valuenow="gauge(s)" aria-valuemin="0" aria-valuemax="100" :aria-label="t('storage.meterAria', { name: s.name })">
            <span :style="{ width: `${gauge(s)}%` }" />
          </div>
          <dl v-if="s.used_bytes !== null" class="detail">
            <div><dt>{{ t('storage.files') }}</dt><dd>{{ size(s.files_bytes ?? 0) }}</dd></div>
            <div><dt>{{ t('storage.versionsRecoverable') }}</dt><dd>{{ size(s.versions_bytes ?? 0) }}</dd></div>
            <div><dt>{{ t('storage.trashRecoverable') }}</dt><dd>{{ size(s.trash_bytes ?? 0) }}</dd></div>
            <div><dt>{{ t('storage.free') }}</dt><dd>{{ s.disk ? size(s.disk.free) : t('storage.freeUnknown') }}</dd></div>
            <div v-if="s.disk" class="secondary"><dt>{{ t('storage.diskSize') }}</dt><dd>{{ size(s.disk.total) }}</dd></div>
          </dl>
          <p v-if="s.error" class="note bad">{{ s.error }}</p>
          <p v-if="s.shared" class="note">{{ t('storage.shared') }}</p>
        </li>
      </ul>
    </SettingsCard>
    <SettingsCard
      :title="t('storage.ownTitle')"
      :description="t(data.state.truncated ? 'storage.ownDescriptionTruncated' : 'storage.ownDescription', { size: size(data.state.total) })"
    >
      <ul class="own">
        <li v-for="o in own" :key="o.label">
          <span class="lab">{{ o.label }}<small>{{ o.hint }}</small></span>
          <span class="size">{{ size(o.bytes) }}</span>
        </li>
      </ul>
      <p v-if="data.state.measured_at" class="note">{{ t('storage.measured', { date: formatDateTime(data.state.measured_at) }) }}</p>
      <div class="actions">
        <button type="button" class="btn" :disabled="data.state.thumbnails === 0 || cleaning" aria-describedby="cleanup-hint" @click="cleanUp">
          <Icon name="refresh" :size="16" :class="{ spin: cleaning }" />{{ cleaning ? t('storage.cleaningUp') : t('storage.cleanup') }}
        </button>
        <button type="button" class="btn" :disabled="data.state.thumbnails === 0 || cleaning" @click="confirming = true">
          <Icon name="trash" :size="16" />{{ t('storage.clearCache') }}
        </button>
      </div>
      <p id="cleanup-hint" class="note">{{ t('storage.cleanupHint') }}</p>
    </SettingsCard>
  </template>

  <ConfirmDialog v-if="confirming" :title="t('storage.dialogTitle')" :confirm="t('storage.dialogConfirm')" :action="clearCache" @close="confirming = false">
    <p>{{ t('storage.dialogText') }}</p>
  </ConfirmDialog>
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
.disks,
.own {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 6px;
}
.note {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 12px;
}
.note.bad {
  color: var(--color-warn-text);
}
.meter {
  height: 8px;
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
.detail {
  display: grid;
  gap: 2px;
  margin: 8px 0 0;
  font-size: 12px;
}
.detail div {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}
.detail dt {
  color: var(--color-text-muted);
}
.detail dd {
  margin: 0;
  font-variant-numeric: tabular-nums;
}
.detail .secondary {
  color: var(--color-text-muted);
}
.own {
  gap: 0;
}
.own li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.own li:last-child {
  border-bottom: none;
}
.lab {
  display: flex;
  flex-direction: column;
  font-weight: 600;
}
.lab small {
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 400;
}
.size {
  font-variant-numeric: tabular-nums;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
