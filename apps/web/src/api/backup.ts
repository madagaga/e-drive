import { request } from './client'

// Backup endpoints: copies of the databases, the optional rsync backup, restoring from a snapshot.

export type BackupDest = '' | 'local' | 'ssh'

export interface BackupConfig {
  enabled: boolean
  dest: BackupDest
  path: string
  host: string
  user: string
  port: number
  /** Ids of the spaces that are not backed up. */
  excluded_spaces: string[]
  hour: number
  keep_daily: number
  keep_weekly: number
  keep_monthly: number
  db_copies: number
}

export interface BackupRun {
  kind: 'db' | 'rsync'
  started_at: string
  finished_at: string
  result: 'ok' | 'error' | 'canceled'
  snapshot: string
  bytes: number
  /** Why it failed, or the warnings of a successful run. */
  error: string | null
  /** Translatable form of `error` when the server wrote it itself (canceled, warnings, skipped); null for a failure. */
  error_code?: string | null
  error_params?: Record<string, unknown> | null
}

export interface BackupProgress {
  kind: 'db' | 'rsync'
  phase: string
  item: string
  bytes: number
  started_at: string
}

export interface BackupTool {
  found: boolean
  version: string
}

export interface BackupSpace {
  id: string
  name: string
  status: string
  selected: boolean
}

export interface BackupOverview {
  config: BackupConfig
  tools: { rsync: BackupTool; ssh: BackupTool }
  databases: {
    count: number
    size: number
    last_at: string | null
    last_run: BackupRun | null
    next_at: string
    copies: { name: string; at: string; size: number }[]
  }
  public_key: string | null
  host_key_accepted: boolean
  spaces: BackupSpace[]
  running: BackupProgress | null
  last_run: BackupRun | null
  next_run: string | null
}

export interface BackupHostKey {
  type: string
  fingerprint: string
  state: 'unknown' | 'trusted' | 'changed'
}

export interface BackupTestResult {
  ok: boolean
  message: string
  host_key: BackupHostKey | null
}

export interface BackupSnapshot {
  name: string
  at: string
  latest: boolean
}

export interface SnapshotEntry {
  name: string
  dir: boolean
  size: number
  modified_at: string
}

export interface RestoreResult {
  folder: string
  files: number
  bytes: number
  skipped: number
}

export function getBackup(signal?: AbortSignal): Promise<BackupOverview> {
  return request<BackupOverview>('/api/backup', signal ? { signal } : {})
}

/** Fields that are absent keep their value. */
export function putBackupConfig(config: Partial<BackupConfig>): Promise<BackupOverview> {
  return request<BackupOverview>('/api/backup/config', { method: 'PUT', json: config })
}

export function runBackup(): Promise<void> {
  return request<void>('/api/backup/run', { method: 'POST' })
}

export function runDatabaseCopy(): Promise<void> {
  return request<void>('/api/backup/db-copy', { method: 'POST' })
}

export function cancelBackup(): Promise<void> {
  return request<void>('/api/backup/cancel', { method: 'POST' })
}

export function createBackupKey(): Promise<{ public_key: string }> {
  return request('/api/backup/ssh-key', { method: 'POST' })
}

export function testBackupDestination(config: BackupConfig): Promise<BackupTestResult> {
  return request<BackupTestResult>('/api/backup/test', { method: 'POST', json: config })
}

export function acceptBackupHostKey(host: string, port: number, fingerprint: string): Promise<void> {
  return request<void>('/api/backup/host-key', { method: 'POST', json: { host, port, fingerprint } })
}

export async function listBackupSnapshots(signal?: AbortSignal): Promise<BackupSnapshot[]> {
  const res = await request<{ items: BackupSnapshot[] }>('/api/backup/snapshots', signal ? { signal } : {})
  return res.items
}

export async function listBackupSnapshotSpaces(snapshot: string, signal?: AbortSignal): Promise<{ id: string; name: string }[]> {
  const res = await request<{ items: { id: string; name: string }[] }>(
    `/api/backup/snapshots/${encodeURIComponent(snapshot)}/spaces`,
    signal ? { signal } : {},
  )
  return res.items
}

export async function browseBackupSnapshot(snapshot: string, space: string, path: string, signal?: AbortSignal): Promise<SnapshotEntry[]> {
  const q = new URLSearchParams({ space, path })
  const res = await request<{ items: SnapshotEntry[] }>(
    `/api/backup/snapshots/${encodeURIComponent(snapshot)}/browse?${q.toString()}`,
    signal ? { signal } : {},
  )
  return res.items
}

export function restoreFromBackupSnapshot(snapshot: string, space: string, path: string): Promise<RestoreResult> {
  return request<RestoreResult>(`/api/backup/snapshots/${encodeURIComponent(snapshot)}/restore`, {
    method: 'POST',
    json: { space, path },
  })
}
