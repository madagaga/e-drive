import { onBeforeUnmount, ref, shallowRef } from 'vue'
import { ApiError, describeError } from '../../api/client'
import { listNodes } from '../../api/spaces'
import type { FsNode, SpaceStatus } from '../../api/types'
import { setSpaceStatus } from '../useSpaces'
import { onUploadDone } from '../useUploads'

/**
 * The listing of one folder: loads it (cancelling a stale request), and reloads it, debounced, when an upload
 * into the folder being displayed completes. `onLoaded` runs after each successful load.
 */
export function useFolderListing(spaceId: () => string, path: () => string, onLoaded: (items: FsNode[]) => void, includeHidden: () => boolean = () => false) {
  const nodes = shallowRef<FsNode[]>([])
  const listedStatus = ref<SpaceStatus | null>(null)
  const loading = ref(true)
  const loadError = ref<{ message: string; notFound: boolean } | null>(null)
  let loadCtrl: AbortController | null = null

  async function load(silent = false): Promise<void> {
    loadCtrl?.abort()
    const mine = new AbortController()
    loadCtrl = mine
    if (!silent) loading.value = true
    try {
      const res = await listNodes(spaceId(), path(), mine.signal, includeHidden())
      if (mine.signal.aborted) return
      nodes.value = res.items
      listedStatus.value = res.space_status
      setSpaceStatus(spaceId(), res.space_status)
      loadError.value = null
      onLoaded(res.items)
    } catch (e) {
      if (mine.signal.aborted) return
      nodes.value = []
      loadError.value = { message: describeError(e), notFound: e instanceof ApiError && e.status === 404 }
    } finally {
      if (!mine.signal.aborted) loading.value = false
    }
  }

  let reloadTimer: ReturnType<typeof setTimeout> | null = null
  const offUpload = onUploadDone((item) => {
    if (item.spaceId !== spaceId() || item.parentPath !== path()) return
    if (reloadTimer) clearTimeout(reloadTimer)
    reloadTimer = setTimeout(() => void load(true), 400)
  })
  onBeforeUnmount(() => {
    offUpload()
    loadCtrl?.abort()
    if (reloadTimer) clearTimeout(reloadTimer)
  })

  return { nodes, listedStatus, loading, loadError, load }
}
