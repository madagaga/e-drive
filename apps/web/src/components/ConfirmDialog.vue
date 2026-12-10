<script setup lang="ts">
import { ref } from 'vue'
import { describeError } from '../api/client'
import { t } from '../i18n/shell'
import AppDialog from './AppDialog.vue'

// Confirmation for destructive actions. `action` rejections are shown in the dialog.
const props = defineProps<{ title: string; confirm: string; action: () => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()

const busy = ref(false)
const error = ref<string | null>(null)

async function run(): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = null
  try {
    await props.action()
    emit('close')
  } catch (e) {
    error.value = describeError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog :title="title" :busy="busy" @close="emit('close')">
    <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
    <slot />
    <template #footer>
      <button type="button" class="btn" autofocus @click="emit('close')">{{ t('dialog.cancel') }}</button>
      <button type="button" class="btn btn-danger" :disabled="busy" @click="run">
        {{ busy ? t('dialog.working') : confirm }}
      </button>
    </template>
  </AppDialog>
</template>
