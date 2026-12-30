import type { DuplicateGroup, DuplicateMember, DuplicatesSummary, FileRef } from '../api/duplicates'
import { t } from '../i18n/duplicates'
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
 * Toggles a member in the selection of files to keep. Deselecting the last one is allowed: no copy is kept then,
 * and the whole group goes to the trash (the view asks for a confirmation first).
 */
export function toggleKeep(keep: ReadonlySet<string>, key: string): Set<string> {
  const next = new Set(keep)
  if (!next.delete(key)) next.add(key)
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

/** True when the choice keeps no copy at all: every member of the group would go to the trash. */
export function trashesAll(c: Choice): boolean {
  return c.kept.length === 0 && c.discarded.length > 0
}

/** "1 kept · 2 copies to the trash · 12.0 MB can be freed", or a note when everything is kept. */
export function choiceSummary(c: Choice): string {
  if (c.discarded.length === 0) return t('duplicates.keptAll')
  if (trashesAll(c)) return t('duplicates.choiceSummaryNone', { count: c.discarded.length, size: formatSize(c.bytes) })
  return t('duplicates.choiceSummary', { kept: c.kept.length, count: c.discarded.length, size: formatSize(c.bytes) })
}

/** Member cards rendered at first, and added by each "Show more": a group can hold over a thousand members. */
export const CARDS_PAGE = 24

/** Label of the trash button: nothing to trash, N files, or every copy of the group. */
export function trashButtonLabel(c: Choice): string {
  if (c.discarded.length === 0) return t('duplicates.nothingToTrash')
  if (trashesAll(c)) return t('duplicates.trashAllButton', { count: c.discarded.length })
  return t('duplicates.sendToTrash', { count: c.discarded.length })
}

/** More discarded files than this always ask for a confirmation. */
export const TRASH_CONFIRM_ABOVE = 10

/** Whether sending `count` files of a group to the trash asks first: every similar group, or many files. */
export function needsTrashConfirmation(g: Pick<DuplicateGroup, 'kind'>, count: number, keptCount = 1): boolean {
  return count > 0 && (keptCount === 0 || g.kind === 'similar' || count > TRASH_CONFIRM_ABOVE)
}

/** "4.2 GB can be freed", or "Nothing to free". */
export function reclaimableText(bytes: number): string {
  return bytes > 0 ? t('duplicates.canFree', { size: formatSize(bytes) }) : t('duplicates.nothingToFree')
}

/** Header line of the page: "37 groups · 4.2 GB can be freed". */
export function headerLine(s: DuplicatesSummary): string {
  const n = s.groups
  return n === 0 ? t(s.hashing_pending > 0 ? 'duplicates.noneYet' : 'duplicates.none') : t('duplicates.headerLine', { count: n, reclaim: reclaimableText(s.reclaimable_bytes) })
}

/** The reminder that the space is not freed at once. */
export function trashNote(): string {
  return t('duplicates.trashNote')
}
/** Name shown for a group in the list: the suggested original. */
export function groupName(g: DuplicateGroup): string {
  return (g.members.find((m) => m.suggested) ?? g.members[0])?.name ?? ''
}

/** "3 copies · 2 spaces" */
export function groupMeta(g: DuplicateGroup): string {
  const spaces = new Set(g.members.map((m) => m.space_id)).size
  const parts = [t(g.kind === 'exact' ? 'duplicates.copies' : 'duplicates.versions', { count: g.members.length })]
  if (spaces > 1) parts.push(t('duplicates.spaces', { count: spaces }))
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
  return t('duplicates.newGroups', { count: now - seen })
}

/** Text of the confirmation of the batch action. */
export function batchPreviewText(r: { groups: number; files: number; bytes: number }): string {
  return t('duplicates.batchPreview', {
    groups: t('duplicates.exactGroups', { count: r.groups }),
    files: t('duplicates.copies', { count: r.files }),
    size: formatSize(r.bytes),
  })
}