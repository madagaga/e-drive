<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { login } from '../api/auth'
import { ApiError, describeError } from '../api/client'
import AuthLayout from '../components/AuthLayout.vue'
import CodeInput from '../components/CodeInput.vue'
import Icon from '../components/Icon.vue'
import { markAuthenticated, takeReturnTo } from '../composables/useAuth'
import { useCountdown } from '../composables/useCountdown'
import { formatCountdown } from '../lib/format'
import { navigate } from '../router/useRoute'

type Step = 'password' | 'code' | 'recovery'

const step = ref<Step>('password')
const password = ref('')
const showPassword = ref(false)
const code = ref('')
const recovery = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const countdown = useCountdown()
const codeInput = ref<InstanceType<typeof CodeInput> | null>(null)
const recoveryEl = ref<HTMLInputElement | null>(null)

const locked = computed(() => countdown.active.value)
const canContinue = computed(() => password.value.length > 0 && !locked.value)
const canVerify = computed(() => code.value.length === 6 && !busy.value && !locked.value)
const canUseRecovery = computed(() => recovery.value.trim().length > 0 && !busy.value && !locked.value)

async function go(next: Step): Promise<void> {
  step.value = next
  error.value = null
  await nextTick()
  if (next === 'code') codeInput.value?.focus()
  else if (next === 'recovery') recoveryEl.value?.focus()
}

function toCode(): void {
  if (canContinue.value) void go('code')
}

async function submit(): Promise<void> {
  if (busy.value || locked.value) return
  const body =
    step.value === 'code'
      ? { password: password.value, totp_code: code.value }
      : { password: password.value, recovery_code: recovery.value.trim() }
  busy.value = true
  error.value = null
  try {
    await login(body)
    password.value = ''
    code.value = ''
    recovery.value = ''
    markAuthenticated()
    navigate(takeReturnTo() ?? '/', { replace: true })
  } catch (e) {
    if (e instanceof ApiError && e.status === 429) {
      countdown.start(e.retryAfter ?? 60)
      error.value = null
    } else if (e instanceof ApiError && e.status === 401) {
      error.value = 'Incorrect password or code. Check both and try again.'
    } else {
      error.value = describeError(e)
    }
    if (step.value === 'code') code.value = ''
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AuthLayout>
    <form v-if="step === 'password'" class="form" novalidate @submit.prevent="toCode">
      <div class="head">
        <h1>Sign in</h1>
        <span class="sub">Step 1 of 2 · password</span>
      </div>
      <div v-if="locked" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span><strong>Too many attempts.</strong> Sign-in is paused. Try again in {{ formatCountdown(countdown.remaining.value) }}.</span>
      </div>
      <div class="field">
        <label for="pw">Password</label>
        <div class="pw">
          <input
            id="pw"
            v-model="password"
            class="input"
            :type="showPassword ? 'text' : 'password'"
            autocomplete="current-password"
            autofocus
            required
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
      </div>
      <button type="submit" class="btn btn-primary cta" :disabled="!canContinue">Continue</button>
      <p class="note">
        Forgot your password? On a personal instance it is reset from the server:
        <code>edrive auth reset --yes</code>
      </p>
    </form>

    <form v-else-if="step === 'code'" class="form" novalidate @submit.prevent="submit">
      <div class="head">
        <h1>Verification code</h1>
        <span class="sub">
          Step 2 of 2 · open your authenticator app and enter the 6-digit code for <strong>e-drive</strong>.
        </span>
      </div>
      <div v-if="locked" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span><strong>Too many attempts.</strong> Sign-in is paused. Try again in {{ formatCountdown(countdown.remaining.value) }}.</span>
      </div>
      <div v-else-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <CodeInput ref="codeInput" v-model="code" :invalid="error !== null" :disabled="busy" />
      <button type="submit" class="btn btn-primary cta" :disabled="!canVerify">
        {{ busy ? 'Verifying…' : 'Verify and sign in' }}
      </button>
      <div class="links">
        <button type="button" class="link muted" @click="go('password')">← Back</button>
        <button type="button" class="link" @click="go('recovery')">Use a recovery code</button>
      </div>
    </form>

    <form v-else class="form" novalidate @submit.prevent="submit">
      <div class="head">
        <h1>Recovery code</h1>
        <span class="sub">
          Enter one of the codes you saved when two-factor authentication was set up. Each code works once.
        </span>
      </div>
      <div v-if="locked" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span><strong>Too many attempts.</strong> Sign-in is paused. Try again in {{ formatCountdown(countdown.remaining.value) }}.</span>
      </div>
      <div v-else-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <div class="field">
        <label for="rc">Recovery code</label>
        <input
          id="rc"
          ref="recoveryEl"
          v-model="recovery"
          class="input mono"
          :class="{ 'is-invalid': error !== null }"
          type="text"
          placeholder="xxxx-xxxx"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
        />
      </div>
      <button type="submit" class="btn btn-primary cta" :disabled="!canUseRecovery">
        {{ busy ? 'Verifying…' : 'Sign in' }}
      </button>
      <p class="note">After signing in, remember to generate new recovery codes.</p>
      <button type="button" class="link muted start" @click="go('code')">← Back to the app code</button>
    </form>
  </AuthLayout>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 22px;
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
.note {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-muted);
}
code {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--color-surface-3);
  font-size: 12px;
}
.links {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 12px;
}
.link {
  height: 40px;
  padding: 0;
  border: none;
  background: transparent;
  color: var(--color-accent-text);
  font-size: 14px;
  font-weight: 600;
}
.link.muted {
  color: var(--color-text-2);
}
.start {
  align-self: flex-start;
}
.mono {
  height: 52px;
  font: 600 18px var(--font-mono);
  letter-spacing: 0.12em;
}
</style>
