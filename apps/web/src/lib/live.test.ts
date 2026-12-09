import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { canPlayCodec, createLongPress, liveVideoOf, similarityLabel, similarTitle } from './live'

describe('liveVideoOf', () => {
  it('is the video id of a paired still only', () => {
    expect(liveVideoOf({ kind: 'image', live_video: 'v1' })).toBe('v1')
    expect(liveVideoOf({ kind: 'image', live_video: null })).toBeNull()
    expect(liveVideoOf({ kind: 'image' })).toBeNull()
    expect(liveVideoOf({ kind: 'video', live_video: 'v1' })).toBeNull()
  })
})

describe('createLongPress', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('starts after the delay and stops on release', () => {
    const start = vi.fn()
    const stop = vi.fn()
    const p = createLongPress(start, stop, 400)
    p.down(10, 10)
    vi.advanceTimersByTime(399)
    expect(start).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(start).toHaveBeenCalledTimes(1)
    expect(p.active).toBe(true)
    p.up()
    expect(stop).toHaveBeenCalledTimes(1)
    expect(p.active).toBe(false)
  })

  it('a short tap does nothing', () => {
    const start = vi.fn()
    const stop = vi.fn()
    const p = createLongPress(start, stop, 400)
    p.down(0, 0)
    vi.advanceTimersByTime(200)
    p.up()
    vi.advanceTimersByTime(1000)
    expect(start).not.toHaveBeenCalled()
    expect(stop).not.toHaveBeenCalled()
  })

  it('a finger that moves is panning, not pressing', () => {
    const start = vi.fn()
    const p = createLongPress(start, vi.fn(), 400, 10)
    p.down(0, 0)
    p.move(3, 4) // within the slop
    vi.advanceTimersByTime(100)
    p.move(30, 0)
    vi.advanceTimersByTime(1000)
    expect(start).not.toHaveBeenCalled()
  })

  it('a move after the press fired does not stop it', () => {
    const stop = vi.fn()
    const p = createLongPress(vi.fn(), stop, 100, 10)
    p.down(0, 0)
    vi.advanceTimersByTime(100)
    p.move(50, 50)
    expect(stop).not.toHaveBeenCalled()
    p.up()
    expect(stop).toHaveBeenCalledTimes(1)
  })

  it('a second press starts over', () => {
    const start = vi.fn()
    const p = createLongPress(start, vi.fn(), 100)
    p.down(0, 0)
    vi.advanceTimersByTime(60)
    p.down(0, 0)
    vi.advanceTimersByTime(60)
    expect(start).not.toHaveBeenCalled()
    vi.advanceTimersByTime(40)
    expect(start).toHaveBeenCalledTimes(1)
  })
})

describe('canPlayCodec', () => {
  const none = () => ''
  const only = (...ok: string[]) => (t: string) => (ok.includes(t) ? 'probably' : '')

  it('tries the video when the codec is unknown', () => {
    expect(canPlayCodec('video/mp4', null, none)).toBe(true)
    expect(canPlayCodec('video/mp4', undefined, none)).toBe(true)
    expect(canPlayCodec('video/mp4', '', none)).toBe(true)
  })

  it('asks the browser with the codec, then with a full codec string', () => {
    expect(canPlayCodec('video/mp4', 'avc1', only('video/mp4; codecs="avc1"'))).toBe(true)
    expect(canPlayCodec('video/mp4', 'avc1', only('video/mp4; codecs="avc1.42E01E"'))).toBe(true)
    expect(canPlayCodec('video/mp4', 'hvc1', only('video/mp4; codecs="avc1"'))).toBe(false)
    expect(canPlayCodec('video/mp4', 'hvc1', none)).toBe(false)
    expect(canPlayCodec('video/mp4', 'xyz1', none)).toBe(false)
  })

  it('tests QuickTime as MP4', () => {
    expect(canPlayCodec('video/quicktime', 'avc1', only('video/mp4; codecs="avc1"'))).toBe(true)
  })
})

describe('similar strip labels', () => {
  it('titles the strip with its count once known', () => {
    expect(similarTitle(null)).toBe('Similar photos')
    expect(similarTitle(0)).toBe('Similar photos (0)')
    expect(similarTitle(7)).toBe('Similar photos (7)')
  })
  it('labels the distance', () => {
    expect(similarityLabel(0)).toBe('Identical')
    expect(similarityLabel(2)).toBe('Nearly identical')
    expect(similarityLabel(6)).toBe('Similar')
  })
})
