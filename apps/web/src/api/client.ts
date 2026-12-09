// TODO: generate the types and operations from api/openapi.yaml (the API source of truth).
// Until then this layer is hand-written: see types.ts, auth.ts and spaces.ts.

export class ApiError extends Error {
  readonly status: number
  readonly body: unknown
  /** Short machine-readable error from the server (`error` field). */
  readonly error: string | undefined
  /** Typed conflict code (`offline`, `suspended`, `scan_running`, `case_collision`, ...). */
  readonly code: string | undefined
  /** Seconds to wait before retrying (429 only). */
  readonly retryAfter: number | undefined

  constructor(status: number, message: string, body?: unknown, retryAfter?: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.body = body
    const rec = isRecord(body) ? body : undefined
    this.error = typeof rec?.error === 'string' ? rec.error : undefined
    this.code = typeof rec?.code === 'string' ? rec.code : undefined
    this.retryAfter = retryAfter
  }
}

/** Network failure (server unreachable, request aborted, etc.). */
export class NetworkError extends Error {
  constructor(message: string, options?: { cause?: unknown }) {
    super(message, options)
    this.name = 'NetworkError'
  }
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null
}

/** Header required by the server on every mutating request (CSRF protection). */
export const CSRF_HEADER = 'X-Requested-With'
export const CSRF_VALUE = 'edrive'

const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS'])

export function isMutating(method: string): boolean {
  return !SAFE_METHODS.has(method.toUpperCase())
}

type UnauthenticatedHandler = () => void
let onUnauthenticated: UnauthenticatedHandler | null = null

/** Registers the callback run when a protected route answers 401 `unauthenticated`. */
export function setUnauthenticatedHandler(fn: UnauthenticatedHandler | null): void {
  onUnauthenticated = fn
}

/** Lets other transports (tus) report an expired session the same way. */
export function notifyUnauthenticated(): void {
  onUnauthenticated?.()
}

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  /** Request body, sent as JSON. */
  json?: unknown
  /**
   * Do not treat a 401 as an expired session. Used by login/setup, where 401 means
   * "wrong credentials". (Only a 401 whose error is `unauthenticated` counts anyway.)
   */
  noSessionExpiry?: boolean
}

export async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const { json, noSessionExpiry, ...init } = opts
  const method = (init.method ?? 'GET').toUpperCase()
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (isMutating(method)) headers.set(CSRF_HEADER, CSRF_VALUE)

  let body: string | undefined
  if (json !== undefined) {
    body = JSON.stringify(json)
    if (!headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  }

  let res: Response
  try {
    res = await fetch(path, { ...init, method, headers, body, credentials: 'same-origin' })
  } catch (cause) {
    throw new NetworkError('Server unreachable', { cause })
  }

  const isJson = res.headers.get('Content-Type')?.includes('application/json') ?? false
  let parsed: unknown
  if (res.status !== 204) {
    try {
      parsed = isJson ? await res.json() : await res.text()
    } catch {
      parsed = undefined
    }
  }

  if (!res.ok) {
    const rec = isRecord(parsed) ? parsed : undefined
    const msg = typeof rec?.error === 'string' ? rec.error : `HTTP ${res.status}`
    let retryAfter: number | undefined
    if (res.status === 429) {
      const fromBody = rec?.retry_after_seconds
      const fromHeader = Number(res.headers.get('Retry-After'))
      if (typeof fromBody === 'number') retryAfter = fromBody
      else if (Number.isFinite(fromHeader) && fromHeader > 0) retryAfter = fromHeader
    }
    const err = new ApiError(res.status, msg, parsed, retryAfter)
    if (res.status === 401 && err.error === 'unauthenticated' && !noSessionExpiry) {
      onUnauthenticated?.()
    }
    throw err
  }
  return parsed as T
}

/** Human-readable message for any error thrown by the API layer. */
export function describeError(e: unknown): string {
  if (e instanceof NetworkError) return 'The server is unreachable. Check your connection and try again.'
  if (e instanceof ApiError) {
    switch (e.code) {
      case 'offline':
        return 'The space is offline. Reconnect the disk and try again.'
      case 'suspended':
        return 'The space is suspended after a scan found many missing files. Run a full rescan to confirm.'
      case 'scan_running':
        return 'A scan or another change is running on this space. Try again in a moment.'
      case 'case_collision':
        return 'An item whose name differs only by upper/lower case already exists here.'
      case 'cross_space_not_supported':
        return 'Moving items to another space is not supported yet.'
    }
    switch (e.status) {
      case 400:
        return 'The request was rejected as invalid.'
      case 401:
        return 'Your session has expired. Sign in again.'
      case 403:
        return 'The request was refused by the server.'
      case 404:
        return 'The item no longer exists.'
      case 409:
        return 'An item with that name already exists.'
      case 413:
        return 'The file is larger than the server allows.'
      case 429:
        return 'Too many attempts. Try again later.'
    }
    return `The server reported an error (HTTP ${e.status}).`
  }
  if (e instanceof Error) return e.message
  return 'Something went wrong.'
}

export function getVersion(signal?: AbortSignal) {
  return request<import('./types').VersionInfo>('/api/version', signal ? { signal } : {})
}
