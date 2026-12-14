import { request } from './client'
import type { Schemas } from './schema'

// Settings page endpoints (account profile, instance settings, diagnostics).

export type Profile = Schemas['Profile']

export type SettingKind = 'bytes' | 'seconds' | 'days' | 'bool' | 'percent'

export type Setting = Schemas['Setting']

export type StartupSetting = Schemas['StartupSetting']

export type Alert = Schemas['Alert']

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

export type SystemReport = Schemas['SystemReport']

export type DiskUsage = Schemas['DiskUsage']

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

export type StorageReport = Schemas['StorageReport']

export type SpaceDiagnostic = Schemas['SpaceDiagnostic']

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
