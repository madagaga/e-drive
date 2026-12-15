import { request } from './client'
import type {
  CreateSpaceRequest,
  FileVersion,
  FsNode,
  InboxAcceptResult,
  InboxResult,
  ListNodesResponse,
  MediaDetail,
  MediaInfo,
  MoveNodeRequest,
  ReceivingFolder,
  ScanStats,
  ScanStatus,
  SearchKind,
  SearchResult,
  Space,
  TrashItem,
} from './types'

const base = (spaceId: string) => `/api/spaces/${encodeURIComponent(spaceId)}`

function sig(signal?: AbortSignal): { signal?: AbortSignal } {
  return signal ? { signal } : {}
}

export async function listSpaces(signal?: AbortSignal): Promise<Space[]> {
  const res = await request<{ items: Space[] }>('/api/spaces', sig(signal))
  return res.items
}

/** A folder directly under the server data directory that can be adopted as a space. */
export interface Mount {
  name: string
  path: string
  space_id: string | null
}

export async function listMounts(signal?: AbortSignal): Promise<Mount[]> {
  const res = await request<{ items: Mount[] }>('/api/mounts', sig(signal))
  return res.items
}

export function createSpace(body: CreateSpaceRequest): Promise<Space> {
  return request<Space>('/api/spaces', { method: 'POST', json: body })
}

/** Lists a folder; with `includeHidden` the hidden nodes (flagged, or dotfiles) come back too, marked `hidden`. */
export function listNodes(spaceId: string, path: string, signal?: AbortSignal, includeHidden = false): Promise<ListNodesResponse> {
  const hidden = includeHidden ? '&include_hidden=true' : ''
  return request<ListNodesResponse>(`${base(spaceId)}/nodes?path=${encodeURIComponent(path)}${hidden}`, sig(signal))
}

export function moveNode(spaceId: string, body: MoveNodeRequest): Promise<FsNode> {
  return request<FsNode>(`${base(spaceId)}/nodes`, { method: 'PATCH', json: body })
}

/** Moves an item to the trash; the returned entry is what "Undo" restores. */
export function trashNode(spaceId: string, path: string): Promise<TrashItem> {
  return request<TrashItem>(`${base(spaceId)}/nodes?path=${encodeURIComponent(path)}`, { method: 'DELETE' })
}

export function createFolder(spaceId: string, parentPath: string, name: string): Promise<FsNode> {
  return request<FsNode>(`${base(spaceId)}/folders`, {
    method: 'POST',
    json: { parent_path: parentPath, name },
  })
}

/** URL of a file download (attachment) or inline view. Same-origin: the session cookie is sent. */
export function fileUrl(spaceId: string, path: string, inline = false): string {
  return `${base(spaceId)}/files?path=${encodeURIComponent(path)}${inline ? '&inline=1' : ''}`
}

/**
 * URL of the grid thumbnail (WebP) of an image or video. With the thumb_key of the listing the URL names the
 * content, so the browser may cache it for good; without it the server answers 202 while it is being generated.
 */
export function thumbUrl(spaceId: string, nodeId: string, thumbKey?: string | null): string {
  return `${base(spaceId)}/nodes/${encodeURIComponent(nodeId)}/thumb${thumbKey ? `?v=${encodeURIComponent(thumbKey)}` : ''}`
}

/**
 * URL of the large (about 1920 px WebP) version of an image, for the lightbox. A browser-native picture that is
 * small enough is served as it is. The server answers 202 while it is being generated.
 */
export function largeUrl(spaceId: string, nodeId: string, thumbKey?: string | null): string {
  const v = thumbKey ? `&v=${encodeURIComponent(thumbKey)}` : ''
  return `${base(spaceId)}/nodes/${encodeURIComponent(nodeId)}/thumb?size=large${v}`
}

/** Details of an image or video: camera, folder, size and the albums it is in. */
export function getMediaDetail(spaceId: string, nodeId: string, signal?: AbortSignal): Promise<MediaDetail> {
  return request<MediaDetail>(`${base(spaceId)}/nodes/${encodeURIComponent(nodeId)}/info`, sig(signal))
}

/** Rotates a picture (degrees clockwise: 0, 90, 180, 270). The file is never written; resolves to the new media info. */
export function setRotation(spaceId: string, nodeId: string, degrees: number): Promise<MediaInfo> {
  return request<MediaInfo>(`${base(spaceId)}/nodes/${encodeURIComponent(nodeId)}/rotation`, { method: 'PUT', json: { degrees } })
}

export async function listTrash(spaceId: string, signal?: AbortSignal): Promise<TrashItem[]> {
  const res = await request<{ items: TrashItem[] }>(`${base(spaceId)}/trash`, sig(signal))
  return res.items
}

export function restoreTrashItem(spaceId: string, trashId: string): Promise<FsNode> {
  return request<FsNode>(`${base(spaceId)}/trash/${encodeURIComponent(trashId)}/restore`, { method: 'POST' })
}

export function purgeTrashItem(spaceId: string, trashId: string): Promise<void> {
  return request<void>(`${base(spaceId)}/trash/${encodeURIComponent(trashId)}`, { method: 'DELETE' })
}

export function emptyTrash(spaceId: string): Promise<{ purged: number }> {
  return request<{ purged: number }>(`${base(spaceId)}/trash`, { method: 'DELETE' })
}

const versionBase = (spaceId: string, nodeId: string) => `${base(spaceId)}/nodes/${encodeURIComponent(nodeId)}/versions`

/** Previous versions of a file, newest first. */
export async function listVersions(spaceId: string, nodeId: string, signal?: AbortSignal): Promise<FileVersion[]> {
  const res = await request<{ items: FileVersion[] }>(versionBase(spaceId, nodeId), sig(signal))
  return res.items
}

/** URL of the content of a version (attachment). Same-origin: the session cookie is sent. */
export function versionUrl(spaceId: string, nodeId: string, versionNo: number, inline = false): string {
  return `${versionBase(spaceId, nodeId)}/${versionNo}/content${inline ? '?inline=1' : ''}`
}

/** Makes a version the current content; the current content becomes a new version. */
export function restoreVersion(spaceId: string, nodeId: string, versionNo: number): Promise<FsNode> {
  return request<FsNode>(`${versionBase(spaceId, nodeId)}/${versionNo}/restore`, { method: 'POST' })
}

export function deleteVersion(spaceId: string, nodeId: string, versionNo: number): Promise<void> {
  return request<void>(`${versionBase(spaceId, nodeId)}/${versionNo}`, { method: 'DELETE' })
}

/** Changes the period of the scheduled scan of a space: a Go duration ("6h", "90m"), "0" to turn it off. */
export function updateSpaceScanInterval(spaceId: string, interval: string): Promise<Space> {
  return request<Space>(base(spaceId), { method: 'PATCH', json: { scan_interval: interval } })
}

/** Forgets an offline space (its index, favourites, album entries, links); no file is deleted. 409 `space_online` otherwise. */
export function removeSpace(spaceId: string): Promise<void> {
  return request<void>(base(spaceId), { method: 'DELETE' })
}

export function scanSpace(spaceId: string, path = '/', recursive = true): Promise<ScanStats> {
  return request<ScanStats>(`${base(spaceId)}/scan`, { method: 'POST', json: { path, recursive } })
}

export function getScanStatus(spaceId: string, signal?: AbortSignal): Promise<ScanStatus> {
  return request<ScanStatus>(`${base(spaceId)}/scan/status`, sig(signal))
}

export interface SearchOptions {
  /** Restrict the search to one space. */
  space?: string
  /** Restrict the search to this folder of `space` and its subfolders (needs `space`). */
  path?: string
  limit?: number
  /** Restrict the type of the results. */
  kind?: SearchKind
}

export function searchNodes(q: string, opts: SearchOptions = {}, signal?: AbortSignal): Promise<SearchResult> {
  const params = new URLSearchParams({ q })
  if (opts.space) {
    params.set('space', opts.space)
    if (opts.path !== undefined) params.set('path', opts.path)
  }
  if (opts.kind) params.set('kind', opts.kind)
  if (opts.limit) params.set('limit', String(opts.limit))
  return request<SearchResult>(`/api/search?${params.toString()}`, sig(signal))
}

export function listFavorites(signal?: AbortSignal): Promise<SearchResult> {
  return request<SearchResult>('/api/favorites', sig(signal))
}

/** What waits in the receiving folder, or in its subfolder `parent` (relative to it: a unit being expanded). */
export function listInbox(parent?: string, signal?: AbortSignal): Promise<InboxResult> {
  const q = parent ? `?parent=${encodeURIComponent(parent)}` : ''
  return request<InboxResult>(`/api/inbox${q}`, sig(signal))
}

export function getReceivingFolder(signal?: AbortSignal): Promise<ReceivingFolder> {
  return request<ReceivingFolder>('/api/receiving-folder', sig(signal))
}

export interface ReceivingFolderBody {
  enabled: boolean
  space_id?: string
  path?: string
  include_subfolders?: boolean
}

export function setReceivingFolder(body: ReceivingFolderBody): Promise<ReceivingFolder> {
  return request<ReceivingFolder>('/api/receiving-folder', { method: 'PUT', json: body })
}

export async function getInboxCount(signal?: AbortSignal): Promise<number> {
  const res = await request<{ count: number }>('/api/inbox/count', sig(signal))
  return res.count
}

const inboxBase = (spaceId: string, nodeId: string) => `${base(spaceId)}/inbox/${encodeURIComponent(nodeId)}`

/**
 * Moves an inbox entry to `destination` of `destinationSpaceId` (its own space when omitted), or to its suggestion
 * when no destination is given; a taken name gets a suffix. To another space the answer carries a move job.
 */
export function acceptInboxItem(
  spaceId: string,
  nodeId: string,
  destination?: string,
  destinationSpaceId?: string,
): Promise<InboxAcceptResult> {
  const json: Record<string, string> = {}
  if (destination !== undefined) json.destination_path = destination
  if (destinationSpaceId !== undefined) json.destination_space_id = destinationSpaceId
  return request<InboxAcceptResult>(`${inboxBase(spaceId, nodeId)}/accept`, { method: 'POST', json })
}

export function dismissInboxItem(spaceId: string, nodeId: string): Promise<void> {
  return request<void>(`${inboxBase(spaceId, nodeId)}/dismiss`, { method: 'POST' })
}

/** Moves an accepted file back, or returns a dismissed one to the inbox. */
export function undoInboxItem(spaceId: string, nodeId: string): Promise<FsNode> {
  return request<FsNode>(`${inboxBase(spaceId, nodeId)}/undo`, { method: 'POST' })
}

export function addFavorite(spaceId: string, nodeId: string): Promise<void> {
  return request<void>(`/api/spaces/${encodeURIComponent(spaceId)}/favorites/${encodeURIComponent(nodeId)}`, { method: 'PUT' })
}

export function removeFavorite(spaceId: string, nodeId: string): Promise<void> {
  return request<void>(`/api/spaces/${encodeURIComponent(spaceId)}/favorites/${encodeURIComponent(nodeId)}`, { method: 'DELETE' })
}
