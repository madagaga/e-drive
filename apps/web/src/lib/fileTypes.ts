import { extensionOf } from './paths'

// The one place that maps a file extension to its type: the badge of the file icon (label and colour) and
// how the file is opened. Keep it in step with the server (apps/server/internal/http/inline.go lists what
// may be shown inline; everything else is downloaded).

export type FileCategory =
  | 'pdf'
  | 'word'
  | 'sheet'
  | 'slides'
  | 'text'
  | 'markdown'
  | 'csv'
  | 'archive'
  | 'audio'
  | 'video'
  | 'image'
  | 'vector'
  | 'unknown'

/** How a file is shown: in a new tab by the browser itself, or downloaded. */
export type OpenMode = 'inline' | 'download'

export interface FileKind {
  /** Short label shown on the document badge. */
  label: string
  color: string
  category: FileCategory
}

const COLORS = {
  pdf: '#b91c1c', // red
  word: '#1d4ed8', // blue
  wordOdf: '#2563eb', // lighter blue
  sheet: '#15803d', // green
  sheetOdf: '#16a34a', // lighter green
  slides: '#c2410c', // orange
  slidesOdf: '#ea580c', // lighter orange
  text: '#4b5563', // grey
  markdown: '#4338ca', // indigo
  csv: '#0f766e', // teal
  archive: '#6d28d9', // purple
  audio: '#be185d', // pink
  video: '#0e7490', // cyan
  image: '#0369a1', // sky
  vector: '#a21caf', // fuchsia
  unknown: '#57534e', // stone
} as const

const kind = (label: string, color: string, category: FileCategory): FileKind => ({ label, color, category })

const TABLE: Record<string, FileKind> = {}
function add(exts: string[], k: (ext: string) => FileKind): void {
  for (const e of exts) TABLE[e] = k(e)
}

add(['pdf'], () => kind('PDF', COLORS.pdf, 'pdf'))
add(['docx', 'docm', 'dotx'], () => kind('DOCX', COLORS.word, 'word'))
add(['doc', 'dot', 'rtf'], (e) => kind(e === 'rtf' ? 'RTF' : 'DOC', COLORS.word, 'word'))
add(['odt', 'ott'], () => kind('ODT', COLORS.wordOdf, 'word'))
add(['xlsx', 'xlsm', 'xltx'], () => kind('XLSX', COLORS.sheet, 'sheet'))
add(['xls'], () => kind('XLS', COLORS.sheet, 'sheet'))
add(['ods', 'ots'], () => kind('ODS', COLORS.sheetOdf, 'sheet'))
add(['pptx', 'pptm', 'potx'], () => kind('PPTX', COLORS.slides, 'slides'))
add(['ppt', 'pps'], () => kind('PPT', COLORS.slides, 'slides'))
add(['odp', 'otp'], () => kind('ODP', COLORS.slidesOdf, 'slides'))
add(['txt', 'log', 'nfo', 'ini', 'conf', 'srt'], () => kind('TXT', COLORS.text, 'text'))
add(['md', 'markdown'], () => kind('MD', COLORS.markdown, 'markdown'))
add(['csv', 'tsv'], () => kind('CSV', COLORS.csv, 'csv'))
add(['zip', 'tar', 'gz', 'tgz', '7z', 'rar', 'bz2', 'xz'], (e) => kind(e === 'tgz' ? 'TGZ' : e.toUpperCase(), COLORS.archive, 'archive'))
add(['mp3', 'flac', 'wav', 'ogg', 'oga', 'm4a', 'aac', 'opus', 'wma'], (e) => kind(e.toUpperCase(), COLORS.audio, 'audio'))
add(['mp4', 'mkv', 'mov', 'avi', 'webm', 'm4v', '3gp'], () => kind('MP4', COLORS.video, 'video'))
add(['jpg', 'jpeg', 'png', 'gif', 'webp', 'heic', 'heif', 'avif', 'bmp', 'tif', 'tiff'], () => kind('IMG', COLORS.image, 'image'))
add(['svg'], () => kind('SVG', COLORS.vector, 'vector'))

const UNKNOWN: FileKind = kind('?', COLORS.unknown, 'unknown')

/** The badge (label, colour, category) of a file, judged by its extension; unknown extensions show themselves. */
export function fileKind(name: string): FileKind {
  const ext = extensionOf(name)
  if (ext === '') return UNKNOWN
  return TABLE[ext] ?? kind(ext.slice(0, 4).toUpperCase(), COLORS.unknown, 'unknown')
}

// What is opened in a new tab by the browser itself: PDF, pictures, text (served as text/plain, so HTML and
// XML show their source) and audio (native player). SVG is never inline. Videos open in the lightbox.
const INLINE_EXT = new Set([
  'pdf',
  'jpg',
  'jpeg',
  'png',
  'gif',
  'webp',
  'avif',
  'bmp',
  'txt',
  'md',
  'markdown',
  'csv',
  'tsv',
  'log',
  'json',
  'xml',
  'html',
  'htm',
  'yaml',
  'yml',
  'ini',
  'toml',
  'srt',
  'tex',
  'rst',
  'nfo',
  'mp3',
  'flac',
  'wav',
  'ogg',
  'oga',
  'opus',
  'm4a',
  'aac',
])

export function openMode(name: string): OpenMode {
  return INLINE_EXT.has(extensionOf(name)) ? 'inline' : 'download'
}

/** Files the browser can display itself: opened in a new tab instead of downloaded. */
export function opensInline(name: string): boolean {
  return openMode(name) === 'inline'
}
