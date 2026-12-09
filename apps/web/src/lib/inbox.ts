// Pure helpers of the inbox ("Inbox" in the UI): labels, relative times, which items can be accepted.

import type { InboxItem, InboxSource } from '../api/types'

/** Stable key of an item across spaces. */
export function inboxKey(item: Pick<InboxItem, 'space_id' | 'node'>): string {
  return `${item.space_id}/${item.node.id}`
}

/** "3 files to sort · every move can be undone" (the first part is "Nothing to sort" when empty). */
export function inboxSubtitle(count: number): string {
  if (count <= 0) return 'Nothing to sort'
  return `${count} ${count === 1 ? 'file' : 'files'} to sort · every move can be undone`
}

/** Verb of the origin: uploads are "uploaded", files found by a scan are "detected". */
export function sourceVerb(source: InboxSource): 'uploaded' | 'detected' {
  return source === 'upload' ? 'uploaded' : 'detected'
}

/** "just now", "5 min ago", "2 h ago", "yesterday", "4 days ago"; a date beyond two weeks. */
export function relativeTime(iso: string, now = Date.now()): string {
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return ''
  const s = Math.max(0, Math.floor((now - t) / 1000))
  if (s < 60) return 'just now'
  const min = Math.floor(s / 60)
  if (min < 60) return `${min} min ago`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} h ago`
  const d = Math.floor(h / 24)
  if (d === 1) return 'yesterday'
  if (d < 14) return `${d} days ago`
  return new Date(t).toLocaleDateString(undefined, { dateStyle: 'medium' })
}

/** "Docs · uploaded 5 min ago" */
export function itemOrigin(item: Pick<InboxItem, 'space_name' | 'source' | 'added_at'>, now = Date.now()): string {
  return `${item.space_name} · ${sourceVerb(item.source)} ${relativeTime(item.added_at, now)}`.trimEnd()
}

/** What "Why this suggestion?" says about the origin of the file. */
export function originDescription(source: InboxSource): string {
  return source === 'upload' ? 'Uploaded to the root of the space' : 'Detected in the root of the space by a scan'
}

/** The items "Accept all suggestions" would move: those with a suggestion that are still waiting, in a writable space. */
export function acceptable(items: readonly InboxItem[], decided: ReadonlySet<string>): InboxItem[] {
  return items.filter((i) => i.suggestion !== null && !i.read_only && !decided.has(inboxKey(i)))
}
