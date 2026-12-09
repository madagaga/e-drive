import { ref, watch } from 'vue'
import { PHOTO_ZOOMS, type PhotoZoom } from '../lib/photoLayout'
import type { SortDir, SortKey } from '../lib/sorting'

export type ViewMode = 'grid' | 'list'

const KEY = 'e-drive.prefs'

interface Prefs {
  view: ViewMode
  sortKey: SortKey
  sortDir: SortDir
  photoZoom: PhotoZoom
}

const defaults: Prefs = { view: 'grid', sortKey: 'name', sortDir: 'asc', photoZoom: 'medium' }

function load(): Prefs {
  try {
    const raw = localStorage.getItem(KEY)
    if (raw) {
      const p = JSON.parse(raw) as Partial<Prefs>
      return {
        view: p.view === 'list' ? 'list' : 'grid',
        sortKey: p.sortKey === 'size' || p.sortKey === 'mtime' ? p.sortKey : 'name',
        sortDir: p.sortDir === 'desc' ? 'desc' : 'asc',
        photoZoom: PHOTO_ZOOMS.find((z) => z === p.photoZoom) ?? 'medium',
      }
    }
  } catch {
    // corrupt or unavailable: defaults
  }
  return { ...defaults }
}

const initial = load()
export const viewMode = ref<ViewMode>(initial.view)
export const sortKey = ref<SortKey>(initial.sortKey)
export const sortDir = ref<SortDir>(initial.sortDir)
/** Row height of the Photos timeline. */
export const photoZoom = ref<PhotoZoom>(initial.photoZoom)

watch([viewMode, sortKey, sortDir, photoZoom], () => {
  try {
    localStorage.setItem(KEY, JSON.stringify({ view: viewMode.value, sortKey: sortKey.value, sortDir: sortDir.value, photoZoom: photoZoom.value }))
  } catch {
    // ignored
  }
})
