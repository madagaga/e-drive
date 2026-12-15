// Pure helpers of the Settings page: the tabs, the units of the editable values, the security summary.

import type { Alert, Setting } from '../api/settings'
import { alertMessage } from './alerts'
import type { IconName } from '../components/icons'
import { t } from '../i18n/settings'
import { formatSize } from './format'

export type SettingsTab =
  | 'account'
  | 'security'
  | 'sessions'
  | 'appearance'
  | 'archive'
  | 'spaces'
  | 'storage'
  | 'backup'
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

// The labels are getters: they are read at render time, so they follow the language.
export const ACCOUNT_TABS: readonly TabDef[] = [
  { id: 'account', icon: 'user', get label() { return t('tab.account.label') }, get description() { return t('tab.account.description') } },
  { id: 'security', icon: 'shield', get label() { return t('tab.security.label') }, get description() { return t('tab.security.description') } },
  { id: 'sessions', icon: 'smartphone', get label() { return t('tab.sessions.label') }, get description() { return t('tab.sessions.description') } },
  { id: 'appearance', icon: 'sun', get label() { return t('appearance.title') }, get description() { return t('appearance.description') } },
  { id: 'archive', icon: 'archive', get label() { return t('tab.archive.label') }, get description() { return t('tab.archive.description') } },
]

export const INSTANCE_TABS: readonly TabDef[] = [
  { id: 'spaces', icon: 'folder', get label() { return t('tab.spaces.label') }, get description() { return t('tab.spaces.description') } },
  { id: 'storage', icon: 'drive', get label() { return t('tab.storage.label') }, get description() { return t('tab.storage.description') } },
  { id: 'backup', icon: 'archive', get label() { return t('tab.backup.label') }, get description() { return t('tab.backup.description') } },
  { id: 'system', icon: 'server', get label() { return t('tab.system.label') }, get description() { return t('tab.system.description') } },
  { id: 'parameters', icon: 'sliders', get label() { return t('tab.parameters.label') }, get description() { return t('tab.parameters.description') } },
  { id: 'activity', icon: 'clock', get label() { return t('tab.activity.label') }, get description() { return t('tab.activity.description') } },
]

const ALL_TABS: readonly TabDef[] = [...ACCOUNT_TABS, ...INSTANCE_TABS]

export function isSettingsTab(s: string): s is SettingsTab {
  return ALL_TABS.some((d) => d.id === s)
}

export function tabDef(tab: SettingsTab): TabDef {
  return ALL_TABS.find((d) => d.id === tab) ?? ACCOUNT_TABS[0]!
}

// ---- Units of the editable values -------------------------------------------------------------

export interface Unit {
  /** Stable identifier: what the form keeps. */
  id: string
  /** What the owner reads; a getter, so it follows the language. */
  label: string
  factor: number
}

const UNITS: Record<Exclude<Setting['kind'], 'bool'>, readonly Unit[]> = {
  bytes: [
    { id: 'MiB', get label() { return t('unit.mib') }, factor: 2 ** 20 },
    { id: 'GiB', get label() { return t('unit.gib') }, factor: 2 ** 30 },
    { id: 'TiB', get label() { return t('unit.tib') }, factor: 2 ** 40 },
  ],
  seconds: [
    { id: 'seconds', get label() { return t('unit.seconds') }, factor: 1 },
    { id: 'minutes', get label() { return t('unit.minutes') }, factor: 60 },
    { id: 'hours', get label() { return t('unit.hours') }, factor: 3600 },
    { id: 'days', get label() { return t('unit.days') }, factor: 86400 },
  ],
  days: [{ id: 'days', get label() { return t('unit.days') }, factor: 1 }],
  percent: [{ id: 'percent', label: '%', factor: 1 }],
}

export function unitsOf(kind: Setting['kind']): readonly Unit[] {
  return kind === 'bool' ? [] : UNITS[kind]
}

/** The amount and unit that show an integer value best: the largest unit that divides it evenly. */
export function splitValue(kind: Setting['kind'], value: string): { amount: string; unit: string } {
  const units = unitsOf(kind)
  const n = Number(value)
  if (units.length === 0 || !Number.isFinite(n)) return { amount: value, unit: units[0]?.id ?? '' }
  let best = units[0]!
  for (const u of units) {
    if (n !== 0 && n % u.factor === 0) best = u
  }
  if (n === 0) best = units.find((u) => u.id === 'seconds') ?? units[0]!
  return { amount: String(n / best.factor), unit: best.id }
}

/** The integer value (as the server expects it) for an amount typed in a unit; null when it is not a whole count. */
export function joinValue(kind: Setting['kind'], amount: string, unit: string): string | null {
  const u = unitsOf(kind).find((x) => x.id === unit)
  const a = Number(amount)
  if (!u || amount.trim() === '' || !Number.isFinite(a) || a < 0) return null
  const n = Math.round(a * u.factor)
  if (!Number.isSafeInteger(n) || Math.abs(n - a * u.factor) > 1e-6) return null
  return String(n)
}

/** An error message when `value` (an integer string) is outside what the server accepts, else null. */
export function validateValue(s: Pick<Setting, 'kind' | 'min' | 'max' | 'zero_ok' | 'label'>, value: string | null): string | null {
  if (value === null) return t('validate.wholeNumber')
  if (s.kind === 'bool') return null
  const n = Number(value)
  if (n === 0 && s.zero_ok) return null
  const min = Number(s.min ?? 0)
  const max = Number(s.max ?? Number.MAX_SAFE_INTEGER)
  if (n < min) return t(s.zero_ok ? 'validate.minOrZero' : 'validate.min', { value: formatValue(s.kind, String(min)) })
  if (n > max) return t('validate.max', { value: formatValue(s.kind, String(max)) })
  return null
}

function formatSeconds(n: number): string {
  if (n % 86400 === 0) return t('value.days', { count: n / 86400 })
  if (n % 3600 === 0) return `${n / 3600} h`
  if (n % 60 === 0) return `${n / 60} min`
  return `${n} s`
}

/**
 * Whether a space can be removed from e-drive: it is offline, either flagged so or active in the index while its
 * folder is gone. An online or suspended space cannot (the server refuses it too).
 */
export function isSpaceRemovable(s: { status: string; mounted: boolean }): boolean {
  return s.status === 'offline' || (s.status === 'active' && !s.mounted)
}

/** Human form of a value: "20.0 GB", "24 h", "90 days", "On". */
export function formatValue(kind: Setting['kind'], value: string): string {
  const n = Number(value)
  switch (kind) {
    case 'bool':
      return value === 'true' ? t('value.on') : t('value.off')
    case 'bytes':
      return formatSize(n)
    case 'days':
      return t('value.days', { count: n })
    case 'percent':
      return t('value.percent', { value: n })
    case 'seconds':
      return n === 0 ? t('value.off') : formatSeconds(n)
  }
}

/** A value of 0 means "off", or "forever" for the retention of the activity. */
export function formatSettingValue(s: Pick<Setting, 'kind' | 'key' | 'value'>): string {
  if (s.kind === 'seconds' && s.value === '0' && s.key === 'audit_retention') return t('value.forever')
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
    if (f.recoveryCodes === 0) warnings.push(t('security.noCodes'))
    else if (f.recoveryCodes <= 2) warnings.push(t('security.fewCodes', { count: f.recoveryCodes }))
  }
  if (f.sessions !== null && f.sessions > MANY_SESSIONS) {
    warnings.push(t('security.manySessions', { count: f.sessions }))
  }
  if (f.passwordChangedAt) {
    const changed = Date.parse(f.passwordChangedAt)
    if (!Number.isNaN(changed) && now - changed > PASSWORD_MAX_AGE_DAYS * 86_400_000) {
      warnings.push(t('security.oldPassword'))
    }
  }
  for (const a of f.alerts) warnings.push(alertMessage(a))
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
  { get label() { return t('scan.never') }, value: '0', seconds: 0 },
  { get label() { return t('scan.hour') }, value: '1h', seconds: 3600 },
  { get label() { return t('scan.6h') }, value: '6h', seconds: 6 * 3600 },
  { get label() { return t('scan.12h') }, value: '12h', seconds: 12 * 3600 },
  { get label() { return t('scan.day') }, value: '24h', seconds: 24 * 3600 },
  { get label() { return t('scan.week') }, value: '168h', seconds: 168 * 3600 },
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

/** The fill of the sidebar gauge: what the spaces hold against what they hold plus what is still free. */
export function gaugePercent(used: number, free: number): number {
  return usedPercent(used, Math.max(used, 0) + Math.max(free, 0))
}

/** "3 d 4 h", "5 h 12 min", "42 min", "30 s". */
export function formatUptime(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return t('uptime.daysHours', { d, h })
  if (h > 0) return `${h} h ${m} min`
  if (m > 0) return `${m} min`
  return `${s} s`
}

/** True for a user agent of a phone or tablet (the icon of the session). */
export function isMobileUserAgent(ua: string): boolean {
  return /Android|iPhone|iPad|iPod|Mobile/i.test(ua) || /^(Dart|okhttp)\b/.test(ua)
}
