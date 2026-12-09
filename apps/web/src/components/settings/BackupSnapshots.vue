<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  browseBackupSnapshot,
  listBackupSnapshotSpaces,
  listBackupSnapshots,
  restoreFromBackupSnapshot,
  type BackupOverview,
  type SnapshotEntry,
} from '../../api/backup'
import { describeError } from '../../api/client'
import { useLoader } from '../../composables/useLoader'
import { pushToast } from '../../composables/useToasts'
import { t } from '../../i18n/backup'
import { breadcrumbs, joinPath, restoreFolderName, snapshotLabel } from '../../lib/backup'
import { formatSize } from '../../lib/format'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

const props = defineProps<{ overview: BackupOverview }>()

const { data: snapshots, loading, error, reload } = useLoader(listBackupSnapshots)

// A finished run adds a snapshot (and may remove old ones).
watch(
  () => props.overview.last_run?.finished_at,
  () => void reload(),
)

// ---- Browser ----------------------------------------------------------------------------------

const snapshot = ref<string | null>(null)
const spaces = ref<{ id: string; name: string }[]>([])
const space = ref<{ id: string; name: string } | null>(null)
const path = ref('')
const entries = ref<SnapshotEntry[]>([])
const busy = ref(false)
const problem = ref<string | null>(null)

// What the owner is asked to confirm: an item of the folder, or the folder itself.
const confirm = ref<{ path: string; label: string } | null>(null)
const restoring = ref(false)

async function open(name: string): Promise<void> {
  snapshot.value = name
  space.value = null
  entries.value = []
  confirm.value = null
  problem.value = null
  busy.value = true
  try {
    spaces.value = await listBackupSnapshotSpaces(name)
    if (spaces.value.length === 1) await choose(spaces.value[0]!)
  } catch (e) {
    problem.value = describeError(e)
  } finally {
    busy.value = false
  }
}

function close(): void {
  snapshot.value = null
  space.value = null
  confirm.value = null
}

async function choose(s: { id: string; name: string }): Promise<void> {
  space.value = s
  await go('')
}

async function go(p: string): Promise<void> {
  if (!snapshot.value || !space.value) return
  busy.value = true
  problem.value = null
  confirm.value = null
  try {
    entries.value = await browseBackupSnapshot(snapshot.value, space.value.id, p)
    path.value = p
  } catch (e) {
    problem.value = describeError(e)
  } finally {
    busy.value = false
  }
}

function ask(e: SnapshotEntry | null): void {
  confirm.value = e ? { path: joinPath(path.value, e.name), label: e.name } : { path: path.value, label: path.value === '' ? space.value!.name : path.value }
}

async function restore(): Promise<void> {
  if (!snapshot.value || !space.value || !confirm.value) return
  restoring.value = true
  problem.value = null
  try {
    const r = await restoreFromBackupSnapshot(snapshot.value, space.value.id, confirm.value.path)
    const params = { count: r.files, size: formatSize(r.bytes), folder: r.folder, space: space.value.name, skipped: r.skipped }
    pushToast(t(r.skipped > 0 ? 'snapshots.restoredSkipped' : 'snapshots.restored', params), {
      kind: 'success',
      timeout: 10000,
    })
    confirm.value = null
  } catch (e) {
    problem.value = describeError(e)
  } finally {
    restoring.value = false
  }
}
</script>

<template>
  <SettingsCard
    :title="t('snapshots.title')"
    :description="t('snapshots.description')"
  >
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
      <button type="button" class="btn" @click="reload()">{{ t('tab.tryAgain') }}</button>
    </div>
    <p v-else-if="loading && snapshots === null" class="muted" role="status">{{ t('snapshots.readingDestination') }}</p>
    <p v-else-if="snapshots && snapshots.length === 0" class="muted">{{ t('snapshots.none') }}</p>

    <ul v-if="snapshots && snapshots.length" class="snaps">
      <li v-for="s in snapshots" :key="s.name" :class="{ current: s.name === snapshot }">
        <span class="when">{{ snapshotLabel(s.name) }}</span>
        <span v-if="s.latest" class="badge">{{ t('snapshots.latest') }}</span>
        <button v-if="s.name !== snapshot" type="button" class="btn btn-quiet" :disabled="busy" @click="open(s.name)">{{ t('snapshots.browse') }}</button>
        <button v-else type="button" class="btn btn-quiet" @click="close">{{ t('snapshots.close') }}</button>
      </li>
    </ul>

    <section v-if="snapshot" class="browser" :aria-label="t('snapshots.contentsAria')">
      <p v-if="problem" class="err" role="alert">{{ problem }}</p>

      <template v-if="!space">
        <p v-if="busy" class="muted" role="status">{{ t('snapshots.reading') }}</p>
        <p v-else-if="spaces.length === 0 && !problem" class="muted">{{ t('snapshots.noSpace') }}</p>
        <ul v-else class="choose">
          <li v-for="s in spaces" :key="s.id">
            <button type="button" class="btn" @click="choose(s)"><Icon name="folder" :size="16" />{{ s.name }}</button>
          </li>
        </ul>
      </template>

      <template v-else>
        <nav class="crumbs" :aria-label="t('snapshots.folderAria')">
          <template v-for="(c, i) in breadcrumbs(path, space.name)" :key="c.path">
            <span v-if="i > 0" class="sep" aria-hidden="true">/</span>
            <button type="button" class="crumb" :disabled="busy" @click="go(c.path)">{{ c.name }}</button>
          </template>
          <button type="button" class="btn btn-quiet here" :disabled="busy || restoring" @click="ask(null)">
            <Icon name="restore" :size="16" />{{ path === '' ? t('snapshots.restoreSpace') : t('snapshots.restoreFolder') }}
          </button>
        </nav>

        <p v-if="busy" class="muted" role="status">{{ t('snapshots.reading') }}</p>
        <p v-else-if="entries.length === 0 && !problem" class="muted">{{ t('snapshots.empty') }}</p>
        <ul v-else class="entries">
          <li v-for="e in entries" :key="e.name">
            <button v-if="e.dir" type="button" class="name dir" @click="go(joinPath(path, e.name))"><Icon name="folder" :size="16" />{{ e.name }}</button>
            <span v-else class="name"><Icon name="download" :size="16" />{{ e.name }}</span>
            <span class="size">{{ e.dir ? '' : formatSize(e.size) }}</span>
            <button type="button" class="btn btn-quiet" :disabled="restoring" :aria-label="t('snapshots.restoreItemAria', { name: e.name })" @click="ask(e)">{{ t('snapshots.restore') }}</button>
          </li>
        </ul>

        <div v-if="confirm" class="confirm" role="alertdialog" :aria-label="t('snapshots.confirmAria')">
          <p>{{ t('snapshots.confirmText', { item: confirm.label, folder: restoreFolderName(snapshot), space: space.name }) }}</p>
          <div class="btns">
            <button type="button" class="btn btn-primary" :disabled="restoring" @click="restore">{{ restoring ? t('snapshots.restoring') : t('snapshots.restore') }}</button>
            <button type="button" class="btn btn-quiet" :disabled="restoring" @click="confirm = null">{{ t('snapshots.cancel') }}</button>
          </div>
        </div>
      </template>
    </section>

    <div class="btns">
      <button type="button" class="btn" :disabled="loading" @click="reload()"><Icon name="refresh" :size="16" />{{ t('snapshots.refresh') }}</button>
    </div>
  </SettingsCard>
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
.snaps,
.entries,
.choose {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.choose {
  flex-direction: row;
  flex-wrap: wrap;
  gap: 8px;
}
.snaps li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 4px 8px;
  border-radius: var(--radius);
  font-size: 13px;
}
.snaps li.current {
  background: var(--color-accent-soft);
}
.when {
  font-variant-numeric: tabular-nums;
}
.badge {
  padding: 1px 8px;
  border-radius: 999px;
  background: var(--color-ok-soft);
  color: var(--color-ok-text);
  font-size: 11px;
  font-weight: 600;
}
.snaps .btn {
  margin-left: auto;
}
.browser {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius);
}
.crumbs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  font-size: 13px;
}
.crumb {
  padding: 2px 4px;
  border: none;
  border-radius: 4px;
  background: none;
  color: var(--color-accent-text);
  font: inherit;
  cursor: pointer;
}
.crumb:hover {
  background: var(--color-hover);
}
.sep {
  color: var(--color-text-muted);
}
.here {
  margin-left: auto;
}
.entries li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 2px 4px;
  font-size: 13px;
}
.name {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  min-width: 0;
  overflow-wrap: anywhere;
  text-align: left;
}
.dir {
  border: none;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.dir:hover {
  text-decoration: underline;
}
.size {
  min-width: 70px;
  color: var(--color-text-muted);
  font-size: 12px;
  text-align: right;
}
.confirm {
  padding: 12px 14px;
  border-radius: var(--radius);
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-size: 13px;
}
.confirm p {
  margin: 0 0 10px;
}
.btns {
  display: flex;
  gap: 8px;
}
.err {
  margin: 0;
  color: var(--color-danger-text);
  font-size: 12px;
}
</style>
