// Pure helpers of the Import wizard: the form and its checks, the request, summaries of progress and reports.
// An import brings files from outside e-drive: the import folder of the server (files, folders, archives, the drives
// the host mounted) or direct download links. The server recognizes a Google Takeout by itself.

import type {
  ArchiveGroup,
  ImportFolder,
  ImportJob,
  ImportMode,
  ImportProgress,
  ImportReport,
  ImportRequest,
  ImportStatus,
  ImportTreeNode,
} from '../api/imports'
import { formatNumber } from '../i18n'
import { t } from '../i18n/import'
import { translateServer } from '../i18n/server'
import { formatSize } from './format'

/** The ways an import can start; "drive" (Google Drive over OAuth) is shown but not available. */
export type SourceChoice = 'folder' | 'url' | 'upload' | 'drive'

/** An archive the browser sent to the server, waiting for the import (Schemas['ImportUpload']). */
export interface UploadedArchive {
  id: string
  name: string
  size: number
}

export interface ImportForm {
  mode: Exclude<SourceChoice, 'drive'>
  /** Files, folders or archives selected in the import folder, relative to it. */
  selected: string[]
  /** Addresses, one per line. */
  urls: string
  /** Archives uploaded from this computer (upload mode). */
  uploads: UploadedArchive[]
  /** Id of the destination space. */
  space: string
  /** Destination folder inside the space, without a leading slash; '' is the root of the space. */
  folder: string
  deleteArchives: boolean
}

export function defaultForm(): ImportForm {
  return {
    mode: 'folder',
    selected: [],
    urls: '',
    uploads: [],
    space: '',
    folder: '',
    deleteArchives: false,
  }
}

const MAX_SOURCES = 200

/** The addresses typed in the box: one per line (or separated by blanks), without duplicates. */
export function parseUrls(text: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const raw of text.split(/\s+/)) {
    const u = raw.trim()
    if (u !== '' && !seen.has(u)) {
      seen.add(u)
      out.push(u)
    }
  }
  return out
}

/** The first problem of an address, null when it can be sent. https only, unless the server accepts http. */
export function validateUrl(raw: string, allowHttp: boolean): string | null {
  let u: URL
  try {
    u = new URL(raw)
  } catch {
    return t('imports.notAddress', { raw })
  }
  if (u.protocol !== 'https:' && !(allowHttp && u.protocol === 'http:')) {
    return t(allowHttp ? 'imports.onlyHttpsHttp' : 'imports.onlyHttps', { raw })
  }
  if (u.hostname === '') return t('imports.noHost', { raw })
  if (u.username !== '' || u.password !== '') return t('imports.credentials')
  return null
}

/** A folder path of a space: no "..", no backslash. */
export function validateFolder(p: string): string | null {
  const trimmed = p.trim()
  if (/[\\\u0000-\u001f]/.test(trimmed) || trimmed.split('/').includes('..')) return t('imports.badFolder')
  return null
}

/** The first problem of the source (step "Source"), null when it can be used. */
export function validateImportSource(f: ImportForm, allowHttp: boolean, uploading = false): string | null {
  if (f.mode === 'upload') {
    if (uploading) return t('imports.uploadPending')
    if (f.uploads.length === 0) return t('imports.uploadNeeded')
    if (f.uploads.length > MAX_SOURCES) return t('imports.maxUploads', { max: MAX_SOURCES })
  } else if (f.mode === 'folder') {
    if (f.selected.length === 0) return t('imports.chooseItems')
    if (f.selected.length > MAX_SOURCES) return t('imports.maxItems', { max: MAX_SOURCES })
  } else {
    const urls = parseUrls(f.urls)
    if (urls.length === 0) return t('imports.pasteOne')
    if (urls.length > MAX_SOURCES) return t('imports.maxUrls', { max: MAX_SOURCES })
    for (const u of urls) {
      const p = validateUrl(u, allowHttp)
      if (p) return p
    }
  }
  return null
}

/** The first problem of the destination (step "Destination"), null when it can be used. */
export function validateImportDestination(f: ImportForm): string | null {
  if (f.space === '') return t('imports.chooseSpace')
  const p = validateFolder(f.folder)
  if (p) return p
  // (deleteArchives is ignored by buildRequest when the selection holds no archive: the option is not offered then.)
  return null
}

/** The archive formats the server reads, by extension (it checks the content too): zip, tar, tar.gz, tar.bz2. */
export const ARCHIVE_NAME = /\.(zip|tar|tgz|tar\.gz|tbz2|tar\.bz2)$/i
/** The ccept of a file input for archives. */
export const ARCHIVE_ACCEPT = '.zip,.tar,.tgz,.tar.gz,.tbz2,.tar.bz2'

/** True for the path of an archive (zip, tar, tgz, tar.gz, tbz2, tar.bz2): the only thing an import may delete. */
export function isArchivePath(p: string): boolean {
  return ARCHIVE_NAME.test(p)
}

/** True when the import reads archives from the import folder. */
export function hasArchives(f: Pick<ImportForm, 'mode' | 'selected'>): boolean {
  return f.mode === 'folder' && f.selected.some(isArchivePath)
}

/** Whether to offer "delete the archives": the server can write in the import folder and the selection holds archives. */
export function canDeleteArchives(f: Pick<ImportForm, 'mode' | 'selected'>, writable: boolean): boolean {
  return writable && hasArchives(f)
}

/** The first problem of the whole form, null when it can be started (or checked). */
export function validateImportForm(f: ImportForm, allowHttp: boolean): string | null {
  return validateImportSource(f, allowHttp) ?? validateImportDestination(f)
}
/** The request the server expects. */
export function buildRequest(f: ImportForm, dryRun: boolean): ImportRequest {
  const mode: ImportMode = f.mode
  // The server files a Takeout's Photos and Drive entries separately; both go to the one folder the user picked, and
  // the folders of the source are kept (layout "albums"). The root of the space is '' (the server accepts it).
  const folder = f.folder.trim().replace(/^\/+/, '')
  return {
    dry_run: dryRun,
    source:
      mode === 'folder'
        ? { kind: 'folder', root: 'import', paths: [...f.selected] }
        : mode === 'upload'
          ? { kind: 'upload', uploads: f.uploads.map((u) => u.id) }
          : { kind: 'url', urls: parseUrls(f.urls) },
    rules: {
      photos_space: f.space,
      photos_folder: folder,
      drive_space: f.space,
      drive_folder: folder,
      photos_layout: 'albums',
      albums: true,
      delete_archives: f.deleteArchives && hasArchives(f),
    },
  }
}

// ---- Archives ---------------------------------------------------------------------------------

/** "3 parts, 4.2 GB". */
export function groupSummary(g: ArchiveGroup): string {
  const n = g.parts.length
  return t('imports.groupSummary', { count: n, size: formatSize(g.size) })
}

/** A warning for a group whose sequence has gaps ("part 2 is missing"), '' when complete. */
export function missingWarning(g: ArchiveGroup): string {
  if (g.missing.length === 0) return ''
  const list = g.missing.map((n) => String(n).padStart(3, '0'))
  return g.missing.length === 1 ? t('imports.missingOne', { parts: list[0] ?? '' }) : t('imports.missingMany', { parts: list.join(', ') })
}
/** The paths of every part of a group. */
export function groupPaths(g: ArchiveGroup): string[] {
  return g.parts.map((p) => p.path)
}

/** True when every part of the group is selected. */
export function groupSelected(g: ArchiveGroup, selected: readonly string[]): boolean {
  return g.parts.length > 0 && g.parts.every((p) => selected.includes(p.path))
}

/** The selection after a group is checked or unchecked. */
export function toggleGroup(g: ArchiveGroup, selected: readonly string[], on: boolean): string[] {
  const paths = new Set(groupPaths(g))
  const rest = selected.filter((p) => !paths.has(p))
  return on ? [...rest, ...groupPaths(g)] : rest
}

/** The path of an entry of the folder `dir` of the listing ("" is the import folder itself). */
export function childPath(dir: string, name: string): string {
  return dir === '' ? name : `${dir}/${name}`
}

/** "256 GB, 120 GB free" for a drive; just the size when the free space is unknown, '' when nothing is known. */
export function driveSummary(f: Pick<ImportFolder, 'total_bytes' | 'free_bytes'>): string {
  if (f.total_bytes <= 0) return ''
  const total = formatSize(f.total_bytes)
  return f.free_bytes >= 0 ? t('imports.driveFree', { total, free: formatSize(f.free_bytes) }) : total
}
/** The parent of a folder path of the listing ("" for the root). */
export function parentFolder(p: string): string {
  const i = p.lastIndexOf('/')
  return i < 0 ? '' : p.slice(0, i)
}

// ---- Progress and results ---------------------------------------------------------------------

/** The phase names the server sends; any other one (a newer server) is shown as a generic label. */
const PHASES = ['Starting', 'Preparing', 'Downloading', 'Importing', 'Simulating', 'Reading the archives', 'Creating albums'] as const
function phaseLabel(phase: string): string {
  return (PHASES as readonly string[]).includes(phase) ? t(`imports.phase.${phase as (typeof PHASES)[number]}`) : t('imports.phase.other')
}

/** One line for the running job: "Importing: 120 of 4,000 files (1.2 GB)". */
export function progressLine(p: ImportProgress): string {
  if (p.phase === 'Downloading') {
    return p.bytes > 0 ? t('imports.downloadingSize', { item: p.item, size: formatSize(p.bytes) }) : t('imports.downloading', { item: p.item })
  }
  const phase = phaseLabel(p.phase)
  if (p.total > 0) {
    const params = { phase, done: formatNumber(p.done), total: formatNumber(p.total), size: formatSize(p.bytes) }
    return p.bytes > 0 ? t('imports.filesDoneSize', params) : t('imports.filesDone', params)
  }
  return p.item ? t('imports.phaseItem', { phase, item: p.item }) : phase
}
/** Share of the files handled, 0-100; null while the total is not known. */
export function progressPercent(p: ImportProgress): number | null {
  if (p.total <= 0) return null
  return Math.min(100, Math.max(0, (p.done * 100) / p.total))
}

/** How to name a job in the history: "Check", "Import". */
export function jobKind(j: Pick<ImportJob, 'dry_run'>): string {
  return j.dry_run ? t('imports.kindCheck') : t('imports.kindImport')
}

export interface StatusView {
  tone: 'ok' | 'warn' | 'bad' | 'run'
  text: string
}

/** How to present the state of a job. A job that finished with errors is shown as such. */
export function statusView(j: Pick<ImportJob, 'status' | 'report'>): StatusView {
  const s: ImportStatus = j.status
  switch (s) {
    case 'running':
      return { tone: 'run', text: t('imports.status.running') }
    case 'done':
      return j.report && j.report.errors > 0
        ? { tone: 'warn', text: t('imports.status.doneErrors') }
        : { tone: 'ok', text: t('imports.status.done') }
    case 'canceled':
      return { tone: 'warn', text: t('imports.status.canceled') }
    case 'interrupted':
      return { tone: 'warn', text: t('imports.status.interrupted') }
    default:
      return { tone: 'bad', text: t('imports.status.failed') }
  }
}

/** The state of a job as a lowercase word, for a sentence ("did not finish (canceled)"). */
export function statusWord(status: ImportStatus): string {
  switch (status) {
    case 'running':
      return t('imports.word.running')
    case 'done':
      return t('imports.word.done')
    case 'canceled':
      return t('imports.word.canceled')
    case 'interrupted':
      return t('imports.word.interrupted')
    default:
      return t('imports.word.failed')
  }
}
/** A real job that stopped before the end can be resumed. */
export function canResume(j: Pick<ImportJob, 'status' | 'dry_run'>): boolean {
  return !j.dry_run && (j.status === 'interrupted' || j.status === 'canceled' || j.status === 'failed')
}

/** The lines that sum up a report. A simulation speaks in the conditional. */
export function reportLines(r: ImportReport): string[] {
  const out: string[] = []
  const num = (n: number) => formatNumber(n)
  out.push(t(r.dry_run ? 'imports.wouldImport' : 'imports.imported', { count: r.imported, num: num(r.imported), size: formatSize(r.imported_bytes) }))
  if (r.duplicates > 0) out.push(t('imports.skipped', { count: r.duplicates, num: num(r.duplicates), size: formatSize(r.duplicate_bytes) }))
  if (r.unsupported > 0) out.push(t('imports.unsupported', { count: r.unsupported, num: num(r.unsupported) }))
  if (r.metadata_files > 0) out.push(t('imports.metadata', { count: r.metadata_files, num: num(r.metadata_files) }))
  if (r.albums.length > 0) {
    const n = r.albums.length
    out.push(r.dry_run ? t('imports.albums', { count: n, num: num(n) }) : t('imports.albumsCreated', { count: n, num: num(n), created: r.albums_created }))
  }
  if (r.errors > 0) out.push(t('imports.errors', { count: r.errors, num: num(r.errors) }))
  return out
}

/** The reasons entries were not imported, with their counts, most frequent first. */
export function unsupportedLines(r: Pick<ImportReport, 'unsupported_by' | 'unsupported_codes'>): string[] {
  return Object.entries(r.unsupported_by)
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([reason, n]) => {
      const c = r.unsupported_codes?.[reason]
      return t('imports.reasonCount', { reason: c ? translateServer(`importSkip.${c.code}`, c.params, reason) : reason, num: formatNumber(n) })
    })
}

/** The notes of a report in the language of the interface (the English text of the server for an unknown one). */
export function warningLines(r: Pick<ImportReport, 'warnings' | 'warning_codes'>): string[] {
  return r.warnings.map((w, i) => {
    const c = r.warning_codes?.[i]
    return c ? translateServer(`importNote.${c.code}`, c.params, w) : w
  })
}
/** A warning when a destination does not have room for what the import needs; '' otherwise. */
export function spaceWarning(r: Pick<ImportReport, 'destinations'>): string {
  for (const d of r.destinations) {
    if (d.free_bytes >= 0 && d.required_bytes > d.free_bytes) {
      return t('imports.spaceWarning', { space: d.space_name, free: formatSize(d.free_bytes), needed: formatSize(d.required_bytes) })
    }
  }
  return ''
}

/** A folder of the preview, with the totals of everything below it. */
export interface TreeFolder {
  /** Unique in the tree. */
  id: string
  name: string
  files: number
  bytes: number
  duplicates: number
  children: TreeFolder[]
}

/**
 * Builds the nested preview from the flat list of the report: one root per destination space (named after the
 * space), then the folders, sorted by name. Folders that only hold other folders are added, and every folder
 * shows the totals of its subtree.
 */
export function buildTree(nodes: readonly ImportTreeNode[]): TreeFolder[] {
  const roots = new Map<string, TreeFolder>()
  const mk = (id: string, name: string): TreeFolder => ({ id, name, files: 0, bytes: 0, duplicates: 0, children: [] })
  for (const n of nodes) {
    let root = roots.get(n.space)
    if (!root) {
      root = mk(`${n.space}:`, n.space_name || n.space)
      roots.set(n.space, root)
    }
    const chain: TreeFolder[] = [root]
    let cur = root
    let id = ''
    for (const seg of n.path.split('/').filter((s) => s !== '')) {
      id += `/${seg}`
      let next = cur.children.find((c) => c.name === seg)
      if (!next) {
        next = mk(`${n.space}:${id}`, seg)
        cur.children.push(next)
      }
      chain.push(next)
      cur = next
    }
    for (const f of chain) {
      f.files += n.files
      f.bytes += n.bytes
      f.duplicates += n.duplicates
    }
  }
  const sort = (f: TreeFolder) => {
    f.children.sort((a, b) => a.name.localeCompare(b.name))
    f.children.forEach(sort)
  }
  const out = [...roots.values()]
  out.forEach(sort)
  return out.sort((a, b) => a.name.localeCompare(b.name))
}

/** "1,200 files, 3.4 GB, 12 already there" for a folder of the preview. */
export function treeFolderLine(f: Pick<TreeFolder, 'files' | 'bytes' | 'duplicates'>): string {
  const parts =
    f.files > 0 || f.duplicates === 0
      ? [t('imports.treeFiles', { count: f.files, num: formatNumber(f.files) }), formatSize(f.bytes)]
      : []
  if (f.duplicates > 0) parts.push(t('imports.treeAlready', { count: f.duplicates, num: formatNumber(f.duplicates) }))
  return parts.join(', ')
}

/** "2 min 5 s" for a duration in seconds. */
export function durationLabel(seconds: number): string {
  const s = Math.max(0, Math.round(seconds))
  if (s >= 3600) return t('imports.durationHours', { h: Math.floor(s / 3600), m: Math.floor((s % 3600) / 60) })
  if (s >= 60) return t('imports.durationMinutes', { m: Math.floor(s / 60), s: s % 60 })
  return t('imports.durationSeconds', { s })
}
// ---- Uploads ----------------------------------------------------------------------------------

/** The first problem of a file picked for upload (not an archive, larger than the server accepts), null when it can be sent. */
export function validateArchiveFile(file: Pick<File, 'name' | 'size'>, maxUpload: number): string | null {
  if (!ARCHIVE_NAME.test(file.name)) return t('imports.notArchive', { name: file.name })
  if (maxUpload > 0 && file.size > maxUpload) return t('imports.archiveTooLarge', { name: file.name, max: formatSize(maxUpload) })
  return null
}

/** The share of an upload that is sent, 0-100 (0 while the size is unknown). */
export function uploadPercent(sent: number, total: number): number {
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, Math.floor((sent * 100) / total)))
}
