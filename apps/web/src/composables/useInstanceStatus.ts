import { computed, readonly, ref } from 'vue'
import { getStorage, listAlerts, type Alert } from '../api/settings'

// What the sidebar shows about the instance: the alerts (a dot on the Settings entry) and the storage gauge.
// Both are cheap on the server (no walk of the state directory) and change slowly: they are read when the user
// signs in, every few minutes, and after the actions that change them.

const alerts = ref<Alert[]>([])
const gauge = ref<{ used: number; total: number } | null>(null)

/** How often the status is read again while the app is open. */
const POLL_MS = 5 * 60_000

let timer: ReturnType<typeof setInterval> | null = null
let seq = 0

export async function refreshInstanceStatus(): Promise<void> {
  const mine = ++seq
  const [a, s] = await Promise.allSettled([listAlerts(), getStorage(false)])
  if (mine !== seq) return
  // A failure keeps the previous value: the dot and the gauge are not worth an error message.
  if (a.status === 'fulfilled') alerts.value = a.value
  if (s.status === 'fulfilled') gauge.value = { used: s.value.used_bytes, total: s.value.total_bytes }
}

/** Sets the alerts from a report that already has them (the System tab). */
export function setAlerts(list: Alert[]): void {
  alerts.value = list
}

export function installInstanceStatus(): void {
  if (timer !== null) return
  void refreshInstanceStatus()
  timer = setInterval(() => void refreshInstanceStatus(), POLL_MS)
}

export function stopInstanceStatus(): void {
  if (timer !== null) clearInterval(timer)
  timer = null
  seq++
  alerts.value = []
  gauge.value = null
}

export function useInstanceStatus() {
  return {
    alerts: readonly(alerts),
    gauge: readonly(gauge),
    hasAlerts: computed(() => alerts.value.length > 0),
    refreshInstanceStatus,
  }
}
