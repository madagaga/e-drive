// Pure helpers of the Backup tab: checks that mirror the server's, snapshot names, summaries of runs.

import type { BackupConfig, BackupProgress, BackupRun } from '../api/backup'
import { t } from '../i18n/backup'
import { formatSize } from './format'

const REMOTE_PATH_RE = /^\/[A-Za-z0-9._@%+=,:/-]*$/
const HOST_RE = /^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$/
const USER_RE = /^[A-Za-z_][A-Za-z0-9_.-]{0,31}$/
const SNAPSHOT_RE = /^(\d{4})-(\d{2})-(\d{2})T(\d{2})(\d{2})(\d{2})$/

// Bounds accepted by the server.
export const BOUNDS = {
  keep_daily: { min: 1, max: 60 },
  keep_weekly: { min: 0, max: 52 },
  keep_monthly: { min: 0, max: 60 },
  db_copies: { min: 1, max: 60 },
} as const

/** True when a path on the remote machine is absolute, free of "..", and uses only the characters the server accepts. */
export function isValidRemotePath(p: string): boolean {
  const s = p.trim()
  return REMOTE_PATH_RE.test(s) && s !== '/' && !s.split('/').includes('..')
}

function isValidLocalPath(p: string): boolean {
  const s = p.trim()
  // Absolute on a Unix machine (the container) or on Windows.
  const abs = s.startsWith('/') || /^[A-Za-z]:[\\/]/.test(s)
  return abs && !/[\u0000-\u001f]/.test(s) && !s.split(/[\\/]/).includes('..') && !/^([A-Za-z]:)?[\\/]?$/.test(s)
}

function inRange(v: number, b: { min: number; max: number }): boolean {
  return Number.isInteger(v) && v >= b.min && v <= b.max
}

/** The first problem of a configuration, null when it can be saved. Enabled configurations need a destination. */
export function validateBackupConfig(c: BackupConfig): string | null {
  if (!Number.isInteger(c.hour) || c.hour < 0 || c.hour > 23) return t('validate.hour')
  if (!inRange(c.keep_daily, BOUNDS.keep_daily)) return t('validate.daily', BOUNDS.keep_daily)
  if (!inRange(c.keep_weekly, BOUNDS.keep_weekly)) return t('validate.weekly', BOUNDS.keep_weekly)
  if (!inRange(c.keep_monthly, BOUNDS.keep_monthly)) return t('validate.monthly', BOUNDS.keep_monthly)
  if (!inRange(c.db_copies, BOUNDS.db_copies)) return t('validate.copies', BOUNDS.db_copies)
  if (c.dest === '') return c.enabled ? t('validate.chooseDest') : null
  if (c.dest === 'local') return isValidLocalPath(c.path) ? null : t('validate.localPath')
  if (!HOST_RE.test(c.host.trim())) return t('validate.host')
  if (!USER_RE.test(c.user.trim())) return t('validate.user')
  if (!Number.isInteger(c.port) || c.port < 1 || c.port > 65535) return t('validate.port')
  if (!isValidRemotePath(c.path)) return t('validate.remotePath')
  return null
}

/** The configuration as it is sent: text fields trimmed. */
export function normalizeConfig(c: BackupConfig): BackupConfig {
  return {
    ...c,
    path: c.path.trim(),
    host: c.host.trim(),
    user: c.user.trim(),
    excluded_spaces: [...c.excluded_spaces].sort(),
  }
}

/** True when two configurations are the same once normalized. */
export function sameConfig(a: BackupConfig, b: BackupConfig): boolean {
  return JSON.stringify(normalizeConfig(a)) === JSON.stringify(normalizeConfig(b))
}

/** "03:00". */
export function formatHour(h: number): string {
  return `${String(h).padStart(2, '0')}:00`
}

/** "7 daily, 4 weekly and 6 monthly snapshots". */
export function retentionSummary(c: Pick<BackupConfig, 'keep_daily' | 'keep_weekly' | 'keep_monthly'>): string {
  const d = c.keep_daily
  const w = c.keep_weekly
  const m = c.keep_monthly
  if (w > 0 && m > 0) return t('retention.dwm', { d, w, m })
  if (w > 0) return t('retention.dw', { d, w })
  if (m > 0) return t('retention.dm', { d, m })
  return t('retention.d', { d, count: d })
}

/** The date of a snapshot name ("2026-12-08T030000", server local time); null when it is not one. */
export function parseSnapshotName(name: string): Date | null {
  const m = SNAPSHOT_RE.exec(name)
  if (!m) return null
  const [, y, mo, d, h, mi, s] = m.map(Number)
  const date = new Date(y!, mo! - 1, d!, h!, mi!, s!)
  return Number.isNaN(date.getTime()) ? null : date
}

/** "2026-12-08 03:00". */
export function snapshotLabel(name: string): string {
  const m = SNAPSHOT_RE.exec(name)
  return m ? `${m[1]}-${m[2]}-${m[3]} ${m[4]}:${m[5]}` : name
}

/** The folder a restore creates in the space: "Restored 2026-12-08". The server names it, so it is not translated. */
export function restoreFolderName(snapshot: string): string {
  const m = SNAPSHOT_RE.exec(snapshot)
  return m ? `Restored ${m[1]}-${m[2]}-${m[3]}` : 'Restored'
}

export interface Outcome {
  tone: 'ok' | 'warn' | 'bad' | 'none'
  text: string
}

/** How to present the last run. A successful run with warnings is shown as such. */
export function runOutcome(run: BackupRun | null): Outcome {
  if (!run) return { tone: 'none', text: t('outcome.never') }
  switch (run.result) {
    case 'ok':
      return run.error ? { tone: 'warn', text: t('outcome.warnings') } : { tone: 'ok', text: t('outcome.ok') }
    case 'canceled':
      return { tone: 'warn', text: t('outcome.canceled') }
    default:
      return { tone: 'bad', text: t('outcome.failed') }
  }
}

/** "2 min 5 s". */
export function durationText(startedAt: string, finishedAt: string): string {
  const s = Math.max(0, Math.round((Date.parse(finishedAt) - Date.parse(startedAt)) / 1000))
  if (Number.isNaN(s)) return ''
  if (s >= 3600) return `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`
  if (s >= 60) return `${Math.floor(s / 60)} min ${s % 60} s`
  return `${s} s`
}

/** The phase names the server sends; any other one (a newer server) is shown as a generic label. */
const PHASES = ['Starting', 'Copying databases', 'Checking the destination', 'Copying', 'Finishing', 'Removing old snapshots'] as const

/** One line for the progress of a running operation: "Copying: Photos (1.2 GB)". */
export function progressText(p: BackupProgress): string {
  const known = (PHASES as readonly string[]).includes(p.phase)
  const phase = known ? t(`progress.phase.${p.phase as (typeof PHASES)[number]}`) : t('progress.phase.other')
  const text = p.item ? t('progress.item', { phase, item: p.item }) : phase
  return p.bytes > 0 ? t('progress.size', { text, size: formatSize(p.bytes) }) : text
}

/** Joins a folder and a name inside a snapshot ("" is the root). */
export function joinPath(base: string, name: string): string {
  return base === '' ? name : `${base}/${name}`
}

export interface Crumb {
  name: string
  path: string
}

/** The path of a folder as clickable parts, starting with the root (named `root`). */
export function breadcrumbs(path: string, root: string): Crumb[] {
  const out: Crumb[] = [{ name: root, path: '' }]
  let acc = ''
  for (const part of path.split('/').filter(Boolean)) {
    acc = joinPath(acc, part)
    out.push({ name: part, path: acc })
  }
  return out
}

/** The command that authorizes the key on the remote machine. The key is base64 text plus a comment: no quote in it. */
export function authorizedKeysCommand(publicKey: string): string {
  return `echo '${publicKey.replace(/'/g, '')}' >> ~/.ssh/authorized_keys`
}
