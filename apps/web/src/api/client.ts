// TODO: generate the types and operations from api/openapi.yaml (the API source of truth).
// Until then this layer is hand-written: see types.ts, auth.ts and spaces.ts.

import { translateServer } from '../i18n/server'
import { t } from '../i18n/shell'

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

/** Codes that only repeat the HTTP status: the message of the status is used. */
const GENERIC_CODES = new Set(['not_found', 'conflict', 'invalid', 'internal'])

/** Human-readable message for any error thrown by the API layer (in the language of the interface). */
export function describeError(e: unknown): string {
  if (e instanceof NetworkError) return t('error.network')
  if (e instanceof ApiError) {
    switch (e.code) {
      case 'offline':
        return t('error.offline')
      case 'suspended':
        return t('error.suspended')
      case 'scan_running':
        return t('error.scanRunning')
      case 'case_collision':
        return t('error.caseCollision')
      case 'cross_space_not_supported':
        return t('error.crossSpace')
    }
    // Any other code the catalog knows is translated; a code it does not know shows the server's own text (a newer
    // server). The generic codes say no more than the status does.
    if (e.code && !GENERIC_CODES.has(e.code)) {
      const text = translateServer(`apiError.${e.code}`, {}, '')
      if (text !== '') return text
      if (e.error && e.status !== 500) return e.error
    }
    switch (e.status) {
      case 400:
        return t('error.400')
      case 401:
        return t('error.401')
      case 403:
        return t('error.403')
      case 404:
        return t('error.404')
      case 409:
        return t('error.409')
      case 413:
        return t('error.413')
      case 429:
        return t('error.429')
    }
    return t('error.http', { status: e.status })
  }
  if (e instanceof Error) return e.message
  return t('error.unknown')
}
export function getVersion(signal?: AbortSignal) {
  return request<import('./types').VersionInfo>('/api/version', signal ? { signal } : {})
}
