import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { contrastOf, parseTokens } from './contrast'

// vitest runs from apps/web.
const css = readFileSync(resolve(process.cwd(), 'src/styles/tokens.css'), 'utf8')

const light = parseTokens(css, ':root {')
const dark = parseTokens(css, ":root[data-theme='dark'] {")
// The system-preference block must carry the same values as the forced one.
const darkAuto = parseTokens(css, ":root:not([data-theme='light']) {")

// The dark theme only overrides some tokens: the rest is inherited from :root.
const themes: Record<string, Record<string, string>> = { light, dark: { ...light, ...dark } }

// [foreground, background, minimum ratio, what]. 4.5 for text, 3 for UI components and large text.
const pairs: [string, string, number][] = []
const surfaces = ['--color-bg', '--color-surface', '--color-surface-2', '--color-surface-3']
for (const s of surfaces) {
  pairs.push(['--color-text', s, 4.5], ['--color-text-2', s, 4.5], ['--color-text-muted', s, 4.5])
  pairs.push(['--color-accent-text', s, 4.5])
}
pairs.push(
  ['--color-accent-text', '--color-accent-softer', 4.5],
  ['--color-accent-text', '--color-accent-soft', 4.5],
  ['--color-accent-text', '--color-accent-well', 4.5],
  ['--color-text', '--color-accent-soft', 4.5],
  ['--color-text-muted', '--color-accent-soft', 4.5],
  ['--color-accent-contrast', '--color-accent', 4.5],
  ['--color-accent-contrast', '--color-accent-hover', 4.5],
  ['--color-warn-text', '--color-warn-soft', 4.5],
  ['--color-danger-text', '--color-danger-soft', 4.5],
  ['--color-ok-text', '--color-ok-soft', 4.5],
  ['--color-info-text', '--color-info-soft', 4.5],
  ['--color-inverse-text', '--color-inverse', 4.5],
  ['--color-danger', '--color-surface', 4.5],
  ['--color-ok', '--color-surface', 4.5],
  ['--color-warn', '--color-surface', 4.5],
  ['--color-offline', '--color-surface', 4.5],
  // UI components and focus indicators: 3:1.
  ['--color-accent', '--color-surface', 3],
  ['--color-accent', '--color-bg', 3],
  ['--color-accent-text', '--color-surface', 3],
  ['--color-warn-contrast', '--color-warn', 4.5],
  ['--color-danger', '--color-surface', 3],
  ['--color-border-input', '--color-surface', 3],
)

describe('design tokens contrast', () => {
  it('dark blocks are identical', () => {
    expect(darkAuto).toEqual(dark)
  })

  for (const [name, tokens] of Object.entries(themes)) {
    describe(name, () => {
      for (const [fg, bg, min] of pairs) {
        it(`${fg} on ${bg} >= ${min}:1`, () => {
          const f = tokens[fg]
          const b = tokens[bg]
          expect(f, fg).toBeDefined()
          expect(b, bg).toBeDefined()
          expect(contrastOf(f!, b!)).toBeGreaterThanOrEqual(min)
        })
      }
      it('danger button label >= 4.5:1', () => {
        expect(contrastOf(tokens['--color-danger-contrast']!, tokens['--color-danger']!)).toBeGreaterThanOrEqual(4.5)
      })
    })
  }
})


