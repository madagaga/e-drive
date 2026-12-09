// Pure helpers of the Settings page: the tabs, the units of the editable values, the security summary.

import type { Alert, Setting } from '../api/settings'
import type { IconName } from '../components/icons'
import { formatSize } from './format'

export type SettingsTab =
  | 'account'
  | 'security'
  | 'sessions'
  | 'appearance'
  | 'spaces'
  | 'storage'
  | 'backup'
  | 'import'
  | 'system'
  | 'parameters'
  | 'activity'

export interface TabDef {
  id: SettingsTab
  label: string
  icon: IconName
  /** One line shown under the title of the tab. */
  description: string
}

export const ACCOUNT_TABS: readonly TabDef[] = [
  { id: 'account', label: 'Account', icon: 'user', description: 'Your name and the spaces you own.' },
  { id: 'security', label: 'Security', icon: 'shield', description: 'Password, two-factor authentication and what happened lately.' },
  { id: 'sessions', label: 'Sessions & devices', icon: 'smartphone', description: 'Browsers and apps currently signed in.' },
  { id: 'appearance', label: 'Appearance', icon: 'sun', description: 'How e-drive looks on this device.' },
]

export const INSTANCE_TABS: readonly TabDef[] = [
  { id: 'spaces', label: 'Spaces', icon: 'folder', description: 'The folders e-drive manages, and whether they are healthy.' },
  { id: 'storage', label: 'Storage', icon: 'drive', description: 'Disk space of your spaces and what e-drive keeps for itself.' },
  { id: 'backup', label: 'Backup', icon: 'archive', description: 'Copies of the databases, and an optional backup to another disk or machine.' },
  { id: 'import', label: 'Import', icon: 'download', description: 'Bring in your Google Photos and Google Drive from a Takeout.' },
  { id: 'system', label: 'System', icon: 'server', description: 'Version, helper tools, background work and alerts.' },
  { id: 'parameters', label: 'Parameters', icon: 'sliders', description: 'Instance settings that apply without a restart.' },
  { id: 'activity', label: 'Activity', icon: 'clock', description: 'Security-relevant events on this instance. Secrets and passwords are never recorded.' },
]

const ALL_TABS: readonly TabDef[] = [...ACCOUNT_TABS, ...INSTANCE_TABS]

export function isSettingsTab(s: string): s is SettingsTab {
  return ALL_TABS.some((t) => t.id === s)
}

export function tabDef(tab: SettingsTab): TabDef {
  return ALL_TABS.find((t) => t.id === tab) ?? ACCOUNT_TABS[0]!
}

// ---- Units of the editable values -------------------------------------------------------------

export interface Unit {
  label: string
  factor: number
}

const UNITS: Record<Exclude<Setting['kind'], 'bool'>, readonly Unit[]> = {
  bytes: [
    { label: 'MiB', factor: 2 ** 20 },
    { label: 'GiB', factor: 2 ** 30 },
    { label: 'TiB', factor: 2 ** 40 },
  ],
  seconds: [
    { label: 'seconds', factor: 1 },
    { label: 'minutes', factor: 60 },
    { label: 'hours', factor: 3600 },
    { label: 'days', factor: 86400 },
  ],
  days: [{ label: 'days', factor: 1 }],
}

export function unitsOf(kind: Setting['kind']): readonly Unit[] {
  return kind === 'bool' ? [] : UNITS[kind]
}

/** The amount and unit that show an integer value best: the largest unit that divides it evenly. */
export function splitValue(kind: Setting['kind'], value: string): { amount: string; unit: string } {
  const units = unitsOf(kind)
  const n = Number(value)
  if (units.length === 0 || !Number.isFinite(n)) return { amount: value, unit: units[0]?.label ?? '' }
  let best = units[0]!
  for (const u of units) {
    if (n !== 0 && n % u.factor === 0) best = u
  }
  if (n === 0) best = units.find((u) => u.label === 'seconds') ?? units[0]!
  return { amount: String(n / best.factor), unit: best.label }
}

/** The integer value (as the server expects it) for an amount typed in a unit; null when it is not a whole count. */
export function joinValue(kind: Setting['kind'], amount: string, unit: string): string | null {
  const u = unitsOf(kind).find((x) => x.label === unit)
  const a = Number(amount)
  if (!u || amount.trim() === '' || !Number.isFinite(a) || a < 0) return null
  const n = Math.round(a * u.factor)
  if (!Number.isSafeInteger(n) || Math.abs(n - a * u.factor) > 1e-6) return null
  return String(n)
}

/** An error message when `value` (an integer string) is outside what the server accepts, else null. */
export function validateValue(s: Pick<Setting, 'kind' | 'min' | 'max' | 'zero_ok' | 'label'>, value: string | null): string | null {
  if (value === null) return 'Enter a whole number.'
  if (s.kind === 'bool') return null
  const n = Number(value)
  if (n === 0 && s.zero_ok) return null
  const min = Number(s.min ?? 0)
  const max = Number(s.max ?? Number.MAX_SAFE_INTEGER)
  if (n < min) return `The smallest accepted value is ${formatValue(s.kind, String(min))}${s.zero_ok ? ' (or 0)' : ''}.`
  if (n > max) return `The largest accepted value is ${formatValue(s.kind, String(max))}.`
  return null
}

function formatSeconds(n: number): string {
  if (n % 86400 === 0) return `${n / 86400} ${n === 86400 ? 'day' : 'days'}`
  if (n % 3600 === 0) return `${n / 3600} h`
  if (n % 60 === 0) return `${n / 60} min`
  return `${n} s`
}

/** Human form of a value: "20.0 GB", "24 h", "90 days", "On". */
export function formatValue(kind: Setting['kind'], value: string): string {
  const n = Number(value)
  switch (kind) {
    case 'bool':
      return value === 'true' ? 'On' : 'Off'
    case 'bytes':
      return formatSize(n)
    case 'days':
      return `${n} ${n === 1 ? 'day' : 'days'}`
    case 'seconds':
      return n === 0 ? 'Off' : formatSeconds(n)
  }
}

/** A value of 0 means "off", or "forever" for the retention of the activity. */
export function formatSettingValue(s: Pick<Setting, 'kind' | 'key' | 'value'>): string {
  if (s.kind === 'seconds' && s.value === '0' && s.key === 'audit_retention') return 'Forever'
  return formatValue(s.kind, s.value)
}

// ---- Security summary -------------------------------------------------------------------------

export interface SecurityFacts {
  recoveryCodes: number | null
  sessions: number | null
  passwordChangedAt: string | null
  alerts: readonly Alert[]
}

export interface SecuritySummary {
  /** True when there is nothing to warn about. */
  ok: boolean
  warnings: string[]
}

const PASSWORD_MAX_AGE_DAYS = 365
const MANY_SESSIONS = 5

/** "All good" or the list of what deserves attention. Two-factor authentication is mandatory, so it is never off. */
export function securitySummary(f: SecurityFacts, now = Date.now()): SecuritySummary {
  const warnings: string[] = []
  if (f.recoveryCodes !== null) {
    if (f.recoveryCodes === 0) warnings.push('You have no recovery codes left. Generate new ones in case you lose your authenticator.')
    else if (f.recoveryCodes <= 2) warnings.push(`Only ${f.recoveryCodes} recovery ${f.recoveryCodes === 1 ? 'code is' : 'codes are'} left.`)
  }
  if (f.sessions !== null && f.sessions > MANY_SESSIONS) {
    warnings.push(`${f.sessions} sessions are signed in. Sign out the ones you do not recognise.`)
  }
  if (f.passwordChangedAt) {
    const t = Date.parse(f.passwordChangedAt)
    if (!Number.isNaN(t) && now - t > PASSWORD_MAX_AGE_DAYS * 86_400_000) {
      warnings.push('Your password has not changed for over a year.')
    }
  }
  for (const a of f.alerts) warnings.push(a.message)
  return { ok: warnings.length === 0, warnings }
}

// ---- Scan interval of a space -----------------------------------------------------------------

/** Seconds in a Go duration as the server writes it ("24h0m0s", "90m0s", "0s"); null when it is not one. */
export function parseGoDuration(s: string): number | null {
  const m = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(s)
  if (!m || s === '') return null
  return Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0)
}

export const SCAN_INTERVALS: readonly { label: string; value: string; seconds: number }[] = [
  { label: 'Never', value: '0', seconds: 0 },
  { label: 'Every hour', value: '1h', seconds: 3600 },
  { label: 'Every 6 hours', value: '6h', seconds: 6 * 3600 },
  { label: 'Every 12 hours', value: '12h', seconds: 12 * 3600 },
  { label: 'Every day', value: '24h', seconds: 24 * 3600 },
  { label: 'Every week', value: '168h', seconds: 168 * 3600 },
]

// ---- Misc -------------------------------------------------------------------------------------

/** The letter of the avatar: the first letter of the display name, "E" (e-drive) when there is none. */
export function avatarInitial(displayName: string): string {
  const c = Array.from(displayName.trim())[0]
  return c ? c.toUpperCase() : 'E'
}

/** Share of a disk in use, 0-100 (0 when its size is unknown). */
export function usedPercent(used: number, total: number): number {
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, (used * 100) / total))
}

/** "3 d 4 h", "5 h 12 min", "42 min", "30 s". */
export function formatUptime(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d} d ${h} h`
  if (h > 0) return `${h} h ${m} min`
  if (m > 0) return `${m} min`
  return `${s} s`
}

/** True for a user agent of a phone or tablet (the icon of the session). */
export function isMobileUserAgent(ua: string): boolean {
  return /Android|iPhone|iPad|iPod|Mobile/i.test(ua) || /^(Dart|okhttp)\b/.test(ua)
}
