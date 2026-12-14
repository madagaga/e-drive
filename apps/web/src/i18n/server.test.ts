import { afterEach, describe, expect, it } from 'vitest'
import { ApiError, describeError } from '../api/client'
import type { Alert } from '../api/settings'
import type { AppNotification } from '../api/notifications'
import { alertMessage } from '../lib/alerts'
import { unsupportedLines, warningLines } from '../lib/imports'
import { notificationBody, notificationTitle } from '../lib/notifications'
import { setLocalePref } from '.'
import { cleanParams, hasServerText, toolEnables, translateServer } from './server'

afterEach(() => setLocalePref('en'))

function notif(over: Partial<AppNotification>): AppNotification {
  return { id: 1, kind: 'k', severity: 'info', title: 'Server title', body: 'Server body', link: '', created_at: '2026-05-10T12:00:00Z', read_at: null, ...over }
}

describe('translateServer', () => {
  it('uses the catalog when the key is known and the params are complete', () => {
    expect(translateServer('notif.update.available.body', { latest: '1.2.0', current: '1.1.0' }, 'x')).toBe('Version 1.2.0 is available (current 1.1.0).')
    setLocalePref('fr')
    expect(translateServer('notif.update.available.body', { latest: '1.2.0', current: '1.1.0' }, 'x')).toBe('La version 1.2.0 est disponible (actuelle : 1.1.0).')
  })
  it('falls back to the server text for an unknown key or a missing param', () => {
    expect(translateServer('notif.nope.title', {}, 'English text')).toBe('English text')
    expect(translateServer('notif.update.available.body', { latest: '1.2.0' }, 'English text')).toBe('English text')
    expect(translateServer('toString', {}, 'English text')).toBe('English text')
    expect(hasServerText('apiError.name_taken')).toBe(true)
    expect(hasServerText('apiError.nope')).toBe(false)
  })
  it('keeps only strings and numbers as params', () => {
    expect(cleanParams({ a: 'x', b: 2, c: null, d: { e: 1 }, f: true })).toEqual({ a: 'x', b: 2 })
    expect(cleanParams(undefined)).toEqual({})
  })
  it('picks plural variants with count', () => {
    expect(translateServer('notif.duplicates.found.body', { count: 1 }, 'x')).toBe('1 new group of duplicate or similar files is waiting for review.')
    expect(translateServer('notif.duplicates.found.body', { count: 4 }, 'x')).toBe('4 new groups of duplicate or similar files are waiting for review.')
    setLocalePref('fr')
    expect(translateServer('notif.duplicates.found.body', { count: 4 }, 'x')).toMatch(/^4 nouveaux groupes/)
  })
})

describe('notifications', () => {
  it('renders a known code in English and in French', () => {
    const n = notif({ code: 'import.done', params: { imported: 12, duplicates: 3, errors: 0 } })
    expect(notificationTitle(n)).toBe('Import finished')
    expect(notificationBody(n)).toBe('12 files imported, 3 duplicates skipped, 0 errors.')
    setLocalePref('fr')
    expect(notificationTitle(n)).toBe('Import terminé')
    expect(notificationBody(n)).toBe('Fichiers importés : 12, doublons ignorés : 3, erreurs : 0.')
  })
  it('keeps the server text for an unknown code, a missing code and a body without entry', () => {
    setLocalePref('fr')
    expect(notificationTitle(notif({ code: 'brand.new', params: {} }))).toBe('Server title')
    expect(notificationBody(notif({ code: 'brand.new', params: {} }))).toBe('Server body')
    expect(notificationTitle(notif({}))).toBe('Server title')
    // A failed backup is titled in French but its body is the error of the run, as the server wrote it.
    const failed = notif({ code: 'backup.rsync.failed', params: { error: 'disk gone' }, body: 'disk gone' })
    expect(notificationTitle(failed)).toBe('Échec de la sauvegarde')
    expect(notificationBody(failed)).toBe('disk gone')
  })
  it('renders the name of a space', () => {
    setLocalePref('fr')
    expect(notificationTitle(notif({ code: 'space.offline', params: { space: 'Photos' } }))).toBe('L’espace « Photos » est hors ligne')
  })
})

describe('instance alerts', () => {
  const alert = (over: Partial<Alert>): Alert => ({ id: 'a', severity: 'warning', code: '', params: {}, message: 'Server message', tab: 'system', ...over })
  it('translates the missing tool alert, naming the feature after the tool', () => {
    const a = alert({ code: 'tool.missing', params: { tool: 'vipsthumbnail', feature: 'thumbnails of pictures' } })
    expect(alertMessage(a)).toBe('vipsthumbnail is not installed. This turns off: thumbnails of pictures.')
    setLocalePref('fr')
    expect(alertMessage(a)).toBe('vipsthumbnail n’est pas installé. Cela désactive : miniatures des images.')
    expect(toolEnables('ffmpeg', 'x')).toBe('Vignettes des vidéos')
    expect(toolEnables('unknown-tool', 'Whatever')).toBe('Whatever')
  })
  it('falls back to the server message', () => {
    setLocalePref('fr')
    expect(alertMessage(alert({}))).toBe('Server message')
    expect(alertMessage(alert({ code: 'future.code', params: {} }))).toBe('Server message')
    expect(alertMessage(alert({ code: 'disk.full', params: { space: 'Photos' } }))).toBe('Server message') // percent is missing
    expect(alertMessage(alert({ code: 'disk.full', params: { space: 'Photos', percent: 93 } }))).toContain('93')
  })
})

describe('import report texts', () => {
  it('translates the notes and the reasons, and keeps the unknown ones', () => {
    const r = {
      warnings: ['the archives were kept because some entries could not be imported', 'something new'],
      warning_codes: [{ code: 'archives.kept', params: {} }],
      unsupported_by: { 'Gmail is not imported': 3, 'In the Google Photos trash': 1, Mystery: 1 },
      unsupported_codes: { 'Gmail is not imported': { code: 'skip.product', params: { product: 'Gmail' } }, 'In the Google Photos trash': { code: 'skip.photosTrash', params: {} } },
    }
    expect(warningLines(r)).toEqual(['The archives were kept because some entries could not be imported.', 'something new'])
    setLocalePref('fr')
    expect(warningLines(r)[0]).toMatch(/^Les archives ont été conservées/)
    expect(unsupportedLines(r)).toEqual(expect.arrayContaining([expect.stringContaining('Gmail n’est pas importé'), expect.stringContaining('Dans la corbeille de Google Photos'), expect.stringContaining('Mystery')]))
  })
})

describe('API errors', () => {
  const err = (status: number, body: Record<string, unknown>) => new ApiError(status, String(body.error ?? ''), body)
  it('translates the codes of the catalog', () => {
    const e = err(409, { error: 'x: name already taken', code: 'name_taken' })
    expect(describeError(e)).toBe('An item with that name already exists.')
    setLocalePref('fr')
    expect(describeError(e)).toBe('Un élément portant ce nom existe déjà.')
    expect(describeError(err(507, { error: 'no space left', code: 'storage_full' }))).toBe('Le disque est plein.')
    expect(describeError(err(400, { error: 'invalid file name', code: 'invalid_name' }))).toBe('Ce nom n’est pas valide.')
  })
  it('shows the server text for a code it does not know, and the status message for no code or a generic one', () => {
    setLocalePref('fr')
    expect(describeError(err(400, { error: 'Brand new problem', code: 'brand_new' }))).toBe('Brand new problem')
    expect(describeError(err(404, { error: 'not found', code: 'not_found' }))).toBe('Cet élément n’existe plus.')
    expect(describeError(err(409, { error: 'conflict' }))).toBe('Un élément portant ce nom existe déjà.')
    expect(describeError(err(500, { error: 'internal error', code: 'internal' }))).toMatch(/erreur/)
  })
})
