import { afterEach, describe, expect, it } from 'vitest'
import type { CopyJob, RemoteEntry } from '../api/federation'
import { setLocalePref } from '../i18n'
import { canRemoveGrant, canRevoke, canWrite, copyStatusText, crumbsOf, grantStateLabels, isFinished, looksLikeShareLink, parentOf, roleLabel, sortEntries } from './federation'

afterEach(() => setLocalePref('en'))

const entry = (name: string, kind: 'file' | 'folder'): RemoteEntry => ({ name, path: name, kind, size: 0, mtime: '', version: 'v', has_thumb: false })

describe('grants', () => {
  it('can be revoked only while live, and removed once ended', () => {
    expect(canRevoke({ state: 'active' })).toBe(true)
    expect(canRevoke({ state: 'inactive' })).toBe(true)
    for (const s of ['released', 'revoked', 'expired'] as const) {
      expect(canRevoke({ state: s })).toBe(false)
      expect(canRemoveGrant({ state: s })).toBe(true)
    }
    expect(canRemoveGrant({ state: 'active' })).toBe(false)
  })
  it('labels the states in both languages', () => {
    expect(grantStateLabels.released).toBe('Removed by recipient')
    setLocalePref('fr')
    expect(grantStateLabels.released).toBe('Retiré par le destinataire')
    expect(roleLabel('editor')).toBe('Lecture et écriture')
  })
})

describe('remote disks', () => {
  it('writes only as an editor on a share that is still there', () => {
    expect(canWrite({ role: 'editor', state: 'active' })).toBe(true)
    expect(canWrite({ role: 'editor', state: 'gone' })).toBe(false)
    expect(canWrite({ role: 'viewer', state: 'active' })).toBe(false)
  })
  it('sorts folders first, then by name with numbers in order', () => {
    const names = sortEntries([entry('b.txt', 'file'), entry('img10.jpg', 'file'), entry('Z', 'folder'), entry('img2.jpg', 'file'), entry('a', 'folder')]).map((e) => e.name)
    expect(names).toEqual(['a', 'Z', 'b.txt', 'img2.jpg', 'img10.jpg'])
  })
  it('builds the breadcrumb of a path', () => {
    expect(parentOf('a/b/c.txt')).toBe('a/b')
    expect(parentOf('c.txt')).toBe('')
    expect(crumbsOf('Holidays', '')).toEqual([{ name: 'Holidays', path: '' }])
    expect(crumbsOf('Holidays', 'a/b')).toEqual([
      { name: 'Holidays', path: '' },
      { name: 'a', path: 'a' },
      { name: 'b', path: 'a/b' },
    ])
  })
})

describe('copy jobs', () => {
  const job = (over: Partial<CopyJob>): CopyJob => ({
    id: 'j', disk_id: 'd', space_id: 's', dest_path: '', state: 'running', files: 3, skipped: 2, failed: 0, folders: 1, bytes: 10, started_at: '2026-01-01T00:00:00Z', ...over,
  })
  it('says where the job stands', () => {
    expect(copyStatusText(job({}))).toBe('Copying… 3 copied, 2 already in your e-drive.')
    expect(copyStatusText(job({ state: 'done' }))).toBe('Copy finished: 3 copied, 2 already in your e-drive.')
    expect(copyStatusText(job({ state: 'failed', error: 'boom' }))).toBe('The copy did not complete: boom')
    expect(isFinished(job({}))).toBe(false)
    expect(isFinished(job({ state: 'canceled' }))).toBe(true)
  })
})

describe('looksLikeShareLink', () => {
  const token = 'a'.repeat(32)
  it('accepts the address of a public link', () => {
    expect(looksLikeShareLink(`https://alice.example/p/${token}`)).toBe(true)
    expect(looksLikeShareLink(`  https://alice.example/sub/p/${token}  `)).toBe(true)
  })
  it('refuses anything else', () => {
    expect(looksLikeShareLink('')).toBe(false)
    expect(looksLikeShareLink('hello')).toBe(false)
    expect(looksLikeShareLink('https://alice.example/p/short')).toBe(false)
    expect(looksLikeShareLink(`ftp://alice.example/p/${token}`)).toBe(false)
    expect(looksLikeShareLink(`https://alice.example/q/${token}`)).toBe(false)
  })
})
