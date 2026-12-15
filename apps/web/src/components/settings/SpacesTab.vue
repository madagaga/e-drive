<script setup lang="ts">
import { computed, ref } from 'vue'
import { describeError } from '../../api/client'
import { listSpaceDiagnostics, type SpaceDiagnostic } from '../../api/settings'
import { removeSpace, scanSpace, updateSpaceScanInterval } from '../../api/spaces'
import type { Space } from '../../api/types'
import { refreshInstanceStatus } from '../../composables/useInstanceStatus'
import { useLoader } from '../../composables/useLoader'
import { loadSpaces } from '../../composables/useSpaces'
import { pushToast } from '../../composables/useToasts'
import { formatNumber } from '../../i18n'
import { t } from '../../i18n/settings'
import { formatDateTime } from '../../lib/format'
import { relativeTime } from '../../lib/inbox'
import { isSpaceRemovable, parseGoDuration, SCAN_INTERVALS } from '../../lib/settings'
import { driveUrl } from '../../router/routes'
import { useRoute } from '../../router/useRoute'
import ConfirmDialog from '../ConfirmDialog.vue'
import CreateSpaceDialog from '../CreateSpaceDialog.vue'
import Icon from '../Icon.vue'
import PhotosExclusionsCard from './PhotosExclusionsCard.vue'
import ReceivingFolderCard from './ReceivingFolderCard.vue'
import TabHeader from './TabHeader.vue'

const { data, loading, error, reload } = useLoader(listSpaceDiagnostics)
const { onLinkClick } = useRoute()

const adding = ref(false)
const scanning = ref<Set<string>>(new Set())
const removing = ref<SpaceDiagnostic | null>(null)

// What changes the diagnostics also changes the sidebar (status, last scan) and the alerts.
async function refreshAll(): Promise<void> {
  await Promise.all([reload(), loadSpaces(), refreshInstanceStatus()])
}

async function scanNow(s: SpaceDiagnostic): Promise<void> {
  if (scanning.value.has(s.space_id)) return
  scanning.value = new Set(scanning.value).add(s.space_id)
  try {
    const st = await scanSpace(s.space_id)
    const changed = st.added + st.updated + st.removed + st.moved
    pushToast(changed === 0 ? t('spaces.noChanges', { name: s.name }) : t('spaces.changes', { name: s.name, count: changed }), {
      kind: 'success',
    })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    const next = new Set(scanning.value)
    next.delete(s.space_id)
    scanning.value = next
    await refreshAll()
  }
}

/** The select value of the interval of a space: one of the presets, or the raw duration when it is none. */
function intervalValue(s: SpaceDiagnostic): string {
  const secs = parseGoDuration(s.scan_interval)
  return SCAN_INTERVALS.find((i) => i.seconds === secs)?.value ?? s.scan_interval
}

async function changeInterval(s: SpaceDiagnostic, value: string): Promise<void> {
  try {
    await updateSpaceScanInterval(s.space_id, value)
    pushToast(t('spaces.scheduleSaved'), { kind: 'success' })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
  await reload()
}

// The dialog shows a failure itself; the list is refreshed either way (the space may be gone or back online).
async function remove(s: SpaceDiagnostic): Promise<void> {
  try {
    await removeSpace(s.space_id)
  } finally {
    await refreshAll()
  }
  pushToast(t('spaces.removed', { name: s.name }), { kind: 'success' })
}

function onCreated(space: Space): void {
  pushToast(t('spaces.added', { name: space.name }), { kind: 'success' })
  void refreshAll()
}

function duration(ms: number): string {
  return ms < 1000 ? `${ms} ms` : `${formatNumber(ms / 1000, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} s`
}

const items = computed(() => data.value ?? [])
</script>

<template>
  <TabHeader :title="t('tab.spaces.label')" :description="t('tab.spaces.description')" />
  <div class="bar">
    <button type="button" class="btn btn-primary" @click="adding = true"><Icon name="plus" :size="16" />{{ t('spaces.add') }}</button>
  </div>

  <div v-if="error" class="alert alert-error" role="alert">
    <Icon name="alert" />
    <span>{{ error }}</span>
    <button type="button" class="btn" @click="reload()">{{ t('common.tryAgain') }}</button>
  </div>
  <p v-else-if="loading && data === null" class="muted" role="status">{{ t('common.loading') }}</p>
  <p v-else-if="items.length === 0" class="muted">{{ t('spaces.empty') }}</p>

  <article v-for="s in items" :key="s.space_id" class="space" :aria-label="s.name">
    <header>
      <Icon name="folder" :size="20" />
      <h3><a :href="driveUrl(s.space_id)" @click="onLinkClick($event, driveUrl(s.space_id))">{{ s.name }}</a></h3>
      <span v-if="s.status === 'active' && s.mounted" class="pill ok">{{ t('status.online') }}</span>
      <span v-else-if="s.status === 'suspended'" class="pill bad">{{ t('status.suspended') }}</span>
      <span v-else class="pill bad">{{ t('status.offline') }}</span>
      <span v-if="s.read_only" class="pill">{{ s.read_only_reason === 'mount' ? t('spaces.readOnlyDisk') : t('status.readOnly') }}</span>
    </header>
    <p class="root">{{ s.root }}</p>

    <dl class="facts">
      <dt>{{ t('spaces.folder') }}</dt>
      <dd>{{ s.mounted ? t('spaces.mounted') : t('spaces.notFound') }}</dd>
      <dt>{{ t('spaces.indexed') }}</dt>
      <dd>{{ s.items === null ? t('spaces.unknown') : formatNumber(s.items) }}</dd>
      <dt>{{ t('spaces.lastScan') }}</dt>
      <dd v-if="s.scan.running">{{ t('spaces.runningNow') }}</dd>
      <dd v-else-if="s.last_scan_at" :title="formatDateTime(s.last_scan_at)">
        {{ s.scan.last_duration_ms !== null ? t('spaces.tookDuration', { when: relativeTime(s.last_scan_at), duration: duration(s.scan.last_duration_ms) }) : relativeTime(s.last_scan_at) }}
      </dd>
      <dd v-else>{{ t('spaces.never') }}</dd>
      <template v-if="s.scan.pending > 0">
        <dt>{{ t('spaces.skipped') }}</dt>
        <dd>{{ t('spaces.pending', { count: s.scan.pending }) }}</dd>
      </template>
      <template v-if="s.scan.last_error">
        <dt>{{ t('spaces.lastError') }}</dt>
        <dd class="bad-text">{{ s.scan.last_error }}</dd>
      </template>
    </dl>

    <footer>
      <div class="field">
        <label :for="`iv-${s.space_id}`">{{ t('spaces.scanAuto') }}</label>
        <select
          :id="`iv-${s.space_id}`"
          class="input select"
          :value="intervalValue(s)"
          @change="changeInterval(s, ($event.target as HTMLSelectElement).value)"
        >
          <option v-for="i in SCAN_INTERVALS" :key="i.value" :value="i.value">{{ i.label }}</option>
          <option v-if="!SCAN_INTERVALS.some((i) => i.value === intervalValue(s))" :value="s.scan_interval">{{ t('spaces.every', { interval: s.scan_interval }) }}</option>
        </select>
      </div>
      <button type="button" class="btn" :disabled="scanning.has(s.space_id) || s.scan.running || s.status !== 'active'" @click="scanNow(s)">
        <Icon name="refresh" :size="16" :class="{ spin: scanning.has(s.space_id) || s.scan.running }" />
        {{ scanning.has(s.space_id) || s.scan.running ? t('spaces.scanning') : t('spaces.scanNow') }}
      </button>
      <button v-if="isSpaceRemovable(s)" type="button" class="btn btn-danger" @click="removing = s">
        <Icon name="trash" :size="16" />
        {{ t('spaces.remove') }}
      </button>
    </footer>
  </article>

  <ReceivingFolderCard />
  <PhotosExclusionsCard />

  <CreateSpaceDialog v-if="adding" @close="adding = false" @created="onCreated" />
  <ConfirmDialog
    v-if="removing"
    :title="t('spaces.removeAsk', { name: removing.name })"
    :confirm="t('spaces.removeConfirm')"
    :action="() => remove(removing as SpaceDiagnostic)"
    @close="removing = null"
  >
    <p>{{ t('spaces.removeMsg') }}</p>
  </ConfirmDialog>
</template>

<style scoped>
.bar {
  display: flex;
}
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
.space {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px 20px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
header {
  display: flex;
  align-items: center;
  gap: 10px;
}
h3 {
  min-width: 0;
  overflow: hidden;
  font-family: var(--font-display);
  font-size: 17px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
h3 a {
  color: var(--color-text);
  text-decoration: none;
}
.pill {
  padding: 2px 9px;
  border-radius: var(--radius-pill);
  background: var(--color-surface-2);
  color: var(--color-text-muted);
  font-size: 11px;
  font-weight: 600;
}
.pill.ok {
  background: var(--color-ok-soft);
  color: var(--color-ok-text);
}
.pill.bad {
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
}
.root {
  margin: 0;
  color: var(--color-text-muted);
  font-family: var(--font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.facts {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 6px 16px;
  margin: 4px 0;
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
.bad-text {
  color: var(--color-danger-text);
}
footer {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.select {
  height: 36px;
  font-size: 13px;
  min-width: 180px;
}
</style>
