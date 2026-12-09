<script setup lang="ts">
import { computed, ref } from 'vue'
import { clearThumbnailCache, getStorage } from '../../api/settings'
import { refreshInstanceStatus } from '../../composables/useInstanceStatus'
import { useLoader } from '../../composables/useLoader'
import { pushToast } from '../../composables/useToasts'
import { formatDateTime, formatSize } from '../../lib/format'
import { usedPercent } from '../../lib/settings'
import ConfirmDialog from '../ConfirmDialog.vue'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader((signal) => getStorage(true, signal))
const confirming = ref(false)

const own = computed(() => {
  const s = data.value?.state
  if (!s) return []
  return [
    { label: 'Databases', hint: 'The index of every space', bytes: s.databases },
    { label: 'Thumbnails', hint: 'Cached, rebuilt when needed', bytes: s.thumbnails },
    { label: 'Trash', hint: 'Deleted items waiting to be purged', bytes: s.trash },
    { label: 'Versions', hint: 'Previous versions of files', bytes: s.versions },
    { label: 'Temporary files', hint: 'Uploads in progress and scratch space', bytes: s.other },
  ]
})

async function clearCache(): Promise<void> {
  const res = await clearThumbnailCache()
  pushToast(`Thumbnail cache cleared: ${res.files} ${res.files === 1 ? 'file' : 'files'}, ${formatSize(res.bytes) || '0 B'} freed.`, {
    kind: 'success',
  })
  void reload()
  void refreshInstanceStatus()
}

function pct(used: number, total: number): number {
  return Math.round(usedPercent(used, total))
}
</script>

<template>
  <TabHeader title="Storage" description="Disk space of your spaces and what e-drive keeps for itself." />

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">Try again</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">Loading…</p>

  <template v-if="data">
    <SettingsCard title="Disks" :description="data.spaces.length === 0 ? 'No spaces yet.' : `${formatSize(data.used_bytes) || '0 B'} used of ${formatSize(data.total_bytes) || '0 B'} across your disks.`">
      <ul v-if="data.spaces.length > 0" class="disks">
        <li v-for="s in data.spaces" :key="s.space_id">
          <div class="head">
            <strong>{{ s.name }}</strong>
            <span v-if="s.error" class="note bad">{{ s.error }}</span>
            <span v-else class="note">{{ formatSize(s.free) || '0 B' }} free of {{ formatSize(s.total) || '0 B' }}</span>
          </div>
          <div v-if="!s.error" class="meter" role="meter" :aria-valuenow="pct(s.total - s.free, s.total)" aria-valuemin="0" aria-valuemax="100" :aria-label="`${s.name} disk usage`">
            <span :class="{ full: pct(s.total - s.free, s.total) >= 90 }" :style="{ width: `${pct(s.total - s.free, s.total)}%` }" />
          </div>
          <p v-if="s.shared" class="note">Shares its disk with another space.</p>
        </li>
      </ul>
    </SettingsCard>

    <SettingsCard
      title="What e-drive stores"
      :description="`${formatSize(data.state.total) || '0 B'} in its own data folder${data.state.truncated ? ' (at least: the folder is large, only part of it was counted)' : ''}. Your files are never copied here.`"
    >
      <ul class="own">
        <li v-for="o in own" :key="o.label">
          <span class="lab">{{ o.label }}<small>{{ o.hint }}</small></span>
          <span class="size">{{ formatSize(o.bytes) || '0 B' }}</span>
        </li>
      </ul>
      <p v-if="data.state.measured_at" class="note">Measured {{ formatDateTime(data.state.measured_at) }}. The figures are kept for a minute.</p>
      <div class="actions">
        <button type="button" class="btn" :disabled="data.state.thumbnails === 0" @click="confirming = true">
          <Icon name="trash" :size="16" />Clear thumbnail cache
        </button>
      </div>
    </SettingsCard>
  </template>

  <ConfirmDialog v-if="confirming" title="Clear the thumbnail cache?" confirm="Clear cache" :action="clearCache" @close="confirming = false">
    <p>
      Every cached thumbnail is deleted. Nothing is lost: thumbnails are generated again when you open a folder or the
      photos, which can be slow for a while on a large library.
    </p>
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
.meter span.full {
  background: var(--color-warn);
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
}
</style>
