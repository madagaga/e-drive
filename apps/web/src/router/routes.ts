// Route table of the SPA: pure functions turning a pathname into a route and back.
//
//   /setup                first-run setup
//   /login
//   /install              public page that installs the Android app, signed in or not
//   /                     home (redirects to /drive)
//   /drive                combined root: every space as a top-level folder
//   /photos               photo timeline of all spaces
//   /search?q=...         search results (the query is not part of the route)
//   /inbox                files waiting to be sorted, all spaces
//   /favorites            favourites of all spaces
//   /duplicates           exact copies and similar pictures to review
//   /import               the Google Takeout import wizard
//   /archive, /hidden     redirect to /settings/archive (archived pictures and hidden files)
//   /settings             the Settings page, on its Account tab
//   /settings/:tab        account, security, sessions, appearance, archive, spaces, storage, backup, system, parameters, activity
//   /links                shared (public) links
//   /activity             redirects to /settings/activity
//   /s/:spaceId/*path     folder of a space (path "/" at the root)
//   /trash                trash of every space (/trash?space=ID: of one space)
//   /s/:spaceId/trash     legacy trash URL of a space, redirects to /trash?space=ID
//   /r/:diskId/*path      folder of a remote disk (a share received from another e-drive)
//
// A root folder literally named "trash" is addressed as /s/:spaceId/%74rash so that it
// cannot be mistaken for the trash view.

import { normalizePath } from '../lib/paths'
import { isSettingsTab, type SettingsTab } from '../lib/settings'

export type Route =
  | { name: 'home' }
  | { name: 'allspaces' }
  | { name: 'setup' }
  | { name: 'login' }
  | { name: 'install' }
  | { name: 'photos' }
  | { name: 'search' }
  | { name: 'favorites' }
  | { name: 'inbox' }
  | { name: 'duplicates' }
  | { name: 'import' }
  | { name: 'archive' }
  | { name: 'hidden' }
  | { name: 'settings'; tab: SettingsTab }
  | { name: 'links' }
  | { name: 'activity' }
  | { name: 'drive'; spaceId: string; path: string }
  | { name: 'trash' }
  | { name: 'spacetrash'; spaceId: string }
  | { name: 'remote'; diskId: string; path: string }
  | { name: 'notfound' }

function decodeSegment(s: string): string | null {
  try {
    return decodeURIComponent(s)
  } catch {
    return null
  }
}

export function parseRoute(pathname: string): Route {
  const raw = pathname.split('/').filter((s) => s !== '')
  const head = raw[0]
  if (head === undefined) return { name: 'home' }
  if (raw.length === 1) {
    if (head === 'setup') return { name: 'setup' }
    if (head === 'login') return { name: 'login' }
    if (head === 'install') return { name: 'install' }
    if (head === 'drive') return { name: 'allspaces' }
    if (head === 'photos') return { name: 'photos' }
    if (head === 'search') return { name: 'search' }
    if (head === 'favorites') return { name: 'favorites' }
    if (head === 'inbox') return { name: 'inbox' }
    if (head === 'duplicates') return { name: 'duplicates' }
    if (head === 'import') return { name: 'import' }
    if (head === 'archive') return { name: 'archive' }
    if (head === 'hidden') return { name: 'hidden' }
    if (head === 'settings') return { name: 'settings', tab: 'account' }
    if (head === 'trash') return { name: 'trash' }
    if (head === 'links') return { name: 'links' }
    if (head === 'activity') return { name: 'activity' }
    return { name: 'notfound' }
  }
  if (head === 'settings') {
    const tab = decodeSegment(raw[1] ?? '')
    return raw.length === 2 && tab !== null && isSettingsTab(tab) ? { name: 'settings', tab } : { name: 'notfound' }
  }
  if (head === 'r') {
    const diskId = decodeSegment(raw[1] ?? '')
    if (diskId === null || diskId === '') return { name: 'notfound' }
    const segs: string[] = []
    for (const r of raw.slice(2)) {
      const d = decodeSegment(r)
      if (d === null) return { name: 'notfound' }
      segs.push(d)
    }
    return { name: 'remote', diskId, path: segs.join('/') }
  }
  if (head !== 's') return { name: 'notfound' }

  const spaceId = decodeSegment(raw[1] ?? '')
  if (spaceId === null || spaceId === '') return { name: 'notfound' }
  if (raw.length === 3 && raw[2] === 'trash') return { name: 'spacetrash', spaceId }

  const segs: string[] = []
  for (const r of raw.slice(2)) {
    const d = decodeSegment(r)
    if (d === null) return { name: 'notfound' }
    segs.push(d)
  }
  return { name: 'drive', spaceId, path: '/' + segs.join('/') }
}

function encodeSegment(s: string, first: boolean): string {
  const e = encodeURIComponent(s)
  return first && e === 'trash' ? '%74rash' : e
}

/** The combined root of the Drive: every space as a top-level folder. */
export function allSpacesUrl(): string {
  return '/drive'
}

export function driveUrl(spaceId: string, path = '/'): string {
  const segs = normalizePath(path).split('/').filter((s) => s !== '')
  const tail = segs.map((s, i) => encodeSegment(s, i === 0)).join('/')
  return `/s/${encodeURIComponent(spaceId)}/${tail}`.replace(/\/$/, '') || '/'
}

/** A folder of a remote disk; `path` is relative to the share ("" for the share itself). */
export function remoteUrl(diskId: string, path = ''): string {
  const tail = path.split('/').filter((s) => s !== '').map(encodeURIComponent).join('/')
  return `/r/${encodeURIComponent(diskId)}${tail ? `/${tail}` : ''}`
}

/** The unified trash, optionally filtered on one space and by name (q, set by the header search box). */
export function trashUrl(spaceId?: string, q?: string): string {
  const p = new URLSearchParams()
  if (spaceId) p.set('space', spaceId)
  if (q) p.set('q', q)
  const qs = p.toString().replace(/\+/g, '%20')
  return qs ? `/trash?${qs}` : '/trash'
}

/** A folder of a space that a search is restricted to (the folder and its subfolders). */
export interface SearchFolder {
  spaceId: string
  /** Path of the folder in the space; '/' (or empty) for the whole space. */
  path: string
}

/**
 * Search results page; an empty query gives the bare /search page (with its scope, if any).
 *   /search?q=rep&kind=images&space=S&path=/Docs
 */
export function searchUrl(q: string, kind?: string, scope?: SearchFolder): string {
  const p = new URLSearchParams()
  if (q !== '') p.set('q', q)
  if (q !== '' && kind) p.set('kind', kind)
  if (scope?.spaceId) {
    p.set('space', scope.spaceId)
    const path = normalizePath(scope.path)
    if (path !== '/') p.set('path', path)
  }
  const qs = p.toString().replace(/\+/g, '%20')
  return qs ? `/search?${qs}` : '/search'
}

export function favoritesUrl(): string {
  return '/favorites'
}

/** The Settings page; without a tab, its default one (Account). */
export function settingsUrl(tab?: SettingsTab): string {
  return tab ? `/settings/${tab}` : '/settings'
}

export function inboxUrl(): string {
  return '/inbox'
}

export function duplicatesUrl(): string {
  return '/duplicates'
}

export function importUrl(): string {
  return '/import'
}

export function archiveUrl(): string {
  return settingsUrl('archive')
}

export function hiddenUrl(): string {
  return settingsUrl('archive')
}

export function linksUrl(): string {
  return '/links'
}

export function activityUrl(): string {
  return settingsUrl('activity')
}

/** A folder of a space with one of its items selected once it is listed. */
export function revealUrl(spaceId: string, folderPath: string, nodeId: string): string {
  return `${driveUrl(spaceId, folderPath)}?select=${encodeURIComponent(nodeId)}`
}
