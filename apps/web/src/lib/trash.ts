// Pure logic of the unified trash view (selection, bulk results, labels).

/** The server takes at most this many items per bulk request. */
export const TRASH_BATCH = 5000

/** Up to this many items, a restore or a purge goes through the one-item routes and answers at once; above, it is a job. */
export const SYNC_MAX = 10

export interface TrashRef {
  space_id: string
  trash_id: string
}

interface Keyed {
  space_id: string
  id: string
}

/** Splits a list into chunks of at most `size` items. */
export function chunk<T>(items: readonly T[], size = TRASH_BATCH): T[][] {
  const out: T[][] = []
  for (let i = 0; i < items.length; i += size) out.push(items.slice(i, i + size))
  return out
}

/** Trash ids are unique per space; the key adds the space. */
export function trashKey(e: Keyed): string {
  return `${e.space_id}/${e.id}`
}

export function toRefs(entries: readonly Keyed[]): TrashRef[] {
  return entries.map((e) => ({ space_id: e.space_id, trash_id: e.id }))
}

/** Toggles a key in a selection, returning a new set. */
export function toggleSelected(sel: ReadonlySet<string>, key: string): Set<string> {
  const next = new Set(sel)
  if (!next.delete(key)) next.add(key)
  return next
}

/** Selects every loaded item, or none when they are all selected already. */
export function toggleAll(items: readonly Keyed[], sel: ReadonlySet<string>): Set<string> {
  if (items.length > 0 && items.every((e) => sel.has(trashKey(e)))) return new Set()
  return new Set(items.map(trashKey))
}

/** Selection restricted to the items that are still listed (after a reload or a removal). */
export function pruneSelection(items: readonly Keyed[], sel: ReadonlySet<string>): Set<string> {
  const live = new Set(items.map(trashKey))
  return new Set([...sel].filter((k) => live.has(k)))
}

/** The items left in the list once a bulk operation is over: the ones that failed stay. */
export function afterBatch<T extends Keyed>(items: readonly T[], requested: readonly Keyed[], failed: readonly { space_id: string; trash_id?: string }[]): T[] {
  const gone = new Set(requested.map(trashKey))
  for (const f of failed) gone.delete(`${f.space_id}/${f.trash_id ?? ''}`)
  return items.filter((e) => !gone.has(trashKey(e)))
}

/** "Photos, Docs" for the banner about the spaces whose trash could not be read. */
export function skippedNames(skipped: readonly { name: string }[]): string {
  return skipped.map((s) => s.name).join(', ')
}

/** Merges a page into the loaded list without repeating an item already there. */
export function appendUnique<T extends Keyed>(items: readonly T[], page: readonly T[]): T[] {
  const seen = new Set(items.map(trashKey))
  return [...items, ...page.filter((e) => !seen.has(trashKey(e)))]
}