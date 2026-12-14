import { request } from './client'

// Settings page endpoints (account profile, instance settings, diagnostics).

export interface Profile {
  display_name: string
  created_at: string
  password_changed_at: string | null
  totp_enrolled_at: string | null
}

export type SettingKind = 'bytes' | 'seconds' | 'days' | 'bool' | 'percent'

export interface Setting {
  key: string
  env: string
  label: string
  description: string
  kind: SettingKind
  /** Effective value: an integer in the unit of `kind`, or 'true' / 'false'. */
  value: string
  default: string
  source: 'env' | 'stored' | 'default'
  /** An environment variable sets the value: it cannot be edited here. */
  locked: boolean
  min?: string
  max?: string
  /** 0 is accepted although it is under `min` (0 = disabled, or forever). */
  zero_ok: boolean
}

export interface StartupSetting {
  key: string
  env: string
  label: string
  value: string
}

export interface Alert {
  id: string
  severity: 'warning' | 'critical'
  /** English text; `code` and `params` are its translatable form (absent from an older server). */
  message: string
  code?: string
  params?: Record<string, unknown>
  /** Settings tab that explains it. */
  tab: string
}

export interface ToolInfo {
  name: string
  enables: string
  found: boolean
  path: string
  version: string
}

export interface WorkerInfo {
  id: string
  label: string
  queued: number
  running: number
  failed: number
  last_error: string | null
}

export interface SystemReport {
  version: string
  started_at: string
  uptime_seconds: number
  go_version: string
  os: string
  arch: string
  cpus: number
  tools: ToolInfo[]
  workers: WorkerInfo[]
  alerts: Alert[]
}

export interface DiskUsage {
  total: number
  used: number
  free: number
}

export interface SpaceDisk {
  space_id: string
  name: string
  root: string
  /** What the index of the space holds; null when the index cannot be read. */
  files_bytes: number | null
  versions_bytes: number | null
  trash_bytes: number | null
  used_bytes: number | null
  /** The filesystem of the space; null when it is not reachable. */
  disk: DiskUsage | null
  error: string | null
  shared: boolean
}

export interface StateUsage {
  databases: number
  thumbnails: number
  trash: number
  versions: number
  other: number
  total: number
  truncated: boolean
  measured_at: string | null
}

export interface StorageReport {
  /** What the spaces hold, summed from their indexes (files, versions, trash). */
  used_bytes: number
  /** Free space of the distinct filesystems of the spaces. */
  free_bytes: number
  /** Size of those filesystems (secondary). */
  total_bytes: number
  spaces: SpaceDisk[]
  state: StateUsage
  state_disk: DiskUsage | null
}

export interface SpaceDiagnostic {
  space_id: string
  name: string
  root: string
  status: 'active' | 'suspended' | 'offline'
  mounted: boolean
  read_only: boolean
  read_only_reason: 'mount' | 'user' | null
  last_scan_at: string | null
  scan_interval: string
  items: number | null
  scan: {
    running: boolean
    last_finished_at: string | null
    last_duration_ms: number | null
    last_error: string | null
    pending: number
  }
}

function sig(signal?: AbortSignal): { signal?: AbortSignal } {
  return signal ? { signal } : {}
}

export function getProfile(signal?: AbortSignal): Promise<Profile> {
  return request<Profile>('/api/account', sig(signal))
}

export function updateProfile(displayName: string): Promise<Profile> {
  return request<Profile>('/api/account', { method: 'PATCH', json: { display_name: displayName } })
}

export function listSettings(signal?: AbortSignal): Promise<{ items: Setting[]; startup: StartupSetting[] }> {
  return request('/api/settings', sig(signal))
}

/** Changes a setting; `null` goes back to the default. */
export function putSetting(key: string, value: string | null): Promise<Setting> {
  return request<Setting>(`/api/settings/${encodeURIComponent(key)}`, { method: 'PUT', json: { value } })
}

export async function listAlerts(signal?: AbortSignal): Promise<Alert[]> {
  const res = await request<{ items: Alert[] }>('/api/alerts', sig(signal))
  return res.items
}

export function getSystem(signal?: AbortSignal): Promise<SystemReport> {
  return request<SystemReport>('/api/system', sig(signal))
}

/** `withState: false` skips the walk of the state directory (the sidebar gauge only needs the disks). */
export function getStorage(withState = true, signal?: AbortSignal): Promise<StorageReport> {
  return request<StorageReport>(`/api/storage${withState ? '' : '?state=0'}`, sig(signal))
}

export function clearThumbnailCache(): Promise<{ files: number; bytes: number }> {
  return request('/api/storage/thumbnails', { method: 'DELETE' })
}

/** Deletes the thumbnails that no file of any space needs any more. */
export function cleanupThumbnailCache(): Promise<{ scanned: number; files: number; bytes: number }> {
  return request('/api/storage/thumbnails/cleanup', { method: 'POST' })
}

export async function listSpaceDiagnostics(signal?: AbortSignal): Promise<SpaceDiagnostic[]> {
  const res = await request<{ items: SpaceDiagnostic[] }>('/api/diagnostics/spaces', sig(signal))
  return res.items
}
