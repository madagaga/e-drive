// Sharing between e-drive instances: the shares given (peer grants) and the shares received (remote disks).

import { ApiError, CSRF_HEADER, CSRF_VALUE, NetworkError, request } from './client'
import type { LinkRole } from './types'

export type GrantState = 'active' | 'inactive' | 'released' | 'revoked' | 'expired'

/** A share given to another e-drive instance. */
export interface PeerGrant {
  id: string
  link_id: string
  peer_name: string
  peer_url: string
  space_id: string
  node_id: string
  name: string
  kind: 'file' | 'folder'
  /** Current path of the shared item; empty when it is no longer in the drive. */
  path: string
  role: LinkRole
  state: GrantState
  created_at: string
  last_seen_at: string | null
  ended_at: string | null
  expires_at: string | null
}

/** `gone`: the other instance answered 403 (revoked, released or expired). */
export type RemoteState = 'active' | 'gone'

/** A share received from another e-drive instance, shown like a space in the drive. */
export interface RemoteDisk {
  id: string
  name: string
  kind: 'file' | 'folder'
  role: LinkRole
  state: RemoteState
  issuer_name: string
  issuer_url: string
  created_at: string
  last_ok_at: string | null
  last_error: string
}

export interface RemoteEntry {
  name: string
  /** Path inside the share. */
  path: string
  kind: 'file' | 'folder'
  size: number
  mtime: string
  /** Opaque version: what a rename or a delete is checked against. */
  version: string
  has_thumb: boolean
}

export interface RemoteListing {
  node: RemoteEntry
  role: LinkRole
  entries: RemoteEntry[]
}

export interface RemoveResult {
  /** The other instance was told. */
  released: boolean
  /** It could not be reached: the release is retried in the background. */
  queued: boolean
}

export type CopyState = 'running' | 'done' | 'failed' | 'canceled'

export interface CopyJob {
  id: string
  disk_id: string
  space_id: string
  dest_path: string
  state: CopyState
  files: number
  skipped: number
  failed: number
  folders: number
  bytes: number
  error?: string
  /** Translatable form of `error` when the server wrote it itself. */
  error_code?: string
  error_params?: Record<string, unknown>
  started_at: string
  finished_at?: string
}

export function listPeerGrants(signal?: AbortSignal): Promise<{ items: PeerGrant[] }> {
  return request('/api/peer-grants', signal ? { signal } : {})
}

export function revokePeerGrant(id: string): Promise<void> {
  return request<void>(`/api/peer-grants/${encodeURIComponent(id)}/revoke`, { method: 'POST' })
}

export function deletePeerGrant(id: string): Promise<void> {
  return request<void>(`/api/peer-grants/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export function listRemoteDisks(signal?: AbortSignal): Promise<{ items: RemoteDisk[] }> {
  return request('/api/remote-disks', signal ? { signal } : {})
}

/** Claims the link pasted in the Import view (`https://host/p/<token>`). */
export function addRemoteDisk(url: string): Promise<RemoteDisk> {
  return request<RemoteDisk>('/api/remote-disks', { method: 'POST', json: { url } })
}

export function removeRemoteDisk(id: string): Promise<RemoveResult> {
  return request<RemoveResult>(`/api/remote-disks/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

const disk = (id: string) => `/api/remote-disks/${encodeURIComponent(id)}`

export function listRemoteFolder(id: string, path: string, signal?: AbortSignal): Promise<RemoteListing> {
  return request<RemoteListing>(`${disk(id)}/list?path=${encodeURIComponent(path)}`, signal ? { signal } : {})
}

export function remoteContentUrl(id: string, path: string, inline = false): string {
  return `${disk(id)}/content?path=${encodeURIComponent(path)}${inline ? '&inline=1' : ''}`
}

export function remoteThumbUrl(id: string, e: Pick<RemoteEntry, 'path' | 'version'>, size: 'grid' | 'large' = 'grid'): string {
  return `${disk(id)}/thumb?path=${encodeURIComponent(e.path)}&size=${size}&v=${encodeURIComponent(e.version)}`
}

/** Long poll: answers when something changed inside the share, or after wait seconds. An empty since only returns the cursor. */
export function remoteChanges(id: string, since: string, wait: number, signal?: AbortSignal): Promise<{ cursor: string; reset: boolean; changes: { path: string; op: string }[] }> {
  const q = new URLSearchParams({ since })
  if (wait > 0) q.set('wait', String(wait))
  return request(`/api/remote-disks/${encodeURIComponent(id)}/changes?${q}`, signal ? { signal } : {})
}

export function remoteMkdir(id: string, parent: string, name: string): Promise<unknown> {
  return request(`${disk(id)}/mkdir`, { method: 'POST', json: { parent, name } })
}

export function remoteRename(id: string, e: Pick<RemoteEntry, 'path' | 'version'>, name: string): Promise<unknown> {
  return request(`${disk(id)}/rename`, { method: 'POST', json: { path: e.path, name, version: e.version } })
}

export function remoteDelete(id: string, e: Pick<RemoteEntry, 'path' | 'version'>): Promise<void> {
  return request<void>(`${disk(id)}/nodes?path=${encodeURIComponent(e.path)}&version=${encodeURIComponent(e.version)}`, { method: 'DELETE' })
}

/** Sends one file to a folder of a remote disk (editor role). There is no offline queue: it fails when the other e-drive is down. */
export async function remoteUpload(id: string, parent: string, file: File, signal?: AbortSignal): Promise<void> {
  const url = `${disk(id)}/upload?path=${encodeURIComponent(parent)}&name=${encodeURIComponent(file.name)}`
  let res: Response
  try {
    res = await fetch(url, {
      method: 'PUT',
      headers: { [CSRF_HEADER]: CSRF_VALUE, Accept: 'application/json' },
      body: file,
      credentials: 'same-origin',
      ...(signal ? { signal } : {}),
    })
  } catch (cause) {
    throw new NetworkError('network error', { cause })
  }
  if (!res.ok) {
    let body: unknown
    try {
      body = await res.json()
    } catch {
      body = undefined
    }
    const msg = typeof (body as { error?: unknown } | undefined)?.error === 'string' ? (body as { error: string }).error : res.statusText
    throw new ApiError(res.status, msg, body)
  }
}

export function startRemoteCopy(id: string, paths: string[], spaceId: string, destPath: string): Promise<CopyJob> {
  return request<CopyJob>(`${disk(id)}/copy`, { method: 'POST', json: { paths, space_id: spaceId, dest_path: destPath } })
}

export function getRemoteCopy(id: string, signal?: AbortSignal): Promise<CopyJob> {
  return request<CopyJob>(`/api/remote-copies/${encodeURIComponent(id)}`, signal ? { signal } : {})
}

export function cancelRemoteCopy(id: string): Promise<void> {
  return request<void>(`/api/remote-copies/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
