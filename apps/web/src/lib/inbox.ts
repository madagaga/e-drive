// Pure helpers of the inbox ("To sort" in the UI): labels, relative times, which items can be accepted.

import type { InboxItem } from '../api/types'
import { formatDateStyle } from '../i18n'
import { t } from '../i18n/inbox'
import { fileKind } from './fileTypes'
import { matchesText } from './search'

/** Stable key of an item across spaces. */
export function inboxKey(item: Pick<InboxItem, 'space_id' | 'node'>): string {
  return `${item.space_id}/${item.node.id}`
}

/** "3 items to sort · moves within a space can be undone" (the first part is "Nothing to sort" when empty). */
export function inboxSubtitle(count: number): string {
  if (count <= 0) return t('inbox.nothing')
  return t('inbox.subtitle', { count })
}

/** "just now", "5 min ago", "2 h ago", "yesterday", "4 days ago"; a date beyond two weeks. */
export function relativeTime(iso: string, now = Date.now()): string {
  const ts = Date.parse(iso)
  if (Number.isNaN(ts)) return ''
  const s = Math.max(0, Math.floor((now - ts) / 1000))
  if (s < 60) return t('inbox.justNow')
  const min = Math.floor(s / 60)
  if (min < 60) return t('inbox.minAgo', { n: min })
  const h = Math.floor(min / 60)
  if (h < 24) return t('inbox.hoursAgo', { n: h })
  const d = Math.floor(h / 24)
  if (d === 1) return t('inbox.yesterday')
  if (d < 14) return t('inbox.daysAgo', { n: d })
  return formatDateStyle(ts, { dateStyle: 'medium' })
}

/** "Docs · received 5 min ago" */
export function itemOrigin(item: Pick<InboxItem, 'space_name' | 'added_at'>, now = Date.now()): string {
  return t('inbox.originReceived', { space: item.space_name, when: relativeTime(item.added_at, now) }).trimEnd()
}

/** A subfolder of the receiving folder, proposed as one unit that can be expanded. */
export function isUnit(item: Pick<InboxItem, 'node'>): boolean {
  return item.node.kind === 'folder'
}

/**
 * Path of an entry relative to the receiving folder, as the `parent` of the listing that expands it ("Holiday",
 * "Holiday/Day 1"). `folder` is the path of the receiving folder ("/" for the root of a space).
 */
export function relativeToFolder(nodePath: string, folder: string): string {
  const base = folder === '/' ? '' : folder.replace(/\/+$/, '')
  const rel = nodePath.startsWith(`${base}/`) ? nodePath.slice(base.length + 1) : nodePath.replace(/^\/+/, '')
  return rel
}

/** The items "Accept all suggestions" would move: those with a suggestion that are still waiting, in a writable space. */
export function acceptable(items: readonly InboxItem[], decided: ReadonlySet<string>): InboxItem[] {
  return items.filter((i) => i.suggestion !== null && !i.read_only && !decided.has(inboxKey(i)))
}

export const INBOX_KINDS = ['all', 'images', 'videos', 'documents', 'audio', 'archives', 'other', 'folders'] as const
export type InboxKind = (typeof INBOX_KINDS)[number]
export const INBOX_SUGGESTIONS = ['all', 'with', 'without'] as const

export interface InboxFilter {
  /** Words found anywhere in the name or in the suggested folder. */
  text: string
  kind: InboxKind
  suggestion: (typeof INBOX_SUGGESTIONS)[number]
}

function kindOfItem(item: Pick<InboxItem, 'node'>): InboxKind {
  if (isUnit(item)) return 'folders'
  switch (fileKind(item.node.name).category) {
    case 'image':
    case 'vector':
      return 'images'
    case 'video':
      return 'videos'
    case 'audio':
      return 'audio'
    case 'archive':
      return 'archives'
    case 'unknown':
      return 'other'
    default:
      return 'documents'
  }
}

/** The items the filters keep. */
export function filterInbox(items: readonly InboxItem[], f: InboxFilter): InboxItem[] {
  return items.filter(
    (i) =>
      (f.kind === 'all' || kindOfItem(i) === f.kind) &&
      (f.suggestion === 'all' || (i.suggestion !== null) === (f.suggestion === 'with')) &&
      matchesText(f.text, i.node.name, i.suggestion?.path ?? ''),
  )
}

/** Whether an upload into `parentPath` of `spaceId` lands in the receiving folder or one of its subfolders. */
export function landsInReceiving(upload: { spaceId: string; parentPath: string }, folder: { space_id: string; path: string }): boolean {
  if (upload.spaceId !== folder.space_id) return false
  const root = folder.path.replace(/\/+$/, '')
  const p = upload.parentPath.replace(/\/+$/, '')
  return root === '' || p === root || p.startsWith(`${root}/`)
}
