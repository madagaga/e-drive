// Pure helpers of the Import tab: the form and its checks, the request, summaries of progress and reports.

import type {
  ArchiveGroup,
  ImportJob,
  ImportMode,
  ImportProgress,
  ImportReport,
  ImportRequest,
  ImportRoot,
  ImportStatus,
  PhotosLayout,
} from '../api/imports'
import { formatSize } from './format'

/** The ways an import can start; "drive" (Google Drive over OAuth) is shown but not available. */
export type SourceChoice = 'folder' | 'url' | 'drive'

export interface ImportForm {
  mode: Exclude<SourceChoice, 'drive'>
  root: ImportRoot
  /** Archives or folders selected in the import folder, relative to the root. */
  selected: string[]
  /** Addresses, one per line. */
  urls: string
  photosEnabled: boolean
  photosSpace: string
  photosFolder: string
  driveEnabled: boolean
  driveSpace: string
  driveFolder: string
  layout: PhotosLayout
  albums: boolean
  deleteArchives: boolean
}

export function defaultForm(): ImportForm {
  return {
    mode: 'folder',
    root: 'import',
    selected: [],
    urls: '',
    photosEnabled: true,
    photosSpace: '',
    photosFolder: 'Photos/Google',
    driveEnabled: true,
    driveSpace: '',
    driveFolder: 'Google Drive',
    layout: 'albums',
    albums: true,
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
    return `"${raw}" is not an address.`
  }
  if (u.protocol !== 'https:' && !(allowHttp && u.protocol === 'http:')) {
    return `Only https addresses are accepted${allowHttp ? ' (and http)' : ''}: "${raw}".`
  }
  if (u.hostname === '') return `The address has no host: "${raw}".`
  if (u.username !== '' || u.password !== '') return 'An address must not contain a user name or a password.'
  return null
}

/** A folder path of a space: no "..", no backslash. */
export function validateFolder(p: string): string | null {
  const t = p.trim()
  if (/[\\\u0000-\u001f]/.test(t) || t.split('/').includes('..')) return 'A folder cannot contain "..", a backslash or control characters.'
  return null
}

/** The first problem of the form, null when it can be started (or simulated). */
export function validateImportForm(f: ImportForm, allowHttp: boolean): string | null {
  if (f.mode === 'folder') {
    if (f.selected.length === 0) return 'Choose at least one archive or folder.'
    if (f.selected.length > MAX_SOURCES) return `Choose at most ${MAX_SOURCES} archives.`
  } else {
    const urls = parseUrls(f.urls)
    if (urls.length === 0) return 'Paste at least one address.'
    if (urls.length > MAX_SOURCES) return `Give at most ${MAX_SOURCES} addresses.`
    for (const u of urls) {
      const p = validateUrl(u, allowHttp)
      if (p) return p
    }
  }
  if (!f.photosEnabled && !f.driveEnabled) return 'Import Google Photos, Google Drive, or both.'
  if (f.photosEnabled) {
    if (f.photosSpace === '') return 'Choose the space for Google Photos.'
    const p = validateFolder(f.photosFolder)
    if (p) return p
  }
  if (f.driveEnabled) {
    if (f.driveSpace === '') return 'Choose the space for Google Drive.'
    const p = validateFolder(f.driveFolder)
    if (p) return p
  }
  if (f.deleteArchives && (f.mode !== 'folder' || f.root !== 'import' || f.selected.some((p) => !/\.(zip|tgz|tar\.gz)$/i.test(p)))) {
    return 'Archives can only be deleted from the import folder, and not folders.'
  }
  return null
}

/** The request the server expects. */
export function buildRequest(f: ImportForm, dryRun: boolean): ImportRequest {
  const mode: ImportMode = f.mode
  return {
    dry_run: dryRun,
    source:
      mode === 'folder'
        ? { kind: 'folder', root: f.root, paths: [...f.selected] }
        : { kind: 'url', urls: parseUrls(f.urls) },
    rules: {
      photos_space: f.photosEnabled ? f.photosSpace : '',
      photos_folder: f.photosFolder.trim(),
      drive_space: f.driveEnabled ? f.driveSpace : '',
      drive_folder: f.driveFolder.trim(),
      photos_layout: f.layout,
      albums: f.photosEnabled && f.albums,
      delete_archives: f.mode === 'folder' && f.root === 'import' && f.deleteArchives,
    },
  }
}

/** The form that reproduces a job (to run a simulation for real). */
export function formFromJob(job: Pick<ImportJob, 'source' | 'rules'>): ImportForm {
  const base = defaultForm()
  const r = job.rules
  return {
    ...base,
    mode: job.source.kind === 'url' ? 'url' : 'folder',
    root: job.source.root ?? 'import',
    selected: [...(job.source.paths ?? [])],
    urls: (job.source.urls ?? []).join('\n'),
    photosEnabled: r.photos_space !== '',
    photosSpace: r.photos_space,
    photosFolder: r.photos_folder,
    driveEnabled: r.drive_space !== '',
    driveSpace: r.drive_space,
    driveFolder: r.drive_folder,
    layout: r.photos_layout || 'albums',
    albums: r.albums,
    deleteArchives: r.delete_archives,
  }
}

// ---- Archives ---------------------------------------------------------------------------------

/** "3 parts, 4.2 GB". */
export function groupSummary(g: ArchiveGroup): string {
  const n = g.parts.length
  return `${n} ${n === 1 ? 'file' : 'parts'}, ${formatSize(g.size)}`
}

/** A warning for a group whose sequence has gaps ("part 2 is missing"), '' when complete. */
export function missingWarning(g: ArchiveGroup): string {
  if (g.missing.length === 0) return ''
  const list = g.missing.map((n) => String(n).padStart(3, '0'))
  return g.missing.length === 1 ? `Part ${list[0]} is missing.` : `Parts ${list.join(', ')} are missing.`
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

/** The parent of a folder path of the listing ("" for the root). */
export function parentFolder(p: string): string {
  const i = p.lastIndexOf('/')
  return i < 0 ? '' : p.slice(0, i)
}

// ---- Progress and results ---------------------------------------------------------------------

/** One line for the running job: "Importing: 120 of 4,000 files (1.2 GB)". */
export function progressLine(p: ImportProgress): string {
  if (p.phase === 'Downloading') {
    return `Downloading ${p.item}${p.bytes > 0 ? ` (${formatSize(p.bytes)})` : ''}`
  }
  if (p.total > 0) {
    const size = p.bytes > 0 ? ` (${formatSize(p.bytes)})` : ''
    return `${p.phase}: ${p.done.toLocaleString('en-US')} of ${p.total.toLocaleString('en-US')} files${size}`
  }
  return p.item ? `${p.phase}: ${p.item}` : p.phase
}

/** Share of the files handled, 0-100; null while the total is not known. */
export function progressPercent(p: ImportProgress): number | null {
  if (p.total <= 0) return null
  return Math.min(100, Math.max(0, (p.done * 100) / p.total))
}

/** How to name a job in the history: "Simulation", "Import". */
export function jobKind(j: Pick<ImportJob, 'dry_run'>): string {
  return j.dry_run ? 'Simulation' : 'Import'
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
      return { tone: 'run', text: 'Running' }
    case 'done':
      return j.report && j.report.errors > 0 ? { tone: 'warn', text: 'Finished with errors' } : { tone: 'ok', text: 'Finished' }
    case 'canceled':
      return { tone: 'warn', text: 'Canceled' }
    case 'interrupted':
      return { tone: 'warn', text: 'Interrupted' }
    default:
      return { tone: 'bad', text: 'Failed' }
  }
}

/** A real job that stopped before the end can be resumed. */
export function canResume(j: Pick<ImportJob, 'status' | 'dry_run'>): boolean {
  return !j.dry_run && (j.status === 'interrupted' || j.status === 'canceled' || j.status === 'failed')
}

function plural(n: number, one: string, many: string): string {
  return `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`
}

/** The lines that sum up a report. A simulation speaks in the conditional. */
export function reportLines(r: ImportReport): string[] {
  const out: string[] = []
  const verb = r.dry_run ? 'would be imported' : 'imported'
  out.push(`${plural(r.imported, 'file', 'files')} ${verb} (${formatSize(r.imported_bytes)})`)
  if (r.duplicates > 0) out.push(`${plural(r.duplicates, 'file', 'files')} skipped: the same content is already there (${formatSize(r.duplicate_bytes)})`)
  if (r.unsupported > 0) out.push(`${plural(r.unsupported, 'entry', 'entries')} not imported`)
  if (r.metadata_files > 0) out.push(`${plural(r.metadata_files, 'metadata file', 'metadata files')} read, kept in the database only`)
  if (r.albums.length > 0) out.push(`${plural(r.albums.length, 'album', 'albums')}${r.dry_run ? '' : ` (${r.albums_created} created)`}`)
  if (r.errors > 0) out.push(`${plural(r.errors, 'error', 'errors')}`)
  return out
}

/** The reasons entries were not imported, with their counts, most frequent first. */
export function unsupportedLines(r: Pick<ImportReport, 'unsupported_by'>): string[] {
  return Object.entries(r.unsupported_by)
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([reason, n]) => `${reason}: ${n.toLocaleString('en-US')}`)
}

/** A warning when a destination does not have room for what the import needs; '' otherwise. */
export function spaceWarning(r: Pick<ImportReport, 'destinations'>): string {
  for (const d of r.destinations) {
    if (d.free_bytes >= 0 && d.required_bytes > d.free_bytes) {
      return `${d.space_name} has ${formatSize(d.free_bytes)} free and the import needs ${formatSize(d.required_bytes)}.`
    }
  }
  return ''
}

/** "2 min 5 s" for a duration in seconds. */
export function durationLabel(seconds: number): string {
  const s = Math.max(0, Math.round(seconds))
  if (s >= 3600) return `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`
  if (s >= 60) return `${Math.floor(s / 60)} min ${s % 60} s`
  return `${s} s`
}
