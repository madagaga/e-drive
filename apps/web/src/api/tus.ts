// Minimal tus 1.0.0 client (creation extension): create -> PATCH chunks -> resume with HEAD.
// Written by hand to avoid a dependency; only what the e-drive server needs.

import { CSRF_HEADER, CSRF_VALUE, notifyUnauthenticated } from './client'

export const TUS_VERSION = '1.0.0'
export const DEFAULT_CHUNK_SIZE = 8 * 1024 * 1024
/** Delays (ms) between consecutive retries; the upload fails after the last one. */
export const DEFAULT_RETRY_DELAYS = [1000, 3000, 5000, 10000]

/** The upload was paused or canceled through `pause()` / `cancel()`. */
export class TusAbortError extends Error {
  constructor() {
    super('Upload aborted')
    this.name = 'TusAbortError'
  }
}

/** Stable failure kinds; the interface translates them (see `lib/uploadErrors.ts`). */
export type TusErrorCode =
  | 'sessionExpired'
  | 'tooLarge'
  | 'caseCollision'
  | 'folderExists'
  | 'spaceUnavailable'
  | 'spaceBusy'
  | 'noLocation'
  | 'badOffset'
  | 'network'
  | 'retriesExhausted'
  | 'stepFailed'

/** English texts: the `message` of the error, for logs and tests. The user sees the translated one. */
const ENGLISH: Record<Exclude<TusErrorCode, 'stepFailed'>, string> = {
  sessionExpired: 'Your session has expired',
  tooLarge: 'The file is larger than the server allows',
  caseCollision: 'A file whose name differs only by case already exists here',
  folderExists: 'A folder with this name already exists here',
  spaceUnavailable: 'The space is read-only, offline or suspended',
  spaceBusy: 'The space is busy (a scan is running): try the upload again in a moment',
  noLocation: 'The server did not return an upload location',
  badOffset: 'Invalid Upload-Offset from the server',
  network: 'Network error during upload',
  retriesExhausted: 'Upload failed after several retries',
}

export class TusError extends Error {
  readonly code: TusErrorCode
  readonly status: number | undefined
  /** Retrying would not help (bad request, refused, too large...). */
  readonly fatal: boolean
  /** Values for the translated message (`step` and `status` of `stepFailed`). */
  readonly params: Record<string, string | number>

  constructor(
    code: TusErrorCode,
    status: number | undefined,
    fatal: boolean,
    options?: { cause?: unknown; params?: Record<string, string | number> },
  ) {
    const params = options?.params ?? {}
    super(
      code === 'stepFailed' ? `Upload ${params.step} failed (HTTP ${params.status})` : ENGLISH[code],
      options && 'cause' in options ? { cause: options.cause } : undefined,
    )
    this.name = 'TusError'
    this.code = code
    this.status = status
    this.fatal = fatal
    this.params = params
  }
}

export interface TusOptions {
  file: Blob
  metadata: Record<string, string>
  endpoint?: string
  chunkSize?: number
  retryDelays?: number[]
  onProgress?: (offset: number, total: number) => void
  /** Injection points for tests. */
  fetchFn?: typeof fetch
  sleep?: (ms: number, signal: AbortSignal) => Promise<void>
}

export interface TusResult {
  url: string
  /** Final logical path in the space (`X-Edrive-Path`), when the server reported it. */
  path: string | undefined
}

/** Encodes a string as base64 of its UTF-8 bytes (tus metadata values). */
export function base64Utf8(value: string): string {
  const bytes = new TextEncoder().encode(value)
  let bin = ''
  for (const b of bytes) bin += String.fromCharCode(b)
  return btoa(bin)
}

export function encodeMetadata(meta: Record<string, string>): string {
  return Object.entries(meta)
    .map(([k, v]) => `${k} ${base64Utf8(v)}`)
    .join(',')
}

function defaultSleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) return reject(new TusAbortError())
    const t = setTimeout(() => {
      signal.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      clearTimeout(t)
      reject(new TusAbortError())
    }
    signal.addEventListener('abort', onAbort, { once: true })
  })
}

function decodePathHeader(v: string | null): string | undefined {
  if (!v) return undefined
  try {
    return decodeURIComponent(v)
  } catch {
    return v
  }
}

export class TusUpload {
  private readonly opts: Required<Pick<TusOptions, 'endpoint' | 'chunkSize' | 'retryDelays'>> & TusOptions
  private readonly fetchFn: typeof fetch
  private readonly sleep: (ms: number, signal: AbortSignal) => Promise<void>
  private controller: AbortController | null = null
  private location: string | null = null
  private offset = 0
  private path: string | undefined

  constructor(opts: TusOptions) {
    this.opts = {
      endpoint: '/api/uploads/',
      chunkSize: DEFAULT_CHUNK_SIZE,
      retryDelays: DEFAULT_RETRY_DELAYS,
      ...opts,
    }
    this.fetchFn = opts.fetchFn ?? ((input, init) => fetch(input, init))
    this.sleep = opts.sleep ?? defaultSleep
  }

  /** Upload URL once created (kept across pause/resume). */
  get url(): string | null {
    return this.location
  }

  /**
   * Runs (or resumes) the upload. Rejects with TusAbortError after pause()/cancel(),
   * with TusError on failure. Calling start() again after a pause or a failure resumes.
   */
  async start(): Promise<TusResult> {
    const controller = new AbortController()
    this.controller = controller
    const signal = controller.signal
    const total = this.opts.file.size
    let attempt = 0
    // After an interruption the server offset is the only truth: re-sync with HEAD.
    let needSync = this.location !== null

    for (;;) {
      try {
        if (this.location === null) {
          await this.create(signal)
          needSync = false
        }
        if (needSync) {
          await this.sync(signal)
          needSync = false
        }
        while (this.offset < total) {
          const before = this.offset
          await this.patch(signal)
          if (this.offset > before) attempt = 0
        }
        // Zero-length uploads finish on creation; nothing more to send.
        return { url: this.location as string, path: this.path }
      } catch (e) {
        if (signal.aborted || e instanceof TusAbortError) throw new TusAbortError()
        if (e instanceof TusError && e.fatal) {
          if (e.status === 404 || e.status === 410) {
            // The upload resource is gone on the server: start over once.
            if (this.location !== null && attempt === 0) {
              this.location = null
              this.offset = 0
              attempt++
              continue
            }
          }
          throw e
        }
        const delay = this.opts.retryDelays[attempt]
        if (delay === undefined) {
          throw e instanceof TusError ? e : new TusError('retriesExhausted', undefined, false, { cause: e })
        }
        attempt++
        await this.sleep(delay, signal)
        needSync = this.location !== null
      }
    }
  }

  /** Stops sending; the upload can be resumed with start(). */
  pause(): void {
    this.controller?.abort()
  }

  /** Stops sending and asks the server to discard the partial upload (best effort). */
  async cancel(): Promise<void> {
    this.pause()
    const url = this.location
    this.location = null
    this.offset = 0
    if (url === null) return
    try {
      await this.fetchFn(url, {
        method: 'DELETE',
        headers: this.headers(),
        credentials: 'same-origin',
      })
    } catch {
      // The server purges abandoned uploads by itself.
    }
  }

  private headers(extra: Record<string, string> = {}): Record<string, string> {
    return { 'Tus-Resumable': TUS_VERSION, [CSRF_HEADER]: CSRF_VALUE, ...extra }
  }

  private async send(url: string, init: RequestInit, signal: AbortSignal): Promise<Response> {
    let res: Response
    try {
      res = await this.fetchFn(url, { ...init, signal, credentials: 'same-origin' })
    } catch (cause) {
      if (signal.aborted) throw new TusAbortError()
      throw new TusError('network', undefined, false, { cause })
    }
    if (res.status === 401) notifyUnauthenticated()
    return res
  }

  private async create(signal: AbortSignal): Promise<void> {
    const res = await this.send(
      this.opts.endpoint,
      {
        method: 'POST',
        headers: this.headers({
          'Upload-Length': String(this.opts.file.size),
          'Upload-Metadata': encodeMetadata(this.opts.metadata),
        }),
      },
      signal,
    )
    if (res.status !== 201) throw await this.failure(res, 'create')
    const loc = res.headers.get('Location')
    if (!loc) throw new TusError('noLocation', res.status, true)
    this.location = loc
    this.offset = 0
    this.path = decodePathHeader(res.headers.get('X-Edrive-Path')) ?? this.path
    this.opts.onProgress?.(0, this.opts.file.size)
  }

  private async sync(signal: AbortSignal): Promise<void> {
    const res = await this.send(this.location as string, { method: 'HEAD', headers: this.headers() }, signal)
    if (res.status !== 200 && res.status !== 204) throw await this.failure(res, 'resume')
    const off = Number(res.headers.get('Upload-Offset'))
    if (!Number.isFinite(off) || off < 0) throw new TusError('badOffset', res.status, true)
    this.offset = off
    this.opts.onProgress?.(off, this.opts.file.size)
  }

  private async patch(signal: AbortSignal): Promise<void> {
    const end = Math.min(this.offset + this.opts.chunkSize, this.opts.file.size)
    const res = await this.send(
      this.location as string,
      {
        method: 'PATCH',
        headers: this.headers({
          'Content-Type': 'application/offset+octet-stream',
          'Upload-Offset': String(this.offset),
        }),
        body: this.opts.file.slice(this.offset, end),
      },
      signal,
    )
    if (res.status !== 204 && res.status !== 200) throw await this.failure(res, 'send')
    const off = Number(res.headers.get('Upload-Offset'))
    if (!Number.isFinite(off) || off < this.offset) {
      throw new TusError('badOffset', res.status, true)
    }
    this.offset = off
    const p = decodePathHeader(res.headers.get('X-Edrive-Path'))
    if (p) this.path = p
    this.opts.onProgress?.(off, this.opts.file.size)
  }

  private async failure(res: Response, step: 'create' | 'send' | 'resume'): Promise<TusError> {
    let text = ''
    try {
      text = await res.text()
    } catch {
      // body unavailable
    }
    const s = res.status
    if (s === 401) return new TusError('sessionExpired', s, true)
    if (s === 413) return new TusError('tooLarge', s, true)
    if (s === 409 && step === 'create') {
      if (text.includes('CASE_COLLISION')) {
        return new TusError('caseCollision', s, true)
      }
      if (text.includes('cannot be replaced')) {
        return new TusError('folderExists', s, true)
      }
      return new TusError('spaceUnavailable', s, true)
    }
    // The final PATCH of a replacing upload is refused while a scan (or another change) holds the space.
    if (s === 409 && step === 'send' && text.includes('scan already running')) {
      return new TusError('spaceBusy', s, true)
    }
    // 409 on PATCH means an offset mismatch: a HEAD re-sync fixes it. 5xx, 408, 423, 429 are transient.
    const transient = s >= 500 || s === 408 || s === 409 || s === 423 || s === 429
    return new TusError('stepFailed', s, !transient, { params: { step, status: s } })
  }
}
