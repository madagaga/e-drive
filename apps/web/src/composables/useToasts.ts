import { computed, readonly, ref } from 'vue'

export type ToastKind = 'info' | 'success' | 'error'

export interface Toast {
  id: number
  kind: ToastKind
  message: string
  key?: string
  action?: { label: string; run: () => void | Promise<void> }
}

/** Toasts on screen at the same time. */
export const MAX_VISIBLE = 3

const toasts = ref<Toast[]>([])
/** Errors first (they wait for a free place rather than being lost), then the latest of the others, in order of arrival. */
const visible = computed<Toast[]>(() => {
  const errors = toasts.value.filter((t) => t.kind === 'error').slice(0, MAX_VISIBLE)
  const others = toasts.value.filter((t) => t.kind !== 'error')
  const room = MAX_VISIBLE - errors.length
  const shown = new Set([...errors, ...(room > 0 ? others.slice(-room) : [])])
  return toasts.value.filter((t) => shown.has(t))
})
const timers = new Map<number, ReturnType<typeof setTimeout>>()
const timeouts = new Map<number, number>()
let held = false
let seq = 0

function stopTimer(id: number): void {
  const t = timers.get(id)
  if (t !== undefined) clearTimeout(t)
  timers.delete(id)
}

/** Starts the time of the toasts on screen: one that waits for a place gets its full time. */
function arm(): void {
  if (held) return
  for (const { id } of visible.value) {
    const ms = timeouts.get(id)
    if (ms !== undefined && !timers.has(id)) timers.set(id, setTimeout(() => dismissToast(id), ms))
  }
}

export function dismissToast(id: number): void {
  stopTimer(id)
  timeouts.delete(id)
  toasts.value = toasts.value.filter((x) => x.id !== id)
  if (toasts.value.length === 0) held = false // nothing is left under the pointer
  arm()
}

export interface ToastOptions {
  kind?: ToastKind
  action?: Toast['action']
  /** Milliseconds before auto-dismissal (default 5 s, 8 s for errors, 10 s with an action; 0 = sticky). */
  timeout?: number
  /** A toast with the same key is replaced, and its time starts again. */
  key?: string
}

export function pushToast(message: string, opts: ToastOptions = {}): number {
  const kind = opts.kind ?? 'info'
  // The same error again (many files failing for one reason) is still one error.
  const same = toasts.value.find((t) => (opts.key !== undefined ? t.key === opts.key : kind === 'error' && !opts.action && t.kind === 'error' && !t.action && t.message === message))
  const id = same?.id ?? ++seq
  const toast: Toast = { id, kind, message }
  if (opts.key !== undefined) toast.key = opts.key
  if (opts.action) toast.action = opts.action
  toasts.value = same ? toasts.value.map((t) => (t.id === id ? toast : t)) : [...toasts.value, toast]
  stopTimer(id)
  timeouts.delete(id)
  const timeout = opts.timeout ?? (kind === 'error' ? 8000 : opts.action ? 10_000 : 5000)
  if (timeout > 0) timeouts.set(id, timeout)
  // Too many: the oldest ones that are not errors go.
  const shown = new Set(visible.value.map((t) => t.id))
  for (const t of toasts.value) if (t.kind !== 'error' && !shown.has(t.id)) dismissToast(t.id)
  arm()
  return id
}

export function isToastOpen(id: number): boolean {
  return toasts.value.some((t) => t.id === id)
}

/** Stops the auto-dismissal while the pointer or the keyboard is on the toasts (WCAG 2.2.1: time to read and act). */
export function holdToasts(): void {
  held = true
  for (const t of timers.values()) clearTimeout(t)
  timers.clear()
}

/** Starts the auto-dismissal again, with the full delay, for every toast that has one. */
export function releaseToasts(): void {
  held = false
  arm()
}

/** One toast for a series of similar actions: it counts them while it is on screen, and its button undoes them all. */
export function createToastSeries<T>(opts: {
  key: string
  kind?: ToastKind
  /** The text for more than one action. */
  many: (count: number) => string
  undo?: { label: string; run: (entries: T[]) => void | Promise<void> }
}) {
  let id = 0
  let entries = new Map<string, T>()
  function show(message: string): void {
    const { undo } = opts
    const list = [...entries.values()]
    id = pushToast(message, { key: opts.key, kind: opts.kind ?? 'success', ...(undo ? { action: { label: undo.label, run: () => undo.run(list) } } : {}) })
  }
  return {
    add(added: ReadonlyArray<readonly [string, T]>, one: string): void {
      if (added.length === 0) return
      if (!isToastOpen(id)) entries = new Map()
      for (const [k, e] of added) entries.set(k, e)
      show(entries.size === 1 ? one : opts.many(entries.size))
    },
    /** An action undone on its own is no longer part of the series. */
    drop(key: string): void {
      if (!entries.delete(key) || !isToastOpen(id)) return
      if (entries.size === 0) dismissToast(id)
      else show(opts.many(entries.size))
    },
  }
}

export function useToasts() {
  return { toasts: readonly(visible), pushToast, dismissToast, holdToasts, releaseToasts }
}
