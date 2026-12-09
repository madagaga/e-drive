<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from 'vue'
import { finishSetup, startSetup } from '../api/auth'
import { ApiError, describeError } from '../api/client'
import type { SetupStartResponse } from '../api/types'
import AuthLayout from '../components/AuthLayout.vue'
import CodeInput from '../components/CodeInput.vue'
import Icon from '../components/Icon.vue'
import RecoveryCodes from '../components/RecoveryCodes.vue'
import SetupWizard from '../components/SetupWizard.vue'
import { markAuthenticated } from '../composables/useAuth'
import { useCountdown } from '../composables/useCountdown'
import { formatCountdown } from '../lib/format'
import { navigate } from '../router/useRoute'

// Loaded on demand: the QR encoder is only needed during the one-time setup.
const QrCode = defineAsyncComponent(() => import('../components/QrCode.vue'))

type Step = 'account' | 'enroll' | 'recovery' | 'wizard'
const MIN_PASSWORD = 10

const step = ref<Step>('account')
const token = ref('')
const password = ref('')
const confirm = ref('')
const showPassword = ref(false)
const pending = ref<SetupStartResponse | null>(null)
const code = ref('')
const recoveryCodes = ref<string[]>([])
const saved = ref(false)
const busy = ref(false)
const error = ref<string | null>(null)
const countdown = useCountdown()

const passwordError = computed(() => {
  if (password.value.length > 0 && password.value.length < MIN_PASSWORD) {
    return `Use at least ${MIN_PASSWORD} characters.`
  }
  if (confirm.value.length > 0 && confirm.value !== password.value) return 'The passwords do not match.'
  return null
})
const canStart = computed(
  () =>
    token.value.trim() !== '' &&
    password.value.length >= MIN_PASSWORD &&
    confirm.value === password.value &&
    !busy.value &&
    !countdown.active.value,
)

function fail(e: unknown, fallback?: Record<number, string>): void {
  if (e instanceof ApiError && e.status === 429) {
    countdown.start(e.retryAfter ?? 60)
    error.value = null
    return
  }
  if (e instanceof ApiError && fallback?.[e.status]) error.value = fallback[e.status] as string
  else error.value = describeError(e)
}

async function start(): Promise<void> {
  if (!canStart.value) return
  busy.value = true
  error.value = null
  try {
    pending.value = await startSetup(token.value.trim(), password.value)
    step.value = 'enroll'
    code.value = ''
  } catch (e) {
    fail(e, {
      403: 'The setup token is wrong or has expired. Copy it again from the server log.',
      409: 'This instance is already set up. Sign in instead.',
    })
  } finally {
    busy.value = false
  }
}

async function finish(): Promise<void> {
  if (!pending.value || code.value.length !== 6 || busy.value) return
  busy.value = true
  error.value = null
  try {
    const res = await finishSetup(pending.value.setup_id, code.value)
    recoveryCodes.value = res.recovery_codes
    step.value = 'recovery'
    password.value = ''
    confirm.value = ''
  } catch (e) {
    code.value = ''
    fail(e, {
      400: 'That code is not valid. Wait for the next code in your app and try again.',
      404: 'The setup session expired. Start again.',
      403: 'The setup token has expired. Restart the server to get a new one.',
    })
    if (e instanceof ApiError && e.status === 404) step.value = 'account'
  } finally {
    busy.value = false
  }
}

// The account exists and the session cookie is set: the optional steps run before the app opens.
function next(): void {
  recoveryCodes.value = []
  step.value = 'wizard'
}

function enter(to: string): void {
  markAuthenticated()
  navigate(to, { replace: true })
}
</script>

<template>
  <AuthLayout>
    <form v-if="step === 'account'" class="form" novalidate @submit.prevent="start">
      <div class="head">
        <h1>Set up e-drive</h1>
        <span class="sub">Step 1 of 6 · setup token and password</span>
      </div>
      <p class="note">
        The one-time setup token is printed in the server log when it starts (valid for 24 hours).
      </p>
      <div v-if="countdown.active.value" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span>Too many attempts. Try again in {{ formatCountdown(countdown.remaining.value) }}.</span>
      </div>
      <div v-else-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <div class="field">
        <label for="tok">Setup token</label>
        <input id="tok" v-model="token" class="input mono" type="text" autocomplete="off" spellcheck="false" autofocus />
      </div>
      <div class="field">
        <label for="pw">Password</label>
        <div class="pw">
          <input
            id="pw"
            v-model="password"
            class="input"
            :type="showPassword ? 'text' : 'password'"
            autocomplete="new-password"
            :aria-describedby="passwordError ? 'pw-hint' : undefined"
          />
          <button
            type="button"
            class="icon-btn reveal"
            :aria-label="showPassword ? 'Hide password' : 'Show password'"
            :aria-pressed="showPassword"
            @click="showPassword = !showPassword"
          >
            <Icon :name="showPassword ? 'eyeOff' : 'eye'" />
          </button>
        </div>
        <span class="hint">At least {{ MIN_PASSWORD }} characters, no other rule.</span>
      </div>
      <div class="field">
        <label for="pw2">Confirm password</label>
        <input
          id="pw2"
          v-model="confirm"
          class="input"
          :class="{ 'is-invalid': confirm !== '' && confirm !== password }"
          :type="showPassword ? 'text' : 'password'"
          autocomplete="new-password"
        />
        <span v-if="passwordError" id="pw-hint" class="hint err" role="status">{{ passwordError }}</span>
      </div>
      <button type="submit" class="btn btn-primary cta" :disabled="!canStart">
        {{ busy ? 'Checking…' : 'Continue' }}
      </button>
    </form>

    <form v-else-if="step === 'enroll' && pending" class="form" novalidate @submit.prevent="finish">
      <div class="head">
        <h1>Two-factor authentication</h1>
        <span class="sub">
          Step 2 of 6 · scan the QR code with an authenticator app, then enter the 6-digit code it shows.
        </span>
      </div>
      <div class="qr-wrap">
        <QrCode :value="pending.otpauth_uri" label="QR code to add e-drive to your authenticator app" />
      </div>
      <div class="field">
        <span class="label">Can't scan? Enter this key manually</span>
        <code class="secret">{{ pending.totp_secret }}</code>
      </div>
      <div v-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <CodeInput v-model="code" :invalid="error !== null" :disabled="busy" />
      <button type="submit" class="btn btn-primary cta" :disabled="code.length !== 6 || busy">
        {{ busy ? 'Verifying…' : 'Verify' }}
      </button>
      <button type="button" class="link muted start" @click="step = 'account'">← Back</button>
    </form>

    <div v-else-if="step === 'recovery'" class="form">
      <div class="head">
        <h1>Save your recovery codes</h1>
        <span class="sub">
          Step 3 of 6 · these 10 codes let you sign in if you lose your authenticator. Each works once.
          They are shown only now.
        </span>
      </div>
      <RecoveryCodes :codes="recoveryCodes" />
      <label class="check">
        <input v-model="saved" type="checkbox" />
        I have saved these codes somewhere safe
      </label>
      <button type="button" class="btn btn-primary cta" :disabled="!saved" @click="next">Continue</button>
    </div>

    <SetupWizard v-else @done="enter" />
  </AuthLayout>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.head {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
h1 {
  font-family: var(--font-display);
  font-size: 30px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.sub {
  font-size: 14px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.note,
.hint {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
.hint.err {
  color: var(--color-danger);
}
.pw {
  position: relative;
}
.pw .input {
  padding-right: 52px;
}
.reveal {
  position: absolute;
  top: 4px;
  right: 4px;
  width: 40px;
  height: 40px;
  color: var(--color-text-muted);
}
.cta {
  height: 50px;
  border-radius: var(--radius-input);
  font-size: 15px;
  font-weight: 700;
}
.cta:disabled {
  background: #9aa5a3;
  color: #ffffff;
  opacity: 1;
}
.mono {
  font-family: var(--font-mono);
  font-size: 14px;
}
.qr-wrap {
  align-self: center;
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
.check {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
}
.check input {
  width: 18px;
  height: 18px;
  accent-color: var(--color-accent);
}
.link {
  height: 40px;
  padding: 0;
  border: none;
  background: transparent;
  font-size: 14px;
  font-weight: 600;
}
.link.muted {
  color: var(--color-text-2);
}
.start {
  align-self: flex-start;
}
</style>
