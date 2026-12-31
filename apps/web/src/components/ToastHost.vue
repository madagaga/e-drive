<script setup lang="ts">
import { t } from '../i18n/shell'
import { useToasts } from '../composables/useToasts'
import Icon from './Icon.vue'

const { toasts, dismissToast, holdToasts, releaseToasts } = useToasts()

async function runAction(id: number, fn: () => void | Promise<void>): Promise<void> {
  dismissToast(id)
  releaseToasts() // the button that held them is gone
  await fn()
}
</script>

<template>
  <div class="host" role="status" aria-live="polite" aria-atomic="false" @mouseenter="holdToasts" @mouseleave="releaseToasts" @focusin="holdToasts" @focusout="releaseToasts">
    <div v-for="toast in toasts" :key="toast.id" class="toast" :class="`k-${toast.kind}`">
      <span class="msg">{{ toast.message }}</span>
      <button v-if="toast.action" type="button" class="act" @click="runAction(toast.id, toast.action.run)">
        {{ toast.action.label }}
      </button>
      <button type="button" class="x" :aria-label="t('toast.dismiss')" @click="dismissToast(toast.id)">
        <Icon name="x" :size="16" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.host {
  position: fixed;
  left: 50%;
  bottom: 20px;
  z-index: 200;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  transform: translateX(-50%);
  pointer-events: none;
}
.toast {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: min(560px, calc(100vw - 32px));
  padding: 6px 6px 6px 16px;
  border-radius: var(--radius-lg);
  background: var(--color-inverse);
  color: var(--color-inverse-text);
  box-shadow: var(--shadow-2);
  font-size: 13px;
  pointer-events: auto;
}
.k-error {
  background: var(--color-danger);
  color: var(--color-danger-contrast);
}
.msg {
  flex: 1;
  padding: 6px 0;
}
.act {
  height: 32px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: inherit;
  font-weight: 700;
  text-decoration: underline;
}
.x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: inherit;
}
.act:focus-visible,
.x:focus-visible {
  outline: 2px solid currentcolor;
  outline-offset: -2px;
}
.act:hover,
.x:hover {
  background: rgb(127 127 127 / 25%);
}
</style>
