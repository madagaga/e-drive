import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'
import type { FsNode } from '../../api/types'
import { t } from '../../i18n/drive'
import { describeError } from '../../api/client'
import { createFolder, listNodes } from '../../api/spaces'
import { planConflicts, type ConflictChoice } from '../../lib/conflicts'
import { dirsOfRelativePath, planFolderUpload, splitRelative, walkEntries, type EntryLike, type PickedFile } from '../../lib/folderUpload'
import { pushToast } from '../useToasts'
import { addUploads, currentCancelEpoch } from '../useUploads'

export interface PendingConflict {
  name: string
  remaining: number
  resolve: (a: { choice: ConflictChoice; all: boolean }) => void
}

/** Upload into the folder shown: the hidden file input, the drop zone and the "file already exists" question. */
export function useDriveUpload(opts: {
  spaceId: () => string
  path: () => string
  nodes: () => readonly FsNode[]
  canWrite: () => boolean
  /** Called when a folder upload created folders, so the listing shows them. */
  reload?: () => void
}) {
  const fileInput = ref<HTMLInputElement | null>(null)
  const folderInput = ref<HTMLInputElement | null>(null)
  const dragging = ref(false)
  let dragDepth = 0

  // Pending "file already exists" question; the promise resolves with the answer.
  const conflict = ref<PendingConflict | null>(null)

  function askConflict(file: File, remaining: number): Promise<{ choice: ConflictChoice; all: boolean }> {
    return new Promise((resolve) => {
      conflict.value = {
        name: file.name,
        remaining,
        resolve: (a) => {
          conflict.value = null
          resolve(a)
        },
      }
    })
  }

  async function startUpload(list: readonly File[]): Promise<void> {
    if (list.length === 0) return
    if (!opts.canWrite()) {
      pushToast(t('drive.uploadBlocked'), { kind: 'error' })
      return
    }
    // The server renames a taken name silently, so files that would collide with a file of the folder
    // being displayed are asked about first (the listing is what the user sees; a race is still renamed).
    const spaceId = opts.spaceId()
    const path = opts.path()
    const plan = await planConflicts(list, opts.nodes(), askConflict)
    if (spaceId !== opts.spaceId() || path !== opts.path()) {
      pushToast(t('drive.uploadCanceled'), { kind: 'error' })
      return
    }
    addUploads(spaceId, path, [...plan.plain, ...plan.keep])
    addUploads(spaceId, path, plan.replace, 'replace')
  }

  /**
   * Uploads files together with the folders they sit in: missing folders are created (an existing folder of the
   * same name is reused), then each file is queued into its folder, asking about name conflicts like a plain upload.
   * Cancelling the uploads (cancelAll) stops the creation of the remaining folders and the queuing of their files.
   */
  async function startTree(picked: readonly PickedFile[], emptyDirs: readonly (readonly string[])[] = []): Promise<void> {
    if (picked.length === 0 && emptyDirs.length === 0) return
    if (!opts.canWrite()) {
      pushToast(t('drive.uploadBlocked'), { kind: 'error' })
      return
    }
    const spaceId = opts.spaceId()
    const root = opts.path()
    const epoch = currentCancelEpoch()
    const cancelled = (): boolean => currentCancelEpoch() !== epoch
    const plan = planFolderUpload(picked, emptyDirs)
    const dest = new Map<string, string>([['', root]])
    const listings = new Map<string, readonly FsNode[]>([[root, opts.nodes()]])
    let created = false
    const listingOf = async (abs: string): Promise<readonly FsNode[]> => {
      let l = listings.get(abs)
      if (!l) {
        l = (await listNodes(spaceId, abs)).items
        listings.set(abs, l)
      }
      return l
    }
    const nfc = (s: string): string => s.normalize('NFC')
    try {
      for (const rel of ['', ...plan.folders]) {
        if (cancelled()) break
        if (rel !== '') {
          const [parentRel, name] = splitRelative(rel)
          const parentAbs = dest.get(parentRel)
          if (parentAbs === undefined) continue // the parent could not be created: skip the subtree
          try {
            const hit = (await listingOf(parentAbs)).find((n) => n.kind === 'folder' && nfc(n.name) === nfc(name))
            if (hit) dest.set(rel, hit.path)
            else {
              if (cancelled()) break
              const node = await createFolder(spaceId, parentAbs, name)
              dest.set(rel, node.path)
              listings.set(node.path, [])
              created = true
            }
          } catch (e) {
            pushToast(t('drive.folderFailed', { name, reason: describeError(e) }), { kind: 'error' })
            continue
          }
        }
        const files = plan.byDir.get(rel)
        const abs = dest.get(rel)
        if (!files || files.length === 0 || abs === undefined) continue
        const choices = await planConflicts(files, await listingOf(abs), askConflict)
        if (cancelled()) break
        addUploads(spaceId, abs, [...choices.plain, ...choices.keep])
        addUploads(spaceId, abs, choices.replace, 'replace')
      }
    } finally {
      if (created) opts.reload?.()
    }
  }

  function onFilesPicked(e: Event): void {
    const input = e.target as HTMLInputElement
    const picked = Array.from(input.files ?? [])
    input.value = ''
    void startUpload(picked)
  }

  function onFolderPicked(e: Event): void {
    const input = e.target as HTMLInputElement
    const picked: PickedFile[] = Array.from(input.files ?? []).map((file) => ({ file, dirs: dirsOfRelativePath(file.webkitRelativePath || file.name) }))
    input.value = ''
    void startTree(picked)
  }

  function hasFiles(e: DragEvent): boolean {
    return Array.from(e.dataTransfer?.types ?? []).includes('Files')
  }

  function onDragEnter(e: DragEvent): void {
    if (!hasFiles(e)) return
    e.preventDefault()
    dragDepth++
    dragging.value = true
  }

  function onDragOver(e: DragEvent): void {
    if (!hasFiles(e)) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = opts.canWrite() ? 'copy' : 'none'
  }

  function onDragLeave(e: DragEvent): void {
    if (!hasFiles(e)) return
    dragDepth = Math.max(0, dragDepth - 1)
    if (dragDepth === 0) dragging.value = false
  }

  function onDrop(e: DragEvent): void {
    if (!hasFiles(e)) return
    e.preventDefault()
    dragDepth = 0
    dragging.value = false
    // Items must be read synchronously, during the event.
    const items = Array.from(e.dataTransfer?.items ?? [])
    if (items.length === 0) {
      void startUpload(Array.from(e.dataTransfer?.files ?? []))
      return
    }
    const entries: EntryLike[] = []
    const dropped: File[] = []
    let hasFolder = false
    for (const it of items) {
      if (it.kind !== 'file') continue
      const entry = it.webkitGetAsEntry?.() as EntryLike | null | undefined
      if (entry?.isDirectory) hasFolder = true
      if (entry) entries.push(entry)
      const f = it.getAsFile()
      if (f) dropped.push(f)
    }
    if (!hasFolder) {
      void startUpload(dropped)
      return
    }
    void (async () => {
      const epoch = currentCancelEpoch()
      const walked = await walkEntries(entries, {
        get aborted() {
          return currentCancelEpoch() !== epoch
        },
      })
      if (walked.failed > 0) pushToast(t('drive.foldersSkipped', { count: walked.failed }), { kind: 'error' })
      await startTree(walked.files, walked.emptyDirs)
    })()
  }

  onMounted(() => {
    // Dropping a file outside the drop zone must not make the browser navigate to it.
    const stop = (e: DragEvent) => {
      if (hasFiles(e) && !(e.target as HTMLElement | null)?.closest?.('.view')) e.preventDefault()
    }
    window.addEventListener('dragover', stop)
    window.addEventListener('drop', stop)
    onBeforeUnmount(() => {
      window.removeEventListener('dragover', stop)
      window.removeEventListener('drop', stop)
    })
  })

  return {
    fileInput: fileInput as Ref<HTMLInputElement | null>,
    folderInput: folderInput as Ref<HTMLInputElement | null>,
    dragging,
    conflict,
    onFilesPicked,
    onFolderPicked,
    /** Listeners for the drop zone element, for `v-on`. */
    zoneHandlers: { dragenter: onDragEnter, dragover: onDragOver, dragleave: onDragLeave, drop: onDrop },
  }
}
