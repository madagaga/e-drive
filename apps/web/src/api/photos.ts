import { request } from './client'
import type { FolderAlbumsResult, PhotosPage, PhotosSummary, SimilarResult } from './types'

/** Restricts the timeline to the media directly in one folder of a space. */
export interface PhotosFilter {
  space?: string
  /** Path of the folder in the space ("/" for the root); needs `space`. */
  folder?: string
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
