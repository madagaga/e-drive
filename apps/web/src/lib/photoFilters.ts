// The filters of the Photos timeline, kept in the URL query so that a filtered view can be bookmarked, shared with
// oneself and survives a reload. Pure helpers: parsing, building the URL, mapping to the API query.

import type { PhotosFilter } from '../api/photos'
import { normalizeQuery } from './search'

export type PhotoKind = '' | 'image' | 'video'

export interface PhotoFilters {
  /** Only the favourites. */
  favorite: boolean
  /** Only pictures or only videos. */
  kind: PhotoKind
  /** Camera name, as listed by the server ("Canon EOS R"). */
  camera: string
  /** Free text: the media whose name or camera matches every word (the header search box). */
  q: string
  /** Id of a virtual album. */
  album: string
  /** First and last day of the period, "YYYY-MM-DD" (local days, both included). */
  from: string
  to: string
  /** Space id; with `folder`, a folder album. */
  space: string
  /** Path of a folder of `space`; null when the whole space (or every space) is shown. */
  folder: string | null
}

export const noFilters: PhotoFilters = Object.freeze({ favorite: false, kind: '', camera: '', q: '', album: '', from: '', to: '', space: '', folder: null })

/** "YYYY-MM-DD" that is a real calendar day, else "". */
function validDay(v: string | null): string {
  if (!v || !/^\d{4}-\d{2}-\d{2}$/.test(v)) return ''
  const [y, m, d] = v.split('-').map(Number) as [number, number, number]
  const date = new Date(y, m - 1, d)
  return date.getFullYear() === y && date.getMonth() === m - 1 && date.getDate() === d ? v : ''
}

/**
 *   fav=1  kind=image|video  camera=Canon%20EOS%20R  inalbum=ID  from=2024-01-01  to=2024-12-31  space=S  folder=/P
 *
 * (`album` is taken: it opens the photos of a virtual album, see lib/albums.)
 */
export function parsePhotoFilters(search: string): PhotoFilters {
  const p = new URLSearchParams(search)
  const kind = p.get('kind')
  const space = p.get('space') ?? ''
  const folder = p.get('folder')
  const from = validDay(p.get('from'))
  const to = validDay(p.get('to'))
  return {
    favorite: p.get('fav') === '1',
    kind: kind === 'image' || kind === 'video' ? kind : '',
    camera: p.get('camera') ?? '',
    q: normalizeQuery(p.get('q') ?? ''),
    album: p.get('inalbum') ?? '',
    from,
    to,
    space,
    folder: space && folder !== null ? (folder === '' ? '/' : folder) : null,
  }
}

/** How many filters are on (the space and its folder count as one each). The search text is not one: the header box owns it. */
export function activeFilterCount(f: PhotoFilters): number {
  return [f.favorite, f.kind !== '', f.camera !== '', f.album !== '', f.from !== '' || f.to !== '', f.space !== '', f.folder !== null].filter(Boolean).length
}

/** Identity of a set of filters, to tell when the list must be loaded again. */
export function filtersKey(f: PhotoFilters): string {
  return JSON.stringify([f.favorite, f.kind, f.camera, f.q, f.album, f.from, f.to, f.space, f.folder])
}

/** The URL of the timeline with these filters ("/photos" when there are none). */
export function photosUrl(f: PhotoFilters): string {
  const p = new URLSearchParams()
  if (f.favorite) p.set('fav', '1')
  if (f.kind) p.set('kind', f.kind)
  if (f.camera) p.set('camera', f.camera)
  if (f.q) p.set('q', f.q)
  if (f.album) p.set('inalbum', f.album)
  if (f.from) p.set('from', f.from)
  if (f.to) p.set('to', f.to)
  if (f.space) {
    p.set('space', f.space)
    if (f.folder !== null) p.set('folder', f.folder)
  }
  const qs = p.toString()
  return qs ? `/photos?${qs}` : '/photos'
}

/** Midnight (local time) that starts the given "YYYY-MM-DD" day, plus `addDays`, as an RFC 3339 instant. */
function dayStart(day: string, addDays: number): string {
  const [y, m, d] = day.split('-').map(Number) as [number, number, number]
  return new Date(y, m - 1, d + addDays).toISOString()
}

/** The query of the API for these filters: the period covers whole local days, `to` included. */
export function toApiFilter(f: PhotoFilters): PhotosFilter {
  const q: PhotosFilter = {}
  if (f.space) {
    q.space = f.space
    if (f.folder !== null) q.folder = f.folder
  }
  if (f.favorite) q.favorite = true
  if (f.kind) q.kind = f.kind
  if (f.camera) q.camera = f.camera
  if (f.q) q.q = f.q
  if (f.album) q.album = f.album
  if (f.from) q.from = dayStart(f.from, 0)
  if (f.to) q.to = dayStart(f.to, 1)
  return q
}

/** The filters with `patch` applied. Changing the space drops the folder (it belongs to another space). */
export function patchFilters(f: PhotoFilters, patch: Partial<PhotoFilters>): PhotoFilters {
  const next = { ...f, ...patch }
  if ('space' in patch && patch.space !== f.space && !('folder' in patch)) next.folder = null
  if (next.from && next.to && next.from > next.to) {
    // A period that ends before it starts: the last edited bound wins.
    if ('from' in patch) next.to = next.from
    else next.from = next.to
  }
  return next
}
