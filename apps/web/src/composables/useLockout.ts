import { ApiError } from '../api/client'
import { useCountdown } from './useCountdown'

/** Lockout countdown for forms whose failures are rate limited (429 + Retry-After). */
export function useLockout() {
  const countdown = useCountdown()

  /** Starts the countdown when `e` is a 429 and returns true; false for any other error. */
  function handle(e: unknown): boolean {
    if (e instanceof ApiError && e.status === 429) {
      countdown.start(e.retryAfter ?? 60)
      return true
    }
    return false
  }

  return { ...countdown, handle }
}
