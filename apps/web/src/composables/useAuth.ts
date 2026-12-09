import { readonly, ref } from 'vue'
import { getAuthState, logout as apiLogout } from '../api/auth'
import { setUnauthenticatedHandler } from '../api/client'

export type AuthStatus = 'loading' | 'setup' | 'anonymous' | 'authenticated' | 'unreachable'

const status = ref<AuthStatus>('loading')
/** Path to go back to after signing in again (session expired while browsing). */
const returnTo = ref<string | null>(null)

export async function refreshAuth(): Promise<void> {
  try {
    const s = await getAuthState()
    status.value = s.setup_required ? 'setup' : s.authenticated ? 'authenticated' : 'anonymous'
  } catch {
    status.value = 'unreachable'
  }
}

export function markAuthenticated(): void {
  status.value = 'authenticated'
}

export async function signOut(): Promise<void> {
  try {
    await apiLogout()
  } catch {
    // The cookie may already be invalid: leave the session either way.
  }
  returnTo.value = null
  status.value = 'anonymous'
}

/** Called by the API layer when the session expired while using the app. */
export function handleSessionExpired(currentPath: string): void {
  if (status.value !== 'authenticated') return
  returnTo.value = currentPath
  status.value = 'anonymous'
}

export function takeReturnTo(): string | null {
  const v = returnTo.value
  returnTo.value = null
  return v
}

export function installSessionExpiry(getPath: () => string): void {
  setUnauthenticatedHandler(() => handleSessionExpired(getPath()))
}

export function useAuth() {
  return { status: readonly(status), refreshAuth, markAuthenticated, signOut, takeReturnTo }
}
