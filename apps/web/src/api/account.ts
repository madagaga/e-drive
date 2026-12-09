import { request } from './client'
import type { AccountSession, SetupFinishResponse, TotpEnrolStart } from './types'
import type { Reauth } from '../lib/account'

// A wrong password or code answers 401 `invalid credentials` (not `unauthenticated`), so the
// session-expiry handler is not triggered; `noSessionExpiry` documents that.

export function changePassword(auth: Reauth, newPassword: string): Promise<{ revoked_sessions: number }> {
  return request('/api/account/password', {
    method: 'POST',
    json: { ...auth, new_password: newPassword },
    noSessionExpiry: true,
  })
}

export function getRecoveryCodeCount(signal?: AbortSignal): Promise<{ unused: number }> {
  return request('/api/account/recovery-codes', signal ? { signal } : {})
}

export function regenerateRecoveryCodes(auth: Reauth): Promise<SetupFinishResponse> {
  return request('/api/account/recovery-codes', { method: 'POST', json: auth, noSessionExpiry: true })
}

export function startTotpEnrolment(auth: Reauth): Promise<TotpEnrolStart> {
  return request('/api/account/totp/start', { method: 'POST', json: auth, noSessionExpiry: true })
}

export function confirmTotpEnrolment(enrolId: string, totpCode: string): Promise<void> {
  return request('/api/account/totp/confirm', {
    method: 'POST',
    json: { enrol_id: enrolId, totp_code: totpCode },
    noSessionExpiry: true,
  })
}

export async function listAccountSessions(signal?: AbortSignal): Promise<AccountSession[]> {
  const res = await request<{ items: AccountSession[] }>('/api/account/sessions', signal ? { signal } : {})
  return res.items
}

export function revokeAccountSession(id: string): Promise<void> {
  return request(`/api/account/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export function revokeOtherSessions(): Promise<{ revoked_sessions: number }> {
  return request('/api/account/sessions?others=1', { method: 'DELETE' })
}
