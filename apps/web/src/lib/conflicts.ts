import type { FsNode } from '../api/types'

export type ConflictChoice = 'replace' | 'keep' | 'cancel'

/** What to do with the files of a drop whose name is already taken by a file of the folder. */
export interface ConflictPlan<T> {
  /** Uploaded as they are (name is free, or taken by a folder, which the server resolves by renaming). */
  plain: T[]
  /** Uploaded with on_conflict=replace. */
  replace: T[]
  /** Uploaded with the default behaviour: the server suffixes the name (" (1)"). */
  keep: T[]
  /** Not uploaded. */
  skipped: T[]
}

const nfc = (s: string): string => s.normalize('NFC')

/** Splits the files into those whose name is taken by an existing file (the server stores names in NFC) and the others. */
export function splitConflicts<T extends { name: string }>(
  files: readonly T[],
  existing: readonly Pick<FsNode, 'name' | 'kind'>[],
): { fresh: T[]; conflicting: T[] } {
  const taken = new Set(existing.filter((n) => n.kind === 'file').map((n) => nfc(n.name)))
  const fresh: T[] = []
  const conflicting: T[] = []
  for (const f of files) (taken.has(nfc(f.name)) ? conflicting : fresh).push(f)
  return { fresh, conflicting }
}

/**
 * Resolves the conflicts one by one with `ask`. When an answer comes with "apply to all", it is used for
 * every remaining conflict without asking again. `remaining` is the number of conflicts left including
 * this one, so the dialog can offer "apply to all" only when it makes sense.
 */
export async function planConflicts<T extends { name: string }>(
  files: readonly T[],
  existing: readonly Pick<FsNode, 'name' | 'kind'>[],
  ask: (file: T, remaining: number) => Promise<{ choice: ConflictChoice; all: boolean }>,
): Promise<ConflictPlan<T>> {
  const { fresh, conflicting } = splitConflicts(files, existing)
  const plan: ConflictPlan<T> = { plain: fresh, replace: [], keep: [], skipped: [] }
  let forAll: ConflictChoice | null = null
  for (const [i, f] of conflicting.entries()) {
    let choice: ConflictChoice
    if (forAll !== null) choice = forAll
    else {
      const answer = await ask(f, conflicting.length - i)
      choice = answer.choice
      if (answer.all) forAll = choice
    }
    if (choice === 'replace') plan.replace.push(f)
    else if (choice === 'keep') plan.keep.push(f)
    else plan.skipped.push(f)
  }
  return plan
}
