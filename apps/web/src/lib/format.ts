import { formatDateStyle, formatNumber, locale } from '../i18n'

const UNITS = {
  en: ['B', 'KB', 'MB', 'GB', 'TB'],
  fr: ['o', 'Ko', 'Mo', 'Go', 'To'],
} as const

/** "412 KB", "1.2 MB" (powers of 1024); "412 Ko", "1,2 Mo" in French. */
export function formatSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return ''
  let v = bytes
  let i = 0
  while (v >= 1024 && i < UNITS.en.length - 1) {
    v /= 1024
    i++
  }
  const digits = i === 0 || v >= 100 ? 0 : 1
  const num = formatNumber(v, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false })
  // French puts a no-break space between the number and the unit.
  return `${num}${locale.value === 'fr' ? '\u00a0' : ' '}${UNITS[locale.value][i]}`
}

export function formatDate(iso: string): string {
  const t = Date.parse(iso)
  return Number.isNaN(t) ? '' : formatDateStyle(t, { dateStyle: 'medium' })
}

export function formatDateTime(iso: string): string {
  const t = Date.parse(iso)
  return Number.isNaN(t) ? '' : formatDateStyle(t, { dateStyle: 'medium', timeStyle: 'short' })
}

/** "1:05" or "14 min" style countdown for lockouts. */
export function formatCountdown(totalSeconds: number): string {
  const s = Math.max(0, Math.ceil(totalSeconds))
  if (s >= 3600) {
    const h = Math.floor(s / 3600)
    const m = Math.floor((s % 3600) / 60)
    return `${h} h ${String(m).padStart(2, '0')} min`
  }
  const m = Math.floor(s / 60)
  return `${m}:${String(s % 60).padStart(2, '0')}`
}

/** Whole days left until `iso` ("today" when less than a day). */
export function daysUntil(iso: string, now = Date.now()): number {
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return 0
  return Math.max(0, Math.ceil((t - now) / 86_400_000))
}
