import { afterEach, describe, expect, it } from 'vitest'
import type { BackupProgress } from '../api/backup'
import type { ImportProgress } from '../api/imports'
import { setLocalePref } from '../i18n'
import { progressText } from './backup'
import { progressLine } from './imports'

afterEach(() => setLocalePref('en'))

const bk = (over: Partial<BackupProgress>): BackupProgress => ({ kind: 'rsync', phase: 'Copying', item: '', bytes: 0, started_at: '', ...over })
const im = (over: Partial<ImportProgress>): ImportProgress => ({
  job_id: 'j', dry_run: false, phase: 'Importing', item: '', done: 0, total: 0, bytes: 0, started_at: '', ...over,
})

describe('server phases', () => {
  it('translates the backup phases and hides an unknown one', () => {
    setLocalePref('fr')
    expect(progressText(bk({ phase: 'Removing old snapshots' }))).toBe('Suppression des anciennes sauvegardes')
    expect(progressText(bk({ phase: 'Copying', item: 'Photos', bytes: 2048 }))).toBe('Copie : Photos (2,0 Ko)')
    expect(progressText(bk({ phase: 'Brand new phase' }))).toBe('En cours')
    setLocalePref('en')
    expect(progressText(bk({ phase: 'Brand new phase' }))).toBe('Working')
  })

  it('translates the import phases and hides an unknown one', () => {
    setLocalePref('fr')
    expect(progressLine(im({ phase: 'Reading the archives', item: 'a.zip' }))).toBe('Lecture des archives : a.zip')
    expect(progressLine(im({ phase: 'Creating albums' }))).toBe('Création des albums')
    expect(progressLine(im({ phase: 'Brand new phase' }))).toBe('En cours')
    setLocalePref('en')
    expect(progressLine(im({ phase: 'Brand new phase' }))).toBe('Working')
  })
})
