<script setup lang="ts">
import { computed, inject } from 'vue'
import type { PhotoMonthCount } from '../api/types'
import { t } from '../i18n/photos'
import { monthShort, scrubEntries, sectionAtTop, type ScrubEntry } from '../lib/photoLayout'
import { photosStateKey } from './photosState'

// The date rail on the right: years, and the months of the year being looked at. Pressing an entry or
// dragging along the rail jumps to that month.

const props = defineProps<{ months: readonly PhotoMonthCount[] }>()
const emit = defineEmits<{ jump: [year: number, month: number] }>()

const state = inject(photosStateKey)

// Year and month of the section at the top of the viewport. A jump scrolls to the month separator, which sits above
// the first day header: sectionAtTop counts the separator as part of its section.
const active = computed<{ year: number; month: number } | null>(() => {
  if (!state) return null
  const l = state.layout.value
  const s = l.sections[sectionAtTop(l, state.scrollTop.value)]
  return s ? { year: s.year, month: s.month } : null
})// Only the year being viewed is expanded; the value changes a few times per scroll, not per frame.
const activeYear = computed(() => active.value?.year ?? props.months[0]?.year ?? null)
const entries = computed(() => scrubEntries(props.months, activeYear.value))

function isActive(e: ScrubEntry): boolean {
  const a = active.value
  if (!a) return false
  return e.kind === 'year' ? false : e.year === a.year && e.month === a.month
}

let dragging = false
let lastKey = ''

function entryAt(x: number, y: number): ScrubEntry | null {
  const el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-year]')
  if (!el) return null
  return entries.value.find((e) => e.kind === el.dataset.kind && e.year === Number(el.dataset.year) && e.month === Number(el.dataset.month)) ?? null
}

function go(e: ScrubEntry): void {
  const key = `${e.kind}:${e.year}-${e.month}`
  if (key === lastKey) return
  lastKey = key
  emit('jump', e.year, e.month)
}

function onDown(ev: PointerEvent): void {
  if (ev.button !== 0) return
  const e = entryAt(ev.clientX, ev.clientY)
  if (!e) return
  dragging = true
  lastKey = ''
  ;(ev.currentTarget as HTMLElement).setPointerCapture(ev.pointerId)
  go(e)
}
function onMove(ev: PointerEvent): void {
  if (!dragging) return
  const e = entryAt(ev.clientX, ev.clientY)
  if (e) go(e)
}
function onUp(ev: PointerEvent): void {
  dragging = false
  const t = ev.currentTarget as HTMLElement
  if (t.hasPointerCapture(ev.pointerId)) t.releasePointerCapture(ev.pointerId)
}
// Enter or Space on a focused entry (a keyboard "click" has no pointer: detail is 0).
function onKey(ev: MouseEvent, e: ScrubEntry): void {
  if (ev.detail !== 0) return
  lastKey = ''
  go(e)
}
</script>

<template>
  <nav v-if="months.length > 0" class="rail" :aria-label="t('scrubber.jump')">
    <div class="track" @pointerdown="onDown" @pointermove="onMove" @pointerup="onUp" @pointercancel="onUp">
      <button
        v-for="e in entries"
        :key="`${e.kind}:${e.year}-${e.month}`"
        type="button"
        class="entry"
        :class="[e.kind, { on: isActive(e) || (e.kind === 'year' && e.year === activeYear) }]"
        :data-kind="e.kind"
        :data-year="e.year"
        :data-month="e.month"
        :aria-current="isActive(e) ? 'true' : undefined"
        :title="t('photos.items', { count: e.count })"
        @click="onKey($event, e)"
      >
        {{ e.kind === 'year' ? e.year : monthShort(e.month) }}
      </button>
    </div>
  </nav>
</template>

<style scoped>
.rail {
  flex: none;
  width: 64px;
  overflow-y: auto;
  border-left: 1px solid var(--color-border-subtle);
  padding: 12px 0;
  scrollbar-width: none;
}
.track {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  touch-action: none;
  user-select: none;
}
.entry {
  width: 52px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-muted);
  font-size: 11px;
  cursor: pointer;
}
.entry.year {
  height: 26px;
  color: var(--color-text);
  font-weight: 700;
}
.entry.month {
  font-weight: 500;
}
.entry:hover {
  background: var(--color-hover);
}
.entry.month.on {
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-weight: 700;
}
@media (max-width: 640px) {
  .rail {
    width: 48px;
  }
  .entry {
    width: 40px;
  }
}
</style>
