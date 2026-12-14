import { request } from './client'
import type { MediaInfo } from './types'

export type DuplicateKind = 'exact' | 'similar'
export type DuplicateType = 'all' | 'photos' | 'documents'

/** One file of a group of duplicates, with what the side-by-side comparison shows. */
export interface DuplicateMember {
  space_id: string
  space_name: string
  /** Node id. */
  id: string
  name: string
  path: string
  size: number
  mtime: string
  width: number | null
  height: number | null
  taken_at: string | null
  camera: string | null
  has_gps: boolean
  /** Media metadata of a picture or video (feeds NodeThumb), null for any other file. */
  media: MediaInfo | null
  favorite: boolean
  /** Number of albums that contain the file. */
  albums: number
  /** The original the server would keep. */
  suggested: boolean
  /** Why it is suggested ("Highest resolution", "Oldest"...); only set on the suggested member. */
  reason: string | null
  /** Stable code of `reason` (absent from an older server). */
  reason_code?: string | null
}

export interface DuplicateGroup {
  id: string
  kind: DuplicateKind
  class: 'photos' | 'documents' | 'other'
  /** Size of every copy (exact groups), 0 for similar groups. */
  size: number
  /** What keeping a single file would free (once the trash is emptied). */
  reclaimable_bytes: number
  /** Lowest similarity between two members, in percent (similar groups), null otherwise. */
  similarity: number | null
  suggested_id: string
  members: DuplicateMember[]
}

export interface DuplicatesPage {
  items: DuplicateGroup[]
  next_cursor: string | null
  /** Groups that match the filters. */
  total: number
}

export interface DuplicatesSummary {
  /** Exact and similar groups waiting for a decision (the badge). */
  groups: number
  exact_groups: number
  similar_groups: number
  reclaimable_bytes: number
  similar_bytes: number
  /** Files still to be hashed. */
  pending_fingerprints: number
  working: boolean
  updated_at: string | null
}

export interface DuplicatesQuery {
  kind: DuplicateKind
  type?: DuplicateType
  space?: string
  cursor?: string
  limit?: number
}

export interface TrashedCopy {
  space_id: string
  space_name: string
  trash_id: string
  path: string
  size: number
}

export interface KeepResult {
  trashed: TrashedCopy[]
  failed: { space_id: string; node_id: string; path: string; error: string; code?: string }[]
  freed_bytes: number
}

export interface BatchResult {
  groups: number
  files: number
  bytes: number
  failed: number
  remaining: number
  trashed: TrashedCopy[]
}

export interface FileRef {
  space_id: string
  node_id: string
}

export interface HiddenItem {
  space_id: string
  space_name: string
  id: string
  name: string
  path: string
  size: number
  masked_at: string
  media: MediaInfo | null
}

export function getDuplicatesSummary(signal?: AbortSignal): Promise<DuplicatesSummary> {
  return request<DuplicatesSummary>('/api/duplicates/summary', signal ? { signal } : {})
}

export function listDuplicates(q: DuplicatesQuery, signal?: AbortSignal): Promise<DuplicatesPage> {
  const params = new URLSearchParams({ kind: q.kind })
  if (q.type && q.type !== 'all') params.set('type', q.type)
  if (q.space) params.set('space', q.space)
  if (q.cursor) params.set('cursor', q.cursor)
  if (q.limit) params.set('limit', String(q.limit))
  return request<DuplicatesPage>(`/api/duplicates?${params.toString()}`, signal ? { signal } : {})
}

/** Keeps the listed files of a group and moves the others to the trash (the result says where, for Undo). */
export function keepDuplicates(groupId: string, keep: FileRef[]): Promise<KeepResult> {
  return request<KeepResult>(`/api/duplicates/${encodeURIComponent(groupId)}/keep`, { method: 'POST', json: { keep } })
}

/** "Keep all, don't remind me": the group stays hidden until a new identical file joins it. */
export function dismissDuplicates(groupId: string): Promise<void> {
  return request<void>(`/api/duplicates/${encodeURIComponent(groupId)}/dismiss`, { method: 'POST' })
}

/** Applies the suggested choice to the exact groups; with dryRun it only counts what would be done. */
export function applySuggestions(opts: { type?: DuplicateType; space?: string; dryRun?: boolean; limit?: number }): Promise<BatchResult> {
  const json: Record<string, unknown> = { dry_run: opts.dryRun ?? false }
  if (opts.type && opts.type !== 'all') json.type = opts.type
  if (opts.space) json.space = opts.space
  if (opts.limit) json.limit = opts.limit
  return request<BatchResult>('/api/duplicates/apply-suggestions', { method: 'POST', json })
}

type FlagAction = 'mask' | 'unmask' | 'archive' | 'unarchive'

function flag(action: FlagAction, items: FileRef[]): Promise<{ updated: number }> {
  return request<{ updated: number }>(`/api/nodes/${action}`, { method: 'POST', json: { items } })
}

/** Hides files from the e-drive views (they stay on disk). */
export const maskNodes = (items: FileRef[]) => flag('mask', items)
export const unmaskNodes = (items: FileRef[]) => flag('unmask', items)
/** Takes pictures out of the Photos timeline (they stay in the drive). */
export const archiveNodes = (items: FileRef[]) => flag('archive', items)
export const unarchiveNodes = (items: FileRef[]) => flag('unarchive', items)

export async function listHidden(signal?: AbortSignal): Promise<HiddenItem[]> {
  const res = await request<{ items: HiddenItem[] }>('/api/hidden', signal ? { signal } : {})
  return res.items
}
