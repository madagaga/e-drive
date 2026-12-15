import type { FsNode } from '../api/types'

/** True when a name starts with a dot: the Drive treats such nodes as hidden, whatever the flag (the server derives it too). */
export function isDotName(name: string): boolean {
  return name.startsWith('.')
}

/** Whether the flag can be set or cleared on a node: dotfiles are hidden by their name and cannot be unhidden. */
export function canFlagHidden(n: Pick<FsNode, 'name'>): boolean {
  return !isDotName(n.name)
}

/**
 * What the "Hide" / "Unhide" menu entry does for the targets: `unhide` when every node that can carry the flag is
 * hidden, `hide` when at least one is not, `null` when none can carry it (only dotfiles).
 */
export function hideAction(targets: readonly Pick<FsNode, 'name' | 'hidden'>[]): 'hide' | 'unhide' | null {
  const flaggable = targets.filter(canFlagHidden)
  if (flaggable.length === 0) return null
  return flaggable.every((n) => n.hidden === true) ? 'unhide' : 'hide'
}
