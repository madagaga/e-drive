import { describe, expect, it } from 'vitest'
import { summarizeUserAgent } from './userAgent'

describe('summarizeUserAgent', () => {
  it('names the browser and the system', () => {
    expect(summarizeUserAgent('Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0')).toBe('Firefox on Linux')
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36',
      ),
    ).toBe('Chrome on Windows')
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36 Edg/126.0.0.0',
      ),
    ).toBe('Edge on Windows')
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15',
      ),
    ).toBe('Safari on macOS')
  })

  it('prefers Android and iOS over the generic Linux / macOS tokens', () => {
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36',
      ),
    ).toBe('Chrome on Android')
    expect(
      summarizeUserAgent(
        'Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1',
      ),
    ).toBe('Safari on iOS')
  })

  it('recognises native clients', () => {
    expect(summarizeUserAgent('Dart/3.4 (dart:io)')).toBe('e-drive app')
    expect(summarizeUserAgent('okhttp/4.12.0')).toBe('e-drive app')
  })

  it('degrades gracefully', () => {
    expect(summarizeUserAgent('')).toBe('Unknown device')
    expect(summarizeUserAgent('   ')).toBe('Unknown device')
    expect(summarizeUserAgent('curl/8.5.0')).toBe('Unknown device')
    expect(summarizeUserAgent('Something (Linux)')).toBe('Browser on Linux')
    expect(summarizeUserAgent('Firefox/1')).toBe('Firefox')
  })
})
