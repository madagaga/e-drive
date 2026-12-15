// Pure helpers of the search feature: query normalisation, result locations, snippets, debouncing.
import type { SearchKind } from '../api/types'
import { t } from '../i18n/drive'

/** Delay between the last keystroke and the search request. */
export const SEARCH_DEBOUNCE_MS = 250

/** Trims the query and collapses runs of whitespace ("  a   b " -> "a b"). */
export function normalizeQuery(q: string): string {
  return q.trim().replace(/\s+/g, ' ')
}

/**
 * True when the query holds at least one letter or digit. The server searches words only:
 * "-", "*" or quotes alone have nothing to match, so no request is worth sending.
 */
export function hasSearchableText(q: string): boolean {
  return /[\p{L}\p{N}]/u.test(q)
}

/** Lower case without diacritics, to compare names the way the server does. */
function fold(s: string): string {
  return s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
}

/** The words of a query: runs of letters and digits, folded (case and diacritics). */
export function queryWords(q: string): string[] {
  return fold(q).split(/[^\p{L}\p{N}]+/u).filter((w) => w !== '')
}

/**
 * True when every word of the query is part of one of the fields (the filter of the lists that are already loaded,
 * like the server's name search but on substrings). A query without any word keeps everything.
 */
export function matchesText(q: string, ...fields: string[]): boolean {
  const words = queryWords(q)
  if (words.length === 0) return true
  const hay = fold(fields.join(' '))
  return words.every((w) => hay.includes(w))
}

/** Reads one parameter of a location search string ("?q=a&select=b"). */
export function queryParam(search: string, key: string): string | null {
  return new URLSearchParams(search).get(key)
}

/** "Photos › Trips › 2024" for a hit in /Trips/2024 of the space "Photos"; just the space name at its root. */
export function hitLocation(hit: { space_name: string; parent_path: string }): string {
  const segs = hit.parent_path.split('/').filter((s) => s !== '')
  return [hit.space_name, ...segs].join(' › ')
}

/** The type filters of the search page, in display order (the first one is "everything"). */
export const SEARCH_KINDS: ReadonlyArray<{ id: SearchKind | '' }> = [{ id: '' }, { id: 'documents' }, { id: 'images' }, { id: 'videos' }, { id: 'folders' }]

/** The label of a type filter, in the active language. */
export function searchKindLabel(id: SearchKind | ''): string {
  switch (id) {
    case 'documents':
      return t('search.kindDocuments')
    case 'images':
      return t('search.kindImages')
    case 'videos':
      return t('search.kindVideos')
    case 'folders':
      return t('search.kindFolders')
    default:
      return t('search.kindAll')
  }
}

/** Reads the kind filter of a location search string; anything unknown means "all". */
export function kindParam(search: string): SearchKind | '' {
  const k = queryParam(search, 'kind')
  return SEARCH_KINDS.some((s) => s.id === k && k !== '') ? (k as SearchKind) : ''
}

/** A piece of a snippet: plain text, highlighted or not. */
export interface SnippetPart {
  text: string
  mark: boolean
}

const MARK_OPEN = '\u0002'
const MARK_CLOSE = '\u0003'

/**
 * Splits a snippet of the server into plain-text parts. Only the two markers U+0002 / U+0003 mean anything
 * (they become highlights); every other control character is dropped. The parts are text, to be rendered
 * through interpolation: the snippet is never HTML.
 */
export function snippetParts(snippet: string): SnippetPart[] {
  const parts: SnippetPart[] = []
  let mark = false
  let cur = ''
  const flush = () => {
    if (cur !== '') parts.push({ text: cur, mark })
    cur = ''
  }
  for (const ch of snippet) {
    if (ch === MARK_OPEN) {
      flush()
      mark = true
    } else if (ch === MARK_CLOSE) {
      flush()
      mark = false
    } else {
      cur += /\p{Cc}/u.test(ch) ? ' ' : ch
    }
  }
  flush()
  return parts
}

export interface Debouncer<A extends unknown[]> {
  /** Schedules fn with these arguments, replacing any pending call. */
  call: (...args: A) => void
  /** Runs the pending call now (no-op when none is pending). */
  flush: () => void
  /** Drops the pending call. */
  cancel: () => void
}

export function createDebouncer<A extends unknown[]>(fn: (...args: A) => void, ms: number): Debouncer<A> {
  let timer: ReturnType<typeof setTimeout> | null = null
  let pending: A | null = null
  const cancel = () => {
    if (timer !== null) clearTimeout(timer)
    timer = null
    pending = null
  }
  const flush = () => {
    if (pending === null) return
    const args = pending
    cancel()
    fn(...args)
  }
  const call = (...args: A) => {
    if (timer !== null) clearTimeout(timer)
    pending = args
    timer = setTimeout(flush, ms)
  }
  return { call, flush, cancel }
}
