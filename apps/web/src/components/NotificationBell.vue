<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { AppNotification } from '../api/notifications'
import {
  dismissNotification,
  loadMoreNotifications,
  openNotification,
  readAllNotifications,
  refreshNotifications,
  useNotifications,
} from '../composables/useNotifications'
import { t } from '../i18n/shell'
import { badgeLabel, bellLabel, groupByDay, notificationBody, notificationTitle, relativeTime } from '../lib/notifications'
import { useRoute } from '../router/useRoute'
import Icon from './Icon.vue'
import type { IconName } from './icons'

const { items, unread, hasMore, loaded, failed } = useNotifications()
const { path } = useRoute()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const button = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)
// The relative times follow the clock while the panel is open.
const now = ref(Date.now())
let clock: ReturnType<typeof setInterval> | undefined

const label = computed(() => bellLabel(unread.value))
const badge = computed(() => badgeLabel(unread.value))
const groups = computed(() => groupByDay(items.value, now.value))

const ICONS: Record<AppNotification['severity'], IconName> = { info: 'info', warning: 'warning', error: 'alert' }
const SEVERITY_KEYS = { info: 'notif.severity.info', warning: 'notif.severity.warning', error: 'notif.severity.error' } as const

async function show(): Promise<void> {
  open.value = true
  now.value = Date.now()
  void refreshNotifications()
  await nextTick()
  // The first notification, else the panel itself: the keyboard lands inside, Tab walks the list.
  const first = panel.value?.querySelector<HTMLElement>('.main')
  ;(first ?? panel.value)?.focus()
}

function hide(restoreFocus: boolean): void {
  if (!open.value) return
  open.value = false
  if (restoreFocus) void nextTick(() => button.value?.focus())
}

function toggle(): void {
  if (open.value) hide(true)
  else void show()
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    hide(true)
    return
  }
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
  const mains = Array.from(panel.value?.querySelectorAll<HTMLElement>('.main') ?? [])
  if (mains.length === 0) return
  const i = mains.indexOf(document.activeElement as HTMLElement)
  const next = e.key === 'ArrowDown' ? (i + 1) % mains.length : (i - 1 + mains.length) % mains.length
  mains[i < 0 ? 0 : next]?.focus()
  e.preventDefault()
}

function onFocusOut(e: FocusEvent): void {
  const to = e.relatedTarget as Node | null
  if (to && root.value && !root.value.contains(to)) hide(false)
}

function onOutside(e: Event): void {
  if (root.value && !root.value.contains(e.target as Node)) hide(false)
}

watch(open, (o) => {
  if (o) {
    document.addEventListener('pointerdown', onOutside, true)
    clock = setInterval(() => (now.value = Date.now()), 30_000)
  } else {
    document.removeEventListener('pointerdown', onOutside, true)
    if (clock !== undefined) clearInterval(clock)
    clock = undefined
  }
})

// Following a link (or any other navigation) closes the panel.
watch(path, () => hide(false))

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', onOutside, true)
  if (clock !== undefined) clearInterval(clock)
})

async function follow(n: AppNotification): Promise<void> {
  hide(false)
  await openNotification(n)
}

async function dismiss(n: AppNotification, e: MouseEvent): Promise<void> {
  // Keep the keyboard where it was: on a neighbour, else the panel.
  const li = (e.currentTarget as HTMLElement).closest('li')
  const sibling = (li?.nextElementSibling ?? li?.previousElementSibling)?.querySelector<HTMLElement>('.main')
  await dismissNotification(n)
  await nextTick()
  ;(sibling && sibling.isConnected ? sibling : (panel.value?.querySelector<HTMLElement>('.main') ?? panel.value))?.focus()
}
</script>

<template>
  <div ref="root" class="bell" @keydown="onKeydown" @focusout="onFocusOut">
    <button
      ref="button"
      type="button"
      class="icon-btn round trigger"
      aria-haspopup="dialog"
      :aria-expanded="open"
      aria-controls="notification-panel"
      :aria-label="label"
      @click="toggle"
    >
      <Icon name="bell" :size="20" />
      <span v-if="badge" class="badge" aria-hidden="true">{{ badge }}</span>
    </button>

    <section v-if="open" id="notification-panel" ref="panel" class="panel" role="dialog" :aria-label="t('notif.title')" tabindex="-1">
      <header class="head">
        <h2>{{ t('notif.title') }}</h2>
        <button type="button" class="link" :disabled="unread === 0" @click="readAllNotifications()">{{ t('notif.markAllRead') }}</button>
      </header>

      <div class="body">
        <p v-if="!loaded && !failed" class="empty" role="status">{{ t('notif.loading') }}</p>
        <p v-else-if="!loaded && failed" class="empty" role="alert">{{ t('notif.failed') }}</p>
        <div v-else-if="items.length === 0" class="empty" role="status">
          <Icon name="bell" :size="28" />
          <strong>{{ t('notif.emptyTitle') }}</strong>
          <span>{{ t('notif.emptyText') }}</span>
        </div>
        <template v-else>
          <section v-for="g in groups" :key="g.label" class="group" :aria-label="g.label">
            <h3>{{ g.label }}</h3>
            <ul>
              <li v-for="n in g.items" :key="n.id" class="item" :class="[`s-${n.severity}`, { unread: n.read_at === null }]">
                <button type="button" class="main" @click="follow(n)">
                  <span class="sev"><Icon :name="ICONS[n.severity]" :size="18" /></span>
                  <span class="text">
                    <span class="title">
                      <span v-if="n.read_at === null" class="dot" aria-hidden="true" />
                      <span class="sr-only">{{ t(n.read_at === null ? 'notif.srUnread' : 'notif.srRead', { severity: t(SEVERITY_KEYS[n.severity]) }) }}</span>{{ notificationTitle(n) }}
                    </span>
                    <span v-if="notificationBody(n)" class="msg">{{ notificationBody(n) }}</span>
                    <time class="when" :datetime="n.created_at">{{ relativeTime(n.created_at, now) }}</time>
                  </span>
                </button>
                <button type="button" class="x" :aria-label="t('notif.dismiss', { title: notificationTitle(n) })" @click="dismiss(n, $event)">
                  <Icon name="x" :size="16" />
                </button>
              </li>
            </ul>
          </section>
          <button v-if="hasMore()" type="button" class="more" @click="loadMoreNotifications()">{{ t('notif.showOlder') }}</button>
        </template>
      </div>
    </section>
  </div>
</template>

<style scoped>
.bell {
  position: relative;
}
.trigger {
  position: relative;
}
.round {
  width: 44px;
  height: 44px;
  border-radius: 50%;
}
.badge {
  position: absolute;
  top: 4px;
  right: 2px;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 9px;
  background: var(--color-danger);
  color: var(--color-danger-contrast);
  font: 700 11px/18px var(--font-sans);
  text-align: center;
}
.panel {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 100;
  display: flex;
  flex-direction: column;
  width: 380px;
  max-height: min(560px, calc(100vh - 90px));
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  background: var(--color-surface);
  box-shadow: var(--shadow-1), 0 12px 32px rgb(20 20 20 / 16%);
}
.panel:focus {
  outline: none;
}
.head {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px 8px 16px;
}
.head h2 {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}
.link {
  padding: 6px 8px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-accent-text);
  font-size: 13px;
  font-weight: 600;
}
.link:hover:not(:disabled) {
  background: var(--color-hover);
}
.link:disabled {
  color: var(--color-text-muted);
  opacity: 0.6;
}
.body {
  flex: 1;
  min-height: 0;
  padding: 0 6px 8px;
  overflow-y: auto;
}
.group h3 {
  margin: 8px 10px 4px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 600;
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.item {
  display: flex;
  align-items: flex-start;
  border-radius: var(--radius);
}
.item:hover {
  background: var(--color-hover);
}
.main {
  display: flex;
  flex: 1;
  gap: 10px;
  min-width: 0;
  padding: 10px 4px 10px 10px;
  border: none;
  border-radius: var(--radius);
  background: transparent;
  text-align: left;
}
.main:focus-visible,
.x:focus-visible,
.link:focus-visible,
.more:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--color-accent);
}
.sev {
  display: grid;
  flex: none;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: var(--color-info-soft);
  color: var(--color-info-text);
}
.s-warning .sev {
  background: var(--color-warn-soft);
  color: var(--color-warn-text);
}
.s-error .sev {
  background: var(--color-danger-soft);
  color: var(--color-danger-text);
}
.text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.title {
  font-size: 13px;
  line-height: 18px;
}
.unread .title {
  font-weight: 600;
}
.dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  margin-right: 6px;
  border-radius: 50%;
  background: var(--color-accent);
  vertical-align: middle;
}
.msg {
  display: -webkit-box;
  overflow: hidden;
  color: var(--color-text-2);
  font-size: 12px;
  line-height: 17px;
  overflow-wrap: anywhere;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  line-clamp: 3;
}
.when {
  color: var(--color-text-muted);
  font-size: 11px;
}
.x {
  display: grid;
  flex: none;
  place-items: center;
  width: 32px;
  height: 32px;
  margin: 8px 6px 0 0;
  border: none;
  border-radius: 50%;
  background: transparent;
  color: var(--color-text-muted);
}
.x:hover {
  background: var(--color-surface-3);
  color: var(--color-text);
}
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  margin: 0;
  padding: 36px 24px;
  color: var(--color-text-muted);
  font-size: 13px;
  text-align: center;
}
.empty strong {
  color: var(--color-text);
  font-size: 14px;
}
.more {
  display: block;
  width: 100%;
  padding: 10px;
  border: none;
  border-radius: var(--radius);
  background: transparent;
  color: var(--color-accent-text);
  font-size: 13px;
  font-weight: 600;
}
.more:hover {
  background: var(--color-hover);
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

@media (max-width: 520px) {
  .bell {
    position: static;
  }
  .panel {
    position: fixed;
    top: 60px;
    right: 8px;
    left: 8px;
    width: auto;
    max-height: calc(100vh - 76px);
  }
}
</style>
