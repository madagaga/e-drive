<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { getAndroidApp } from '../../api/app'
import { listDevices, revokeDevice } from '../../api/devices'
import { describeError } from '../../api/client'
import type { Device } from '../../api/types'
import { pushToast } from '../../composables/useToasts'
import { t as tInstall } from '../../i18n/install'
import { t } from '../../i18n/settings'
import { formatDateTime } from '../../lib/format'
import { relativeTime } from '../../lib/inbox'
import ConfirmDialog from '../ConfirmDialog.vue'
import Icon from '../Icon.vue'
import AddPhoneDialog from './AddPhoneDialog.vue'
import InstallAppDialog from './InstallAppDialog.vue'
import SettingsCard from './SettingsCard.vue'

// Paired phones: the list, "Revoke" and the "Add a phone" dialog.
const devices = ref<Device[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const adding = ref(false)
const installing = ref(false)
/** Set once the instance says it has an app to offer. */
const hasApp = ref(false)
const revoking = ref<Device | null>(null)
let ctrl: AbortController | null = null

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  try {
    const list = await listDevices(mine.signal)
    if (mine.signal.aborted) return
    devices.value = list
    error.value = null
  } catch (e) {
    if (!mine.signal.aborted) error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

// The device only exists once the phone has collected its token, after the approval: read the list again on close.
function closeAdding(): void {
  adding.value = false
  void load()
}

void load()
// Only decides whether the install button shows: a failure hides it.
void getAndroidApp().then(
  (a) => (hasApp.value = a.available),
  () => undefined,
)
onBeforeUnmount(() => ctrl?.abort())

async function revoke(): Promise<void> {
  const d = revoking.value
  if (!d) return
  await revokeDevice(d.id)
  devices.value = devices.value.filter((x) => x.id !== d.id)
  pushToast(t('devices.toastRevoked', { name: d.name }), { kind: 'success' })
}
</script>

<template>
  <SettingsCard :title="t('devices.title')" :description="t('devices.description')">
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
    </div>
    <p v-if="loading" class="muted" role="status">{{ t('common.loading') }}</p>
    <p v-else-if="devices.length === 0" class="muted">{{ t('devices.empty') }}</p>
    <ul v-else class="list" :aria-label="t('devices.listAria')">
      <li v-for="d in devices" :key="d.id" class="row">
        <span class="device" aria-hidden="true"><Icon name="smartphone" :size="20" /></span>
        <div class="info">
          <div class="name">{{ d.name }}</div>
          <div class="meta">
            <span>{{ d.platform }}</span>
            <span :title="formatDateTime(d.last_seen_at)">{{ t('devices.lastSeen', { when: relativeTime(d.last_seen_at) }) }}</span>
            <span>{{ t('devices.pairedOn', { date: formatDateTime(d.created_at) }) }}</span>
          </div>
        </div>
        <button type="button" class="btn" @click="revoking = d">{{ t('devices.revoke') }}</button>
      </li>
    </ul>
    <div class="actions">
      <button type="button" class="btn btn-primary" @click="adding = true">
        <Icon name="plus" :size="16" />{{ t('devices.add') }}
      </button>
      <button v-if="hasApp" type="button" class="btn" @click="installing = true">
        <Icon name="download" :size="16" />{{ tInstall('dialog.title') }}
      </button>
    </div>

    <AddPhoneDialog v-if="adding" @close="closeAdding" @paired="load" />
    <InstallAppDialog v-if="installing" @close="installing = false" />
    <ConfirmDialog
      v-if="revoking"
      :title="t('devices.dialogTitle', { name: revoking.name })"
      :confirm="t('devices.revoke')"
      :action="revoke"
      @close="revoking = null"
    >
      <p>{{ t('devices.dialogText') }}</p>
    </ConfirmDialog>
  </SettingsCard>
</template>

<style scoped>
.list {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.row:last-child {
  border-bottom: none;
}
.device {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  background: var(--color-surface-2);
  color: var(--color-text-muted);
}
.info {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.name {
  font-weight: 600;
}
.meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 14px;
  font-size: 12px;
  color: var(--color-text-muted);
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
