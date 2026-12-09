import { t } from '../i18n/userAgent'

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
/** True when summarizeUserAgent recognised nothing. */
export function isUnknownAgent(ua: string): boolean {
  return ua.trim() === '' || (!/^(Dart|okhttp)\b/.test(ua) && !BROWSERS.some(([k]) => ua.includes(k)) && !SYSTEMS.some(([k]) => ua.includes(k)))
}

export function summarizeUserAgent(ua: string): string {
  if (ua.trim() === '') return t('ua.unknown')
  // Native clients (Dart/Flutter, okhttp) identify themselves without a browser token.
  const native = /^(Dart|okhttp)\b/.exec(ua)
  const system = SYSTEMS.find(([k]) => ua.includes(k))?.[1]
  if (native) return system ? t('ua.appOn', { system }) : t('ua.app')
  const browser = BROWSERS.find(([k]) => ua.includes(k))?.[1]
  if (browser && system) return t('ua.browserOn', { browser, system })
  if (browser) return browser
  if (system) return t('ua.someBrowserOn', { system })
  return t('ua.unknown')
}
