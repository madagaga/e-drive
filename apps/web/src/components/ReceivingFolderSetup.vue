<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { describeError } from '../api/client'
import { useReceiving } from '../composables/useReceiving'
import { useSpaces } from '../composables/useSpaces'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/inbox'
import { formatSize } from '../lib/format'
import ConfirmDialog from './ConfirmDialog.vue'
import Icon from './Icon.vue'

// Turns the receiving folder ("To sort") on or off. It is off by default: this screen says in two sentences what the
// folder is for, offers the writable, online space with the most free room, and creates the folder when needed.
// Turning it off warns that nothing is touched: the folder simply becomes an ordinary one.

const { receiving, loaded, enabled, loadReceiving, saveReceiving } = useReceiving()
const { spaces } = useSpaces()

const writable = computed(() => spaces.value.filter((s) => s.status === 'active' && !s.read_only))
const spaceId = ref('')
const folder = ref('')
const includeSubfolders = ref(false)
const busy = ref(false)
const error = ref<string | null>(null)
const confirmOff = ref(false)

const proposed = computed(() => receiving.value?.proposed ?? null)
const spaceName = computed(() => receiving.value?.space_name || writable.value.find((s) => s.id === receiving.value?.space_id)?.name || '')
const location = computed(() => {
  const p = receiving.value?.path ?? '/'
  return spaceName.value ? { path: p, space: spaceName.value } : { path: p, space: '' }
})

/** Fills the form: the place the folder had when it was last on, else the proposed space and a default folder. */
function initForm(): void {
  const r = receiving.value
  const known = r?.space_id && writable.value.some((s) => s.id === r.space_id)
  spaceId.value = known ? r!.space_id : (proposed.value?.space_id ?? writable.value[0]?.id ?? '')
  folder.value = known && r!.path !== '/' ? r!.path : known ? '/' : `/${t('receiving.defaultFolder')}`
  includeSubfolders.value = r?.include_subfolders ?? false
}

onMounted(async () => {
  await loadReceiving()
  initForm()
})

async function turnOn(): Promise<void> {
  if (busy.value || !spaceId.value) return
  busy.value = true
  error.value = null
  try {
    await saveReceiving({ enabled: true, space_id: spaceId.value, path: folder.value.trim() || '/', include_subfolders: includeSubfolders.value })
    pushToast(t('receiving.saved'), { kind: 'success' })
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

async function turnOff(): Promise<void> {
  await saveReceiving({ enabled: false, include_subfolders: receiving.value?.include_subfolders ?? false })
  pushToast(t('receiving.savedOff'), { kind: 'success' })
  initForm()
}

/** Saves the "subfolders too" choice of a folder that is on (same place). */
async function toggleSubfolders(): Promise<void> {
  const r = receiving.value
  if (!r || busy.value) return
  busy.value = true
  error.value = null
  try {
    await saveReceiving({ enabled: true, space_id: r.space_id, path: r.path, include_subfolders: includeSubfolders.value })
    pushToast(t('receiving.subfoldersSaved'), { kind: 'success' })
  } catch (e) {
    includeSubfolders.value = r.include_subfolders
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}

const warning = computed(() => {
  const n = receiving.value?.pending ?? 0
  const path = location.value.path
  return n > 0 ? t('receiving.disableWarnItems', { count: n, path }) : t('receiving.disableWarn', { path })
})
</script>

<template>
  <div class="setup">
    <p class="intro">{{ t('receiving.intro') }}</p>
    <p v-if="!loaded" class="muted" role="status">{{ t('receiving.loading') }}</p>

    <template v-else-if="enabled">
      <div class="state">
        <span class="pill ok">{{ t('receiving.on') }}</span>
        <span class="where">{{ t('receiving.location', { path: location.path, space: location.space }) }}</span>
      </div>
      <p v-if="(receiving?.pending ?? 0) > 0" class="muted">{{ t('receiving.pending', { count: receiving?.pending ?? 0 }) }}</p>
      <div v-if="receiving?.problem" class="alert alert-warn" role="status">
        <Icon name="alert" />
        <span>{{ receiving.problem === 'offline' ? t('receiving.problemOffline') : t('receiving.problemReadOnly') }}</span>
      </div>
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
      <label class="check">
        <input v-model="includeSubfolders" type="checkbox" :disabled="busy" @change="toggleSubfolders" />
        <span>{{ t('receiving.subfolders') }}</span>
      </label>
      <div>
        <button type="button" class="btn" @click="confirmOff = true">{{ t('receiving.disable') }}</button>
      </div>
    </template>

    <template v-else>
      <p class="muted">{{ t('receiving.off') }}</p>
      <p v-if="writable.length === 0" class="alert alert-warn" role="status">{{ t('receiving.noSpace') }}</p>
      <form v-else class="form" novalidate @submit.prevent="turnOn">
        <div class="field">
          <label for="receiving-space">{{ t('receiving.space') }}</label>
          <select id="receiving-space" v-model="spaceId" class="input">
            <option v-for="s in writable" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <p v-if="proposed" class="hint">{{ t('receiving.proposed', { space: proposed.space_name, free: formatSize(proposed.free_bytes) }) }}</p>
        </div>
        <div class="field">
          <label for="receiving-folder">{{ t('receiving.folder') }}</label>
          <input id="receiving-folder" v-model="folder" class="input" type="text" autocomplete="off" />
          <p class="hint">{{ t('receiving.folderHint') }}</p>
        </div>
        <label class="check">
          <input v-model="includeSubfolders" type="checkbox" />
          <span>{{ t('receiving.subfolders') }}</span>
        </label>
        <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
        <div>
          <button type="submit" class="btn btn-primary" :disabled="busy || !spaceId">{{ busy ? t('receiving.enabling') : t('receiving.enable') }}</button>
        </div>
      </form>
    </template>

    <ConfirmDialog v-if="confirmOff" :title="t('receiving.disableTitle')" :confirm="t('receiving.disable')" :action="turnOff" @close="confirmOff = false">
      <p>{{ warning }}</p>
    </ConfirmDialog>
  </div>
</template>

<style scoped>
.setup {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.intro {
  margin: 0;
  font-size: 14px;
  line-height: 1.5;
}
.muted,
.hint {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.state {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.where {
  font-size: 14px;
  overflow-wrap: anywhere;
}
.pill {
  padding: 2px 9px;
  border-radius: var(--radius-pill);
  background: var(--color-surface-2);
  font-size: 11px;
  font-weight: 600;
}
.pill.ok {
  background: var(--color-ok-soft);
  color: var(--color-ok-text);
}
.check {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 14px;
}
.alert {
  align-items: center;
}
</style>
