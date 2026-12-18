<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { approveDevicePairing, createDevicePairing, denyDevicePairing, getDevicePairing } from '../../api/devices'
import { describeError } from '../../api/client'
import type { DevicePairing, DevicePairingStart } from '../../api/types'
import { t } from '../../i18n/settings'
import { formatCountdown, isOpenPhase, phaseOf, POLL_INTERVAL_MS, secondsLeft } from '../../lib/pairing'
import AppDialog from '../AppDialog.vue'
import QrCode from '../QrCode.vue'

// "Add a phone": shows a QR code the app scans, then lets the owner allow or deny the phone that scanned it.
const emit = defineEmits<{ close: []; paired: [] }>()

const start = ref<DevicePairingStart | null>(null)
const pairing = ref<DevicePairing | null>(null)
const error = ref<string | null>(null)
const deciding = ref(false)
const now = ref(Date.now())

const phase = computed(() => (error.value ? 'error' : phaseOf(pairing.value, now.value)))
const remaining = computed(() => (start.value ? secondsLeft(start.value.expires_at, now.value) : 0))

let pollTimer: ReturnType<typeof setTimeout> | undefined
let tick: ReturnType<typeof setInterval> | undefined
let ctrl: AbortController | null = null
let generation = 0
let unmounted = false

function stop(): void {
  clearTimeout(pollTimer)
  ctrl?.abort()
  ctrl = null
}

async function poll(gen: number, id: string): Promise<void> {
  const mine = new AbortController()
  ctrl = mine
  try {
    const p = await getDevicePairing(id, mine.signal)
    if (gen !== generation || unmounted) return
    pairing.value = p
    now.value = Date.now()
    if (p.state === 'approved') emit('paired')
  } catch (e) {
    if (mine.signal.aborted || gen !== generation) return
    error.value = describeError(e)
    return
  }
  if (gen === generation && isOpenPhase(phase.value)) {
    pollTimer = setTimeout(() => void poll(gen, id), POLL_INTERVAL_MS)
  }
}

async function newCode(): Promise<void> {
  stop()
  const gen = ++generation
  start.value = null
  pairing.value = null
  error.value = null
  try {
    const s = await createDevicePairing()
    if (gen !== generation || unmounted) return
    start.value = s
    pairing.value = { id: s.id, state: 'pending', expires_at: s.expires_at }
    now.value = Date.now()
    pollTimer = setTimeout(() => void poll(gen, s.id), POLL_INTERVAL_MS)
  } catch (e) {
    if (gen === generation) error.value = describeError(e)
  }
}

async function decide(allow: boolean): Promise<void> {
  const id = pairing.value?.id
  if (!id || deciding.value) return
  deciding.value = true
  try {
    if (allow) {
      await approveDevicePairing(id)
      pairing.value = { ...pairing.value!, state: 'approved' }
      emit('paired')
    } else {
      await denyDevicePairing(id)
      pairing.value = { ...pairing.value!, state: 'denied' }
    }
    stop()
  } catch (e) {
    error.value = describeError(e)
  } finally {
    deciding.value = false
  }
}

function close(): void {
  // Closing while a phone waits for a decision refuses it.
  const p = pairing.value
  if (p && phase.value === 'claimed') void denyDevicePairing(p.id).catch(() => undefined)
  emit('close')
}

tick = setInterval(() => (now.value = Date.now()), 1000)
void newCode()
onBeforeUnmount(() => {
  unmounted = true
  stop()
  clearInterval(tick)
})
</script>

<template>
  <AppDialog :title="t('addPhone.title')" :busy="deciding" @close="close">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>

    <p v-if="phase === 'loading'" class="muted" role="status">{{ t('common.loading') }}</p>

    <div v-else-if="phase === 'waiting' && start" class="stack">
      <p class="muted">{{ t('addPhone.scan') }}</p>
      <div class="qr"><QrCode :value="start.qr" :label="t('addPhone.qrLabel')" /></div>
      <p class="muted center" role="timer">{{ t('addPhone.expiresIn', { time: formatCountdown(remaining) }) }}</p>
      <p class="muted center manual" data-testid="manual-code">
        {{ t('addPhone.manual') }} <code>{{ start.code }}</code>
      </p>
    </div>

    <div v-else-if="phase === 'claimed'" class="stack" role="status">
      <p class="ask">
        <strong>{{ t('addPhone.wants', { name: pairing?.device_name ?? '' }) }}</strong>
      </p>
      <p class="muted">{{ t('addPhone.wantsHint') }}</p>
      <p class="muted" role="timer">{{ t('addPhone.expiresIn', { time: formatCountdown(remaining) }) }}</p>
    </div>

    <p v-else-if="phase === 'approved'" class="ok" role="status">
      {{ t('addPhone.approved', { name: pairing?.device_name ?? '' }) }}
    </p>
    <p v-else-if="phase === 'denied'" class="muted" role="status">{{ t('addPhone.denied') }}</p>
    <p v-else-if="phase === 'expired'" class="muted" role="status">{{ t('addPhone.expired') }}</p>

    <template #footer>
      <template v-if="phase === 'claimed'">
        <button type="button" class="btn" :disabled="deciding" @click="decide(false)">{{ t('addPhone.deny') }}</button>
        <button type="button" class="btn btn-primary" :disabled="deciding" @click="decide(true)">{{ t('addPhone.allow') }}</button>
      </template>
      <template v-else>
        <button v-if="phase === 'waiting' || phase === 'expired' || phase === 'denied' || phase === 'error'" type="button" class="btn" @click="newCode">
          {{ t('addPhone.newCode') }}
        </button>
        <button type="button" class="btn btn-primary" @click="close">
          {{ phase === 'approved' ? t('addPhone.done') : t('addPhone.close') }}
        </button>
      </template>
    </template>
  </AppDialog>
</template>

<style scoped>
.stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.qr {
  align-self: center;
  width: min(260px, 100%);
}
.muted {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.center {
  text-align: center;
}
.manual code {
  font-family: var(--font-mono);
  word-break: break-all;
  user-select: all;
  color: var(--color-text);
}
.ask {
  margin: 0;
  font-size: 16px;
}
.ok {
  margin: 0;
  color: var(--color-success, var(--color-text));
  font-weight: 600;
}
</style>
