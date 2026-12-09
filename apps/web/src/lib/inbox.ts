// Pure helpers of the inbox ("Inbox" in the UI): labels, relative times, which items can be accepted.

import type { InboxItem, InboxSource } from '../api/types'
import { formatDateStyle } from '../i18n'
import { t } from '../i18n/inbox'

/** Stable key of an item across spaces. */
export function inboxKey(item: Pick<InboxItem, 'space_id' | 'node'>): string {
  return `${item.space_id}/${item.node.id}`
}

/** "3 files to sort · every move can be undone" (the first part is "Nothing to sort" when empty). */
export function inboxSubtitle(count: number): string {
  if (count <= 0) return t('inbox.nothing')
  return t('inbox.subtitle', { count })
}

/** Verb of the origin: uploads are "uploaded", files found by a scan are "detected". */
export function sourceVerb(source: InboxSource): 'uploaded' | 'detected' {
  return source === 'upload' ? 'uploaded' : 'detected'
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

/** "Docs · uploaded 5 min ago" */
export function itemOrigin(item: Pick<InboxItem, 'space_name' | 'source' | 'added_at'>, now = Date.now()): string {
  const key = sourceVerb(item.source) === 'uploaded' ? 'inbox.originUploaded' : 'inbox.originDetected'
  return t(key, { space: item.space_name, when: relativeTime(item.added_at, now) }).trimEnd()
}

/** What "Why this suggestion?" says about the origin of the file. */
export function originDescription(source: InboxSource): string {
  return source === 'upload' ? t('inbox.descUpload') : t('inbox.descScan')
}

/** The items "Accept all suggestions" would move: those with a suggestion that are still waiting, in a writable space. */
export function acceptable(items: readonly InboxItem[], decided: ReadonlySet<string>): InboxItem[] {
  return items.filter((i) => i.suggestion !== null && !i.read_only && !decided.has(inboxKey(i)))
}
