<script setup lang="ts">
import { computed, ref } from 'vue'
import { changePassword } from '../../api/account'
import { describeAccountError } from '../../api/accountErrors'
import { pushToast } from '../../composables/useToasts'
import { useLockout } from '../../composables/useLockout'
import { buildReauth, canReauth, passwordFormError } from '../../lib/account'
import { t } from '../../i18n/settings'
import { formatCountdown } from '../../lib/format'
import Icon from '../Icon.vue'
import UsernameField from '../UsernameField.vue'
import ReauthFields from './ReauthFields.vue'
import SettingsCard from './SettingsCard.vue'

const emit = defineEmits<{ changed: [] }>()

const current = ref('')
const code = ref('')
const next = ref('')
const confirm = ref('')
const busy = ref(false)
const error = ref<string | null>(null)
const lockout = useLockout()

const formError = computed(() => passwordFormError(next.value, confirm.value))
const canSubmit = computed(
  () =>
    canReauth(current.value, code.value) &&
    next.value !== '' &&
    confirm.value === next.value &&
    formError.value === null &&
    !busy.value &&
    !lockout.active.value,
)

async function submit(): Promise<void> {
  if (!canSubmit.value) return
  busy.value = true
  error.value = null
  try {
    const res = await changePassword(buildReauth(current.value, code.value), next.value)
    current.value = code.value = next.value = confirm.value = ''
    const n = res.revoked_sessions
    pushToast(n > 0 ? t('password.changedSessions', { count: n }) : t('password.changed'), {
      kind: 'success',
    })
    emit('changed')
  } catch (e) {
    code.value = ''
    if (!lockout.handle(e)) error.value = describeAccountError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <SettingsCard
    :title="t('password.title')"
    :description="t('password.description')"
  >
    <form class="form" novalidate @submit.prevent="submit">
      <UsernameField id="password-username" />
      <div v-if="lockout.active.value" class="alert alert-warn" role="alert">
        <Icon name="clock" />
        <span>{{ t('lockout.message', { time: formatCountdown(lockout.remaining.value) }) }}</span>
      </div>
      <div v-else-if="error" class="alert alert-error" role="alert">
        <Icon name="alert" />
        <span>{{ error }}</span>
      </div>
      <ReauthFields v-model:password="current" v-model:code="code" :disabled="busy" />
      <div class="field">
        <label for="new-pw">{{ t('password.new') }}</label>
        <input id="new-pw" v-model="next" name="new-password" class="input" type="password" autocomplete="new-password" :disabled="busy" />
        <span class="hint">{{ t('password.newHint') }}</span>
      </div>
      <div class="field">
        <label for="new-pw2">{{ t('password.confirm') }}</label>
        <input
          id="new-pw2"
          v-model="confirm"
          name="confirm-password"
          class="input"
          :class="{ 'is-invalid': confirm !== '' && confirm !== next }"
          :aria-invalid="confirm !== '' && confirm !== next ? 'true' : undefined"
          :aria-describedby="formError ? 'new-pw2-err' : undefined"
          type="password"
          autocomplete="new-password"
          :disabled="busy"
        />
        <span v-if="formError" id="new-pw2-err" class="hint err" role="status">{{ formError }}</span>
      </div>
      <div class="actions">
        <button type="submit" class="btn btn-primary" :disabled="!canSubmit">
          {{ busy ? t('password.changing') : t('password.change') }}
        </button>
      </div>
    </form>
  </SettingsCard>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
  max-width: 420px;
}
.hint {
  font-size: 12px;
  color: var(--color-text-muted);
}
.hint.err {
  color: var(--color-danger);
}
.actions {
  display: flex;
}
</style>
