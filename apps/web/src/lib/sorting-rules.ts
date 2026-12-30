// Pure helpers of the sorting rules: the ready-made date folders and how a target splits into a folder and one of them.

import type { SortingRule, SortingRulePreview } from '../api/sorting'
import { t } from '../i18n/sorting'

/** The date folders offered for a simple rule, by key; 'custom' stands for a target typed in full. */
export const LAYOUTS = {
  none: '',
  year: '<year>',
  yearMonth: '<year>/<month>',
  yearYearMonth: '<year>/<year>-<month>',
  yearFullDay: '<year>/<year>-<month>-<day>',
} as const

export type Layout = keyof typeof LAYOUTS | 'custom'

const trim = (s: string): string => s.replace(/^\/+|\/+$/g, '').trim()

/** "Photos/<year>/<month>" is the folder "Photos" with the layout yearMonth; anything else is custom. */
export function splitTarget(target: string): { folder: string; layout: Layout } {
  const full = trim(target)
  if (!/[<>]/.test(full)) return { folder: full, layout: 'none' }
  // The longest layout first: "<year>" ends no other one, but the order costs nothing.
  const found = (Object.entries(LAYOUTS) as [keyof typeof LAYOUTS, string][])
    .filter(([, l]) => l !== '' && (full === l || full.endsWith(`/${l}`)))
    .sort((a, b) => b[1].length - a[1].length)[0]
  if (found) {
    const folder = trim(full.slice(0, full.length - found[1].length))
    if (!/[<>]/.test(folder)) return { folder, layout: found[0] }
  }
  return { folder: full, layout: 'custom' }
}

export function joinTarget(folder: string, layout: Layout): string {
  if (layout === 'custom') return trim(folder)
  return [trim(folder), LAYOUTS[layout]].filter((p) => p !== '').join('/')
}

/** The named groups of a pattern, which the target can use. */
export function groupNames(pattern: string): string[] {
  return [...new Set([...pattern.matchAll(/\(\?P?<([A-Za-z_]\w*)>/g)].map((m) => m[1]!))]
}

export function newRule(spaceId: string): SortingRule {
  return { id: '', name: '', enabled: true, mode: 'simple', kind: 'photos', contains: '', pattern: '', space_id: spaceId, target: joinTarget('Photos', 'yearFullDay') }
}

/** One line saying which files a rule takes. */
export function ruleCondition(r: SortingRule): string {
  if (r.mode === 'pattern') return t('rules.condPattern', { pattern: r.pattern })
  const kind = t(`rules.kind.${r.kind}`)
  return r.contains.trim() === '' ? kind : t('rules.condContains', { kind, text: r.contains.trim() })
}

/** Why a rule cannot be used, in the language of the interface. */
export function problemText(p: NonNullable<SortingRulePreview['problem']>): string {
  switch (p.code) {
    case 'pattern':
      return t('rules.problem.pattern', { detail: String(p.params.detail ?? '') })
    case 'target':
      return t('rules.problem.target')
    case 'variable':
      return t('rules.problem.variable', { name: String(p.params.name ?? '') })
    case 'space':
      return t('rules.problem.space')
    case 'inside':
      return t('rules.problem.inside')
    default:
      return p.error
  }
}
