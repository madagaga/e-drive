import { request } from './client'
import type { Schemas } from './schema'

// Import endpoints: files, folders and archives of the import folder, or public links; simulation, progress,
// resume, report.

export type ImportMode = Schemas['ImportJob']['mode']
/** The import folder is the only folder the server reads from. */
export type ImportRoot = NonNullable<Schemas['ImportSource']['root']>
export type ImportStatus = Schemas['ImportStatus']
export type PhotosLayout = Schemas['ImportRules']['photos_layout']

export type ImportSource = Schemas['ImportSource']

export type ImportRules = Schemas['ImportRules']

export type ImportRequest = Schemas['ImportRequest']

/** A message in its translatable form; the English text travels beside it. */
export type CodedMessage = Schemas['CodedMessage']

export type ImportReportError = Schemas['ImportReportError']

export type ImportDestination = Schemas['ImportDestination']

/** A folder of the preview of a simulation (first 3 levels below the destination folder). */
export type ImportTreeNode = Schemas['ImportTreeNode']

export type ImportReport = Schemas['ImportReport']

export type ImportJob = Schemas['ImportJob']

export type ImportProgress = Schemas['ImportProgress']

export type ImportOverview = Schemas['ImportOverview']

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

export type ImportListing = Schemas['ImportListing']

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
