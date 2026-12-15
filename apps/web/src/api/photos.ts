import { request } from './client'
import type { FolderAlbumsResult, PhotoCamerasResult, PhotoExclusionsResult, PhotosPage, PhotosSummary, SimilarResult } from './types'

/** Restricts the timeline to the media directly in one folder of a space. */
export interface PhotosFilter {
  space?: string
  /** Path of the folder in the space ("/" for the root); needs `space`. */
  folder?: string
  /** Keep only the favourites. */
  favorite?: boolean
  /** Keep only the pictures or only the videos. */
  kind?: 'image' | 'video'
  /** Keep only the media of that camera (a name from `listPhotoCameras`). */
  camera?: string
  /** A search: only the media whose name or camera matches every word. */
  q?: string
  /** Keep only the members of that virtual album. */
  album?: string
  /** RFC 3339 instants: captured at or after `from`, strictly before `to`. */
  from?: string
  to?: string
}

export interface PhotosQuery extends PhotosFilter {
  cursor?: string
  /** RFC 3339 instant: start at the newest photo taken strictly before it (ignored with a cursor). */
  before?: string
  limit?: number
  /** List the archived pictures instead of the timeline. */
  archived?: boolean
}

function filterParams(params: URLSearchParams, f: PhotosFilter): void {
  if (f.space) params.set('space', f.space)
  if (f.space && f.folder !== undefined) params.set('folder', f.folder)
  if (f.favorite) params.set('favorite', '1')
  if (f.kind) params.set('kind', f.kind)
  if (f.camera) params.set('camera', f.camera)
  if (f.album) params.set('album', f.album)
  if (f.q) params.set('q', f.q)
  if (f.from) params.set('from', f.from)
  if (f.to) params.set('to', f.to)
}

export function listPhotos(q: PhotosQuery = {}, signal?: AbortSignal): Promise<PhotosPage> {
  const params = new URLSearchParams()
  if (q.cursor) params.set('cursor', q.cursor)
  else if (q.before) params.set('before', q.before)
  if (q.limit) params.set('limit', String(q.limit))
  if (q.archived) params.set('archived', '1')
  filterParams(params, q)
  const qs = params.toString()
  return request<PhotosPage>(`/api/photos${qs ? `?${qs}` : ''}`, signal ? { signal } : {})
}

/** Photos per month (months of the given time zone, minutes east of UTC) and the media still being processed. */
export function getPhotosSummary(tzOffsetMinutes: number, filter: PhotosFilter = {}, signal?: AbortSignal): Promise<PhotosSummary> {
  const params = new URLSearchParams({ tz_offset: String(Math.round(tzOffsetMinutes)) })
  filterParams(params, filter)
  return request<PhotosSummary>(`/api/photos/summary?${params.toString()}`, signal ? { signal } : {})
}

/** Folders that directly contain photos or videos, in every space (hidden folders excluded). */
export function listFolderAlbums(signal?: AbortSignal): Promise<FolderAlbumsResult> {
  return request<FolderAlbumsResult>('/api/albums/folders', signal ? { signal } : {})
}
/** The cameras of the library, most used first (for the camera filter). */
export function listPhotoCameras(signal?: AbortSignal): Promise<PhotoCamerasResult> {
  return request<PhotoCamerasResult>('/api/photos/cameras', signal ? { signal } : {})
}

/** What the owner left out of Photos, and the folder names that are always left out. */
export function listPhotoExclusions(signal?: AbortSignal): Promise<PhotoExclusionsResult> {
  return request<PhotoExclusionsResult>('/api/photos/exclusions', signal ? { signal } : {})
}

const exclusionUrl = (spaceId: string, path: string): string => `/api/photos/exclusions?${new URLSearchParams({ space: spaceId, path }).toString()}`

/** Leaves a folder ("/" = the whole space) out of Photos; its files stay in Drive. */
export function excludeFromPhotos(spaceId: string, path: string): Promise<void> {
  return request<void>(exclusionUrl(spaceId, path), { method: 'PUT' })
}

/** Puts a folder back into Photos. */
export function includeInPhotos(spaceId: string, path: string): Promise<void> {
  return request<void>(exclusionUrl(spaceId, path), { method: 'DELETE' })
}

/** The widest distance the server answers exactly, and its default. */
export const MAX_SIMILAR_DISTANCE = 11
export const DEFAULT_SIMILAR_DISTANCE = 6

/** Pictures of every space that look like the given one (same scene, resized or recompressed copies...). */
export function getSimilarPhotos(
  spaceId: string,
  nodeId: string,
  opts: { maxDistance?: number; limit?: number } = {},
  signal?: AbortSignal,
): Promise<SimilarResult> {
  const params = new URLSearchParams()
  if (opts.maxDistance !== undefined) params.set('max_distance', String(opts.maxDistance))
  if (opts.limit !== undefined) params.set('limit', String(opts.limit))
  const qs = params.toString()
  return request<SimilarResult>(`/api/photos/${encodeURIComponent(spaceId)}/${encodeURIComponent(nodeId)}/similar${qs ? `?${qs}` : ''}`, signal ? { signal } : {})
}
