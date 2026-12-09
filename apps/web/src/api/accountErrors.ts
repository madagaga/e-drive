import { ApiError, describeError } from './client'

/** Message for a failed sensitive account action (429 is handled by the lockout countdown). */
export function describeAccountError(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.status === 401 && e.error === 'invalid credentials') {
      return 'The password or the code is wrong. A code works only once: wait for the next one and try again.'
    }
    if (e.status === 400 && e.error) return e.error.charAt(0).toUpperCase() + e.error.slice(1) + '.'
    if (e.status === 404 && e.error) return 'This step expired. Start again.'
  }
  return describeError(e)
}
