import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { login } from './auth'
import { ApiError, describeError, NetworkError, request, setUnauthenticatedHandler } from './client'
import { fileUrl, listNodes, trashNode } from './spaces'

function json(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  })
}

let fetchMock: ReturnType<typeof vi.fn>

beforeEach(() => {
  fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
})

afterEach(() => {
  vi.unstubAllGlobals()
  setUnauthenticatedHandler(null)
})

function lastInit(): RequestInit {
  return fetchMock.mock.calls[fetchMock.mock.calls.length - 1]?.[1] as RequestInit
}

describe('request headers', () => {
  it.each(['POST', 'PUT', 'PATCH', 'DELETE'])('sends X-Requested-With on %s', async (method) => {
    fetchMock.mockResolvedValue(json(200, {}))
    await request('/api/x', { method })
    expect(new Headers(lastInit().headers).get('X-Requested-With')).toBe('edrive')
    expect(lastInit().credentials).toBe('same-origin')
  })

  it('does not add it on GET', async () => {
    fetchMock.mockResolvedValue(json(200, {}))
    await request('/api/x')
    expect(new Headers(lastInit().headers).has('X-Requested-With')).toBe(false)
  })

  it('serializes json bodies', async () => {
    fetchMock.mockResolvedValue(json(200, { ok: true }))
    await request('/api/x', { method: 'POST', json: { a: 1 } })
    expect(lastInit().body).toBe('{"a":1}')
    expect(new Headers(lastInit().headers).get('Content-Type')).toBe('application/json')
  })

  it('typed helpers go through the same path', async () => {
    fetchMock.mockResolvedValue(json(200, { id: 'n', path: '/a' }))
    await trashNode('s 1', '/a b')
    expect(fetchMock.mock.calls[0]?.[0]).toBe('/api/spaces/s%201/nodes?path=%2Fa%20b')
    expect(lastInit().method).toBe('DELETE')
    expect(new Headers(lastInit().headers).get('X-Requested-With')).toBe('edrive')

    fetchMock.mockResolvedValue(json(200, { path: '/', items: [], space_status: 'active', refreshed: true }))
    await listNodes('s1', '/Docs')
    expect(lastInit().method).toBe('GET')
    expect(fileUrl('s1', '/a&b.pdf', true)).toBe('/api/spaces/s1/files?path=%2Fa%26b.pdf&inline=1')
  })
})

describe('401 handling', () => {
  it('calls the session-expiry handler on 401 unauthenticated', async () => {
    const handler = vi.fn()
    setUnauthenticatedHandler(handler)
    fetchMock.mockResolvedValue(json(401, { error: 'unauthenticated' }))
    await expect(request('/api/spaces')).rejects.toMatchObject({ status: 401, error: 'unauthenticated' })
    expect(handler).toHaveBeenCalledOnce()
  })

  it('does not treat a failed login (401) as an expired session', async () => {
    const handler = vi.fn()
    setUnauthenticatedHandler(handler)
    fetchMock.mockResolvedValue(json(401, { error: 'invalid_credentials' }))
    await expect(login({ password: 'x', totp_code: '123456' })).rejects.toBeInstanceOf(ApiError)
    expect(handler).not.toHaveBeenCalled()
  })

  it('does not call the handler when the caller opted out, even for unauthenticated', async () => {
    const handler = vi.fn()
    setUnauthenticatedHandler(handler)
    fetchMock.mockResolvedValue(json(401, { error: 'unauthenticated' }))
    await expect(request('/api/auth/me', { noSessionExpiry: true })).rejects.toBeInstanceOf(ApiError)
    expect(handler).not.toHaveBeenCalled()
  })
})

describe('errors', () => {
  it('exposes the typed conflict code', async () => {
    fetchMock.mockResolvedValue(json(409, { error: 'conflict', code: 'scan_running' }))
    const err = await request('/api/x', { method: 'PATCH' }).catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).code).toBe('scan_running')
    expect(describeError(err)).toMatch(/scan or another change is running/)
  })

  it('reads the retry delay of a 429 from the body, then from the header', async () => {
    fetchMock.mockResolvedValueOnce(json(429, { error: 'too_many', retry_after_seconds: 42 }, { 'Retry-After': '7' }))
    const a = await request('/api/auth/login', { method: 'POST' }).catch((e: unknown) => e)
    expect((a as ApiError).retryAfter).toBe(42)

    fetchMock.mockResolvedValueOnce(new Response('slow down', { status: 429, headers: { 'Retry-After': '30' } }))
    const b = await request('/api/auth/login', { method: 'POST' }).catch((e: unknown) => e)
    expect((b as ApiError).retryAfter).toBe(30)
  })

  it('wraps network failures', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    const err = await request('/api/x').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(NetworkError)
    expect(describeError(err)).toMatch(/unreachable/)
  })

  it('returns undefined for 204', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }))
    await expect(request('/api/auth/logout', { method: 'POST' })).resolves.toBeUndefined()
  })
})
