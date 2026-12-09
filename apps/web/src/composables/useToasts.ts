import { readonly, ref } from 'vue'

export type ToastKind = 'info' | 'success' | 'error'

export interface Toast {
  id: number
  kind: ToastKind
  message: string
  action?: { label: string; run: () => void | Promise<void> }
}

const toasts = ref<Toast[]>([])
const timers = new Map<number, ReturnType<typeof setTimeout>>()
const timeouts = new Map<number, number>()
let seq = 0

export function dismissToast(id: number): void {
  const t = timers.get(id)
  if (t !== undefined) clearTimeout(t)
  timers.delete(id)
  timeouts.delete(id)
  toasts.value = toasts.value.filter((x) => x.id !== id)
}

export interface ToastOptions {
  kind?: ToastKind
  action?: Toast['action']
  /** Milliseconds before auto-dismissal (default 5 s, 8 s for errors, 10 s with an action; 0 = sticky). */
  timeout?: number
}

export function pushToast(message: string, opts: ToastOptions = {}): number {
  const id = ++seq
  const toast: Toast = { id, kind: opts.kind ?? 'info', message }
  if (opts.action) toast.action = opts.action
  toasts.value = [...toasts.value, toast]
  const timeout = opts.timeout ?? (opts.kind === 'error' ? 8000 : opts.action ? 10_000 : 5000)
  if (timeout > 0) {
    timeouts.set(id, timeout)
    timers.set(id, setTimeout(() => dismissToast(id), timeout))
  }
  return id
}

/** Stops the auto-dismissal while the pointer or the keyboard is on the toasts (WCAG 2.2.1: time to read and act). */
export function holdToasts(): void {
  for (const t of timers.values()) clearTimeout(t)
  timers.clear()
}

/** Starts the auto-dismissal again, with the full delay, for every toast that has one. */
export function releaseToasts(): void {
  for (const [id, ms] of timeouts) {
    if (!timers.has(id)) timers.set(id, setTimeout(() => dismissToast(id), ms))
  }
}

export function useToasts() {
  return { toasts: readonly(toasts), pushToast, dismissToast, holdToasts, releaseToasts }
}
