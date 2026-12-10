<script setup lang="ts">
import { t } from '../../i18n/settings'

// "Confirm it is you": the current password and one second factor, shared by every
// sensitive action of the settings page.
const password = defineModel<string>('password', { required: true })
const code = defineModel<string>('code', { required: true })
defineProps<{ disabled?: boolean }>()

const uid = Math.random().toString(36).slice(2, 9)
</script>

<template>
  <div class="reauth">
    <div class="field">
      <label :for="`pw-${uid}`">{{ t('reauth.password') }}</label>
      <input
        :id="`pw-${uid}`"
        v-model="password"
        name="current-password"
        class="input"
        type="password"
        autocomplete="current-password"
        :disabled="disabled"
      />
    </div>
    <div class="field">
      <label :for="`code-${uid}`">{{ t('reauth.code') }}</label>
      <input
        :id="`code-${uid}`"
        v-model="code"
        class="input mono"
        type="text"
        inputmode="text"
        autocomplete="one-time-code"
        spellcheck="false"
        placeholder="123456"
        :disabled="disabled"
      />
      <span class="hint">{{ t('reauth.hint') }}</span>
    </div>
  </div>
</template>

<style scoped>
.reauth {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.mono {
  font-family: var(--font-mono);
  letter-spacing: 0.06em;
}
.hint {
  font-size: 12px;
  color: var(--color-text-muted);
}
</style>
