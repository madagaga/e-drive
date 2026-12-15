import { describe, expect, it } from 'vitest'
import { dirsOfRelativePath, planFolderUpload, splitRelative, walkEntries, type EntryLike } from './folderUpload'

describe('dirsOfRelativePath', () => {
  it('returns the folders of a relative path', () => {
    expect(dirsOfRelativePath('Photos/2024/a.jpg')).toEqual(['Photos', '2024'])
    expect(dirsOfRelativePath('a.txt')).toEqual([])
    expect(dirsOfRelativePath('')).toEqual([])
  })
  it('ignores empty and dot segments', () => {
    expect(dirsOfRelativePath('/a//./b/../c.txt')).toEqual(['a', 'b'])
  })
})

describe('planFolderUpload', () => {
  it('lists folders parents first and groups files', () => {
    const plan = planFolderUpload([
      { file: 'deep', dirs: ['A', 'B', 'C'] },
      { file: 'top', dirs: ['A'] },
      { file: 'loose', dirs: [] },
      { file: 'other', dirs: ['Z'] },
    ])
    expect(plan.folders).toEqual(['A', 'Z', 'A/B', 'A/B/C'])
    expect(plan.byDir.get('')).toEqual(['loose'])
    expect(plan.byDir.get('A')).toEqual(['top'])
    expect(plan.byDir.get('A/B/C')).toEqual(['deep'])
  })
  it('creates each folder once', () => {
    const plan = planFolderUpload([
      { file: 1, dirs: ['A', 'B'] },
      { file: 2, dirs: ['A', 'B'] },
    ])
    expect(plan.folders).toEqual(['A', 'A/B'])
    expect(plan.byDir.get('A/B')).toEqual([1, 2])
  })
  it('keeps empty folders', () => {
    const plan = planFolderUpload([], [['Empty', 'Sub']])
    expect(plan.folders).toEqual(['Empty', 'Empty/Sub'])
    expect(plan.byDir.size).toBe(0)
  })
  it('drops unusable segments', () => {
    const plan = planFolderUpload([{ file: 1, dirs: ['..', 'a', '', 'b/c'] }])
    expect(plan.folders).toEqual(['a'])
    expect(plan.byDir.get('a')).toEqual([1])
  })
})

describe('splitRelative', () => {
  it('splits the parent from the name', () => {
    expect(splitRelative('a/b/c')).toEqual(['a/b', 'c'])
    expect(splitRelative('a')).toEqual(['', 'a'])
  })
})

function fileEntry(name: string): EntryLike {
  return { isFile: true, isDirectory: false, name, file: (ok) => ok({ name } as File) }
}
function dirEntry(name: string, children: EntryLike[], batch = 2): EntryLike {
  return {
    isFile: false,
    isDirectory: true,
    name,
    createReader: () => {
      let i = 0
      return {
        readEntries: (ok) => {
          const out = children.slice(i, i + batch)
          i += batch
          ok(out)
        },
      }
    },
  }
}

describe('walkEntries', () => {
  it('recurses, reads every batch and reports empty folders', async () => {
    const root = dirEntry('Top', [fileEntry('a'), fileEntry('b'), fileEntry('c'), dirEntry('Sub', [fileEntry('d')]), dirEntry('Empty', [])])
    const res = await walkEntries([root, fileEntry('loose')])
    expect(res.files.map((f) => [f.dirs.join('/'), (f.file as { name: string }).name])).toEqual([
      ['Top', 'a'],
      ['Top', 'b'],
      ['Top', 'c'],
      ['Top/Sub', 'd'],
      ['', 'loose'],
    ])
    expect(res.emptyDirs).toEqual([['Top', 'Empty']])
    expect(res.failed).toBe(0)
  })
  it('counts unreadable entries', async () => {
    const bad: EntryLike = { isFile: true, isDirectory: false, name: 'x', file: (_ok, fail) => fail(new Error('denied')) }
    const res = await walkEntries([bad])
    expect(res.failed).toBe(1)
    expect(res.files).toEqual([])
  })
  it('stops when aborted', async () => {
    const res = await walkEntries([fileEntry('a')], { aborted: true })
    expect(res.files).toEqual([])
  })
})
