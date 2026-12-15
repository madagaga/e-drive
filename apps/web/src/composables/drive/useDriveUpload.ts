import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'
import type { FsNode } from '../../api/types'
import { t } from '../../i18n/drive'
import { planConflicts, type ConflictChoice } from '../../lib/conflicts'
import { pushToast } from '../useToasts'
import { addUploads } from '../useUploads'

export interface PendingConflict {
  name: string
  remaining: number
  resolve: (a: { choice: ConflictChoice; all: boolean }) => void
}

/** Upload into the folder shown: the hidden file input, the drop zone and the "file already exists" question. */
export function useDriveUpload(opts: { spaceId: () => string; path: () => string; nodes: () => readonly FsNode[]; canWrite: () => boolean }) {
  const fileInput = ref<HTMLInputElement | null>(null)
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

  function onFilesPicked(e: Event): void {
    const input = e.target as HTMLInputElement
    const picked = Array.from(input.files ?? [])
    input.value = ''
    void startUpload(picked)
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
    const dropped: File[] = []
    let skippedFolders = 0
    // Items must be read synchronously, during the event.
    const items = Array.from(e.dataTransfer?.items ?? [])
    if (items.length > 0) {
      for (const it of items) {
        if (it.kind !== 'file') continue
        if (it.webkitGetAsEntry?.()?.isDirectory) {
          skippedFolders++
          continue
        }
        const f = it.getAsFile()
        if (f) dropped.push(f)
      }
    } else {
      dropped.push(...Array.from(e.dataTransfer?.files ?? []))
    }
    if (skippedFolders > 0) pushToast(t('drive.foldersSkipped'), { kind: 'error' })
    void startUpload(dropped)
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
    dragging,
    conflict,
    onFilesPicked,
    /** Listeners for the drop zone element, for `v-on`. */
    zoneHandlers: { dragenter: onDragEnter, dragover: onDragOver, dragleave: onDragLeave, drop: onDrop },
  }
}
