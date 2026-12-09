import type { FsNode } from '../api/types'
import { locale } from '../i18n'

export type SortKey = 'name' | 'size' | 'mtime'
export type SortDir = 'asc' | 'desc'

// One collator per language, built on first use: the order of names follows the active locale.
const collators = new Map<string, Intl.Collator>()
function collatorFor(l: string): Intl.Collator {
  let c = collators.get(l)
  if (!c) {
    c = new Intl.Collator(l, { numeric: true, sensitivity: 'base' })
    collators.set(l, c)
  }
  return c
}

/**
 * Returns a new array sorted by `key`, folders always first (whatever the direction).
 * Ties fall back to the name so the order is stable and predictable.
 * O(n log n); timestamps are parsed once per item.
 */
export function sortNodes(nodes: readonly FsNode[], key: SortKey, dir: SortDir): FsNode[] {
  const collator = collatorFor(locale.value)
  const sign = dir === 'asc' ? 1 : -1
  const times = key === 'mtime' ? new Map<FsNode, number>(nodes.map((n) => [n, Date.parse(n.mtime) || 0])) : null

  const cmp = (a: FsNode, b: FsNode): number => {
    const af = a.kind === 'folder'
    const bf = b.kind === 'folder'
    if (af !== bf) return af ? -1 : 1
    let r = 0
    if (key === 'name') r = collator.compare(a.name, b.name)
    else if (key === 'size') {
      // Folder sizes are not meaningful: order folders by name only.
      r = af ? 0 : a.size - b.size
    } else r = (times?.get(a) ?? 0) - (times?.get(b) ?? 0)
    if (r !== 0) return r * sign
    return collator.compare(a.name, b.name)
  }
  return [...nodes].sort(cmp)
}
