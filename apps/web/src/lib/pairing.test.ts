import { describe, expect, it } from 'vitest'
import { formatCountdown, isOpenPhase, phaseOf, secondsLeft } from './pairing'

const NOW = Date.parse('2026-01-01T10:00:00Z')
const later = '2026-01-01T10:04:30Z'
const past = '2026-01-01T09:59:59Z'

describe('secondsLeft', () => {
  it('rounds up and never goes below zero', () => {
    expect(secondsLeft(later, NOW)).toBe(270)
    expect(secondsLeft('2026-01-01T10:00:00.400Z', NOW)).toBe(1)
    expect(secondsLeft(past, NOW)).toBe(0)
    expect(secondsLeft('garbage', NOW)).toBe(0)
  })
})

describe('formatCountdown', () => {
  it('shows minutes and padded seconds', () => {
    expect(formatCountdown(270)).toBe('4:30')
    expect(formatCountdown(65)).toBe('1:05')
    expect(formatCountdown(0)).toBe('0:00')
    expect(formatCountdown(-3)).toBe('0:00')
  })
})

describe('phaseOf', () => {
  it('is loading until the server answered', () => {
    expect(phaseOf(null, NOW)).toBe('loading')
  })

  it('follows the state of the pairing', () => {
    expect(phaseOf({ state: 'pending', expires_at: later }, NOW)).toBe('waiting')
    expect(phaseOf({ state: 'claimed', expires_at: later }, NOW)).toBe('claimed')
    expect(phaseOf({ state: 'approved', expires_at: later }, NOW)).toBe('approved')
    expect(phaseOf({ state: 'denied', expires_at: later }, NOW)).toBe('denied')
    expect(phaseOf({ state: 'expired', expires_at: later }, NOW)).toBe('expired')
  })

  it('expires an undecided pairing locally when its time is up', () => {
    expect(phaseOf({ state: 'pending', expires_at: past }, NOW)).toBe('expired')
    expect(phaseOf({ state: 'claimed', expires_at: past }, NOW)).toBe('expired')
  })

  it('keeps a decision that was taken in time', () => {
    expect(phaseOf({ state: 'approved', expires_at: past }, NOW)).toBe('approved')
    expect(phaseOf({ state: 'denied', expires_at: past }, NOW)).toBe('denied')
  })
})

describe('isOpenPhase', () => {
  it('polls only while the pairing can still change', () => {
    expect(isOpenPhase('waiting')).toBe(true)
    expect(isOpenPhase('claimed')).toBe(true)
    for (const p of ['loading', 'approved', 'denied', 'expired', 'error'] as const) expect(isOpenPhase(p)).toBe(false)
  })
})
