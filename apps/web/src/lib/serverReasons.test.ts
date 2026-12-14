import { afterEach, describe, expect, it } from 'vitest'
import { setLocalePref } from '../i18n'
import { applyErrorText, backupRunNote, copyErrorText, importJobError, importReasonText, keepReason, suggestionReason } from './serverReasons'

afterEach(() => setLocalePref('en'))

describe('suggestionReason', () => {
  const journal = { reason: '2 similar files were moved to Admin/Bank', reason_code: 'journal', reason_params: { count: 2, path: 'Admin/Bank' } }
  it('translates the code in English and French', () => {
    expect(suggestionReason(journal)).toBe('2 similar files were moved to Admin/Bank')
    setLocalePref('fr')
    expect(suggestionReason(journal)).toBe('2 fichiers similaires ont été déplacés vers Admin/Bank')
    expect(suggestionReason({ reason: 'x', reason_code: 'folderName', reason_params: { folder: 'Trips' } })).toBe('Le nom du fichier correspond au dossier « Trips »')
  })
  it('falls back to the English text without a code, with an unknown code or with missing params', () => {
    setLocalePref('fr')
    expect(suggestionReason({ reason: 'Server text' })).toBe('Server text')
    expect(suggestionReason({ reason: 'Server text', reason_code: 'newCode', reason_params: {} })).toBe('Server text')
    expect(suggestionReason({ reason: 'Server text', reason_code: 'journal', reason_params: { count: 2 } })).toBe('Server text')
  })
})

describe('keepReason', () => {
  it('translates a code and falls back to the text', () => {
    setLocalePref('fr')
    expect(keepReason({ reason: 'Oldest', reason_code: 'oldest' })).toBe('Le plus ancien')
    expect(keepReason({ reason: 'Something new', reason_code: 'unknown' })).toBe('Something new')
    expect(keepReason({ reason: 'Oldest' })).toBe('Oldest')
    expect(keepReason({ reason: null, reason_code: null })).toBe('')
  })
})

describe('import causes', () => {
  it('translates the reason of an archive that was not read', () => {
    const e = { reason: 'the archive was not read: boom', reason_code: 'archive.notRead', reason_params: { error: 'boom' } }
    expect(importReasonText(e)).toBe('The archive was not read: boom')
    setLocalePref('fr')
    expect(importReasonText(e)).toBe('L’archive n’a pas été lue : boom')
    expect(importReasonText({ reason: 'an entry failed' })).toBe('an entry failed')
  })
  it('translates the error of a job, with sizes instead of bytes', () => {
    const job = { error: 'too many consecutive errors', error_code: 'import.tooManyErrors', error_params: {} }
    expect(importJobError(job)).toBe('Too many consecutive errors: the destination may be unavailable.')
    const room = { error: 'not enough room in "Photos"', error_code: 'import.notEnoughRoom', error_params: { space: 'Photos', needed: 2048, free: 1024 } }
    expect(importJobError(room)).toBe('Not enough room in "Photos": 2.0 KB are needed and 1.0 KB are free (simulate to see how much is new).')
    expect(importJobError({ ...room, error_params: { space: 'Photos' } })).toBe('not enough room in "Photos"')
    expect(importJobError({ error: 'disk error', error_code: null, error_params: null })).toBe('disk error')
    expect(importJobError({ error: null })).toBe('')
  })
})

describe('backupRunNote', () => {
  it('translates the notes of the server and keeps the text of a failure', () => {
    setLocalePref('fr')
    expect(backupRunNote({ error: 'canceled', error_code: 'canceled', error_params: {} })).toBe('Annulée')
    expect(backupRunNote({ error: 'skipped: a; b', error_code: 'skipped', error_params: { details: 'a; b' } })).toBe('Ignorés : a; b')
    expect(backupRunNote({ error: 'rsync: refused', error_code: null, error_params: null })).toBe('rsync: refused')
    expect(backupRunNote({ error: null })).toBe('')
    expect(backupRunNote(null)).toBe('')
  })
})

describe('copyErrorText', () => {
  it('translates a code and falls back to the text', () => {
    setLocalePref('fr')
    expect(copyErrorText({ error: '3 files could not be copied', error_code: 'copy.someFailed', error_params: { count: 3 } })).toBe('3 fichiers n’ont pas pu être copiés.')
    expect(copyErrorText({ error: 'a/b: boom' })).toBe('a/b: boom')
    expect(copyErrorText({ error: 'x', error_code: 'copy.future', error_params: {} })).toBe('x')
    expect(copyErrorText({})).toBe('')
  })
})

describe('applyErrorText', () => {
  it('reuses the API error translations', () => {
    setLocalePref('fr')
    expect(applyErrorText({ message: 'the space is read-only', code: 'read_only' })).toMatch(/^L’espace est en lecture seule\s: rien ne peut y être modifié\.$/)
    expect(applyErrorText({ message: 'weird failure', code: 'not_in_catalog' })).toBe('weird failure')
    expect(applyErrorText({ message: 'plain' })).toBe('plain')
  })
})
