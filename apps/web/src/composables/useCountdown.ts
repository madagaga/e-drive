import { computed, onBeforeUnmount, ref } from 'vue'

/** Countdown in whole seconds, used for the login lockout (429 Retry-After). */
export function useCountdown() {
  const remaining = ref(0)
  let timer: ReturnType<typeof setInterval> | null = null
  let endsAt = 0

  function stop(): void {
    if (timer !== null) clearInterval(timer)
    timer = null
  }

  function start(seconds: number): void {
    stop()
    endsAt = Date.now() + seconds * 1000
    remaining.value = Math.ceil(seconds)
    timer = setInterval(() => {
      remaining.value = Math.max(0, Math.ceil((endsAt - Date.now()) / 1000))
      if (remaining.value === 0) stop()
    }, 250)
  }

  onBeforeUnmount(stop)
  return { remaining, active: computed(() => remaining.value > 0), start, stop }
}
