import { readonly, shallowRef } from 'vue'
import { excludeFromPhotos, includeInPhotos, listPhotoExclusions } from '../api/photos'
import type { PhotoExclusion } from '../api/types'

// What the owner left out of Photos, shared by Drive (the folder menu) and the Settings list.

const list = shallowRef<PhotoExclusion[]>([])
const defaults = shallowRef<string[]>([])
const loaded = shallowRef(false)

export async function loadPhotoExclusions(signal?: AbortSignal): Promise<void> {
  const res = await listPhotoExclusions(signal)
  list.value = res.items
  defaults.value = res.defaults
  loaded.value = true
}

/** Leaves a folder ("/" = the space) out of Photos or puts it back, then refreshes the list. */
export async function setPhotoExcluded(spaceId: string, path: string, excluded: boolean): Promise<void> {
  if (excluded) await excludeFromPhotos(spaceId, path)
  else await includeInPhotos(spaceId, path)
  await loadPhotoExclusions()
}

export function usePhotoExclusions() {
  return { exclusions: readonly(list), defaults: readonly(defaults), loaded: readonly(loaded), load: loadPhotoExclusions, setExcluded: setPhotoExcluded }
}