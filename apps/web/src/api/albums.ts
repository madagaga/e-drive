import { request } from './client'
import type { Album, AlbumApplyPreview, AlbumApplyRequest, AlbumApplyJob, AlbumApplyState, AlbumApplyUndo, AlbumView, NodeRef } from './types'

const base = (id: string) => `/api/albums/${encodeURIComponent(id)}`

export async function listAlbums(signal?: AbortSignal): Promise<Album[]> {
  const res = await request<{ items: Album[] }>('/api/albums', signal ? { signal } : {})
  return res.items
}

export function createAlbum(name: string, items: NodeRef[] = []): Promise<Album> {
  return request<Album>('/api/albums', { method: 'POST', json: { name, items } })
}

export function getAlbum(id: string, signal?: AbortSignal): Promise<AlbumView> {
  return request<AlbumView>(base(id), signal ? { signal } : {})
}

export function renameAlbum(id: string, name: string): Promise<Album> {
  return request<Album>(base(id), { method: 'PATCH', json: { name } })
}

/** Chooses the cover among the items of the album; null returns to "the first item". */
export function setAlbumCover(id: string, cover: NodeRef | null): Promise<Album> {
  return request<Album>(base(id), { method: 'PATCH', json: cover ? { cover } : { clear_cover: true } })
}

/** Deletes the album; its files are never touched. */
export function deleteAlbum(id: string): Promise<void> {
  return request<void>(base(id), { method: 'DELETE' })
}

/** Appends files to an album (those already in it are skipped); resolves to the number added. */
export async function addToAlbum(id: string, items: NodeRef[]): Promise<number> {
  const res = await request<{ added: number }>(`${base(id)}/items`, { method: 'POST', json: { items } })
  return res.added
}

export function removeFromAlbum(id: string, items: NodeRef[]): Promise<void> {
  return request<void>(`${base(id)}/items`, { method: 'DELETE', json: { items } })
}

/** Puts the listed items first, in that order. */
export function reorderAlbum(id: string, items: NodeRef[]): Promise<void> {
  return request<void>(`${base(id)}/items/order`, { method: 'PUT', json: { items } })
}

/** What applying the album to a folder would do; nothing changes. */
export function previewAlbumApply(id: string, dest: AlbumApplyRequest, signal?: AbortSignal): Promise<AlbumApplyPreview> {
  return request<AlbumApplyPreview>(`${base(id)}/apply/preview`, { method: 'POST', json: dest, ...(signal ? { signal } : {}) })
}

/** Starts moving the files of the album into the folder (created when missing). */
export function applyAlbum(id: string, dest: AlbumApplyRequest): Promise<AlbumApplyJob> {
  return request<AlbumApplyJob>(`${base(id)}/apply`, { method: 'POST', json: dest })
}

/** The running (or last finished) job and the last recorded application of the album. */
export function getAlbumApply(id: string, signal?: AbortSignal): Promise<AlbumApplyState> {
  return request<AlbumApplyState>(`${base(id)}/apply`, signal ? { signal } : {})
}

/** Moves the files of the last application back, as far as they are still where it put them. */
export function undoAlbumApply(id: string): Promise<AlbumApplyUndo> {
  return request<AlbumApplyUndo>(`${base(id)}/apply/undo`, { method: 'POST' })
}
