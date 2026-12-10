<script setup lang="ts">
import { computed, ref } from 'vue'
import { t } from '../i18n/auth'

// Six single-digit boxes behaving as one field: typing advances, Backspace goes back,
// pasting a code fills all the boxes.
const props = withDefaults(defineProps<{ modelValue: string; invalid?: boolean; disabled?: boolean; length?: number }>(), {
  invalid: false,
  disabled: false,
  length: 6,
})
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const boxes = ref<HTMLInputElement[]>([])
const digits = computed(() => Array.from({ length: props.length }, (_, i) => props.modelValue[i] ?? ''))

function setBox(el: unknown, i: number): void {
  if (el instanceof HTMLInputElement) boxes.value[i] = el
}

function focusBox(i: number): void {
  const b = boxes.value[Math.max(0, Math.min(i, props.length - 1))]
  b?.focus()
  b?.select()
}

function commit(next: string): void {
  emit('update:modelValue', next.replace(/\D/g, '').slice(0, props.length))
}

function onInput(e: Event, i: number): void {
  const input = e.target as HTMLInputElement
  const typed = input.value.replace(/\D/g, '')
  const cur = props.modelValue.padEnd(props.length, ' ').split('')
  if (typed === '') {
    cur[i] = ' '
    commit(cur.join('').replace(/ +$/, '').replace(/ /g, ''))
    input.value = ''
    return
  }
  // Several characters at once (autofill, fast typing): spread them over the next boxes.
  for (let k = 0; k < typed.length && i + k < props.length; k++) cur[i + k] = typed[k] as string
  const next = cur.join('').replace(/ /g, '')
  commit(next)
  input.value = next[i] ?? ''
  focusBox(Math.min(i + typed.length, props.length - 1))
}

function onKeydown(e: KeyboardEvent, i: number): void {
  if (e.key === 'Backspace' && (digits.value[i] ?? '') === '' && i > 0) {
    e.preventDefault()
    commit(props.modelValue.slice(0, i - 1))
    focusBox(i - 1)
  } else if (e.key === 'ArrowLeft' && i > 0) {
    e.preventDefault()
    focusBox(i - 1)
  } else if (e.key === 'ArrowRight' && i < props.length - 1) {
    e.preventDefault()
    focusBox(i + 1)
  }
}

function onPaste(e: ClipboardEvent): void {
  const text = e.clipboardData?.getData('text') ?? ''
  const d = text.replace(/\D/g, '')
  if (d === '') return
  e.preventDefault()
  commit(d)
  focusBox(Math.min(d.length, props.length - 1))
}

defineExpose({ focus: () => focusBox(props.modelValue.length) })
</script>

<template>
  <fieldset class="code" :disabled="disabled">
    <legend class="visually-hidden">{{ t('code.legend', { length }) }}</legend>
    <input
      v-for="(d, i) in digits"
      :key="i"
      :ref="(el) => setBox(el, i)"
      class="box"
      :class="{ invalid }"
      :aria-invalid="invalid ? 'true' : undefined"
      type="text"
      inputmode="numeric"
      :name="i === 0 ? 'otp' : undefined"
      :autocomplete="i === 0 ? 'one-time-code' : 'off'"
      :maxlength="length"
      :value="d"
      :aria-label="t('code.digit', { n: i + 1 })"
      @input="onInput($event, i)"
      @keydown="onKeydown($event, i)"
      @paste="onPaste"
      @focus="($event.target as HTMLInputElement).select()"
    />
  </fieldset>
</template>

<style scoped>
.code {
  display: flex;
  gap: 8px;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: none;
}
.box {
  flex: 1 1 0;
  min-width: 0;
  height: 60px;
  border: 1px solid var(--color-border-input);
  border-radius: var(--radius-input);
  background: var(--color-surface);
  font: 600 24px var(--font-display);
  text-align: center;
}
.box:focus-visible {
  outline: none;
  border: 2px solid var(--color-accent);
}
.box.invalid {
  border: 2px solid var(--color-danger);
}
</style>
