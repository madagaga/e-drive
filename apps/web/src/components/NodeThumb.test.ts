import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MediaInfo } from '../api/types'
import NodeThumb from './NodeThumb.vue'

function media(over: Partial<MediaInfo> = {}): MediaInfo {
  return {
    kind: 'image',
    mime: 'image/jpeg',
    taken_at: null,
    taken_source: null,
    width: 100,
    height: 50,
    duration_ms: null,
    has_thumb: false,
    thumb_status: 'pending',
    thumb_key: null,
    rotation: 0,
    ...over,
  }
}

const props = (m: MediaInfo) => ({ spaceId: 's1', nodeId: 'n1', media: m })

describe('NodeThumb', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    URL.createObjectURL = vi.fn(() => 'blob:thumb')
    URL.revokeObjectURL = vi.fn()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('shows a ready thumbnail through its content-keyed URL', async () => {
    const w = mount(NodeThumb, { props: props(media({ has_thumb: true, thumb_status: 'done', thumb_key: 'abc123' })) })
    await flushPromises()
    expect(w.find('img').attributes('src')).toBe('/api/spaces/s1/nodes/n1/thumb?v=abc123')
    expect(w.find('img').attributes('loading')).toBe('lazy')
    expect(w.find('img').classes()).not.toContain('on')
    await w.find('img').trigger('load')
    expect(w.find('img').classes()).toContain('on')
  })

  it('keeps only the placeholder for formats that have no thumbnail', async () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const w = mount(NodeThumb, { props: props(media({ thumb_status: 'unsupported' })) })
    await flushPromises()
    expect(w.find('img').exists()).toBe(false)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('polls while the thumbnail is being generated, then shows it', async () => {
    const answers = [new Response('{}', { status: 202, headers: { 'Retry-After': '1' } }), new Response(new Blob(['x']), { status: 200 })]
    const fetchMock = vi.fn(() => Promise.resolve(answers.shift()!))
    vi.stubGlobal('fetch', fetchMock)
    const w = mount(NodeThumb, { props: props(media()) })
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(w.find('img').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1000)
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(w.find('img').attributes('src')).toBe('blob:thumb')
    w.unmount()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:thumb')
  })

  it('stops asking when the server says no thumbnail will exist', async () => {
    const fetchMock = vi.fn(() => Promise.resolve(new Response('{}', { status: 404 })))
    vi.stubGlobal('fetch', fetchMock)
    const w = mount(NodeThumb, { props: props(media()) })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(10_000)
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(w.find('img').exists()).toBe(false)
  })

  it('stops polling when the card goes away', async () => {
    const fetchMock = vi.fn(() => Promise.resolve(new Response('{}', { status: 202 })))
    vi.stubGlobal('fetch', fetchMock)
    const w = mount(NodeThumb, { props: props(media()) })
    await flushPromises()
    w.unmount()
    await vi.advanceTimersByTimeAsync(30_000)
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('badges videos with their duration', async () => {
    const w = mount(NodeThumb, {
      props: props(media({ kind: 'video', mime: 'video/mp4', duration_ms: 65_000, thumb_status: 'unsupported' })),
    })
    expect(w.find('.badge').text()).toBe('1:05')
  })
})
