// Pure helpers of the settings page.

import { t } from '../i18n/settings'

export const MIN_PASSWORD = 10
export const MAX_PASSWORD = 1024

/** The second factor of a re-authentication: a 6-digit TOTP code or a recovery code. */
export interface Reauth {
  password: string
  totp_code?: string
  recovery_code?: string
}

/** Builds the request fields from the password and the single "code" input (TOTP or recovery code). */
export function buildReauth(password: string, code: string): Reauth {
  const trimmed = code.trim()
  const digits = trimmed.replace(/\s+/g, '')
  if (/^\d{6}$/.test(digits)) return { password, totp_code: digits }
  return { password, recovery_code: trimmed }
}

/** True when both fields are filled in enough to send. */
export function canReauth(password: string, code: string): boolean {
  return password !== '' && code.trim() !== ''
}

/** Same rules as the setup: only a length limit. Returns an error message, or null when valid or still empty. */
export function newPasswordError(pw: string): string | null {
  if (pw === '') return null
  const n = [...pw].length
  if (n < MIN_PASSWORD) return t('password.min', { min: MIN_PASSWORD })
  if (n > MAX_PASSWORD) return t('password.max', { max: MAX_PASSWORD })
  return null
}

/** Why the password change form cannot be submitted yet, or null. */
export function passwordFormError(next: string, confirm: string): string | null {
  const e = newPasswordError(next)
  if (e) return e
  if (confirm !== '' && confirm !== next) return t('password.mismatch')
  return null
}
