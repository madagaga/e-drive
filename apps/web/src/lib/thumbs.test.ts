import { describe, expect, it } from 'vitest'
import type { MediaInfo } from '../api/types'
import { formatDuration, mayHaveThumb, thumbRetryDelay } from './thumbs'

function media(over: Partial<MediaInfo> = {}): MediaInfo {
  return {
    kind: 'image',
    mime: 'image/jpeg',
    taken_at: null,
    taken_source: null,
    width: null,
    height: null,
    duration_ms: null,
    has_thumb: false,
    thumb_status: 'pending',
    thumb_key: null,
    rotation: 0,
    ...over,
  }
}

describe('thumbRetryDelay', () => {
  it('starts at the server hint and grows to a cap', () => {
    expect(thumbRetryDelay(0, '1')).toBe(1000)
    expect(thumbRetryDelay(1, '1')).toBe(1500)
    expect(thumbRetryDelay(2, '1')).toBe(2250)
    expect(thumbRetryDelay(20, '1')).toBe(5000)
  })
  it('defaults to one second without a usable hint', () => {
    expect(thumbRetryDelay(0)).toBe(1000)
    expect(thumbRetryDelay(0, 'abc')).toBe(1000)
    expect(thumbRetryDelay(0, '0')).toBe(1000)
  })
  it('honours a longer hint', () => {
    expect(thumbRetryDelay(0, '3')).toBe(3000)
  })
})

describe('mayHaveThumb', () => {
  it('is false once the server gave up', () => {
    expect(mayHaveThumb(media({ thumb_status: 'pending' }))).toBe(true)
    expect(mayHaveThumb(media({ thumb_status: 'done', has_thumb: true }))).toBe(true)
    expect(mayHaveThumb(media({ thumb_status: 'unsupported' }))).toBe(false)
    expect(mayHaveThumb(media({ thumb_status: 'failed' }))).toBe(false)
  })
})

describe('formatDuration', () => {
  it('formats seconds, minutes and hours', () => {
    expect(formatDuration(7000)).toBe('0:07')
    expect(formatDuration(65_400)).toBe('1:05')
    expect(formatDuration(3_723_000)).toBe('1:02:03')
  })
  it('rounds short clips up to one second and hides unknown values', () => {
    expect(formatDuration(200)).toBe('0:01')
    expect(formatDuration(0)).toBe('')
    expect(formatDuration(null)).toBe('')
    expect(formatDuration(undefined)).toBe('')
  })
})
