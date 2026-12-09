import { request } from './client'

// Google Takeout import endpoints: archives of an import folder or public addresses, simulation,
// progress, resume, report.

export type ImportMode = 'folder' | 'url' | 'drive'
export type ImportRoot = 'import' | 'data'
export type ImportStatus = 'running' | 'done' | 'failed' | 'canceled' | 'interrupted'
export type PhotosLayout = 'albums' | 'date'

export interface ImportSource {
  kind: ImportMode
  root?: ImportRoot
  paths?: string[]
  urls?: string[]
}

export interface ImportRules {
  photos_space: string
  photos_folder: string
  drive_space: string
  drive_folder: string
  photos_layout: PhotosLayout
  albums: boolean
  delete_archives: boolean
}

export interface ImportRequest {
  source: ImportSource
  rules: ImportRules
  dry_run: boolean
}

export interface ImportReportError {
  archive: string
  path: string
  reason: string
}

export interface ImportDestination {
  space: string
  space_name: string
  folder: string
  required_bytes: number
  /** Free space of the disk, -1 when unknown. */
  free_bytes: number
}

/** A folder of the preview of a simulation (first 3 levels below the destination folder). */
export interface ImportTreeNode {
  space: string
  space_name: string
  /** Relative to the root of the space, with the names the import would use; '' is the root of the space. */
  path: string
  /** New files in the folder (deeper folders are counted in their ancestor of the third level). */
  files: number
  bytes: number
  /** Files not imported because the space already has them. */
  duplicates: number
}

export interface ImportReport {
  job_id: string
  mode: ImportMode
  dry_run: boolean
  status: ImportStatus
  started_at: string
  finished_at: string
  duration_seconds: number
  archives: string[]
  imported: number
  imported_bytes: number
  duplicates: number
  duplicate_bytes: number
  unsupported: number
  unsupported_by: Record<string, number>
  errors: number
  error_list: ImportReportError[]
  errors_truncated: boolean
  metadata_files: number
  albums: { name: string; imported: number; duplicates: number }[]
  albums_created: number
  destinations: ImportDestination[]
  archives_deleted: string[]
  warnings: string[]
  resumed: boolean
  /** Folders a simulation would create; absent from older reports and empty for a real import. */
  tree?: ImportTreeNode[] | null
  /** True when the preview was capped. */
  tree_truncated?: boolean
}

export interface ImportJob {
  id: string
  mode: ImportMode
  dry_run: boolean
  status: ImportStatus
  created_at: string
  started_at: string
  finished_at: string | null
  error: string | null
  source: ImportSource
  rules: ImportRules
  report: ImportReport | null
}

export interface ImportProgress {
  job_id: string
  dry_run: boolean
  phase: string
  item: string
  done: number
  total: number
  bytes: number
  started_at: string
}

export interface ImportOverview {
  settings: {
    import_dir: string | null
    allow_http: boolean
    max_download: number
    /** Google Drive over OAuth: not implemented yet. */
    drive_available: boolean
  }
  running: ImportProgress | null
  jobs: ImportJob[]
}

export interface ArchivePart {
  name: string
  path: string
  size: number
  modified_at: string
  number: number
}

export interface ArchiveGroup {
  name: string
  size: number
  parts: ArchivePart[]
  /** Numbers of the parts that are missing from the sequence. */
  missing: number[]
}

export interface ImportListing {
  root: ImportRoot
  path: string
  groups: ArchiveGroup[]
  folders: string[]
}

export function getImports(signal?: AbortSignal): Promise<ImportOverview> {
  return request<ImportOverview>('/api/imports', signal ? { signal } : {})
}

export function listImportArchives(root: ImportRoot, path: string, signal?: AbortSignal): Promise<ImportListing> {
  const q = new URLSearchParams({ root, path })
  return request<ImportListing>(`/api/imports/archives?${q.toString()}`, signal ? { signal } : {})
}

export function startImport(req: ImportRequest): Promise<{ id: string }> {
  return request<{ id: string }>('/api/imports', { method: 'POST', json: req })
}

export function getImport(id: string, signal?: AbortSignal): Promise<ImportJob> {
  return request<ImportJob>(`/api/imports/${encodeURIComponent(id)}`, signal ? { signal } : {})
}

export function cancelImport(): Promise<void> {
  return request<void>('/api/imports/cancel', { method: 'POST' })
}

export function resumeImport(id: string): Promise<{ id: string }> {
  return request<{ id: string }>(`/api/imports/${encodeURIComponent(id)}/resume`, { method: 'POST' })
}

export function deleteImport(id: string): Promise<void> {
  return request<void>(`/api/imports/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

/** The address of the JSON report of a job (a download). */
export function importReportUrl(id: string): string {
  return `/api/imports/${encodeURIComponent(id)}/report`
}
