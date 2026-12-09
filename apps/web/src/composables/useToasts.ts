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
let seq = 0

export function dismissToast(id: number): void {
  const t = timers.get(id)
  if (t !== undefined) clearTimeout(t)
  timers.delete(id)
  toasts.value = toasts.value.filter((x) => x.id !== id)
}

export interface ToastOptions {
  kind?: ToastKind
  action?: Toast['action']
  /** Milliseconds before auto-dismissal (default 5 s, 0 = sticky). */
  timeout?: number
}

export function pushToast(message: string, opts: ToastOptions = {}): number {
  const id = ++seq
  const toast: Toast = { id, kind: opts.kind ?? 'info', message }
  if (opts.action) toast.action = opts.action
  toasts.value = [...toasts.value, toast]
  const timeout = opts.timeout ?? (opts.kind === 'error' ? 8000 : 5000)
  if (timeout > 0) timers.set(id, setTimeout(() => dismissToast(id), timeout))
  return id
}

export function useToasts() {
  return { toasts: readonly(toasts), pushToast, dismissToast }
}
