<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, ref } from 'vue'
import {
  confirmTotpEnrolment,
  getRecoveryCodeCount,
  regenerateRecoveryCodes,
  startTotpEnrolment,
} from '../../api/account'
import { describeAccountError } from '../../api/accountErrors'
import type { TotpEnrolStart } from '../../api/types'
import { ApiError, describeError } from '../../api/client'
import { useLockout } from '../../composables/useLockout'
import { pushToast } from '../../composables/useToasts'
import { buildReauth, canReauth } from '../../lib/account'
import { formatCountdown } from '../../lib/format'
import CodeInput from '../CodeInput.vue'
import Icon from '../Icon.vue'
import RecoveryCodes from '../RecoveryCodes.vue'
import ReauthFields from './ReauthFields.vue'
import SettingsCard from './SettingsCard.vue'

// Loaded on demand, like in the setup: the QR encoder is only needed when re-enrolling.
const QrCode = defineAsyncComponent(() => import('../QrCode.vue'))

// Emitted when the recovery codes or the authenticator changed (the security summary reads them).
const emit = defineEmits<{ changed: [] }>()

type Mode = 'idle' | 'regen' | 'codes' | 'reauth' | 'enrol'
const mode = ref<Mode>('idle')

const unused = ref<number | null>(null)
const password = ref('')
const code = ref('')
const newCode = ref('')
const newCodes = ref<string[]>([])
const enrol = ref<TotpEnrolStart | null>(null)
const busy = ref(false)
const error = ref<string | null>(null)
const lockout = useLockout()

const ctrl = new AbortController()
onBeforeUnmount(() => ctrl.abort())

async function loadCount(): Promise<void> {
  try {
    unused.value = (await getRecoveryCodeCount(ctrl.signal)).unused
  } catch (e) {
    if (!ctrl.signal.aborted) {
      unused.value = null
      error.value = describeError(e)
    }
  }
}
void loadCount()

const lowCodes = computed(() => unused.value !== null && unused.value <= 2)
const canSubmit = computed(() => canReauth(password.value, code.value) && !busy.value && !lockout.active.value)

function open(m: Mode): void {
  password.value = code.value = newCode.value = ''
  error.value = null
  enrol.value = null
  mode.value = m
}

function cancel(): void {
  open('idle')
}

/** Runs one request; its failure is reported in the card, a 429 starts the countdown. */
async function run(work: () => Promise<void>): Promise<void> {
  busy.value = true
  error.value = null
  try {
    await work()
  } catch (e) {
    code.value = ''
    newCode.value = ''
    if (!lockout.handle(e)) error.value = describeAccountError(e)
  } finally {
    busy.value = false
  }
}

function regenerate(): Promise<void> {
  if (!canSubmit.value) return Promise.resolve()
  return run(async () => {
    const res = await regenerateRecoveryCodes(buildReauth(password.value, code.value))
    newCodes.value = res.recovery_codes
    password.value = code.value = ''
    mode.value = 'codes'
    void loadCount()
    emit('changed')
  })
}

function doneWithCodes(): void {
  newCodes.value = []
  mode.value = 'idle'
}

function startEnrol(): Promise<void> {
  if (!canSubmit.value) return Promise.resolve()
  return run(async () => {
    enrol.value = await startTotpEnrolment(buildReauth(password.value, code.value))
    password.value = code.value = newCode.value = ''
    mode.value = 'enrol'
  })
}

function confirmEnrol(): Promise<void> {
  const e = enrol.value
  if (!e || newCode.value.length !== 6 || busy.value || lockout.active.value) return Promise.resolve()
  return run(async () => {
    try {
      await confirmTotpEnrolment(e.enrol_id, newCode.value)
    } catch (err) {
      // A 404 means the enrolment expired: the QR code is useless, go back to the start.
      if (err instanceof ApiError && err.status === 404) open('idle')
      throw err
    }
    pushToast('Authenticator replaced. Use the new one the next time you sign in.', { kind: 'success' })
    open('idle')
    emit('changed')
  })
}
</script>

<template>
  <SettingsCard
    title="Two-factor authentication"
    description="Sign-in needs your password and a code from your authenticator app. Recovery codes are the fallback if you lose it."
  >
    <div v-if="lockout.active.value" class="alert alert-warn" role="alert">
      <Icon name="clock" />
      <span>Too many attempts. Try again in {{ formatCountdown(lockout.remaining.value) }}.</span>
    </div>
    <div v-else-if="error" class="alert alert-error" role="alert">
      <Icon name="alert" />
      <span>{{ error }}</span>
    </div>

    <div class="block">
      <div class="line">
        <div class="what">
          <h3>Recovery codes</h3>
          <p v-if="unused !== null" class="state" :class="{ low: lowCodes }">
            {{ unused }} of 10 unused<template v-if="lowCodes"> · generate new codes soon</template>
          </p>
        </div>
        <button v-if="mode === 'idle'" type="button" class="btn" @click="open('regen')">Regenerate…</button>
      </div>

      <form v-if="mode === 'regen'" class="form" novalidate @submit.prevent="regenerate">
        <p class="note">The current codes stop working as soon as new ones are generated.</p>
        <ReauthFields v-model:password="password" v-model:code="code" :disabled="busy" />
        <div class="actions">
          <button type="submit" class="btn btn-primary" :disabled="!canSubmit">
            {{ busy ? 'Generating…' : 'Generate new codes' }}
          </button>
          <button type="button" class="btn" :disabled="busy" @click="cancel">Cancel</button>
        </div>
      </form>

      <div v-else-if="mode === 'codes'" class="form">
        <p class="note">
          Save these 10 new codes now. Each works once, and they are not shown again.
        </p>
        <RecoveryCodes :codes="newCodes" />
        <div class="actions">
          <button type="button" class="btn btn-primary" @click="doneWithCodes">I have saved them</button>
        </div>
      </div>
    </div>

    <div class="block">
      <div class="line">
        <div class="what">
          <h3>Authenticator app</h3>
          <p class="state">Replace it when you change phone or lose access to the current one.</p>
        </div>
        <button v-if="mode === 'idle'" type="button" class="btn" @click="open('reauth')">Replace…</button>
      </div>

      <form v-if="mode === 'reauth'" class="form" novalidate @submit.prevent="startEnrol">
        <p class="note">Your current authenticator keeps working until you confirm a code from the new one.</p>
        <ReauthFields v-model:password="password" v-model:code="code" :disabled="busy" />
        <div class="actions">
          <button type="submit" class="btn btn-primary" :disabled="!canSubmit">
            {{ busy ? 'Checking…' : 'Continue' }}
          </button>
          <button type="button" class="btn" :disabled="busy" @click="cancel">Cancel</button>
        </div>
      </form>

      <form v-else-if="mode === 'enrol' && enrol" class="form" novalidate @submit.prevent="confirmEnrol">
        <p class="note">Scan the QR code with the new authenticator, then enter the 6-digit code it shows.</p>
        <div class="qr-wrap">
          <QrCode :value="enrol.otpauth_uri" label="QR code to add e-drive to your authenticator app" />
        </div>
        <div class="field">
          <span class="label">Can't scan? Enter this key manually</span>
          <code class="secret">{{ enrol.totp_secret }}</code>
        </div>
        <CodeInput v-model="newCode" :invalid="error !== null" :disabled="busy" />
        <div class="actions">
          <button type="submit" class="btn btn-primary" :disabled="newCode.length !== 6 || busy || lockout.active.value">
            {{ busy ? 'Verifying…' : 'Verify and switch' }}
          </button>
          <button type="button" class="btn" :disabled="busy" @click="cancel">Cancel</button>
        </div>
      </form>
    </div>
  </SettingsCard>
</template>

<style scoped>
.block {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding-top: 16px;
  border-top: 1px solid var(--color-border-subtle);
}
.line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
h3 {
  font-size: 15px;
  font-weight: 600;
}
.state,
.note {
  margin: 2px 0 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.state.low {
  color: var(--color-danger);
}
.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
  max-width: 420px;
}
.actions {
  display: flex;
  gap: 8px;
}
.qr-wrap {
  align-self: flex-start;
  width: 220px;
  padding: 8px;
  border: 1px solid var(--color-border-ctl);
  border-radius: var(--radius-lg);
  background: #ffffff;
}
.secret {
  padding: 10px 12px;
  border-radius: var(--radius);
  background: var(--color-surface-3);
  font: 600 14px var(--font-mono);
  letter-spacing: 0.08em;
  word-break: break-all;
  user-select: all;
}
</style>
