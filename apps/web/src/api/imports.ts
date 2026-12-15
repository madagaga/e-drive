import { ApiError, CSRF_HEADER, CSRF_VALUE, NetworkError, notifyUnauthenticated, request } from './client'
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

export type ImportUpload = Schemas['ImportUpload']

/** An upload that was canceled through its `signal`. */
export class UploadAbortError extends Error {
  constructor() {
    super('Upload aborted')
    this.name = 'UploadAbortError'
  }
}

/**
 * Sends an archive (zip, tar, tar.gz, tar.bz2) to the server as the raw request body (streamed to disk there, never held in memory), telling
 * `onProgress` how many bytes are on their way. It uses XMLHttpRequest: fetch cannot report the progress of an upload.
 */
export function uploadImportArchive(file: File, onProgress?: (sent: number, total: number) => void, signal?: AbortSignal): Promise<ImportUpload> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new UploadAbortError())
      return
    }
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `/api/imports/uploads?${new URLSearchParams({ name: file.name }).toString()}`)
    xhr.withCredentials = true
    xhr.responseType = 'text'
    xhr.setRequestHeader(CSRF_HEADER, CSRF_VALUE)
    xhr.setRequestHeader('Accept', 'application/json')
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')
    const abort = () => xhr.abort()
    signal?.addEventListener('abort', abort, { once: true })
    const done = () => signal?.removeEventListener('abort', abort)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress?.(e.loaded, e.total)
    }
    xhr.onload = () => {
      done()
      let body: unknown
      try {
        body = JSON.parse(xhr.responseText)
      } catch {
        body = undefined
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(body as ImportUpload)
        return
      }
      const rec = typeof body === 'object' && body !== null ? (body as Record<string, unknown>) : undefined
      const err = new ApiError(xhr.status, typeof rec?.error === 'string' ? rec.error : `HTTP ${xhr.status}`, body)
      if (xhr.status === 401 && err.error === 'unauthenticated') notifyUnauthenticated()
      reject(err)
    }
    xhr.onerror = () => {
      done()
      reject(new NetworkError('Server unreachable'))
    }
    xhr.onabort = () => {
      done()
      reject(new UploadAbortError())
    }
    xhr.send(file)
  })
}

/** Discards an uploaded archive that was not imported. */
export function deleteImportUpload(id: string): Promise<void> {
  return request<void>(`/api/imports/uploads/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
