// WCAG 2.x contrast helpers, used by the design-token contrast test.

export type Rgb = [number, number, number]

/** Parses #rgb, #rrggbb or rgb(r g b / a%) into [r, g, b, alpha]. */
export function parseColor(value: string): [number, number, number, number] {
  const v = value.trim().toLowerCase()
  const hex = /^#([0-9a-f]{3}|[0-9a-f]{6})$/.exec(v)
  if (hex) {
    let h = hex[1]!
    if (h.length === 3) h = [...h].map((c) => c + c).join('')
    return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16), 1]
  }
  const fn = /^rgba?\(\s*([\d.]+)[\s,]+([\d.]+)[\s,]+([\d.]+)(?:\s*[/,]\s*([\d.]+)(%?))?\s*\)$/.exec(v)
  if (fn) {
    const a = fn[4] === undefined ? 1 : fn[5] ? Number(fn[4]) / 100 : Number(fn[4])
    return [Number(fn[1]), Number(fn[2]), Number(fn[3]), a]
  }
  throw new Error(`unsupported colour: ${value}`)
}

/** Composites a (possibly translucent) foreground over an opaque background. */
export function over(fg: string, bg: string): Rgb {
  const [r, g, b, a] = parseColor(fg)
  const [br, bg2, bb] = parseColor(bg)
  return [r * a + br * (1 - a), g * a + bg2 * (1 - a), b * a + bb * (1 - a)]
}

export function luminance([r, g, b]: Rgb): number {
  const f = (c: number): number => {
    const s = c / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
}

export function contrast(a: Rgb, b: Rgb): number {
  const la = luminance(a)
  const lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

/** Contrast of `fg` (may be translucent) drawn over `bg`. */
export function contrastOf(fg: string, bg: string): number {
  const base = parseColor(bg)
  return contrast(over(fg, bg), [base[0], base[1], base[2]])
}

/** Extracts the custom properties declared in the first rule whose selector contains `selector`. */
export function parseTokens(css: string, selector: string): Record<string, string> {
  const out: Record<string, string> = {}
  let from = 0
  for (;;) {
    const i = css.indexOf(selector, from)
    if (i < 0) break
    const open = css.indexOf('{', i)
    const close = css.indexOf('}', open)
    const body = css.slice(open + 1, close)
    for (const m of body.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) out[m[1]!] = m[2]!.trim()
    from = close
  }
  return out
}
