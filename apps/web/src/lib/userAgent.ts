// Short device description from a User-Agent header ("Firefox on Linux").

const BROWSERS: ReadonlyArray<readonly [token: string, name: string]> = [
  ['Edg/', 'Edge'],
  ['EdgA/', 'Edge'],
  ['OPR/', 'Opera'],
  ['SamsungBrowser/', 'Samsung Internet'],
  ['Firefox/', 'Firefox'],
  ['FxiOS/', 'Firefox'],
  ['CriOS/', 'Chrome'],
  ['Chrome/', 'Chrome'],
  ['Safari/', 'Safari'],
]

// Order matters: Android UAs also contain "Linux", iPhones contain "Mac OS X".
const SYSTEMS: ReadonlyArray<readonly [token: string, name: string]> = [
  ['Android', 'Android'],
  ['iPhone', 'iOS'],
  ['iPad', 'iOS'],
  ['Windows', 'Windows'],
  ['CrOS', 'ChromeOS'],
  ['Mac OS X', 'macOS'],
  ['Macintosh', 'macOS'],
  ['Linux', 'Linux'],
]

/** "Firefox on Linux", "Chrome", "Android app" or "Unknown device" when nothing is recognised. */
export function summarizeUserAgent(ua: string): string {
  if (ua.trim() === '') return 'Unknown device'
  // Native clients (Dart/Flutter, okhttp) identify themselves without a browser token.
  const native = /^(Dart|okhttp)\b/.exec(ua)
  const system = SYSTEMS.find(([t]) => ua.includes(t))?.[1]
  if (native) return system ? `e-drive app on ${system}` : 'e-drive app'
  const browser = BROWSERS.find(([t]) => ua.includes(t))?.[1]
  if (browser && system) return `${browser} on ${system}`
  if (browser) return browser
  if (system) return `Browser on ${system}`
  return 'Unknown device'
}
