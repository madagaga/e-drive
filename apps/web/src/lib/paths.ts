// Helpers for logical space paths ("/" is the root, segments separated by "/").

export function normalizePath(p: string): string {
  const parts = p.split('/').filter((s) => s !== '')
  return '/' + parts.join('/')
}

export function joinPath(parent: string, name: string): string {
  return parent === '/' || parent === '' ? `/${name}` : `${parent.replace(/\/+$/, '')}/${name}`
}

export function parentOf(path: string): string {
  const i = path.lastIndexOf('/')
  return i <= 0 ? '/' : path.slice(0, i)
}

export function baseName(path: string): string {
  return path.slice(path.lastIndexOf('/') + 1)
}

export interface Crumb {
  name: string
  path: string
}

/** Segments of a path with their cumulative path: "/a/b" -> [a: "/a", b: "/a/b"]. */
export function crumbs(path: string): Crumb[] {
  const out: Crumb[] = []
  let acc = ''
  for (const seg of path.split('/')) {
    if (seg === '') continue
    acc += '/' + seg
    out.push({ name: seg, path: acc })
  }
  return out
}

/** True when `path` is `ancestor` itself or lies below it. */
export function isSameOrDescendant(path: string, ancestor: string): boolean {
  if (ancestor === '/') return true
  return path === ancestor || path.startsWith(ancestor + '/')
}

/** Splits "report.final.pdf" into ["report.final", ".pdf"]; dotfiles have no extension. */
export function splitExtension(name: string): [string, string] {
  const i = name.lastIndexOf('.')
  if (i <= 0) return [name, '']
  return [name.slice(0, i), name.slice(i)]
}

export function extensionOf(name: string): string {
  return splitExtension(name)[1].slice(1).toLowerCase()
}
