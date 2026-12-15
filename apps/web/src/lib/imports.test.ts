import { describe, expect, it } from 'vitest'
import type { ArchiveGroup, ImportJob, ImportProgress, ImportReport, ImportTreeNode } from '../api/imports'
import {
  buildRequest,
  buildTree,
  canDeleteArchives,
  childPath,
  driveSummary,
  hasArchives,
  isArchivePath,
  treeFolderLine,
  canResume,
  defaultForm,
  durationLabel,
  groupSelected,
  groupSummary,
  missingWarning,
  parentFolder,
  parseUrls,
  progressLine,
  progressPercent,
  reportLines,
  spaceWarning,
  statusView,
  toggleGroup,
  unsupportedLines,
  validateFolder,
  validateImportDestination,
  validateImportForm,
  validateImportSource,
  validateUrl,
  validateArchiveFile,
  uploadPercent,
} from './imports'

function group(over: Partial<ArchiveGroup> = {}): ArchiveGroup {
  const part = (n: number) => ({ name: `takeout-001-${String(n).padStart(3, '0')}.zip`, path: `takeout-001-${String(n).padStart(3, '0')}.zip`, size: 1024 ** 3, modified_at: '', number: n })
  return { name: 'takeout-001', size: 3 * 1024 ** 3, parts: [part(1), part(2), part(3)], missing: [], ...over }
}

function report(over: Partial<ImportReport> = {}): ImportReport {
  return {
    job_id: 'j', mode: 'folder', dry_run: false, status: 'done', started_at: '', finished_at: '', duration_seconds: 5, archives: [],
    imported: 8, imported_bytes: 2048, duplicates: 1, duplicate_bytes: 100, unsupported: 4, unsupported_by: { 'Gmail is not imported': 3, 'In the Google Photos trash': 1 },
    errors: 0, error_list: [], errors_truncated: false, metadata_files: 4, albums: [{ name: 'Trip', imported: 2, duplicates: 1 }], albums_created: 1,
    destinations: [], archives_deleted: [], warnings: [], resumed: false, ...over,
  }
}

function validForm() {
  return { ...defaultForm(), selected: ['takeout-001-001.zip'], space: 's1' }
}

describe('parseUrls and validateUrl', () => {
  it('splits on blanks and newlines and drops duplicates', () => {
    expect(parseUrls('https://a/x.zip\n  https://b/y.zip \nhttps://a/x.zip\n\n')).toEqual(['https://a/x.zip', 'https://b/y.zip'])
    expect(parseUrls('   ')).toEqual([])
  })

  it('accepts https, and http only when the server does', () => {
    expect(validateUrl('https://example.com/a.zip', false)).toBeNull()
    expect(validateUrl('http://example.com/a.zip', false)).toMatch(/https/)
    expect(validateUrl('http://example.com/a.zip', true)).toBeNull()
    expect(validateUrl('ftp://example.com/a.zip', true)).toMatch(/https/)
    expect(validateUrl('not an address', false)).toMatch(/not an address/)
    expect(validateUrl('https://user:pw@example.com/a.zip', false)).toMatch(/user name/)
  })
})

describe('validateImportForm', () => {
  it('accepts a complete form', () => {
    expect(validateImportForm(validForm(), false)).toBeNull()
  })

  it('needs a source', () => {
    expect(validateImportForm({ ...validForm(), selected: [] }, false)).toMatch(/archive/)
    expect(validateImportForm({ ...validForm(), mode: 'url', urls: '' }, false)).toMatch(/address/)
    expect(validateImportForm({ ...validForm(), mode: 'url', urls: 'http://x.example/a.zip' }, false)).toMatch(/https/)
    expect(validateImportForm({ ...validForm(), mode: 'url', urls: 'https://x.example/a.zip' }, false)).toBeNull()
  })

  it('needs a space, and a valid folder (the root is allowed)', () => {
    expect(validateImportForm({ ...validForm(), space: '' }, false)).toMatch(/space/)
    expect(validateImportForm({ ...validForm(), folder: '' }, false)).toBeNull()
    expect(validateImportForm({ ...validForm(), folder: '../up' }, false)).toMatch(/\.\./)
  })

  it('accepts files, folders and archives of the import folder', () => {
    expect(validateImportForm({ ...validForm(), selected: ['docs/report.pdf', 'usb/photos'] }, false)).toBeNull()
    expect(validateImportSource({ ...validForm(), selected: [] }, false)).toMatch(/file, folder or archive/)
    expect(validateImportSource({ ...validForm(), selected: Array.from({ length: 201 }, (_, i) => 'f' + i) }, false)).toMatch(/at most 200/)
  })

  it('checks a folder', () => {
    expect(validateFolder('Photos/Google')).toBeNull()
    expect(validateFolder('')).toBeNull()
    expect(validateFolder('a/../b')).toMatch(/\.\./)
    expect(validateFolder('a\\b')).toMatch(/backslash/)
  })
})

describe('source and destination validation', () => {
  it('checks the source alone', () => {
    expect(validateImportSource(validForm(), false)).toBeNull()
    expect(validateImportSource({ ...validForm(), selected: [] }, false)).toMatch(/archive/)
    expect(validateImportSource({ ...validForm(), mode: 'url', urls: 'http://x.example/a.zip' }, false)).toMatch(/https/)
    expect(validateImportSource({ ...validForm(), space: '' }, false)).toBeNull()
  })

  it('checks the destination alone', () => {
    expect(validateImportDestination(validForm())).toBeNull()
    expect(validateImportDestination({ ...validForm(), space: '' })).toMatch(/space/)
    expect(validateImportDestination({ ...validForm(), folder: 'a/../b' })).toMatch(/\.\./)
    expect(validateImportDestination({ ...validForm(), selected: [] })).toBeNull()
  })
})

describe('deleting archives', () => {
  it('knows an archive by its name', () => {
    for (const p of ['a.zip', 'dir/B.ZIP', 'x.tgz', 'x.tar.gz', 'x.tar', 'x.tbz2', 'x.TAR.BZ2']) expect(isArchivePath(p)).toBe(true)
    for (const p of ['a.zip.txt', 'x.tar.xz', 'x.zst', 'folder', 'photo.jpg']) expect(isArchivePath(p)).toBe(false)
  })

  it('needs an archive among the chosen items of the import folder', () => {
    expect(hasArchives({ mode: 'folder', selected: ['a.zip'] })).toBe(true)
    expect(hasArchives({ mode: 'folder', selected: ['photo.jpg', 'usb', 'b.tgz'] })).toBe(true)
    expect(hasArchives({ mode: 'folder', selected: ['photo.jpg', 'usb'] })).toBe(false)
    expect(hasArchives({ mode: 'url', selected: ['a.zip'] })).toBe(false)
  })

  it('is offered only when the import folder is writable and the selection holds an archive', () => {
    const f = { mode: 'folder' as const, selected: ['a.zip'] }
    expect(canDeleteArchives(f, true)).toBe(true)
    expect(canDeleteArchives(f, false)).toBe(false)
    expect(canDeleteArchives({ ...f, selected: ['usb'] }, true)).toBe(false)
    expect(canDeleteArchives({ mode: 'url', selected: [] }, true)).toBe(false)
  })

  it('is sent only with an archive in the request', () => {
    const del = (over: object) => buildRequest({ ...validForm(), deleteArchives: true, ...over }, false).rules.delete_archives
    expect(del({})).toBe(true)
    expect(del({ selected: ['a.zip', 'notes.txt', 'usb'] })).toBe(true)
    expect(del({ selected: ['notes.txt', 'usb'] })).toBe(false)
  })
})

describe('listing helpers', () => {
  it('builds the path of an entry below the folder shown', () => {
    expect(childPath('', 'usb')).toBe('usb')
    expect(childPath('usb/photos', '2020')).toBe('usb/photos/2020')
  })

  it('sums up a drive', () => {
    expect(driveSummary({ total_bytes: 256 * 1024 ** 3, free_bytes: 100 * 1024 ** 3 })).toBe('256 GB, 100 GB free')
    expect(driveSummary({ total_bytes: 256 * 1024 ** 3, free_bytes: -1 })).toBe('256 GB')
    expect(driveSummary({ total_bytes: -1, free_bytes: -1 })).toBe('')
  })
})

describe('upload source', () => {
  const up = (over = {}) => ({ ...validForm(), mode: 'upload' as const, selected: [], uploads: [{ id: 'u1', name: 'takeout-001.zip', size: 10 }], ...over })

  it('asks for an archive, and for the upload to be over', () => {
    expect(validateImportSource(up({ uploads: [] }), false)).toMatch(/Upload at least one/)
    expect(validateImportSource(up(), false, true)).toMatch(/Wait/)
    expect(validateImportSource(up(), false)).toBeNull()
    expect(validateImportSource(up({ uploads: Array.from({ length: 201 }, (_, i) => ({ id: `u${i}`, name: 'a.zip', size: 1 })) }), false)).toMatch(/at most 200/)
  })

  it('sends the ids of the uploads, and never deletes archives', () => {
    const r = buildRequest(up({ deleteArchives: true, uploads: [{ id: 'u1', name: 'a.zip', size: 1 }, { id: 'u2', name: 'b.zip', size: 2 }] }), true)
    expect(r.source).toEqual({ kind: 'upload', uploads: ['u1', 'u2'] })
    expect(r.rules.delete_archives).toBe(false)
  })

  it('accepts the archive formats and refuses other files or too large ones', () => {
    expect(validateArchiveFile({ name: 'a.ZIP', size: 5 }, 10)).toBeNull()
    for (const n of ['a.tgz', 'a.tar', 'a.tar.gz', 'a.tar.bz2', 'a.tbz2']) expect(validateArchiveFile({ name: n, size: 5 }, 10)).toBeNull()
    expect(validateArchiveFile({ name: 'a.tar.xz', size: 5 }, 10)).toMatch(/not a \.zip/)
    expect(validateArchiveFile({ name: 'a.7z', size: 5 }, 10)).toMatch(/not a \.zip/)
    expect(validateArchiveFile({ name: 'a.zip', size: 11 }, 10)).toMatch(/larger than/)
    expect(validateArchiveFile({ name: 'a.zip', size: 1e12 }, 0)).toBeNull()
  })

  it('computes the share sent', () => {
    expect(uploadPercent(0, 0)).toBe(0)
    expect(uploadPercent(50, 200)).toBe(25)
    expect(uploadPercent(300, 200)).toBe(100)
  })
})

describe('buildRequest', () => {
  it('sends a plain file, a folder and a drive as paths of the import folder', () => {
    const r = buildRequest({ ...validForm(), selected: ['report.pdf', 'usb/DCIM', 'usb2'] }, false)
    expect(r.source).toEqual({ kind: 'folder', root: 'import', paths: ['report.pdf', 'usb/DCIM', 'usb2'] })
    expect(r.rules.delete_archives).toBe(false)
  })

  it('builds the request of a folder import', () => {
    const f = { ...validForm(), folder: 'Takeout', deleteArchives: true }
    expect(buildRequest(f, true)).toEqual({
      dry_run: true,
      source: { kind: 'folder', root: 'import', paths: ['takeout-001-001.zip'] },
      rules: {
        photos_space: 's1', photos_folder: 'Takeout', drive_space: 's1', drive_folder: 'Takeout', photos_layout: 'albums', albums: true, delete_archives: true,
      },
    })
  })

  it('builds the request of a download, and never deletes there', () => {
    const f = { ...validForm(), mode: 'url' as const, urls: ' https://a.example/x.zip\nhttps://a.example/x.zip ', deleteArchives: true }
    const r = buildRequest(f, false)
    expect(r.source).toEqual({ kind: 'url', urls: ['https://a.example/x.zip'] })
    expect(r.rules.delete_archives).toBe(false)
    expect(r.dry_run).toBe(false)
  })

  it('sends the one folder for both, and accepts the root of the space', () => {
    const root = buildRequest(validForm(), false).rules
    expect(root).toMatchObject({ photos_space: 's1', drive_space: 's1', photos_folder: '', drive_folder: '', photos_layout: 'albums', albums: true })
    const sub = buildRequest({ ...validForm(), folder: '/Trips/2020' }, false).rules
    expect(sub).toMatchObject({ photos_folder: 'Trips/2020', drive_folder: 'Trips/2020' })
  })
})

describe('archives', () => {
  it('summarizes a group and its gaps', () => {
    expect(groupSummary(group())).toBe('3 parts, 3.0 GB')
    expect(groupSummary(group({ parts: [group().parts[0]!], size: 1024 ** 3 }))).toBe('1 file, 1.0 GB')
    expect(missingWarning(group())).toBe('')
    expect(missingWarning(group({ missing: [2] }))).toBe('Part 002 is missing.')
    expect(missingWarning(group({ missing: [2, 5] }))).toBe('Parts 002, 005 are missing.')
  })

  it('selects and unselects the parts of a group together', () => {
    const g = group()
    const on = toggleGroup(g, ['other.zip'], true)
    expect(on).toEqual(['other.zip', ...g.parts.map((p) => p.path)])
    expect(groupSelected(g, on)).toBe(true)
    expect(groupSelected(g, on.slice(0, 2))).toBe(false)
    expect(toggleGroup(g, on, false)).toEqual(['other.zip'])
    expect(toggleGroup(g, on, true)).toEqual(on) // no duplicate
  })

  it('finds the parent folder', () => {
    expect(parentFolder('a/b/c')).toBe('a/b')
    expect(parentFolder('a')).toBe('')
    expect(parentFolder('')).toBe('')
  })
})

describe('progress and results', () => {
  const p = (over: Partial<ImportProgress> = {}): ImportProgress => ({
    job_id: 'j', dry_run: false, phase: 'Importing', item: 'x', done: 120, total: 4000, bytes: 1.2 * 1024 ** 3, started_at: '', ...over,
  })

  it('writes one line for the running job', () => {
    expect(progressLine(p())).toBe('Importing: 120 of 4,000 files (1.2 GB)')
    expect(progressLine(p({ phase: 'Reading the archives', total: 0, item: 'a.zip' }))).toBe('Reading the archives: a.zip')
    expect(progressLine(p({ phase: 'Downloading', item: 'address 1 of 2', bytes: 5 * 1024 ** 2 }))).toBe('Downloading address 1 of 2 (5.0 MB)')
    expect(progressLine(p({ phase: 'Preparing', total: 0, item: '' }))).toBe('Preparing')
  })

  it('computes the percentage', () => {
    expect(progressPercent(p())).toBe(3)
    expect(progressPercent(p({ total: 0 }))).toBeNull()
    expect(progressPercent(p({ done: 9999 }))).toBe(100)
  })

  it('presents the state of a job', () => {
    expect(statusView({ status: 'running', report: null })).toEqual({ tone: 'run', text: 'Running' })
    expect(statusView({ status: 'done', report: report() }).tone).toBe('ok')
    expect(statusView({ status: 'done', report: report({ errors: 2 }) }).text).toBe('Finished with errors')
    expect(statusView({ status: 'interrupted', report: null }).tone).toBe('warn')
    expect(statusView({ status: 'failed', report: null }).tone).toBe('bad')
  })

  it('knows what can be resumed', () => {
    const job = (status: ImportJob['status'], dry_run = false) => ({ status, dry_run })
    expect(canResume(job('interrupted'))).toBe(true)
    expect(canResume(job('canceled'))).toBe(true)
    expect(canResume(job('failed'))).toBe(true)
    expect(canResume(job('done'))).toBe(false)
    expect(canResume(job('running'))).toBe(false)
    expect(canResume(job('canceled', true))).toBe(false) // a simulation is run again
  })

  it('sums up a report, in the conditional for a simulation', () => {
    expect(reportLines(report())).toEqual([
      '8 files imported (2.0 KB)',
      '1 file skipped: the same content is already there (100 B)',
      '4 entries not imported',
      '4 metadata files read, kept in the database only',
      '1 album (1 created)',
    ])
    const sim = reportLines(report({ dry_run: true, errors: 1 }))
    expect(sim[0]).toBe('8 files would be imported (2.0 KB)')
    expect(sim).toContain('1 album')
    expect(sim).toContain('1 error')
  })

  it('lists the reasons, most frequent first', () => {
    expect(unsupportedLines(report())).toEqual(['Gmail is not imported: 3', 'In the Google Photos trash: 1'])
  })

  it('warns when there is no room', () => {
    const d = (required: number, free: number) => ({ destinations: [{ space: 's', space_name: 'Photos', folder: '/', required_bytes: required, free_bytes: free }] })
    expect(spaceWarning(d(10 * 1024 ** 3, 1024 ** 3))).toMatch(/Photos has 1.0 GB free and the import needs 10.0 GB/)
    expect(spaceWarning(d(1, 1024))).toBe('')
    expect(spaceWarning(d(1024 ** 4, -1))).toBe('') // unknown room
  })

  it('formats durations', () => {
    expect(durationLabel(5)).toBe('5 s')
    expect(durationLabel(125)).toBe('2 min 5 s')
    expect(durationLabel(7500)).toBe('2 h 5 min')
  })
})

describe('buildTree', () => {
  const n = (path: string, files: number, bytes: number, duplicates = 0, space = 's'): ImportTreeNode => ({
    space, space_name: `Space ${space}`, path, files, bytes, duplicates,
  })

  it('nests the flat list, adds the folders in between and sums the subtrees', () => {
    const roots = buildTree([n('Takeout/Drive/Docs/sub', 1, 500), n('Takeout', 2, 10, 1), n('Takeout/Photos', 3, 30), n('Takeout/Drive/Docs', 1, 5)])
    expect(roots).toHaveLength(1)
    const root = roots[0]!
    expect(root.name).toBe('Space s')
    expect(root.files).toBe(7)
    expect(root.bytes).toBe(545)
    expect(root.duplicates).toBe(1)
    const takeout = root.children[0]!
    expect(takeout.name).toBe('Takeout')
    expect(takeout.children.map((c) => c.name)).toEqual(['Drive', 'Photos'])
    const drive = takeout.children[0]!
    expect(drive.files).toBe(2) // no files of its own: the totals of Docs
    expect(drive.children[0]!.children[0]!.name).toBe('sub')
    expect(drive.children[0]!.children[0]!.id).toBe('s:/Takeout/Drive/Docs/sub')
  })

  it('keeps the files of the root of the space and one root per space', () => {
    const roots = buildTree([n('', 4, 40), n('a', 1, 1, 0, 't')])
    expect(roots.map((r) => r.name)).toEqual(['Space s', 'Space t'])
    expect(roots[0]!.files).toBe(4)
    expect(roots[0]!.children).toEqual([])
    expect(roots[1]!.children[0]!.name).toBe('a')
    expect(buildTree([])).toEqual([])
  })

  it('words a folder line', () => {
    expect(treeFolderLine({ files: 1200, bytes: 2048, duplicates: 0 })).toBe('1,200 files, 2.0 KB')
    expect(treeFolderLine({ files: 1, bytes: 0, duplicates: 3 })).toBe('1 file, 0 B, 3 already there')
  })
})
