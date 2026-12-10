<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { login } from '../api/auth'
import { ApiError, describeError } from '../api/client'
import AuthLayout from '../components/AuthLayout.vue'
import CodeInput from '../components/CodeInput.vue'
import Icon from '../components/Icon.vue'
import UsernameField from '../components/UsernameField.vue'
import { t } from '../i18n/auth'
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

// One form for the whole sign-in: the password field stays in the DOM (hidden after the
// first step) so password managers see a single credential form and offer to save it.
function onSubmit(): void {
  if (step.value === 'password') toCode()
  else void submit()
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
    // The fields are left filled: the browser offers to save the credential when the form goes away.
    markAuthenticated()
    navigate(takeReturnTo() ?? '/', { replace: true })
  } catch (e) {
    if (e instanceof ApiError && e.status === 429) {
      countdown.start(e.retryAfter ?? 60)
      error.value = null
    } else if (e instanceof ApiError && e.status === 401) {
      error.value = t('login.badCredentials')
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
    <form novalidate method="post" @submit.prevent="onSubmit">
      <UsernameField />
    <div v-show="step === 'password'" class="form">
      <div class="head">
        <h1>{{ t('login.title') }}</h1>
        <span class="sub">{{ t('login.step1') }}</span>
      </div>
      <div v-if="locked" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span><strong>{{ t('auth.tooMany') }}</strong> {{ t('auth.paused', { time: formatCountdown(countdown.remaining.value) }) }}</span>
      </div>
      <div class="field">
        <label for="pw">{{ t('auth.password') }}</label>
        <div class="pw">
          <input
            id="pw"
            v-model="password"
            name="password"
            class="input"
            :type="showPassword ? 'text' : 'password'"
            autocomplete="current-password"
            autofocus
            required
          />
          <button
            type="button"
            class="icon-btn reveal"
            :aria-label="showPassword ? t('auth.hidePassword') : t('auth.showPassword')"
            :aria-pressed="showPassword"
            @click="showPassword = !showPassword"
          >
            <Icon :name="showPassword ? 'eyeOff' : 'eye'" />
          </button>
        </div>
      </div>
      <button type="submit" class="btn btn-primary cta" :disabled="!canContinue">{{ t('auth.continue') }}</button>
      <p class="note">
        {{ t('login.forgot') }}
        <code>edrive auth reset --yes</code>
      </p>
    </div>

    <div v-if="step === 'code'" class="form">
      <div class="head">
        <h1>{{ t('login.codeTitle') }}</h1>
        <span class="sub">{{ t('login.step2') }}</span>
      </div>
      <div v-if="locked" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span><strong>{{ t('auth.tooMany') }}</strong> {{ t('auth.paused', { time: formatCountdown(countdown.remaining.value) }) }}</span>
      </div>
      <div v-else-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <CodeInput ref="codeInput" v-model="code" :invalid="error !== null" :disabled="busy" />
      <button type="submit" class="btn btn-primary cta" :disabled="!canVerify">
        {{ busy ? t('auth.verifying') : t('login.verifySignIn') }}
      </button>
      <div class="links">
        <button type="button" class="link muted" @click="go('password')">{{ t('auth.back') }}</button>
        <button type="button" class="link" @click="go('recovery')">{{ t('login.useRecovery') }}</button>
      </div>
    </div>

    <div v-else-if="step === 'recovery'" class="form">
      <div class="head">
        <h1>{{ t('login.recoveryTitle') }}</h1>
        <span class="sub">{{ t('login.recoveryHelp') }}</span>
      </div>
      <div v-if="locked" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span><strong>{{ t('auth.tooMany') }}</strong> {{ t('auth.paused', { time: formatCountdown(countdown.remaining.value) }) }}</span>
      </div>
      <div v-else-if="error" id="login-error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <div class="field">
        <label for="rc">{{ t('login.recoveryLabel') }}</label>
        <input
          id="rc"
          ref="recoveryEl"
          v-model="recovery"
          class="input mono"
          :class="{ 'is-invalid': error !== null }"
          :aria-invalid="error !== null ? 'true' : undefined"
          :aria-describedby="error !== null && !locked ? 'login-error' : undefined"
          type="text"
          placeholder="xxxx-xxxx"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
        />
      </div>
      <button type="submit" class="btn btn-primary cta" :disabled="!canUseRecovery">
        {{ busy ? t('auth.verifying') : t('login.signIn') }}
      </button>
      <p class="note">{{ t('login.regenerate') }}</p>
      <button type="button" class="link muted start" @click="go('code')">{{ t('login.backToApp') }}</button>
    </div>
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
