// Logic of the "Add a phone" dialog, kept free of Vue so it can be tested.
import type { DevicePairing } from '../api/types'

/** How often the dialog asks the server where the pairing stands. */
export const POLL_INTERVAL_MS = 2000

/** What the dialog shows. */
export type PairingPhase = 'loading' | 'waiting' | 'claimed' | 'approved' | 'denied' | 'expired' | 'error'

/** Whole seconds left before `expiresAt` (never negative). */
export function secondsLeft(expiresAt: string, now: number): number {
  const ms = Date.parse(expiresAt) - now
  return Number.isFinite(ms) ? Math.max(0, Math.ceil(ms / 1000)) : 0
}

/** "4:05" */
export function formatCountdown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

/**
 * The phase for the last state the server reported. A pairing the owner has not decided yet is expired as soon as its
 * time is up, without waiting for the next poll.
 */
export function phaseOf(p: Pick<DevicePairing, 'state' | 'expires_at'> | null, now: number): PairingPhase {
  if (!p) return 'loading'
  switch (p.state) {
    case 'approved':
      return 'approved'
    case 'denied':
      return 'denied'
    case 'expired':
      return 'expired'
    case 'claimed':
    case 'pending':
      if (secondsLeft(p.expires_at, now) <= 0) return 'expired'
      return p.state === 'claimed' ? 'claimed' : 'waiting'
  }
}

/** Whether the dialog still needs to poll. */
export function isOpenPhase(phase: PairingPhase): boolean {
  return phase === 'waiting' || phase === 'claimed'
}
