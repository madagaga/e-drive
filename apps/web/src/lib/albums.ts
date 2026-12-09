// Pure helpers of the albums: where the Photos view gets its photos from (the URL), ordering and drag and drop.

import type { NodeRef, PhotoMonthCount } from '../api/types'

// ---- Photos view source ------------------------------------------------------------------

/** What the Photos view shows, as the URL says: the timeline, the list of albums, or the photos of one album. */
export type PhotosSource =
  | { kind: 'timeline'; year: number | null }
  | { kind: 'albums' }
  | { kind: 'folder'; spaceId: string; path: string }
  | { kind: 'album'; id: string }

/**
 *   /photos                      timeline (all spaces)
 *   /photos?year=2023            timeline, started in that year
 *   /photos?tab=albums           the albums
 *   /photos?space=S&folder=/P    the photos of a folder album
 *   /photos?album=ID             the photos of a virtual album
 */
export function parsePhotosSource(search: string): PhotosSource {
  const p = new URLSearchParams(search)
  const album = p.get('album')
  if (album) return { kind: 'album', id: album }
  const space = p.get('space')
  const folder = p.get('folder')
  if (space && folder !== null) return { kind: 'folder', spaceId: space, path: folder === '' ? '/' : folder }
  if (p.get('tab') === 'albums') return { kind: 'albums' }
  const y = Number(p.get('year'))
  return { kind: 'timeline', year: Number.isInteger(y) && y >= 1 && y <= 9999 ? y : null }
}

/** Identity of a source, to tell when the view must load something else. */
export function sourceKey(s: PhotosSource): string {
  switch (s.kind) {
    case 'timeline':
      return `timeline:${s.year ?? ''}`
    case 'albums':
      return 'albums'
    case 'folder':
      return `folder:${s.spaceId}:${s.path}`
    case 'album':
      return `album:${s.id}`
  }
}

export const timelineUrl = (): string => '/photos'
export const albumsTabUrl = (): string => '/photos?tab=albums'
export const yearUrl = (year: number): string => `/photos?year=${year}`
export const folderAlbumUrl = (spaceId: string, path: string): string => `/photos?${new URLSearchParams({ space: spaceId, folder: path }).toString()}`
export const virtualAlbumUrl = (id: string): string => `/photos?${new URLSearchParams({ album: id }).toString()}`

/** The years of the timeline with their number of items, newest first (`months` is newest first). */
export function yearsOf(months: readonly PhotoMonthCount[]): Array<{ year: number; count: number }> {
  const out: Array<{ year: number; count: number }> = []
  for (const m of months) {
    const last = out[out.length - 1]
    if (last && last.year === m.year) last.count += m.count
    else out.push({ year: m.year, count: m.count })
  }
  return out
}

// ---- Ordering ----------------------------------------------------------------------------

export function refOf(it: { space_id: string; id: string }): NodeRef {
  return { space_id: it.space_id, id: it.id }
}

/** A copy of the list with the element at `from` moved to index `to` (indexes of the list before the move). */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const out = list.slice()
  if (from < 0 || from >= out.length || to < 0 || to >= out.length || from === to) return out
  const [it] = out.splice(from, 1)
  out.splice(to, 0, it as T)
  return out
}

/**
 * The list after dropping `dragged` on `target`: it takes the place of the target (before it when it came from
 * after it, after it when it came from before, as dragging does in any list). Unknown keys leave the list as it was.
 */
export function dropOn<T>(list: readonly T[], key: (t: T) => string, dragged: string, target: string): T[] {
  const from = list.findIndex((t) => key(t) === dragged)
  const to = list.findIndex((t) => key(t) === target)
  if (from < 0 || to < 0) return list.slice()
  return moveItem(list, from, to)
}

/** True when two lists hold the same elements in the same order. */
export function sameOrder<T>(a: readonly T[], b: readonly T[], key: (t: T) => string): boolean {
  return a.length === b.length && a.every((t, i) => key(t) === key(b[i] as T))
}

/** The order to send to the server: every item of the list, as a reference. */
export function orderPayload(list: readonly { space_id: string; id: string }[]): NodeRef[] {
  return list.map(refOf)
}