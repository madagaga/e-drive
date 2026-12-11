import { describe, expect, it } from 'vitest'
import { mapLimit } from './mapLimit'

describe('mapLimit', () => {
  it('keeps input order and settles failures without rejecting', async () => {
    const res = await mapLimit([1, 2, 3, 4], 2, async (n) => {
      await new Promise((r) => setTimeout(r, 5 - n))
      if (n === 2) throw new Error('boom')
      return n * 10
    })
    expect(res.map((r) => r.status)).toEqual(['fulfilled', 'rejected', 'fulfilled', 'fulfilled'])
    expect(res[0]).toEqual({ status: 'fulfilled', value: 10 })
    expect((res[1] as PromiseRejectedResult).reason).toEqual(new Error('boom'))
    expect(res[3]).toEqual({ status: 'fulfilled', value: 40 })
  })

  it('never exceeds the concurrency limit', async () => {
    let running = 0
    let peak = 0
    await mapLimit(Array.from({ length: 10 }, (_, i) => i), 3, async () => {
      running++
      peak = Math.max(peak, running)
      await new Promise((r) => setTimeout(r, 2))
      running--
    })
    expect(peak).toBe(3)
  })

  it('handles empty input and a nonsensical limit', async () => {
    expect(await mapLimit([], 4, async () => 1)).toEqual([])
    const res = await mapLimit([1, 2], 0, async (n) => n)
    expect(res.map((r) => (r as PromiseFulfilledResult<number>).value)).toEqual([1, 2])
  })
})
