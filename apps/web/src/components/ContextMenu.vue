<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import type { OpenMenu } from '../composables/useMenu'
import Icon from './Icon.vue'

const props = defineProps<{ menu: OpenMenu }>()
const emit = defineEmits<{ close: [] }>()

const el = ref<HTMLElement | null>(null)
const pos = ref({ left: props.menu.x, top: props.menu.y })

function itemButtons(): HTMLButtonElement[] {
  return el.value ? Array.from(el.value.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')) : []
}

function close(restoreFocus: boolean): void {
  emit('close')
  if (restoreFocus) props.menu.returnFocus?.focus()
}

function select(id: string): void {
  emit('close')
  props.menu.returnFocus?.focus()
  props.menu.onSelect(id)
}

function onKeydown(e: KeyboardEvent): void {
  const btns = itemButtons()
  const i = btns.indexOf(document.activeElement as HTMLButtonElement)
  switch (e.key) {
    case 'ArrowDown':
      btns[(i + 1) % btns.length]?.focus()
      break
    case 'ArrowUp':
      btns[(i - 1 + btns.length) % btns.length]?.focus()
      break
    case 'Home':
      btns[0]?.focus()
      break
    case 'End':
      btns[btns.length - 1]?.focus()
      break
    case 'Escape':
      close(true)
      break
    case 'Tab':
      close(false)
      return
    default:
      return
  }
  e.preventDefault()
  e.stopPropagation()
}

function onOutside(e: Event): void {
  if (el.value && !el.value.contains(e.target as Node)) close(false)
}

onMounted(async () => {
  await nextTick()
  const node = el.value
  if (node) {
    // Keep the menu inside the viewport.
    const r = node.getBoundingClientRect()
    let left = props.menu.alignRight ? props.menu.x - r.width : props.menu.x
    let top = props.menu.y
    left = Math.max(8, Math.min(left, window.innerWidth - r.width - 8))
    if (top + r.height > window.innerHeight - 8) top = Math.max(8, window.innerHeight - r.height - 8)
    pos.value = { left, top }
  }
  const checked = el.value?.querySelector<HTMLButtonElement>('button[aria-checked="true"]:not(:disabled)')
  ;(checked ?? itemButtons()[0])?.focus()
  document.addEventListener('pointerdown', onOutside, true)
  window.addEventListener('blur', onWindowBlur)
  window.addEventListener('resize', onWindowBlur)
})

function onWindowBlur(): void {
  close(false)
}

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onOutside, true)
  window.removeEventListener('blur', onWindowBlur)
  window.removeEventListener('resize', onWindowBlur)
})
</script>

<template>
  <div
    ref="el"
    class="menu"
    role="menu"
    :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
    @keydown="onKeydown"
    @contextmenu.prevent
  >
    <template v-for="item in menu.items" :key="item.id">
      <hr v-if="item.separator" class="sep" role="separator" />
      <button
        type="button"
        class="item"
        :class="{ danger: item.danger }"
        :role="item.checked !== undefined ? 'menuitemradio' : 'menuitem'"
        :aria-checked="item.checked !== undefined ? item.checked : undefined"
        :disabled="item.disabled"
        @click="select(item.id)"
      >
        <span class="lead">
          <Icon v-if="item.icon" :name="item.icon" :size="16" />
        </span>
        <span class="label">{{ item.label }}</span>
        <Icon v-if="item.checked" name="check" :size="16" class="tick" />
        <kbd v-if="item.hint" class="hint">{{ item.hint }}</kbd>
      </button>
    </template>
  </div>
</template>

<style scoped>
.menu {
  position: fixed;
  z-index: 100;
  min-width: 208px;
  padding: 6px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-1), 0 12px 32px rgb(20 20 20 / 16%);
}
.item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 36px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  font-size: 13px;
  text-align: left;
}
.item:hover:not(:disabled),
.item:focus-visible {
  background: var(--color-hover);
  outline: none;
}
.item:focus-visible {
  box-shadow: inset 0 0 0 2px var(--color-accent);
}
.item:disabled {
  color: var(--color-text-muted);
  opacity: 0.6;
}
.item.danger {
  color: var(--color-danger);
}
.lead {
  display: inline-grid;
  width: 16px;
  place-items: center;
}
.label {
  flex: 1;
}
.tick {
  color: var(--color-accent-text);
}
.hint {
  font: 600 11px var(--font-sans);
  color: var(--color-text-muted);
}
.sep {
  height: 1px;
  margin: 6px 4px;
  border: none;
  background: var(--color-border);
}
</style>
