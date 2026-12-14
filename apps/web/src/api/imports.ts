import { request } from './client'

// Import endpoints: files, folders and archives of the import folder, or public links; simulation, progress,
// resume, report.

export type ImportMode = 'folder' | 'url' | 'drive'
/** The import folder is the only folder the server reads from. */
export type ImportRoot = 'import'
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

/** A message in its translatable form; the English text travels beside it. */
export interface CodedMessage {
  code: string
  params: Record<string, unknown>
}

export interface ImportReportError {
  archive: string
  path: string
  reason: string
  /** Translatable form of `reason` when the server wrote it itself (absent otherwise). */
  reason_code?: string
  reason_params?: Record<string, unknown>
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
  /** Parallel to `warnings`: code and params of each note, for translation (absent from older reports). */
  warning_codes?: CodedMessage[]
  /** Code and params of the reasons that are keys of `unsupported_by`. */
  unsupported_codes?: Record<string, CodedMessage>
  resumed: boolean
  /** Folders a simulation would create; absent from older reports and empty for a real import. */
  tree?: ImportTreeNode[] | null
  /** True when the preview was capped. */
  tree_truncated?: boolean
  /** Translatable form of the error of a failed job; null when the error is free text (absent from older reports). */
  failure?: CodedMessage | null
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
  /** Translatable form of `error` (absent or null when it is free text). */
  error_code?: string | null
  error_params?: Record<string, unknown> | null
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
    /** True when the server can write in the import folder (archives can then be deleted after an import). */
    writable: boolean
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

/** A sub-folder of the listing; at the top of the import folder a `mount` is a drive the host mounted. */
export interface ImportFolder {
  name: string
  mount: boolean
  /** Size of the drive of a mount, -1 when unknown or not a mount. */
  total_bytes: number
  free_bytes: number
}

/** A regular file that is not an archive: it is imported as one file. */
export interface ImportFile {
  name: string
  path: string
  size: number
  modified_at: string
}

export interface ImportListing {
  root: ImportRoot
  path: string
  groups: ArchiveGroup[]
  folders: ImportFolder[]
  files: ImportFile[]
}

export function getImports(signal?: AbortSignal): Promise<ImportOverview> {
  return request<ImportOverview>('/api/imports', signal ? { signal } : {})
}

export function listImportArchives(path: string, signal?: AbortSignal): Promise<ImportListing> {
  const q = new URLSearchParams({ root: 'import', path })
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
