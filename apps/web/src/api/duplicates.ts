import { request } from './client'
import type { Job } from './jobs'
import type { Schemas } from './schema'

export type DuplicateKind = Schemas['DuplicateGroup']['kind']
export type DuplicateType = 'all' | 'photos' | 'documents'

/** One file of a group of duplicates, with what the side-by-side comparison shows. */
export type DuplicateMember = Schemas['DuplicateMember']

export type DuplicateGroup = Schemas['DuplicateGroup']

export type DuplicatesPage = Schemas['DuplicatesPage']

export type DuplicatesSummary = Schemas['DuplicatesSummary']

export interface DuplicatesQuery {
  kind: DuplicateKind
  type?: DuplicateType
  space?: string
  cursor?: string
  limit?: number
}

export type TrashedCopy = Schemas['TrashedCopy']

export type KeepResult = Schemas['KeepResult']

export type BatchResult = Schemas['BatchResult']

export type FileRef = Schemas['FileRef']

export type HiddenItem = Schemas['HiddenItem']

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

/** Moves every copy of a group to the trash, keeping none (the explicit route: keepDuplicates refuses an empty list). */
export function trashDuplicateGroup(groupId: string): Promise<KeepResult> {
  return request<KeepResult>(`/api/duplicates/${encodeURIComponent(groupId)}/trash`, { method: 'POST' })
}

/** "Keep all, don't remind me": the group stays hidden until a new identical file joins it. */
export function dismissDuplicates(groupId: string): Promise<void> {
  return request<void>(`/api/duplicates/${encodeURIComponent(groupId)}/dismiss`, { method: 'POST' })
}

function suggestionsBody(opts: { type?: DuplicateType; space?: string }, dryRun: boolean): Record<string, unknown> {
  const json: Record<string, unknown> = { dry_run: dryRun }
  if (opts.type && opts.type !== 'all') json.type = opts.type
  if (opts.space) json.space = opts.space
  return json
}

/** Counts what applying the suggested choice to the exact groups would do. */
export function previewSuggestions(opts: { type?: DuplicateType; space?: string }): Promise<BatchResult> {
  return request<BatchResult>('/api/duplicates/apply-suggestions', { method: 'POST', json: suggestionsBody(opts, true) })
}

/** Starts the background job that applies the suggested choice to every matching exact group. */
export function applySuggestions(opts: { type?: DuplicateType; space?: string }): Promise<Job> {
  return request<Job>('/api/duplicates/apply-suggestions', { method: 'POST', json: suggestionsBody(opts, false) })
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
