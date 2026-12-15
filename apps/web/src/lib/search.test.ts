import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  SEARCH_DEBOUNCE_MS,
  createDebouncer,
  hasSearchableText,
  hitLocation,
  kindParam,
  matchesText,
  normalizeQuery,
  queryParam,
  snippetParts,
} from './search'

describe('normalizeQuery', () => {
  it('trims and collapses whitespace', () => {
    expect(normalizeQuery('  final   docx \t')).toBe('final docx')
    expect(normalizeQuery('   ')).toBe('')
  })
})

describe('hasSearchableText', () => {
  it('needs a letter or a digit, in any script', () => {
    expect(hasSearchableText('rep')).toBe(true)
    expect(hasSearchableText('v2')).toBe(true)
    expect(hasSearchableText('résumé')).toBe(true)
    expect(hasSearchableText('日本')).toBe(true)
    expect(hasSearchableText('-*"()')).toBe(false)
    expect(hasSearchableText('')).toBe(false)
  })
})

describe('queryParam', () => {
  it('decodes parameters', () => {
    expect(queryParam('?q=a%20b%26c&select=x', 'q')).toBe('a b&c')
    expect(queryParam('?q=a', 'select')).toBeNull()
    expect(queryParam('', 'q')).toBeNull()
  })
})

describe('hitLocation', () => {
  it('joins the space and the folders', () => {
    expect(hitLocation({ space_name: 'Photos', parent_path: '/Trips/2024' })).toBe('Photos › Trips › 2024')
  })
  it('shows only the space for a root item', () => {
    expect(hitLocation({ space_name: 'Docs', parent_path: '/' })).toBe('Docs')
    expect(hitLocation({ space_name: 'Docs', parent_path: '' })).toBe('Docs')
  })
})

describe('snippetParts', () => {
  it('turns the two markers into highlighted parts', () => {
    expect(snippetParts('the \u0002budget\u0003 of the \u0002year\u0003')).toEqual([
      { text: 'the ', mark: false },
      { text: 'budget', mark: true },
      { text: ' of the ', mark: false },
      { text: 'year', mark: true },
    ])
  })
  it('keeps markup as text: nothing but the markers is special', () => {
    const parts = snippetParts('<img src=x onerror=alert(1)> \u0002<b>bold</b>\u0003 &amp;')
    expect(parts.map((p) => p.text).join('')).toBe('<img src=x onerror=alert(1)> <b>bold</b> &amp;')
    expect(parts.filter((p) => p.mark).map((p) => p.text)).toEqual(['<b>bold</b>'])
  })
  it('drops other control characters and tolerates unbalanced markers', () => {
    expect(snippetParts('a\u0001b\nc')).toEqual([{ text: 'a b c', mark: false }])
    expect(snippetParts('\u0002open')).toEqual([{ text: 'open', mark: true }])
    expect(snippetParts('close\u0003 after')).toEqual([
      { text: 'close', mark: false },
      { text: ' after', mark: false },
    ])
    expect(snippetParts('')).toEqual([])
  })
})

describe('kindParam', () => {
  it('accepts the known kinds only', () => {
    expect(kindParam('?q=a&kind=documents')).toBe('documents')
    expect(kindParam('?q=a&kind=folders')).toBe('folders')
    expect(kindParam('?q=a&kind=bogus')).toBe('')
    expect(kindParam('?q=a')).toBe('')
  })
})

describe('createDebouncer', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('runs once, with the last arguments, after the quiet period', () => {
    const fn = vi.fn()
    const d = createDebouncer(fn, SEARCH_DEBOUNCE_MS)
    expect(SEARCH_DEBOUNCE_MS).toBe(250)
    d.call('r')
    vi.advanceTimersByTime(200)
    d.call('re')
    vi.advanceTimersByTime(200)
    d.call('rep')
    expect(fn).not.toHaveBeenCalled()
    vi.advanceTimersByTime(249)
    expect(fn).not.toHaveBeenCalled()
    vi.advanceTimersByTime(1)
    expect(fn).toHaveBeenCalledTimes(1)
    expect(fn).toHaveBeenCalledWith('rep')
  })

  it('flush runs the pending call at once, only once', () => {
    const fn = vi.fn()
    const d = createDebouncer(fn, 250)
    d.call('a')
    d.flush()
    d.flush()
    vi.advanceTimersByTime(1000)
    expect(fn).toHaveBeenCalledTimes(1)
  })

  it('cancel drops the pending call', () => {
    const fn = vi.fn()
    const d = createDebouncer(fn, 250)
    d.call('a')
    d.cancel()
    d.flush()
    vi.advanceTimersByTime(1000)
    expect(fn).not.toHaveBeenCalled()
  })
})

describe('matchesText', () => {
  it('needs every word, in any order, anywhere in the fields, without case or accents', () => {
    expect(matchesText('', 'a')).toBe(true)
    expect(matchesText('._-', 'a')).toBe(true)
    expect(matchesText('resume FINAL', 'Résumé_final-v2.docx')).toBe(true)
    expect(matchesText('final report', 'Résumé_final-v2.docx')).toBe(false)
    expect(matchesText('alpha', 'x.txt', 'projects/alpha')).toBe(true)
    expect(matchesText('pha', 'alpha.md')).toBe(true)
  })
})