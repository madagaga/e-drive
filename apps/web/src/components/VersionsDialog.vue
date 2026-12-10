<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { describeError } from '../api/client'
import { deleteVersion, listVersions, restoreVersion, versionUrl } from '../api/spaces'
import type { FileVersion, FsNode } from '../api/types'
import { formatDateTime, formatSize } from '../lib/format'
import { t } from '../i18n/dialogs'
import AppDialog from './AppDialog.vue'
import Icon from './Icon.vue'

// Lists the previous versions of a file with Download, Restore and Delete. `changed` is emitted
// after a restore (the file now has other content), so the folder listing can be refreshed.
const props = defineProps<{ spaceId: string; node: FsNode; canWrite: boolean }>()
const emit = defineEmits<{ close: []; changed: [] }>()

const versions = ref<FileVersion[] | null>(null)
const busy = ref<number | null>(null)
const confirming = ref<number | null>(null)
const error = ref<string | null>(null)
const ctrl = new AbortController()

async function load(): Promise<void> {
  try {
    versions.value = await listVersions(props.spaceId, props.node.id, ctrl.signal)
  } catch (e) {
    if (ctrl.signal.aborted) return
    versions.value ??= []
    error.value = describeError(e)
  }
}

onMounted(load)
onBeforeUnmount(() => ctrl.abort())

function download(v: FileVersion): void {
  const a = document.createElement('a')
  a.href = versionUrl(props.spaceId, props.node.id, v.version_no)
  a.download = props.node.name
  document.body.appendChild(a)
  a.click()
  a.remove()
}

async function run(v: FileVersion, action: () => Promise<void>): Promise<void> {
  if (busy.value !== null) return
  busy.value = v.version_no
  error.value = null
  try {
    await action()
    confirming.value = null
    await load()
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = null
  }
}

function restore(v: FileVersion): Promise<void> {
  return run(v, async () => {
    await restoreVersion(props.spaceId, props.node.id, v.version_no)
    emit('changed')
  })
}

function remove(v: FileVersion): Promise<void> {
  return run(v, () => deleteVersion(props.spaceId, props.node.id, v.version_no))
}
</script>

<template>
  <AppDialog :title="t('versions.title', { name: node.name })" :busy="busy !== null" @close="emit('close')">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    <p v-if="versions === null" class="muted">{{ t('versions.loading') }}</p>
    <p v-else-if="versions.length === 0" class="muted">{{ t('versions.none') }}</p>
    <ul v-else class="list" :aria-label="t('versions.list')">
      <li v-for="v in versions" :key="v.version_no" class="row">
        <div class="info">
          <span class="when">{{ formatDateTime(v.created_at) }}</span>
          <span class="meta">{{ t('versions.meta', { n: v.version_no, size: formatSize(v.size) }) }}</span>
        </div>
        <div class="actions">
          <template v-if="confirming === v.version_no">
            <span class="ask">{{ t('versions.askDelete') }}</span>
            <button type="button" class="btn btn-danger" :disabled="busy !== null" @click="remove(v)">{{ t('versions.delete') }}</button>
            <button type="button" class="btn" :disabled="busy !== null" @click="confirming = null">{{ t('versions.keep') }}</button>
          </template>
          <template v-else>
            <button type="button" class="icon-btn" :aria-label="t('versions.downloadAria', { n: v.version_no })" :title="t('versions.download')" @click="download(v)">
              <Icon name="download" />
            </button>
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('versions.restoreAria', { n: v.version_no })"
              :title="t('versions.restore')"
              :disabled="!canWrite || busy !== null"
              @click="restore(v)"
            >
              <Icon name="restore" />
            </button>
            <button
              type="button"
              class="icon-btn"
              :aria-label="t('versions.deleteAria', { n: v.version_no })"
              :title="t('versions.deleteTitle')"
              :disabled="busy !== null"
              @click="confirming = v.version_no"
            >
              <Icon name="trash" />
            </button>
          </template>
        </div>
      </li>
    </ul>
    <p v-if="versions !== null && versions.length > 0" class="muted">{{ t('versions.restoreNote') }}</p>
    <template #footer>
      <button type="button" class="btn" @click="emit('close')">{{ t('versions.close') }}</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.muted {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 320px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
}
.info {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.when {
  font-weight: 500;
}
.meta {
  font-size: 12px;
  color: var(--color-text-muted);
}
.actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 4px;
}
.ask {
  font-size: 13px;
}
</style>
