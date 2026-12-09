import { describe, expect, it } from 'vitest'
import { planConflicts, splitConflicts, type ConflictChoice } from './conflicts'

const existing = [
  { name: 'a.txt', kind: 'file' as const },
  { name: 'b.txt', kind: 'file' as const },
  { name: 'docs', kind: 'folder' as const },
  { name: 'café.txt', kind: 'file' as const },
]
const f = (name: string) => ({ name })
const names = (l: { name: string }[]) => l.map((x) => x.name)

describe('splitConflicts', () => {
  it('flags only names taken by a file', () => {
    const { fresh, conflicting } = splitConflicts([f('a.txt'), f('c.txt'), f('docs')], existing)
    expect(names(conflicting)).toEqual(['a.txt'])
    expect(names(fresh)).toEqual(['c.txt', 'docs'])
  })

  it('compares names in NFC, like the server stores them', () => {
    const { conflicting } = splitConflicts([f('café.txt')], existing)
    expect(names(conflicting)).toEqual(['café.txt'])
  })

  it('is case-sensitive: a different case is left to the server', () => {
    expect(splitConflicts([f('A.txt')], existing).conflicting).toEqual([])
  })
})

describe('planConflicts', () => {
  it('asks for each conflict and sorts the answers', async () => {
    const answers: Record<string, ConflictChoice> = { 'a.txt': 'replace', 'b.txt': 'keep' }
    const asked: Array<[string, number]> = []
    const plan = await planConflicts([f('a.txt'), f('b.txt'), f('new.txt')], existing, async (file, remaining) => {
      asked.push([file.name, remaining])
      return { choice: answers[file.name] as ConflictChoice, all: false }
    })
    expect(asked).toEqual([
      ['a.txt', 2],
      ['b.txt', 1],
    ])
    expect(names(plan.replace)).toEqual(['a.txt'])
    expect(names(plan.keep)).toEqual(['b.txt'])
    expect(names(plan.plain)).toEqual(['new.txt'])
    expect(plan.skipped).toEqual([])
  })

  it('applies an "all" answer to the remaining conflicts without asking again', async () => {
    let calls = 0
    const plan = await planConflicts([f('a.txt'), f('b.txt'), f('c.txt')], existing, async () => {
      calls++
      return { choice: 'replace', all: true }
    })
    expect(calls).toBe(1)
    expect(names(plan.replace)).toEqual(['a.txt', 'b.txt'])
    expect(names(plan.plain)).toEqual(['c.txt'])
  })

  it('skips canceled files and still uploads the others', async () => {
    const plan = await planConflicts([f('a.txt'), f('x.txt')], existing, async () => ({ choice: 'cancel', all: false }))
    expect(names(plan.skipped)).toEqual(['a.txt'])
    expect(names(plan.plain)).toEqual(['x.txt'])
  })

  it('does not ask when nothing conflicts', async () => {
    let calls = 0
    const plan = await planConflicts([f('x.txt')], existing, async () => {
      calls++
      return { choice: 'keep', all: false }
    })
    expect(calls).toBe(0)
    expect(names(plan.plain)).toEqual(['x.txt'])
  })
})
