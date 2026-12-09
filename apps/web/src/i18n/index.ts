import { computed, ref, watch } from 'vue'

// A tiny reactive i18n. English is the source language and the fallback; see README.md in this folder.

export type Locale = 'en' | 'fr'
export type LocalePref = 'auto' | Locale

export const LOCALES: readonly Locale[] = ['en', 'fr']

const KEY = 'e-drive.locale'

/** The first supported language of a `navigator.languages`-like list, else English. */
export function detectLocale(languages: readonly string[]): Locale {
  for (const l of languages) {
    const base = l.toLowerCase().split(/[-_]/)[0]
    if (base === 'fr') return 'fr'
    if (base === 'en') return 'en'
  }
  return 'en'
}

function browserLanguages(): readonly string[] {
  if (typeof navigator === 'undefined') return []
  return navigator.languages?.length ? navigator.languages : navigator.language ? [navigator.language] : []
}

function loadPref(): LocalePref {
  try {
    const v = localStorage.getItem(KEY)
    if (v === 'en' || v === 'fr') return v
  } catch {
    // storage unavailable: automatic
  }
  return 'auto'
}

/** The saved choice: 'auto' follows the browser. Stored per device, like the theme. */
export const localePref = ref<LocalePref>(loadPref())

/** The active language. */
export const locale = computed<Locale>(() => (localePref.value === 'auto' ? detectLocale(browserLanguages()) : localePref.value))

export function setLocalePref(pref: LocalePref): void {
  localePref.value = pref
}

function applyLang(l: Locale): void {
  if (typeof document !== 'undefined') document.documentElement.lang = l
}

/** Keeps <html lang> and the saved preference in step with the choice. Call once at startup. */
export function initLocale(): void {
  applyLang(locale.value)
  watch(locale, applyLang)
  watch(localePref, (p) => {
    try {
      if (p === 'auto') localStorage.removeItem(KEY)
      else localStorage.setItem(KEY, p)
    } catch {
      // ignored
    }
  })
}

// ---- Catalogs ----

type PluralCategory = 'zero' | 'one' | 'two' | 'few' | 'many' | 'other'
/** Variants chosen by `params.count`; `other` is required. */
export type PluralMessage = { other: string } & Partial<Record<Exclude<PluralCategory, 'other'>, string>>
export type Message = string | PluralMessage
export type Params = Record<string, string | number>

/** Chosen once per locale: Intl.PluralRules is not free to build. */
const rules = new Map<Locale, Intl.PluralRules>()
function pluralCategory(l: Locale, n: number): PluralCategory {
  let r = rules.get(l)
  if (!r) {
    r = new Intl.PluralRules(l)
    rules.set(l, r)
  }
  return r.select(n)
}

/** Renders a message: picks the plural variant by `count`, then replaces `{name}` placeholders. */
export function render(msg: Message, l: Locale, params?: Params): string {
  let text: string
  if (typeof msg === 'string') text = msg
  else {
    const n = Number(params?.count ?? 0)
    text = msg[pluralCategory(l, n)] ?? msg.other
  }
  if (!params) return text
  return text.replace(/\{(\w+)\}/g, (m, name: string) => (name in params ? String(params[name]) : m))
}

/**
 * Declares the messages of one area. `fr` must have exactly the keys of `en` (a missing or extra key is a type error).
 * Returns that area's `t(key, params?)`, reactive to the locale: use it in templates and computed values.
 */
export function defineMessages<const E extends Record<string, Message>>(
  en: E,
  fr: { [K in keyof E]: Message },
): (key: keyof E & string, params?: Params) => string {
  const catalogs: Record<Locale, Record<string, Message>> = { en, fr }
  return (key, params) => {
    const l = locale.value
    const msg = catalogs[l][key] ?? en[key]
    return msg === undefined ? key : render(msg, l, params)
  }
}

// ---- Formatting that follows the locale ----

const cache = new Map<string, Intl.NumberFormat | Intl.DateTimeFormat | Intl.RelativeTimeFormat>()
function cached<T extends Intl.NumberFormat | Intl.DateTimeFormat | Intl.RelativeTimeFormat>(id: string, make: () => T): T {
  let f = cache.get(id) as T | undefined
  if (!f) {
    f = make()
    cache.set(id, f)
  }
  return f
}

export function formatNumber(n: number, options?: Intl.NumberFormatOptions): string {
  const l = locale.value
  const f = options ? new Intl.NumberFormat(l, options) : cached(`n:${l}`, () => new Intl.NumberFormat(l))
  return f.format(n)
}

export function formatDateStyle(t: number | Date, options: Intl.DateTimeFormatOptions): string {
  const l = locale.value
  return cached(`d:${l}:${JSON.stringify(options)}`, () => new Intl.DateTimeFormat(l, options)).format(t)
}

/** "in 3 days", "2 hours ago": `unit` is an Intl.RelativeTimeFormat unit. */
export function formatRelative(value: number, unit: Intl.RelativeTimeFormatUnit): string {
  const l = locale.value
  return cached(`r:${l}`, () => new Intl.RelativeTimeFormat(l, { numeric: 'auto' })).format(value, unit)
}
