// Pure helpers to upload whole folders: turn picked/dropped entries into a tree of folders to create and
// files to upload into each of them.

/** A file with the folders it sits in, relative to the folder being uploaded into (empty = directly in it). */
export interface PickedFile<F = File> {
  file: F
  dirs: string[]
}

/** What to create and upload: `folders` lists every relative folder path, parents first; `byDir` the files per folder ("" = the destination itself). */
export interface FolderUploadPlan<F = File> {
  folders: string[]
  byDir: Map<string, F[]>
}

const unusable = (s: string): boolean => s === '' || s === '.' || s === '..'

/** Folders of a relative path such as the `webkitRelativePath` "Photos/2024/a.jpg" -> ["Photos", "2024"]. */
export function dirsOfRelativePath(relativePath: string): string[] {
  const parts = relativePath.split('/').filter((s) => !unusable(s))
  return parts.slice(0, -1)
}

/** Cleans a list of folder names: segments that cannot name a folder are dropped. */
function cleanDirs(dirs: readonly string[]): string[] {
  return dirs.filter((s) => !unusable(s) && !s.includes('/'))
}

export function joinRelative(dirs: readonly string[]): string {
  return dirs.join('/')
}

/**
 * Groups files by folder and lists the folders to create. `emptyDirs` are folders without any file that must
 * still exist. Folders come parents first (shorter paths before longer ones, otherwise in first-seen order),
 * so creating them in order always finds the parent.
 */
export function planFolderUpload<F>(files: readonly PickedFile<F>[], emptyDirs: readonly (readonly string[])[] = []): FolderUploadPlan<F> {
  const byDir = new Map<string, F[]>()
  const seen = new Set<string>()
  const folders: string[] = []
  const addFolder = (dirs: string[]): void => {
    for (let i = 1; i <= dirs.length; i++) {
      const p = joinRelative(dirs.slice(0, i))
      if (!seen.has(p)) {
        seen.add(p)
        folders.push(p)
      }
    }
  }
  for (const f of files) {
    const dirs = cleanDirs(f.dirs)
    addFolder(dirs)
    const key = joinRelative(dirs)
    const list = byDir.get(key)
    if (list) list.push(f.file)
    else byDir.set(key, [f.file])
  }
  for (const d of emptyDirs) addFolder(cleanDirs(d))
  // Stable sort by depth: a parent is always created before its children.
  const depth = (p: string): number => p.split('/').length
  folders.sort((a, b) => depth(a) - depth(b))
  return { folders, byDir }
}

/** Parent and last segment of a relative folder path: "a/b" -> ["a", "b"]; "a" -> ["", "a"]. */
export function splitRelative(path: string): [string, string] {
  const i = path.lastIndexOf('/')
  return i < 0 ? ['', path] : [path.slice(0, i), path.slice(i + 1)]
}

// --- Dropped entries (DataTransferItem.webkitGetAsEntry) ---

/** The subset of the File and Directory Entries API used here. */
export interface EntryLike {
  isFile: boolean
  isDirectory: boolean
  name: string
  file?: (ok: (f: File) => void, fail: (e: unknown) => void) => void
  createReader?: () => { readEntries: (ok: (e: EntryLike[]) => void, fail: (e: unknown) => void) => void }
}

export interface WalkResult {
  files: PickedFile[]
  emptyDirs: string[][]
  /** Entries that could not be read. */
  failed: number
}

/** Reads every entry of a directory: `readEntries` returns batches until it returns an empty one. */
async function readAll(entry: EntryLike): Promise<EntryLike[]> {
  const reader = entry.createReader?.()
  if (!reader) return []
  const all: EntryLike[] = []
  for (;;) {
    const batch = await new Promise<EntryLike[]>((ok, fail) => reader.readEntries(ok, fail))
    if (batch.length === 0) return all
    all.push(...batch)
  }
}

/** Recursively lists the files and empty folders of dropped entries. `signal` stops the walk early. */
export async function walkEntries(roots: readonly EntryLike[], signal?: { aborted: boolean }): Promise<WalkResult> {
  const out: WalkResult = { files: [], emptyDirs: [], failed: 0 }
  async function visit(entry: EntryLike, dirs: string[]): Promise<void> {
    if (signal?.aborted) return
    if (entry.isFile) {
      try {
        const file = await new Promise<File>((ok, fail) => (entry.file ? entry.file(ok, fail) : fail(new Error('not readable'))))
        out.files.push({ file, dirs })
      } catch {
        out.failed++
      }
      return
    }
    if (!entry.isDirectory) return
    const here = [...dirs, entry.name]
    let children: EntryLike[]
    try {
      children = await readAll(entry)
    } catch {
      out.failed++
      return
    }
    if (children.length === 0) out.emptyDirs.push(here)
    for (const c of children) await visit(c, here)
  }
  for (const r of roots) await visit(r, [])
  return out
}
