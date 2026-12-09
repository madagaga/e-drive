<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { t } from '../i18n/shell'
import Icon from './Icon.vue'

// Modal dialog on top of the native <dialog> element: focus trap, Escape and inert
// background come from the browser. Mount it with v-if; it opens itself.
defineProps<{ title: string; busy?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const el = ref<HTMLDialogElement | null>(null)
const titleId = `dlg-${Math.random().toString(36).slice(2, 9)}`

onMounted(() => {
  const d = el.value
  if (d && !d.open) d.showModal()
})

function onCancel(e: Event): void {
  // Escape: let the parent decide (it unmounts us).
  e.preventDefault()
  emit('close')
}

function onBackdropClick(e: MouseEvent): void {
  if (e.target === el.value) emit('close')
}
</script>

<template>
  <dialog
    ref="el"
    class="dialog"
    :aria-labelledby="titleId"
    :aria-busy="busy ? 'true' : undefined"
    @cancel="onCancel"
    @click="onBackdropClick"
  >
    <div class="box">
      <header class="head">
        <h2 :id="titleId">{{ title }}</h2>
        <button type="button" class="icon-btn" :aria-label="t('dialog.close')" @click="emit('close')">
          <Icon name="x" />
        </button>
      </header>
      <div class="body"><slot /></div>
      <footer v-if="$slots.footer" class="foot"><slot name="footer" /></footer>
    </div>
  </dialog>
</template>

<style scoped>
.dialog {
  width: min(480px, calc(100vw - 32px));
  max-height: calc(100vh - 32px);
  padding: 0;
  overflow-x: hidden;
  border: none;
  border-radius: var(--radius-xl);
  background: var(--color-surface);
  color: var(--color-text);
  box-shadow: var(--shadow-2);
}
.dialog::backdrop {
  background: var(--color-scrim);
}
.box {
  display: flex;
  flex-direction: column;
  max-height: calc(100vh - 32px);
}
.head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 16px 8px 24px;
}
.head h2 {
  /* Long file names must wrap: otherwise the dialog grows wider than its box and scrolls sideways. */
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: var(--font-display);
  font-size: 18px;
  font-weight: 600;
}
.body {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 8px 24px 16px;
  overflow: auto;
}
.foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 24px 20px;
}
</style>
