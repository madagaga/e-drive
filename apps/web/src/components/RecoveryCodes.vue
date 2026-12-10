<script setup lang="ts">
import { computed } from 'vue'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/auth'
import Icon from './Icon.vue'

// The one-time recovery codes with "Copy" and "Download .txt". Used after the first-run
// setup and after regenerating the codes in the settings.
const props = defineProps<{ codes: readonly string[] }>()

const text = computed(() => props.codes.join('\n'))

async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(text.value)
    pushToast(t('recovery.copied'), { kind: 'success' })
  } catch {
    pushToast(t('recovery.copyFailed'), { kind: 'error' })
  }
}

function download(): void {
  const blob = new Blob([`${t('recovery.fileHeader')}\n\n${text.value}\n`], { type: 'text/plain' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'e-drive-recovery-codes.txt'
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
</script>

<template>
  <div class="recovery">
    <ul class="codes" :aria-label="t('recovery.list')">
      <li v-for="c in codes" :key="c">{{ c }}</li>
    </ul>
    <div class="row">
      <button type="button" class="btn" @click="copy"><Icon name="copy" :size="16" />{{ t('recovery.copy') }}</button>
      <button type="button" class="btn" @click="download"><Icon name="download" :size="16" />{{ t('recovery.download') }}</button>
    </div>
  </div>
</template>

<style scoped>
.recovery {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.codes {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  margin: 0;
  padding: 14px;
  border-radius: var(--radius-lg);
  background: var(--color-surface-2);
  list-style: none;
  font: 600 15px var(--font-mono);
  letter-spacing: 0.06em;
}
.row {
  display: flex;
  gap: 8px;
}
</style>
