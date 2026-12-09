<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { describeError } from '../api/client'
import { splitExtension } from '../lib/paths'
import AppDialog from './AppDialog.vue'

// Asks for a name (new folder, rename). `action` performs the request; a rejection is
// displayed in the dialog, a resolution closes it.
const props = defineProps<{
  title: string
  label: string
  confirm: string
  initial?: string
  action: (name: string) => Promise<void>
}>()
const emit = defineEmits<{ close: [] }>()

const name = ref(props.initial ?? '')
const busy = ref(false)
const error = ref<string | null>(null)
const input = ref<HTMLInputElement | null>(null)

onMounted(async () => {
  await nextTick()
  const el = input.value
  if (!el) return
  el.focus()
  // Select the base name only, so the extension survives typing.
  const [base] = splitExtension(name.value)
  el.setSelectionRange(0, base.length)
})

function validate(n: string): string | null {
  if (n === '') return 'Enter a name.'
  if (n === '.' || n === '..') return 'This name is not allowed.'
  if (/[/\\]/.test(n)) return 'A name cannot contain / or \\.'
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(n)) return 'A name cannot contain control characters.'
  if (new TextEncoder().encode(n).length > 255) return 'This name is too long (255 bytes at most).'
  return null
}

async function submit(): Promise<void> {
  if (busy.value) return
  const n = name.value.trim()
  const problem = validate(n)
  if (problem) {
    error.value = problem
    return
  }
  if (n === props.initial) {
    emit('close')
    return
  }
  busy.value = true
  error.value = null
  try {
    await props.action(n)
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
    <form id="name-form" class="form" novalidate @submit.prevent="submit">
      <div v-if="error" class="alert alert-error" role="alert">{{ error }}</div>
      <div class="field">
        <label for="name-input">{{ label }}</label>
        <input
          id="name-input"
          ref="input"
          v-model="name"
          class="input"
          :class="{ 'is-invalid': error !== null }"
          type="text"
          autocomplete="off"
          spellcheck="false"
        />
      </div>
    </form>
    <template #footer>
      <button type="button" class="btn" @click="emit('close')">Cancel</button>
      <button type="submit" form="name-form" class="btn btn-primary" :disabled="busy">
        {{ busy ? 'Working…' : confirm }}
      </button>
    </template>
  </AppDialog>
</template>

<style scoped>
.form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
