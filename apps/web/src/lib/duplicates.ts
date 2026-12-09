import type { DuplicateGroup, DuplicateMember, DuplicatesSummary, FileRef } from '../api/duplicates'
import { formatSize } from './format'

/** Identity of a member inside the page (a node id is only unique within its space). */
export function memberKey(m: Pick<DuplicateMember, 'space_id' | 'id'>): string {
  return `${m.space_id}/${m.id}`
}

export function memberRef(m: Pick<DuplicateMember, 'space_id' | 'id'>): FileRef {
  return { space_id: m.space_id, node_id: m.id }
}

/** The suggested original is pre-selected (the first member when the server suggested none). */
export function initialKeep(g: DuplicateGroup): Set<string> {
  const pick = g.members.find((m) => m.suggested) ?? g.members[0]
  return new Set(pick ? [memberKey(pick)] : [])
}

/**
 * Toggles a member in the selection of files to keep. At least one file is always kept: deselecting the last one
 * is refused (the selection is returned unchanged).
 */
export function toggleKeep(keep: ReadonlySet<string>, key: string): Set<string> {
  const next = new Set(keep)
  if (next.has(key)) {
    if (next.size <= 1) return next
    next.delete(key)
  } else {
    next.add(key)
  }
  return next
}

/** Selects exactly one file (the radio-button behaviour of the suggestion). */
export function keepOnly(key: string): Set<string> {
  return new Set([key])
}

export interface Choice {
  kept: DuplicateMember[]
  /** The copies that would go to the trash. */
  discarded: DuplicateMember[]
  /** Their total size. */
  bytes: number
}

export function choiceOf(g: DuplicateGroup, keep: ReadonlySet<string>): Choice {
  const kept = g.members.filter((m) => keep.has(memberKey(m)))
  const discarded = g.members.filter((m) => !keep.has(memberKey(m)))
  return { kept, discarded, bytes: discarded.reduce((n, m) => n + m.size, 0) }
}

/** "1 kept · 2 copies to the trash · 12.0 MB can be freed", or a note when everything is kept. */
export function choiceSummary(c: Choice): string {
  if (c.discarded.length === 0) return 'Everything is kept: nothing goes to the trash.'
  const copies = c.discarded.length === 1 ? '1 copy' : `${c.discarded.length} copies`
  return `${c.kept.length} kept · ${copies} to the trash · ${formatSize(c.bytes)} can be freed`
}

/** "4.2 GB can be freed", or "Nothing to free". */
export function reclaimableText(bytes: number): string {
  return bytes > 0 ? `${formatSize(bytes)} can be freed` : 'Nothing to free'
}

/** Header line of the page: "37 groups · 4.2 GB can be freed". */
export function headerLine(s: DuplicatesSummary): string {
  const n = s.groups
  const groups = n === 1 ? '1 group' : `${n} groups`
  return n === 0 ? 'No duplicates found' : `${groups} · ${reclaimableText(s.reclaimable_bytes)}`
}

/** The reminder that the space is not freed at once. */
export const TRASH_NOTE = 'Space is freed only when the trash is emptied (or after 30 days).'

/** Name shown for a group in the list: the suggested original. */
export function groupName(g: DuplicateGroup): string {
  return (g.members.find((m) => m.suggested) ?? g.members[0])?.name ?? ''
}

/** "3 copies · 2 spaces" */
export function groupMeta(g: DuplicateGroup): string {
  const spaces = new Set(g.members.map((m) => m.space_id)).size
  const copies = g.kind === 'exact' ? 'copies' : 'versions'
  const parts = [`${g.members.length} ${copies}`]
  if (spaces > 1) parts.push(`${spaces} spaces`)
  else if (g.members[0]) parts.push(g.members[0].space_name)
  return parts.join(' · ')
}

export function dimensionsText(m: Pick<DuplicateMember, 'width' | 'height'>): string {
  return m.width && m.height ? `${m.width} × ${m.height}` : '—'
}

/** Archiving takes pictures out of the Photos timeline: it only makes sense for photo groups. */
export function canArchive(g: DuplicateGroup): boolean {
  return g.class === 'photos'
}

/** "3 new duplicate groups found", or null when nothing new appeared since `seen` (null = first look: no message). */
export function newGroupsMessage(seen: number | null, now: number): string | null {
  if (seen === null || now <= seen) return null
  const n = now - seen
  return n === 1 ? '1 new duplicate group found' : `${n} new duplicate groups found`
}

/** Text of the confirmation of the batch action. */
export function batchPreviewText(r: { groups: number; files: number; bytes: number }): string {
  const groups = r.groups === 1 ? '1 exact group' : `${r.groups} exact groups`
  const files = r.files === 1 ? '1 copy' : `${r.files} copies`
  return `Keep the suggested original of ${groups} and move ${files} (${formatSize(r.bytes)}) to the trash.`
}
