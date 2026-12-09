import { request } from './client'
import type { Album, AlbumView, NodeRef } from './types'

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