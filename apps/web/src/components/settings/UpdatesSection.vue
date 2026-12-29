<script setup lang="ts">
import { computed, ref } from 'vue'
import { getAndroidApp } from '../../api/app'
import { describeError, getVersion } from '../../api/client'
import { checkUpdates, getUpdates, revertBinary, updateBinary } from '../../api/updates'
import { refreshInstanceStatus } from '../../composables/useInstanceStatus'
import { useLoader } from '../../composables/useLoader'
import { t } from '../../i18n/settings'
import { formatDateTime } from '../../lib/format'
import { describeBlockReason, waitForVersion } from '../../lib/updates'
import ConfirmDialog from '../ConfirmDialog.vue'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

const { data, loading, error, reload } = useLoader(getUpdates)
// The app this instance offers, independently of the releases; the line is left out when it cannot be read.
const { data: app } = useLoader(() => getAndroidApp())

const checking = ref(false)
const checkError = ref<string | null>(null)
const confirmingUpdate = ref(false)
const confirmingRevert = ref(false)
/** Set while the server restarts into another binary. */
const restarting = ref<string | null>(null)
const restartError = ref<string | null>(null)

const status = computed(() => data.value)
const blocked = computed(() => {
  const b = status.value?.binary
  return b && b.available && !b.can_update && b.reason ? describeBlockReason(b.reason) : null
})
const canRevert = computed(() => !!status.value && (status.value.binary.installed || status.value.binary.reverted))

async function check(): Promise<void> {
  if (checking.value) return
  checking.value = true
  checkError.value = null
  try {
    data.value = await checkUpdates()
    void refreshInstanceStatus()
  } catch (e) {
    checkError.value = describeError(e)
  } finally {
    checking.value = false
  }
}

/** Waits for the server to come back with `version`, then reloads the page to load the matching front end. */
async function restartInto(version: string, message: string): Promise<void> {
  restarting.value = message
  restartError.value = null
  const ok = await waitForVersion(version, { readVersion: async () => (await getVersion()).version })
  if (ok) {
    window.location.reload()
    return
  }
  restarting.value = null
  restartError.value = t('updates.timeout')
  void reload()
}

async function applyUpdate(): Promise<void> {
  const r = await updateBinary()
  void restartInto(r.version, t('updates.installing', { version: r.version }))
}

async function applyRevert(): Promise<void> {
  const image = status.value?.image.current ?? ''
  await revertBinary()
  void restartInto(image, t('updates.reverting'))
}
</script>

<template>
  <SettingsCard :title="t('updates.title')" :description="t('updates.description')">
    <div v-if="restarting" class="alert" role="status">
      <Icon name="refresh" />
      <span>{{ t('updates.reloads', { message: restarting }) }}</span>
    </div>
    <div v-if="restartError" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ restartError }}</span>
    </div>
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
      <button type="button" class="btn" @click="reload()">{{ t('common.tryAgain') }}</button>
    </div>
    <p v-else-if="loading && !status" class="muted" role="status">{{ t('common.loading') }}</p>

    <template v-if="status">
      <ul class="rows">
        <li>
          <div class="head">
            <strong>{{ t('updates.binary') }}</strong>
            <span class="versions">
              {{ status.binary.current }}
              <template v-if="status.binary.latest"> · {{ t('updates.latest', { version: status.binary.latest }) }}</template>
            </span>
          </div>
          <p v-if="status.binary.override" class="muted">{{ t('updates.override', { version: status.image.current }) }}</p>
          <p v-if="status.binary.reverted" class="warn">
            {{ t('updates.reverted') }}
          </p>
          <p v-if="status.binary.available && status.binary.can_update" class="ok">
            <Icon name="check" :size="16" />{{ t('updates.available', { version: status.binary.latest }) }}
          </p>
          <p v-else-if="blocked" class="warn">{{ blocked }}</p>
          <p v-else-if="status.binary.latest && !status.binary.available" class="muted">{{ t('updates.upToDate') }}</p>
          <div class="actions">
            <button
              v-if="status.binary.available && status.binary.can_update"
              type="button"
              class="btn btn-primary"
              :disabled="restarting !== null"
              @click="confirmingUpdate = true"
            >
              {{ t('updates.updateBinary') }}
            </button>
            <button v-if="canRevert" type="button" class="btn" :disabled="restarting !== null" @click="confirmingRevert = true">
              {{ t('updates.backToImage') }}
            </button>
          </div>
        </li>

        <li>
          <div class="head">
            <strong>{{ t('updates.image') }}</strong>
            <span class="versions">
              {{ status.image.current || t('updates.notFromImage') }}
              <template v-if="status.image.latest_min"> · {{ t('updates.needed', { version: status.image.latest_min }) }}</template>
            </span>
          </div>
          <p v-if="status.image.required" class="warn">
            {{ t('updates.imageRequired') }}
          </p>
          <p v-else-if="status.image.latest_min" class="muted">{{ t('updates.imageRecent') }}</p>
        </li>

        <li>
          <div class="head">
            <strong>{{ t('updates.mobile') }}</strong>
            <span class="versions">
              <template v-if="status.app.latest">{{ t('updates.mobileLatest', { latest: status.app.latest, min: status.app.min_app }) }}</template>
              <template v-else-if="status.checked_at && !status.error">{{ t('updates.noRelease') }}</template>
              <template v-else>{{ t('updates.noInfo') }}</template>
            </span>
          </div>
          <p v-if="app" class="muted">
            {{ app.available ? t('updates.mobileOffered', { version: app.version ?? '' }) : t('updates.mobileNone') }}
            <a href="/install">{{ t('updates.mobileInstall') }}</a>
          </p>
        </li>
      </ul>

      <p v-if="checkError" class="warn" role="alert">{{ checkError }}</p>
      <p v-if="status.error" class="warn">{{ t('updates.checkFailed', { error: status.error }) }}</p>
      <div class="footer">
        <button type="button" class="btn" :disabled="checking || restarting !== null" @click="check">
          <Icon name="refresh" :size="16" />{{ checking ? t('updates.checking') : t('updates.checkNow') }}
        </button>
        <span class="muted">
          <template v-if="status.checked_at">{{ t('updates.lastChecked', { date: formatDateTime(status.checked_at) }) }}</template>
          <template v-else>{{ t('updates.neverChecked') }}</template>
          {{ status.check_enabled ? t('updates.daily') : t('updates.dailyOff') }}
        </span>
      </div>
    </template>
  </SettingsCard>

  <ConfirmDialog
    v-if="confirmingUpdate && status"
    :title="t('updates.dialogTitle')"
    :confirm="t('updates.dialogConfirm', { version: status.binary.latest })"
    :action="applyUpdate"
    @close="confirmingUpdate = false"
  >
    <p>{{ t('updates.dialogText', { version: status.binary.latest }) }}</p>
  </ConfirmDialog>
  <ConfirmDialog
    v-if="confirmingRevert"
    :title="t('updates.revertTitle')"
    :confirm="t('updates.revertConfirm')"
    :action="applyRevert"
    @close="confirmingRevert = false"
  >
    <p>{{ t('updates.revertText') }}</p>
  </ConfirmDialog>
</template>

<style scoped>
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.ok,
.warn {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  font-size: 13px;
}
.ok {
  color: var(--color-ok-text);
}
.warn {
  color: var(--color-warn-text);
}
.alert {
  align-items: center;
  margin-bottom: 10px;
}
.alert .btn {
  margin-left: auto;
}
.rows {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.rows li {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.rows li:last-child {
  padding-bottom: 0;
  border-bottom: none;
}
.head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-size: 13px;
}
.versions {
  color: var(--color-text-muted);
  font-variant-numeric: tabular-nums;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.actions:empty {
  display: none;
}
.footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-top: 12px;
}
code {
  font-family: var(--font-mono);
  font-size: 12px;
}
</style>
