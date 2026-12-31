import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createToastSeries, dismissToast, holdToasts, pushToast, releaseToasts, useToasts } from './useToasts'

const { toasts } = useToasts()
const messages = () => toasts.value.map((t) => t.message)

beforeEach(() => {
  vi.useFakeTimers()
})
afterEach(() => {
  releaseToasts()
  while (toasts.value.length > 0) dismissToast(toasts.value[0]!.id)
  vi.useRealTimers()
})

describe('toasts', () => {
  it('shows three at most: the oldest go first', () => {
    for (const m of ['a', 'b', 'c', 'd']) pushToast(m)
    expect(messages()).toEqual(['b', 'c', 'd'])
  })

  it('never loses an error, and gives its full time to one that waited', () => {
    for (const m of ['e1', 'e2', 'e3', 'e4']) pushToast(m, { kind: 'error' })
    pushToast('ok')
    expect(messages()).toEqual(['e1', 'e2', 'e3'])
    vi.advanceTimersByTime(8000)
    expect(messages()).toEqual(['e4'])
    vi.advanceTimersByTime(7000)
    expect(messages()).toEqual(['e4'])
    vi.advanceTimersByTime(1000)
    expect(messages()).toEqual([])
  })

  it('says the same error once', () => {
    pushToast('offline', { kind: 'error' })
    pushToast('offline', { kind: 'error' })
    expect(messages()).toEqual(['offline'])
  })

  it('keeps them while the pointer is on them, also one that comes meanwhile', () => {
    pushToast('a')
    holdToasts()
    pushToast('b')
    vi.advanceTimersByTime(60_000)
    expect(messages()).toEqual(['a', 'b'])
    releaseToasts()
    vi.advanceTimersByTime(5000)
    expect(messages()).toEqual([])
  })
})

describe('toast series', () => {
  const make = (run = vi.fn()) => ({ run, series: createToastSeries<string>({ key: 'k', many: (n) => `${n} sorted`, undo: { label: 'Undo', run } }) })

  it('counts in one toast and undoes everything', () => {
    const { run, series } = make()
    series.add([['1', 'x']], 'x sorted')
    expect(messages()).toEqual(['x sorted'])
    vi.advanceTimersByTime(9000)
    series.add([['2', 'y'], ['3', 'z']], 'unused')
    expect(messages()).toEqual(['3 sorted'])
    vi.advanceTimersByTime(9000) // the time started again
    expect(messages()).toEqual(['3 sorted'])
    void toasts.value[0]!.action!.run()
    expect(run).toHaveBeenCalledWith(['x', 'y', 'z'])
  })

  it('forgets what was undone on its own, and starts again once closed', () => {
    const { series } = make()
    series.add([['1', 'x'], ['2', 'y'], ['3', 'z']], '')
    series.drop('2')
    expect(messages()).toEqual(['2 sorted'])
    series.drop('1')
    series.drop('3')
    expect(messages()).toEqual([])
    series.add([['4', 'w']], 'w sorted')
    expect(messages()).toEqual(['w sorted'])
  })
})
