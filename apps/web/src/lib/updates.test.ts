import { describe, expect, it } from 'vitest'
import { compareSemver, describeBlockReason, parseSemver, waitForVersion } from './updates'

describe('semver', () => {
  it('parses plain X.Y.Z only', () => {
    expect(parseSemver('1.2.3')).toEqual([1, 2, 3])
    expect(parseSemver('v10.0.1')).toEqual([10, 0, 1])
    for (const bad of ['', 'dev', '1.2', '1.2.3-rc1', '1.2.3.4', 'main']) expect(parseSemver(bad)).toBeNull()
  })

  it('compares numerically, not lexically', () => {
    expect(compareSemver('1.10.0', '1.9.9')).toBeGreaterThan(0)
    expect(compareSemver('1.2.3', '1.2.3')).toBe(0)
    expect(compareSemver('0.9.0', '1.0.0')).toBeLessThan(0)
    expect(compareSemver('dev', '1.0.0')).toBeNull()
  })
})

describe('describeBlockReason', () => {
  it('explains the refusals and passes unknown ones through', () => {
    expect(describeBlockReason('image update required')).toContain('docker compose pull')
    expect(describeBlockReason('something else')).toBe('something else')
  })
})

describe('waitForVersion', () => {
  const noSleep = () => Promise.resolve()

  it('keeps polling while the server is down or still old', async () => {
    const answers: Array<string | Error> = [new Error('down'), '1.0.0', new Error('down'), '1.1.0']
    let calls = 0
    const ok = await waitForVersion('1.1.0', {
      readVersion: () => {
        const a = answers[calls++]
        return a instanceof Error ? Promise.reject(a) : Promise.resolve(a as string)
      },
      sleep: noSleep,
    })
    expect(ok).toBe(true)
    expect(calls).toBe(4)
  })

  it('gives up at the deadline', async () => {
    let t = 0
    const ok = await waitForVersion('2.0.0', {
      readVersion: () => Promise.resolve('1.0.0'),
      sleep: () => {
        t += 1000
        return Promise.resolve()
      },
      now: () => t,
      timeoutMs: 5000,
    })
    expect(ok).toBe(false)
    expect(t).toBeGreaterThanOrEqual(5000)
  })
})
