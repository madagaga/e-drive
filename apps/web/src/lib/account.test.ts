import { describe, expect, it } from 'vitest'
import { buildReauth, canReauth, newPasswordError, passwordFormError } from './account'

describe('buildReauth', () => {
  it('sends 6 digits as a TOTP code, with or without spaces', () => {
    expect(buildReauth('pw', '123456')).toEqual({ password: 'pw', totp_code: '123456' })
    expect(buildReauth('pw', ' 123 456 ')).toEqual({ password: 'pw', totp_code: '123456' })
  })

  it('sends anything else as a recovery code', () => {
    expect(buildReauth('pw', 'ABCD-EFGH-IJKL-MNOP')).toEqual({ password: 'pw', recovery_code: 'ABCD-EFGH-IJKL-MNOP' })
    expect(buildReauth('pw', '1234567')).toEqual({ password: 'pw', recovery_code: '1234567' })
  })
})

describe('canReauth', () => {
  it('needs both fields', () => {
    expect(canReauth('', '123456')).toBe(false)
    expect(canReauth('pw', '  ')).toBe(false)
    expect(canReauth('pw', '123456')).toBe(true)
  })
})

describe('password rules', () => {
  it('only limits the length', () => {
    expect(newPasswordError('')).toBeNull()
    expect(newPasswordError('short')).toMatch(/at least 10/)
    expect(newPasswordError('exactly 10')).toBeNull()
    expect(newPasswordError('x'.repeat(1025))).toMatch(/at most 1024/)
  })

  it('counts characters, not UTF-16 units', () => {
    expect(newPasswordError('😀'.repeat(10))).toBeNull()
  })

  it('reports a mismatching confirmation', () => {
    expect(passwordFormError('long enough pw', '')).toBeNull()
    expect(passwordFormError('long enough pw', 'long enough p')).toMatch(/do not match/)
    expect(passwordFormError('long enough pw', 'long enough pw')).toBeNull()
    expect(passwordFormError('short', 'short')).toMatch(/at least 10/)
  })
})
