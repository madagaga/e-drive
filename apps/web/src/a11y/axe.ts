import axe, { type AxeResults, type RunOptions } from 'axe-core'

// Runs axe-core on the live document (components must be mounted with attachTo: document.body).
// jsdom has no layout or painting: contrast is covered by tokens.test.ts instead.

export interface AxeOptions {
  /** Extra rule ids to switch off for this run. */
  disable?: string[]
  /** Restrict the run to a part of the page (default: the whole document). */
  context?: Element
}

export async function runAxe(opts: AxeOptions = {}): Promise<AxeResults> {
  const rules: RunOptions['rules'] = { 'color-contrast': { enabled: false } }
  for (const id of opts.disable ?? []) rules![id] = { enabled: false }
  return axe.run(opts.context ?? document.body, {
    runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'] },
    rules,
  })
}

/** A readable summary of the violations, so a failing assertion says what to fix. */
export function describeViolations(results: AxeResults): string {
  return results.violations
    .map((v) => `${v.id} (${v.impact}): ${v.help}\n${v.nodes.map((n) => `    ${n.target.join(' ')}  ${n.html.slice(0, 120)}`).join('\n')}`)
    .join('\n')
}
