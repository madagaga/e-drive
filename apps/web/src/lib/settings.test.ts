import { describe, expect, it } from 'vitest'
import type { Alert } from '../api/settings'
import {
  ACCOUNT_TABS,
  INSTANCE_TABS,
  avatarInitial,
  formatSettingValue,
  formatUptime,
  formatValue,
  gaugePercent,
  isMobileUserAgent,
  isSettingsTab,
  isSpaceRemovable,
  joinValue,
  parseGoDuration,
  securitySummary,
  splitValue,
  usedPercent,
  validateValue,
} from './settings'

describe('tabs', () => {
  it('has the two groups and knows its ids', () => {
    expect(ACCOUNT_TABS.map((t) => t.id)).toEqual(['account', 'security', 'sessions', 'appearance', 'archive'])
    expect(INSTANCE_TABS.map((t) => t.id)).toEqual(['spaces', 'storage', 'backup', 'system', 'parameters', 'activity'])
    expect(isSettingsTab('storage')).toBe(true)
    expect(isSettingsTab('admin')).toBe(false)
  })
})

describe('isSpaceRemovable', () => {
  it('only offers the removal of a space that is offline', () => {
    expect(isSpaceRemovable({ status: 'offline', mounted: false })).toBe(true)
    expect(isSpaceRemovable({ status: 'active', mounted: false })).toBe(true)
    expect(isSpaceRemovable({ status: 'active', mounted: true })).toBe(false)
    expect(isSpaceRemovable({ status: 'suspended', mounted: false })).toBe(false)
    expect(isSpaceRemovable({ status: 'offline', mounted: true })).toBe(true)
  })
})

describe('units', () => {
  it('splits a value into the largest even unit', () => {
    expect(splitValue('bytes', String(20 * 2 ** 30))).toEqual({ amount: '20', unit: 'GiB' })
    expect(splitValue('bytes', String(1536 * 2 ** 20))).toEqual({ amount: '1536', unit: 'MiB' })
    expect(splitValue('seconds', '86400')).toEqual({ amount: '1', unit: 'days' })
    expect(splitValue('seconds', '5400')).toEqual({ amount: '90', unit: 'minutes' })
    expect(splitValue('seconds', '10')).toEqual({ amount: '10', unit: 'seconds' })
    expect(splitValue('seconds', '0')).toEqual({ amount: '0', unit: 'seconds' })
    expect(splitValue('days', '90')).toEqual({ amount: '90', unit: 'days' })
  })

  it('joins an amount and a unit back into an integer', () => {
    expect(joinValue('bytes', '20', 'GiB')).toBe(String(20 * 2 ** 30))
    expect(joinValue('bytes', '1.5', 'GiB')).toBe(String(1.5 * 2 ** 30))
    expect(joinValue('seconds', '2', 'hours')).toBe('7200')
    expect(joinValue('seconds', '0.5', 'seconds')).toBeNull()
    expect(joinValue('days', '30', 'days')).toBe('30')
    expect(joinValue('days', '', 'days')).toBeNull()
    expect(joinValue('days', '-3', 'days')).toBeNull()
    expect(joinValue('days', 'abc', 'days')).toBeNull()
    expect(joinValue('days', '3', 'weeks')).toBeNull()
  })

  it('round-trips split and join', () => {
    for (const [kind, value] of [['bytes', String(7 * 2 ** 30)], ['seconds', '3600'], ['seconds', '90'], ['days', '365']] as const) {
      const { amount, unit } = splitValue(kind, value)
      expect(joinValue(kind, amount, unit)).toBe(value)
    }
  })
})

describe('validateValue', () => {
  const days = { kind: 'days', min: '1', max: '3650', zero_ok: false, label: 'x' } as const
  const interval = { kind: 'seconds', min: '60', max: '31536000', zero_ok: true, label: 'x' } as const

  it('accepts what is in bounds and refuses the rest', () => {
    expect(validateValue(days, '90')).toBeNull()
    expect(validateValue(days, '0')).toMatch(/smallest/)
    expect(validateValue(days, '4000')).toMatch(/largest/)
    expect(validateValue(days, null)).toMatch(/whole number/)
  })

  it('accepts 0 where it means off', () => {
    expect(validateValue(interval, '0')).toBeNull()
    expect(validateValue(interval, '30')).toMatch(/or 0/)
    expect(validateValue(interval, '3600')).toBeNull()
  })
})

describe('formatValue', () => {
  it('writes the values for humans', () => {
    expect(formatValue('bool', 'true')).toBe('On')
    expect(formatValue('bool', 'false')).toBe('Off')
    expect(formatValue('days', '1')).toBe('1 day')
    expect(formatValue('days', '90')).toBe('90 days')
    expect(formatValue('seconds', '0')).toBe('Off')
    expect(formatValue('seconds', '86400')).toBe('1 day')
    expect(formatValue('seconds', '7200')).toBe('2 h')
    expect(formatValue('seconds', '90')).toBe('90 s')
    expect(formatValue('bytes', String(2 ** 30))).toBe('1.0 GB')
  })

  it('says "Forever" for a retention of 0', () => {
    expect(formatSettingValue({ kind: 'seconds', key: 'audit_retention', value: '0' })).toBe('Forever')
    expect(formatSettingValue({ kind: 'seconds', key: 'scan_interval', value: '0' })).toBe('Off')
  })
})

describe('securitySummary', () => {
  const now = Date.parse('2026-12-01T00:00:00Z')
  const base = { recoveryCodes: 8, sessions: 2, passwordChangedAt: '2026-06-01T00:00:00Z', alerts: [] as Alert[] }

  it('is all good when nothing deserves attention', () => {
    expect(securitySummary(base, now)).toEqual({ ok: true, warnings: [] })
  })

  it('warns about recovery codes, sessions, an old password and instance alerts', () => {
    expect(securitySummary({ ...base, recoveryCodes: 0 }, now).warnings[0]).toMatch(/no recovery codes/)
    expect(securitySummary({ ...base, recoveryCodes: 1 }, now).warnings[0]).toMatch(/Only 1 recovery code is left/)
    expect(securitySummary({ ...base, recoveryCodes: 2 }, now).warnings[0]).toMatch(/Only 2 recovery codes are left/)
    expect(securitySummary({ ...base, sessions: 9 }, now).warnings[0]).toMatch(/9 sessions/)
    expect(securitySummary({ ...base, passwordChangedAt: '2025-01-01T00:00:00Z' }, now).warnings[0]).toMatch(/over a year/)
    const alerts: Alert[] = [{ id: 'tool.ffmpeg', severity: 'warning', code: '', params: {}, message: 'ffmpeg is not installed.', tab: 'system' }]
    const s = securitySummary({ ...base, alerts }, now)
    expect(s.ok).toBe(false)
    expect(s.warnings).toEqual(['ffmpeg is not installed.'])
  })

  it('ignores what is not known yet', () => {
    expect(securitySummary({ recoveryCodes: null, sessions: null, passwordChangedAt: null, alerts: [] }, now).ok).toBe(true)
  })
})

describe('misc', () => {
  it('picks the avatar letter', () => {
    expect(avatarInitial('ada lovelace')).toBe('A')
    expect(avatarInitial('  éric')).toBe('É')
    expect(avatarInitial('')).toBe('E')
    expect(avatarInitial('   ')).toBe('E')
  })

  it('computes the share of a disk', () => {
    expect(usedPercent(50, 200)).toBe(25)
    expect(usedPercent(5, 0)).toBe(0)
    expect(usedPercent(500, 200)).toBe(100)
    // The sidebar gauge is used / (used + free), whatever the size of the disk.
    expect(gaugePercent(25, 75)).toBe(25)
    expect(gaugePercent(0, 0)).toBe(0)
    expect(gaugePercent(10, 0)).toBe(100)
    expect(gaugePercent(0, 50)).toBe(0)
  })

  it('formats an uptime', () => {
    expect(formatUptime(30)).toBe('30 s')
    expect(formatUptime(125)).toBe('2 min')
    expect(formatUptime(3 * 3600 + 120)).toBe('3 h 2 min')
    expect(formatUptime(2 * 86400 + 5 * 3600)).toBe('2 d 5 h')
  })

  it('tells a phone from a computer', () => {
    expect(isMobileUserAgent('Mozilla/5.0 (Linux; Android 14; Pixel 8) Mobile Safari/537.36')).toBe(true)
    expect(isMobileUserAgent('Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)')).toBe(true)
    expect(isMobileUserAgent('Dart/3.4 (dart:io)')).toBe(true)
    expect(isMobileUserAgent('Mozilla/5.0 (Windows NT 10.0; Win64; x64) Firefox/120.0')).toBe(false)
    expect(isMobileUserAgent('')).toBe(false)
  })
})

describe('parseGoDuration', () => {
  it('reads the durations of the server', () => {
    expect(parseGoDuration('24h0m0s')).toBe(86400)
    expect(parseGoDuration('1h30m0s')).toBe(5400)
    expect(parseGoDuration('0s')).toBe(0)
    expect(parseGoDuration('90s')).toBe(90)
    expect(parseGoDuration('')).toBeNull()
    expect(parseGoDuration('soon')).toBeNull()
  })
})

describe('similarity threshold setting', () => {
  const pct = { kind: 'percent', min: '83', max: '98', zero_ok: false, label: 'x' } as const

  it('is bounded and shown as a percentage', () => {
    expect(validateValue(pct, '91')).toBeNull()
    expect(validateValue(pct, '82')).toMatch(/smallest accepted value is 83%/)
    expect(validateValue(pct, '99')).toMatch(/largest accepted value is 98%/)
    expect(formatValue('percent', '91')).toBe('91%')
    expect(joinValue('percent', '91', 'percent')).toBe('91')
    expect(splitValue('percent', '91')).toEqual({ amount: '91', unit: 'percent' })
  })
})
