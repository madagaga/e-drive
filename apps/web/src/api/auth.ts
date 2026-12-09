import { request } from './client'
import type { AuthState, LoginRequest, SetupFinishResponse, SetupStartResponse } from './types'

export function getAuthState(signal?: AbortSignal): Promise<AuthState> {
  return request<AuthState>('/api/auth/me', { ...(signal ? { signal } : {}), noSessionExpiry: true })
}

export function startSetup(token: string, password: string): Promise<SetupStartResponse> {
  return request<SetupStartResponse>('/api/auth/setup/start', {
    method: 'POST',
    json: { token, password },
    noSessionExpiry: true,
  })
}

export function finishSetup(setupId: string, totpCode: string): Promise<SetupFinishResponse> {
  return request<SetupFinishResponse>('/api/auth/setup/finish', {
    method: 'POST',
    json: { setup_id: setupId, totp_code: totpCode },
    noSessionExpiry: true,
  })
}

export function login(body: LoginRequest): Promise<{ authenticated: boolean }> {
  return request<{ authenticated: boolean }>('/api/auth/login', {
    method: 'POST',
    json: body,
    noSessionExpiry: true,
  })
}

export function logout(): Promise<void> {
  return request<void>('/api/auth/logout', { method: 'POST', noSessionExpiry: true })
}
