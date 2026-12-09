<script setup lang="ts">
import { computed, ref } from 'vue'
import { describeError, getVersion } from '../../api/client'
import { checkUpdates, getUpdates, revertBinary, updateBinary } from '../../api/updates'
import { refreshInstanceStatus } from '../../composables/useInstanceStatus'
import { useLoader } from '../../composables/useLoader'
import { formatDateTime } from '../../lib/format'
import { describeBlockReason, waitForVersion } from '../../lib/updates'
import ConfirmDialog from '../ConfirmDialog.vue'
import Icon from '../Icon.vue'
import SettingsCard from './SettingsCard.vue'

const { data, loading, error, reload } = useLoader(getUpdates)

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
  restartError.value = 'The server did not come back in time. Check its logs; the previous binary can be restored from here.'
  void reload()
}

async function applyUpdate(): Promise<void> {
  const r = await updateBinary()
  void restartInto(r.version, `Installing ${r.version} and restarting…`)
}

async function applyRevert(): Promise<void> {
  const image = status.value?.image.current ?? ''
  await revertBinary()
  void restartInto(image, 'Going back to the binary of the image and restarting…')
}
</script>

<template>
  <SettingsCard title="Updates" description="Three things can be updated: the server binary, the Docker image and the mobile app.">
    <div v-if="restarting" class="alert" role="status">
      <Icon name="refresh" />
      <span>{{ restarting }} This page reloads when the server is back.</span>
    </div>
    <div v-if="restartError" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ restartError }}</span>
    </div>
    <div v-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
      <button type="button" class="btn" @click="reload()">Try again</button>
    </div>
    <p v-else-if="loading && !status" class="muted" role="status">Loading…</p>

    <template v-if="status">
      <ul class="rows">
        <li>
          <div class="head">
            <strong>Binary</strong>
            <span class="versions">
              {{ status.binary.current }}
              <template v-if="status.binary.latest"> · latest {{ status.binary.latest }}</template>
            </span>
          </div>
          <p v-if="status.binary.override" class="muted">Running an updated binary (the image has {{ status.image.current }}).</p>
          <p v-if="status.binary.reverted" class="warn">
            The updated binary failed to start several times, so the version of the image runs instead.
          </p>
          <p v-if="status.binary.available && status.binary.can_update" class="ok">
            <Icon name="check" :size="16" />Version {{ status.binary.latest }} is available.
          </p>
          <p v-else-if="blocked" class="warn">{{ blocked }}</p>
          <p v-else-if="status.binary.latest && !status.binary.available" class="muted">Up to date.</p>
          <div class="actions">
            <button
              v-if="status.binary.available && status.binary.can_update"
              type="button"
              class="btn btn-primary"
              :disabled="restarting !== null"
              @click="confirmingUpdate = true"
            >
              Update the binary
            </button>
            <button v-if="canRevert" type="button" class="btn" :disabled="restarting !== null" @click="confirmingRevert = true">
              Back to the image's binary
            </button>
          </div>
        </li>

        <li>
          <div class="head">
            <strong>Image</strong>
            <span class="versions">
              {{ status.image.current || 'not running from the image' }}
              <template v-if="status.image.latest_min"> · needed {{ status.image.latest_min }} or later</template>
            </span>
          </div>
          <p v-if="status.image.required" class="warn">
            Image update required: run <code>docker compose pull</code>, then <code>docker compose up -d</code>.
          </p>
          <p v-else-if="status.image.latest_min" class="muted">The image is recent enough for the latest release.</p>
        </li>

        <li>
          <div class="head">
            <strong>Mobile app</strong>
            <span class="versions">
              <template v-if="status.app.latest">latest release {{ status.app.latest }} · needs app {{ status.app.min_app }} or later</template>
              <template v-else-if="status.checked_at && !status.error">no release published yet</template>
              <template v-else>no release information yet</template>
            </span>
          </div>
          <p class="muted">The app is updated from its store.</p>
        </li>
      </ul>

      <p v-if="checkError" class="warn" role="alert">{{ checkError }}</p>
      <p v-if="status.error" class="warn">Last check failed: {{ status.error }}</p>
      <div class="footer">
        <button type="button" class="btn" :disabled="checking || restarting !== null" @click="check">
          <Icon name="refresh" :size="16" />{{ checking ? 'Checking…' : 'Check now' }}
        </button>
        <span class="muted">
          <template v-if="status.checked_at">Last checked {{ formatDateTime(status.checked_at) }}.</template>
          <template v-else>Never checked.</template>
          {{ status.check_enabled ? 'Checked once a day.' : 'The daily check is turned off.' }}
        </span>
      </div>
    </template>
  </SettingsCard>

  <ConfirmDialog
    v-if="confirmingUpdate && status"
    title="Update the binary?"
    :confirm="`Update to ${status.binary.latest}`"
    :action="applyUpdate"
    @close="confirmingUpdate = false"
  >
    <p>
      Version {{ status.binary.latest }} is downloaded, verified, and installed, then the server restarts. The page is
      unavailable for a few seconds. Your files and settings are not touched. You can go back to the binary of the image
      at any time.
    </p>
  </ConfirmDialog>
  <ConfirmDialog
    v-if="confirmingRevert"
    title="Go back to the image's binary?"
    confirm="Remove and restart"
    :action="applyRevert"
    @close="confirmingRevert = false"
  >
    <p>The updated binary is removed and the server restarts on the version that came with the image.</p>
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
