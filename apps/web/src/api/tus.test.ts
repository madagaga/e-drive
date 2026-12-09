import { describe, expect, it, vi } from 'vitest'
import { base64Utf8, encodeMetadata, TusAbortError, TusError, TusUpload, type TusOptions } from './tus'

interface Call {
  method: string
  url: string
  headers: Record<string, string>
  size: number
}

/** A tiny in-memory tus server behind a fetch mock. */
function fakeServer(
  opts: {
    /** Throw a network error on the Nth PATCH (1-based); `applied` tells whether the server got the chunk. */
    dropPatch?: { at: number; applied: boolean }
    createStatus?: number
    createBody?: string
    headStatus?: number
    patchStatus?: number
  } = {},
) {
  const calls: Call[] = []
  let offset = 0
  let patches = 0
  let created = false
  const fetchFn = vi.fn(async (input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> => {
    const headers = Object.fromEntries(new Headers(init.headers).entries())
    const size = init.body instanceof Blob ? init.body.size : 0
    const method = init.method ?? 'GET'
    calls.push({ method, url: String(input), headers, size })
    if (init.signal?.aborted) throw new DOMException('aborted', 'AbortError')

    if (method === 'POST') {
      if (opts.createStatus && opts.createStatus !== 201) {
        return new Response(opts.createBody ?? '', { status: opts.createStatus })
      }
      created = true
      return new Response(null, { status: 201, headers: { Location: '/api/uploads/abc' } })
    }
    if (method === 'HEAD') {
      if (opts.headStatus) return new Response(null, { status: opts.headStatus })
      return new Response(null, { status: 200, headers: { 'Upload-Offset': String(offset) } })
    }
    if (method === 'PATCH') {
      patches++
      if (opts.patchStatus) return new Response('', { status: opts.patchStatus })
      if (Number(headers['upload-offset']) !== offset) return new Response('', { status: 409 })
      if (opts.dropPatch && opts.dropPatch.at === patches) {
        if (opts.dropPatch.applied) offset += size
        throw new TypeError('network down')
      }
      offset += size
      return new Response(null, {
        status: 204,
        headers: { 'Upload-Offset': String(offset), 'X-Edrive-Path': '/docs/a%20(1).txt' },
      })
    }
    if (method === 'DELETE') return new Response(null, { status: 204 })
    throw new Error(`unexpected ${method}`)
  })
  return { fetchFn: fetchFn as unknown as typeof fetch, calls, get offset() { return offset }, get created() { return created } }
}

function make(server: ReturnType<typeof fakeServer>, extra: Partial<TusOptions> = {}) {
  return new TusUpload({
    file: new Blob(['0123456789']),
    metadata: { space_id: 's1', parent_path: '/docs', filename: 'a é.txt' },
    chunkSize: 4,
    retryDelays: [1, 1, 1],
    fetchFn: server.fetchFn,
    sleep: async () => {},
    ...extra,
  })
}

describe('tus metadata', () => {
  it('encodes values as base64 of UTF-8', () => {
    expect(base64Utf8('abc')).toBe('YWJj')
    expect(base64Utf8('é')).toBe('w6k=')
    expect(encodeMetadata({ a: 'x', b: 'y' })).toBe('a eA==,b eQ==')
  })
})

describe('TusUpload', () => {
  it('creates the upload then sends the file in chunks', async () => {
    const server = fakeServer()
    const progress: number[] = []
    const res = await make(server, { onProgress: (o) => progress.push(o) }).start()

    const [create, ...patches] = server.calls
    expect(create?.method).toBe('POST')
    expect(create?.url).toBe('/api/uploads/')
    expect(create?.headers['upload-length']).toBe('10')
    expect(create?.headers['tus-resumable']).toBe('1.0.0')
    expect(create?.headers['x-requested-with']).toBe('edrive')
    expect(create?.headers['upload-metadata']).toContain(`filename ${base64Utf8('a é.txt')}`)
    expect(create?.headers['upload-metadata']).toContain(`space_id ${base64Utf8('s1')}`)

    expect(patches.map((p) => [p.method, p.headers['upload-offset'], p.size])).toEqual([
      ['PATCH', '0', 4],
      ['PATCH', '4', 4],
      ['PATCH', '8', 2],
    ])
    for (const p of patches) {
      expect(p.url).toBe('/api/uploads/abc')
      expect(p.headers['content-type']).toBe('application/offset+octet-stream')
      expect(p.headers['x-requested-with']).toBe('edrive')
    }
    expect(progress).toEqual([0, 4, 8, 10])
    expect(res).toEqual({ url: '/api/uploads/abc', path: '/docs/a (1).txt' })
  })

  it('resumes after a dropped connection using HEAD, without resending bytes', async () => {
    // The server received the 2nd chunk but the response was lost.
    const server = fakeServer({ dropPatch: { at: 2, applied: true } })
    const res = await make(server).start()

    const methods = server.calls.map((c) => c.method)
    expect(methods).toEqual(['POST', 'PATCH', 'PATCH', 'HEAD', 'PATCH'])
    const last = server.calls[server.calls.length - 1]
    expect(last?.headers['upload-offset']).toBe('8')
    expect(last?.size).toBe(2)
    expect(server.offset).toBe(10)
    expect(res.path).toBe('/docs/a (1).txt')
  })

  it('resends the chunk when the server did not get it', async () => {
    const server = fakeServer({ dropPatch: { at: 2, applied: false } })
    await make(server).start()
    expect(server.calls.map((c) => c.method)).toEqual(['POST', 'PATCH', 'PATCH', 'HEAD', 'PATCH', 'PATCH'])
    expect(server.offset).toBe(10)
  })

  it('gives up after the last retry delay on persistent server errors', async () => {
    const server = fakeServer({ patchStatus: 503 })
    await expect(make(server).start()).rejects.toMatchObject({ name: 'TusError', status: 503 })
    // initial attempt + 3 retries
    expect(server.calls.filter((c) => c.method === 'PATCH')).toHaveLength(4)
  })

  it('does not retry fatal errors', async () => {
    const server = fakeServer({ createStatus: 413 })
    const err = await make(server).start().catch((e: unknown) => e)
    expect(err).toBeInstanceOf(TusError)
    expect((err as TusError).fatal).toBe(true)
    expect(server.calls).toHaveLength(1)
  })

  it('reports a case collision on creation', async () => {
    const server = fakeServer({ createStatus: 409, createBody: 'ERR_CASE_COLLISION: name collides' })
    await expect(make(server).start()).rejects.toThrow(/differs only by case/)
  })

  it('pause() aborts with TusAbortError and start() resumes from the server offset', async () => {
    const server = fakeServer()
    let up: TusUpload
    let paused = false
    up = make(server, {
      onProgress: (offset) => {
        if (offset === 4 && !paused) {
          paused = true
          up.pause()
        }
      },
    })
    await expect(up.start()).rejects.toBeInstanceOf(TusAbortError)
    expect(server.offset).toBe(4)

    // The instance keeps the upload URL: starting again resumes.
    const before = server.calls.length
    const res = await up.start()
    const resumed = server.calls.slice(before).map((c) => c.method)
    expect(resumed[0]).toBe('HEAD')
    expect(server.offset).toBe(10)
    expect(res.url).toBe('/api/uploads/abc')
  })

  it('cancel() aborts and terminates the upload on the server', async () => {
    const server = fakeServer()
    let up: TusUpload
    up = make(server, {
      onProgress: (offset) => {
        if (offset === 4) void up.cancel()
      },
    })
    await expect(up.start()).rejects.toBeInstanceOf(TusAbortError)
    await Promise.resolve()
    const del = server.calls.find((c) => c.method === 'DELETE')
    expect(del?.url).toBe('/api/uploads/abc')
    expect(del?.headers['x-requested-with']).toBe('edrive')
    expect(up.url).toBeNull()
  })

  it('creates nothing more than the upload for an empty file', async () => {
    const server = fakeServer()
    const up = make(server, { file: new Blob([]) })
    await up.start()
    expect(server.calls.map((c) => c.method)).toEqual(['POST'])
    expect(server.calls[0]?.headers['upload-length']).toBe('0')
  })

  it('starts over when the upload resource vanished on resume', async () => {
    const server = fakeServer({ headStatus: 404 })
    const up = make(server)
    // Pretend an earlier run created the upload and was interrupted.
    ;(up as unknown as { location: string }).location = '/api/uploads/old'
    await up.start()
    expect(server.calls.map((c) => c.method).slice(0, 3)).toEqual(['HEAD', 'POST', 'PATCH'])
    expect(server.offset).toBe(10)
  })
})
