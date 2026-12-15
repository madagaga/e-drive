import { computed, reactive, readonly } from 'vue'
import { TusAbortError, TusUpload } from '../api/tus'
import { toUploadFailure, type UploadFailure } from '../lib/uploadErrors'

export type UploadStatus = 'queued' | 'uploading' | 'paused' | 'done' | 'error' | 'canceled'

export interface UploadItem {
  id: number
  name: string
  size: number
  spaceId: string
  parentPath: string
  status: UploadStatus
  loaded: number
  error: UploadFailure | null
  /** Final path in the space once done (may differ from the requested name). */
  finalPath: string | null
}

const MAX_CONCURRENT = 2

const items = reactive<UploadItem[]>([])
// Non-reactive companions: the tus session and the file of each item.
const runtime = new Map<number, { file: File; tus: TusUpload }>()
type DoneListener = (item: UploadItem) => void
const listeners = new Set<DoneListener>()
let seq = 0

/** Subscribes to completed uploads (to refresh the folder being displayed). */
export function onUploadDone(fn: DoneListener): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

function running(): number {
  let n = 0
  for (const it of items) if (it.status === 'uploading') n++
  return n
}

function pump(): void {
  for (const it of items) {
    if (running() >= MAX_CONCURRENT) return
    if (it.status === 'queued') void run(it)
  }
}

async function run(it: UploadItem): Promise<void> {
  const rt = runtime.get(it.id)
  if (!rt) return
  it.status = 'uploading'
  it.error = null
  try {
    const res = await rt.tus.start()
    it.status = 'done'
    it.loaded = it.size
    it.finalPath = res.path ?? null
    for (const l of listeners) l(it)
  } catch (e) {
    if (e instanceof TusAbortError) {
      // pause() / cancel() already set the target status.
    } else {
      it.status = 'error'
      it.error = toUploadFailure(e)
    }
  }
  pump()
}

/** What to do when the name is taken by a file: suffix the new one, or replace (the old content becomes a version). */
export type OnConflict = 'rename' | 'replace'

export function uploadMetadata(spaceId: string, parentPath: string, filename: string, onConflict: OnConflict): Record<string, string> {
  const meta: Record<string, string> = { space_id: spaceId, parent_path: parentPath, filename }
  if (onConflict === 'replace') meta.on_conflict = 'replace'
  return meta
}

export function addUploads(spaceId: string, parentPath: string, files: readonly File[], onConflict: OnConflict = 'rename'): void {
  for (const file of files) {
    const id = ++seq
    const tus = new TusUpload({
      file,
      metadata: uploadMetadata(spaceId, parentPath, file.name, onConflict),
      onProgress: (offset) => {
        const it = items.find((x) => x.id === id)
        if (it) it.loaded = offset
      },
    })
    runtime.set(id, { file, tus })
    items.push({
      id,
      name: file.name,
      size: file.size,
      spaceId,
      parentPath,
      status: 'queued',
      loaded: 0,
      error: null,
      finalPath: null,
    })
  }
  pump()
}

function find(id: number): UploadItem | undefined {
  return items.find((x) => x.id === id)
}

export function pauseUpload(id: number): void {
  const it = find(id)
  if (!it || (it.status !== 'uploading' && it.status !== 'queued')) return
  it.status = 'paused'
  runtime.get(id)?.tus.pause()
}

/** Resumes a paused upload or retries a failed one (resumes from the server offset). */
export function resumeUpload(id: number): void {
  const it = find(id)
  if (!it || (it.status !== 'paused' && it.status !== 'error')) return
  it.status = 'queued'
  it.error = null
  pump()
}

export function cancelUpload(id: number): void {
  const it = find(id)
  const rt = runtime.get(id)
  if (!it || !rt || it.status === 'done' || it.status === 'canceled') return
  it.status = 'canceled'
  void rt.tus.cancel()
}

/** Bumped by cancelAll(): a folder upload still creating folders compares it to stop adding files. */
let cancelEpoch = 0
export function currentCancelEpoch(): number {
  return cancelEpoch
}

/** Cancels every upload that is not finished, and tells running folder uploads to stop. */
export function cancelAll(): void {
  cancelEpoch++
  for (const it of items) if (it.status !== 'done' && it.status !== 'canceled') cancelUpload(it.id)
}

export function clearFinished(): void {
  for (let i = items.length - 1; i >= 0; i--) {
    const it = items[i] as UploadItem
    if (it.status === 'done' || it.status === 'canceled') {
      runtime.delete(it.id)
      items.splice(i, 1)
    }
  }
}

export function useUploads() {
  const active = computed(() => items.filter((i) => i.status === 'uploading' || i.status === 'queued').length)
  const totalLoaded = computed(() => items.reduce((n, i) => n + i.loaded, 0))
  const totalSize = computed(() => items.reduce((n, i) => n + i.size, 0))
  return { items: readonly(items), active, totalLoaded, totalSize }
}

