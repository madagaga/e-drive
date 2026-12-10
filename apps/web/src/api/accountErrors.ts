import { t } from '../i18n/settings'
import { ApiError, describeError } from './client'

/** Message for a failed sensitive account action (429 is handled by the lockout countdown). */
export function describeAccountError(e: unknown): string {
  if (e instanceof ApiError) {
    if (e.status === 401 && e.error === 'invalid credentials') {
      return t('accountError.invalid')
    }
    // The text of a 400 comes from the server and is shown as it is.
    if (e.status === 400 && e.error) return e.error.charAt(0).toUpperCase() + e.error.slice(1) + '.'
    if (e.status === 404 && e.error) return t('accountError.expired')
  }
  return describeError(e)
}
