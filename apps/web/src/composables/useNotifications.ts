import { readonly, ref } from 'vue'
import {
  deleteNotification,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
  type AppNotification,
} from '../api/notifications'
import { t } from '../i18n/shell'
import { findArrivals, isAppLink, notificationBody, notificationTitle, withoutNotification } from '../lib/notifications'
import { navigate } from '../router/useRoute'
import { pushToast } from './useToasts'

// The notification center: the list behind the bell, and the toast when something new arrives. The server has no
// event channel, so the first page is read again every minute while the page is visible, and when it becomes
// visible again.

const POLL_MS = 60_000
const PAGE = 30
/** More arrivals than this at once are summed up in one toast. */
const MAX_TOASTS = 3

const items = ref<AppNotification[]>([])
const unread = ref(0)
const nextBefore = ref<number | null>(null)
const loaded = ref(false)
const failed = ref(false)

let seen: Map<number, string> | null = null
let seq = 0
let timer: ReturnType<typeof setInterval> | undefined

function announce(list: readonly AppNotification[]): void {
  const r = findArrivals(list, seen)
  seen = r.seen
  const shown = r.arrivals.slice(-MAX_TOASTS)
  if (r.arrivals.length > MAX_TOASTS) pushToast(t('notif.more', { count: r.arrivals.length - MAX_TOASTS }))
  for (const n of shown) {
    const link = n.link
    const title = notificationTitle(n)
    const body = notificationBody(n)
    pushToast(body ? `${title}. ${body}` : title, {
      kind: n.severity === 'error' ? 'error' : 'info',
      ...(isAppLink(link) ? { action: { label: t('notif.view'), run: () => void openNotification(n) } } : {}),
    })
  }
}

/** Reads the newest notifications; new ones show a toast (not the very first time: that is the baseline). */
export async function refreshNotifications(): Promise<void> {
  const mine = ++seq
  try {
    const page = await listNotifications({ limit: PAGE })
    if (mine !== seq) return
    announce(page.items)
    items.value = page.items
    unread.value = page.unread
    nextBefore.value = page.next_before
    loaded.value = true
    failed.value = false
  } catch {
    // the bell is not worth an error message; the list shows that it could not be read when it is opened
    if (mine === seq) failed.value = true
  }
}

/** Appends the next page of older notifications. Rejects when the page cannot be read (the caller stops asking). */
export async function loadMoreNotifications(): Promise<void> {
  const before = nextBefore.value
  if (before === null) return
  try {
    const page = await listNotifications({ before, limit: PAGE })
    const known = new Set(items.value.map((n) => n.id))
    items.value = [...items.value, ...page.items.filter((n) => !known.has(n.id))]
    for (const n of page.items) seen?.set(n.id, n.created_at)
    nextBefore.value = page.next_before
    unread.value = page.unread
  } catch (e) {
    failed.value = true
    throw e
  }
}

/** Marks one as read (optimistically). */
export async function readNotification(n: AppNotification): Promise<void> {
  if (n.read_at !== null) return
  const at = new Date().toISOString()
  items.value = items.value.map((x) => (x.id === n.id ? { ...x, read_at: at } : x))
  unread.value = Math.max(0, unread.value - 1)
  try {
    await markNotificationRead(n.id)
  } catch {
    void refreshNotifications()
  }
}

export async function readAllNotifications(): Promise<void> {
  const at = new Date().toISOString()
  items.value = items.value.map((x) => (x.read_at === null ? { ...x, read_at: at } : x))
  unread.value = 0
  try {
    await markAllNotificationsRead()
  } catch {
    void refreshNotifications()
  }
}

export async function dismissNotification(n: AppNotification): Promise<void> {
  const r = withoutNotification(items.value, n.id)
  items.value = r.items
  unread.value = Math.max(0, unread.value - r.unreadDelta)
  seen?.delete(n.id)
  try {
    await deleteNotification(n.id)
  } catch {
    void refreshNotifications()
  }
}

/** Marks it as read and follows its link. */
export async function openNotification(n: AppNotification): Promise<void> {
  void readNotification(n)
  if (isAppLink(n.link)) navigate(n.link)
}

function onVisible(): void {
  if (document.visibilityState === 'visible') void refreshNotifications()
}

/** Starts polling (idempotent); stop it with stopNotifications when the user signs out. */
export function installNotifications(): void {
  if (timer !== undefined) return
  void refreshNotifications()
  timer = setInterval(onVisible, POLL_MS)
  document.addEventListener('visibilitychange', onVisible)
}

export function stopNotifications(): void {
  if (timer !== undefined) clearInterval(timer)
  timer = undefined
  document.removeEventListener('visibilitychange', onVisible)
  seq++
  seen = null
  items.value = []
  unread.value = 0
  nextBefore.value = null
  loaded.value = false
  failed.value = false
}

export function useNotifications() {
  return {
    items: readonly(items),
    unread: readonly(unread),
    hasMore: () => nextBefore.value !== null,
    loaded: readonly(loaded),
    failed: readonly(failed),
  }
}