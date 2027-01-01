import { request } from './client'
import type { Schemas } from './schema'

// Backup endpoints: copies of the databases, the optional rsync backup, restoring from a snapshot.

export type BackupDest = Schemas['BackupConfig']['dest']

/**
 * The configuration as the server returns it (every field is set). The spec leaves the fields optional because the PUT
 * accepts a subset: the ones that are absent keep their value.
 */
export type BackupConfig = Required<Schemas['BackupConfig']>

export type BackupRun = Schemas['BackupRun']

export interface BackupProgress {
  kind: 'db' | 'rsync'
  phase: string
  item: string
  bytes: number
  started_at: string
}

export type BackupTool = Schemas['BackupTool']

export interface BackupSpace {
  id: string
  name: string
  status: string
  selected: boolean
}

export type BackupOverview = Omit<Schemas['BackupOverview'], 'config'> & { config: BackupConfig }

export type BackupHostKey = Schemas['BackupHostKey']

export interface BackupTestResult {
  ok: boolean
  message: string
  /** Absent from an older server. */
  code?: string
  params?: unknown
  host_key: BackupHostKey | null
}

export type BackupSnapshot = Schemas['BackupSnapshot']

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
