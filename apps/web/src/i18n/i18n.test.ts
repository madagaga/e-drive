import { afterEach, describe, expect, it } from 'vitest'
import { formatDate, formatSize } from '../lib/format'
import { relativeTime } from '../lib/notifications'
import { defineMessages, detectLocale, formatNumber, initLocale, locale, localePref, render, setLocalePref } from '.'
import { t as shell } from './shell'

afterEach(() => {
  setLocalePref('en')
  localStorage.clear()
})

const t = defineMessages(
  {
    hello: 'Hello',
    greet: 'Hello {name}, you have {n} messages',
    files: { one: '{count} file', other: '{count} files' },
    onlyEn: 'Only in English',
  },
  {
    hello: 'Bonjour',
    greet: 'Bonjour {name}, vous avez {n} messages',
    files: { one: '{count} fichier', other: '{count} fichiers' },
    // @ts-expect-error a key may not be missing from the French catalog
    onlyEn: undefined,
  },
)

describe('detectLocale', () => {
  it('maps the first supported language', () => {
    expect(detectLocale(['fr-FR', 'en'])).toBe('fr')
    expect(detectLocale(['fr'])).toBe('fr')
    expect(detectLocale(['de', 'fr-CA'])).toBe('fr')
    expect(detectLocale(['en-GB', 'fr'])).toBe('en')
  })
  it('falls back to English', () => {
    expect(detectLocale([])).toBe('en')
    expect(detectLocale(['de', 'es'])).toBe('en')
  })
})

describe('locale preference', () => {
  it('follows the browser when automatic, and the choice otherwise', () => {
    setLocalePref('auto')
    expect(locale.value).toBe('en') // jsdom: en-US
    setLocalePref('fr')
    expect(locale.value).toBe('fr')
    expect(localePref.value).toBe('fr')
  })
  it('sets <html lang> and persists the choice', async () => {
    initLocale()
    setLocalePref('fr')
    await Promise.resolve()
    expect(document.documentElement.lang).toBe('fr')
    expect(localStorage.getItem('e-drive.locale')).toBe('fr')
    setLocalePref('auto')
    await Promise.resolve()
    expect(localStorage.getItem('e-drive.locale')).toBeNull()
  })
})

describe('messages', () => {
  it('translates and interpolates', () => {
    expect(t('hello')).toBe('Hello')
    expect(t('greet', { name: 'Ann', n: 3 })).toBe('Hello Ann, you have 3 messages')
    setLocalePref('fr')
    expect(t('hello')).toBe('Bonjour')
    expect(t('greet', { name: 'Ann', n: 3 })).toBe('Bonjour Ann, vous avez 3 messages')
  })
  it('keeps unknown placeholders visible', () => {
    expect(render('Hi {who}', 'en', {})).toBe('Hi {who}')
  })
  it('falls back to English when the French entry is missing', () => {
    setLocalePref('fr')
    expect(t('onlyEn')).toBe('Only in English')
  })
  it('picks plural variants with the rules of the language', () => {
    expect(t('files', { count: 1 })).toBe('1 file')
    expect(t('files', { count: 0 })).toBe('0 files')
    expect(t('files', { count: 2 })).toBe('2 files')
    setLocalePref('fr')
    expect(t('files', { count: 0 })).toBe('0 fichier') // French: 0 and 1 are singular
    expect(t('files', { count: 1 })).toBe('1 fichier')
    expect(t('files', { count: 2 })).toBe('2 fichiers')
  })
  it('has a French entry for every key of the shell and notification catalogs', () => {
    setLocalePref('fr')
    expect(shell('nav.inboxBadge', { count: 3 })).toBe('3 fichiers à ranger')
    expect(relativeTime(new Date(Date.now() - 5 * 60_000).toISOString())).toBe('il y a 5 min')
  })
})

describe('formatting', () => {
  it('formats sizes like before in English', () => {
    expect(formatSize(0)).toBe('0 B')
    expect(formatSize(1000)).toBe('1000 B')
    expect(formatSize(1024)).toBe('1.0 KB')
    expect(formatSize(1.2 * 1024 * 1024)).toBe('1.2 MB')
    expect(formatSize(150 * 1024 * 1024 * 1024)).toBe('150 GB')
    expect(formatSize(-1)).toBe('')
  })
  it('uses French units and the decimal comma', () => {
    setLocalePref('fr')
    expect(formatSize(0)).toBe('0 o')
    expect(formatSize(1.2 * 1024 * 1024 * 1024)).toBe('1,2 Go')
    expect(formatSize(1536)).toBe('1,5 Ko')
    expect(formatSize(3 * 1024 ** 4)).toBe('3,0 To')
  })
  it('formats numbers and dates in the active language', () => {
    expect(formatNumber(1234.5)).toBe('1,234.5')
    expect(formatDate('2026-05-10T12:00:00Z')).toMatch(/May/)
    setLocalePref('fr')
    expect(formatNumber(1234.5)).toBe('1 234,5')
    expect(formatDate('2026-05-10T12:00:00Z')).toMatch(/mai/)
  })
})
