import { shallowRef } from 'vue'
import { navigate } from '../router/useRoute'
import { withView, type LightboxItem } from '../lib/lightbox'

// State shared between the views that list pictures and the lightbox overlay (mounted once, in App.vue).
//
// The open picture lives in the URL (?view=<space>:<node>), so that Back closes the lightbox and a link opens it.
// The view that is on screen registers the list the lightbox navigates in (its neighbours) and how to react to
// what the lightbox changes (favourite, rotation, trash).

/** What the lightbox did to a picture, for the view that lists it to follow. */
export type LightboxChange =
  | { type: 'favorite'; item: LightboxItem; value: boolean }
  | { type: 'rotate'; item: LightboxItem; patch: Pick<LightboxItem, 'rotation' | 'width' | 'height' | 'thumb_key'> }
  | { type: 'trash'; item: LightboxItem }
  | { type: 'restore'; item: LightboxItem }
  | { type: 'archive'; item: LightboxItem }
  | { type: 'unarchive'; item: LightboxItem }

export interface LightboxContext {
  /** The pictures the lightbox walks through, in display order. */
  items: readonly LightboxItem[]
  /** The view's reaction to a change (it updates its own list). */
  onChange?: (e: LightboxChange) => void
  /** Asks the view for more pictures (paging); called when the lightbox gets near the end of `items`. */
  loadMore?: () => void
  /** True while the view has more pictures to give. */
  hasMore?: boolean
  /** True when the view can archive a picture (the Photos timeline): shows the Archive button. */
  canArchive?: boolean
  /** Where the next/previous walk happens: "Back" label for the view, e.g. "Photos". */
  label?: string
}

const empty: LightboxContext = { items: [] }
const context = shallowRef<LightboxContext>(empty)
let owner: symbol | null = null
let openedByPush = false

/** Registers the list of the view that is on screen; returns the token to clear it with. */
export function setLightboxContext(ctx: LightboxContext, token?: symbol): symbol {
  const t = token ?? Symbol('lightbox')
  owner = t
  context.value = ctx
  return t
}

/** Drops the context of a view that goes away (a newer view's context is left alone). */
export function clearLightboxContext(token: symbol): void {
  if (owner !== token) return
  owner = null
  context.value = empty
}

export function useLightboxContext() {
  return context
}

function currentUrl(r: { spaceId: string; nodeId: string } | null): string {
  return window.location.pathname + withView(window.location.search, r)
}

/** Opens the lightbox on a picture: pushes ?view= so that Back closes it. */
export function openLightbox(item: { space_id: string; id: string }): void {
  openedByPush = true
  navigate(currentUrl({ spaceId: item.space_id, nodeId: item.id }))
}

/** Moves to another picture without adding a history entry (Back still closes the lightbox in one step). */
export function showInLightbox(item: { space_id: string; id: string }): void {
  navigate(currentUrl({ spaceId: item.space_id, nodeId: item.id }), { replace: true })
}

/** Closes the lightbox: Back when it was opened by a push from this page, else the parameter is dropped. */
export function closeLightbox(): void {
  if (openedByPush) {
    openedByPush = false
    window.history.back()
  } else {
    navigate(currentUrl(null), { replace: true })
  }
}

/** The URL no longer names a picture (Back, or a link elsewhere): forget how it was opened. */
export function lightboxClosedByUrl(): void {
  openedByPush = false
}