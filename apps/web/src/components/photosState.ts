import type { InjectionKey, Ref } from 'vue'
import type { PhotoItem } from '../api/types'
import type { Layout } from '../lib/photoLayout'

/**
 * What the children of the Photos view read directly. The scroll position changes on every frame: it is handed
 * over as a ref, so only the components that read it re-render (the sticky header, the scrubber), not the view.
 */
export interface PhotosState {
  scrollTop: Readonly<Ref<number>>
  layout: Readonly<Ref<Layout>>
  items: Readonly<Ref<PhotoItem[]>>
}

export const photosStateKey: InjectionKey<PhotosState> = Symbol('photosState')
