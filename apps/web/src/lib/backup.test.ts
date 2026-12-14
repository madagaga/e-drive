import { describe, expect, it } from 'vitest'
import type { BackupConfig, BackupRun } from '../api/backup'
import {
  authorizedKeysCommand,
  breadcrumbs,
  durationText,
  formatHour,
  isValidRemotePath,
  joinPath,
  normalizeConfig,
  parseSnapshotName,
  progressText,
  restoreFolderName,
  retentionSummary,
  runOutcome,
  sameConfig,
  snapshotLabel,
  validateBackupConfig,
} from './backup'

function config(over: Partial<BackupConfig> = {}): BackupConfig {
  return {
    enabled: false, dest: '', path: '', host: '', user: '', port: 22, excluded_spaces: [],
    hour: 3, keep_daily: 7, keep_weekly: 4, keep_monthly: 6, db_copies: 7, ...over,
  }
}

describe('validateBackupConfig', () => {
  it('accepts the default configuration and a complete one', () => {
    expect(validateBackupConfig(config())).toBeNull()
    expect(validateBackupConfig(config({ enabled: true, dest: 'local', path: '/backup' }))).toBeNull()
    expect(validateBackupConfig(config({ dest: 'ssh', host: 'nas.local', user: 'bk', path: '/srv/e-drive' }))).toBeNull()
  })

  it('requires a destination only when enabled', () => {
    expect(validateBackupConfig(config({ enabled: true }))).toMatch(/where/)
  })

  it('checks the bounds', () => {
    expect(validateBackupConfig(config({ hour: 24 }))).toMatch(/hour/)
    expect(validateBackupConfig(config({ keep_daily: 0 }))).toMatch(/Daily/)
    expect(validateBackupConfig(config({ keep_weekly: 53 }))).toMatch(/Weekly/)
    expect(validateBackupConfig(config({ keep_monthly: -1 }))).toMatch(/Monthly/)
    expect(validateBackupConfig(config({ db_copies: 61 }))).toMatch(/Database/)
    expect(validateBackupConfig(config({ keep_daily: 1.5 }))).toMatch(/Daily/)
  })

  it('refuses unsafe or incomplete destinations', () => {
    expect(validateBackupConfig(config({ dest: 'local', path: 'relative' }))).toMatch(/absolute/)
    expect(validateBackupConfig(config({ dest: 'local', path: '/a/../b' }))).toMatch(/absolute/)
    expect(validateBackupConfig(config({ dest: 'local', path: '/' }))).toMatch(/absolute/)
    expect(validateBackupConfig(config({ dest: 'ssh', host: '-oProxyCommand=x', user: 'bk', path: '/srv/b' }))).toMatch(/machine/)
    expect(validateBackupConfig(config({ dest: 'ssh', host: 'nas', user: 'a;b', path: '/srv/b' }))).toMatch(/user/)
    expect(validateBackupConfig(config({ dest: 'ssh', host: 'nas', user: 'bk', port: 0, path: '/srv/b' }))).toMatch(/port/)
    expect(validateBackupConfig(config({ dest: 'ssh', host: 'nas', user: 'bk', path: '/srv/my backup' }))).toMatch(/remote folder/)
    expect(validateBackupConfig(config({ dest: 'ssh', host: 'nas', user: 'bk', path: 'srv/b' }))).toMatch(/remote folder/)
  })
})

describe('isValidRemotePath', () => {
  it('matches the server rules', () => {
    expect(isValidRemotePath('/srv/backup')).toBe(true)
    for (const bad of ['', '/', '/srv/../x', '/srv/a b', '/srv/$(id)', '/srv/a;b', "/srv/a'b", 'srv']) {
      expect(isValidRemotePath(bad)).toBe(false)
    }
  })
})

describe('configs', () => {
  it('compares after trimming and sorting', () => {
    const a = config({ dest: 'local', path: '/backup', excluded_spaces: ['b', 'a'] })
    const b = config({ dest: 'local', path: ' /backup ', excluded_spaces: ['a', 'b'] })
    expect(sameConfig(a, b)).toBe(true)
    expect(sameConfig(a, config({ dest: 'local', path: '/other' }))).toBe(false)
    expect(normalizeConfig(b).path).toBe('/backup')
  })
})

describe('summaries', () => {
  it('formats the hour and the retention', () => {
    expect(formatHour(3)).toBe('03:00')
    expect(formatHour(23)).toBe('23:00')
    expect(retentionSummary(config())).toBe('7 daily, 4 weekly and 6 monthly snapshots')
    expect(retentionSummary(config({ keep_weekly: 0, keep_monthly: 0 }))).toBe('7 daily snapshots')
    expect(retentionSummary(config({ keep_daily: 1, keep_weekly: 0, keep_monthly: 2 }))).toBe('1 daily and 2 monthly snapshots')
  })

  it('describes a run', () => {
    const run = (over: Partial<BackupRun>): BackupRun => ({
      kind: 'rsync', started_at: '2026-12-08T03:00:00Z', finished_at: '2026-12-08T03:02:05Z', result: 'ok', snapshot: '', bytes: 0, error: null, error_code: null, error_params: null, ...over,
    })
    expect(runOutcome(null).tone).toBe('none')
    expect(runOutcome(run({}))).toEqual({ tone: 'ok', text: 'Succeeded' })
    expect(runOutcome(run({ error: 'warnings: x' })).tone).toBe('warn')
    expect(runOutcome(run({ result: 'error', error: 'boom' }))).toEqual({ tone: 'bad', text: 'Failed' })
    expect(runOutcome(run({ result: 'canceled' })).tone).toBe('warn')
    expect(durationText('2026-12-08T03:00:00Z', '2026-12-08T03:02:05Z')).toBe('2 min 5 s')
    expect(durationText('2026-12-08T03:00:00Z', '2026-12-08T03:00:09Z')).toBe('9 s')
    expect(durationText('2026-12-08T03:00:00Z', '2026-12-08T05:30:00Z')).toBe('2 h 30 min')
  })

  it('describes the progress', () => {
    expect(progressText({ kind: 'rsync', phase: 'Copying databases', item: '', bytes: 0, started_at: '' })).toBe('Copying databases')
    expect(progressText({ kind: 'rsync', phase: 'Copying', item: 'Space Photos', bytes: 2048, started_at: '' })).toBe('Copying: Space Photos (2.0 KB)')
  })
})

describe('snapshots', () => {
  it('parses and labels names', () => {
    const d = parseSnapshotName('2026-12-08T030405')
    expect(d?.getFullYear()).toBe(2026)
    expect(d?.getMonth()).toBe(11)
    expect(d?.getHours()).toBe(3)
    expect(parseSnapshotName('2026-12-08')).toBeNull()
    expect(parseSnapshotName('../x')).toBeNull()
    expect(snapshotLabel('2026-12-08T030405')).toBe('2026-12-08 03:04')
    expect(snapshotLabel('weird')).toBe('weird')
    expect(restoreFolderName('2026-12-08T030405')).toBe('Restored 2026-12-08')
  })

  it('builds paths and breadcrumbs', () => {
    expect(joinPath('', 'a')).toBe('a')
    expect(joinPath('a/b', 'c')).toBe('a/b/c')
    expect(breadcrumbs('', 'Photos')).toEqual([{ name: 'Photos', path: '' }])
    expect(breadcrumbs('a/b', 'Photos')).toEqual([
      { name: 'Photos', path: '' },
      { name: 'a', path: 'a' },
      { name: 'b', path: 'a/b' },
    ])
  })

  it('writes the authorized_keys command without a stray quote', () => {
    expect(authorizedKeysCommand("ssh-ed25519 AAAA e-drive@x")).toBe("echo 'ssh-ed25519 AAAA e-drive@x' >> ~/.ssh/authorized_keys")
    expect(authorizedKeysCommand("ssh-ed25519 AA'A; rm -rf / e")).not.toMatch(/'.*'.*'/)
  })
})
