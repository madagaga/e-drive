// What the header search box searches in, derived from the current location (pure functions).
//
//   Drive (/s/:space/*path)        the folder and its subfolders, on the results page /search?space=S&path=/P
//   /search?space=S&path=/P        the same scope, kept by the results page (reload, back/forward)
//   Photos                         the pictures and videos (name, camera): the timeline filtered by ?q=
//   Trash                          the unified trash filtered by name: /trash?q=
//   Favourites, Links, Duplicates, Albums, To sort   the list on screen, filtered by name: ?q=
//   anything else (all spaces root, Settings...)   every space

import { baseName } from './paths'
import { normalizeQuery, queryParam } from './search'
import { parseRoute, searchUrl, type Route } from '../router/routes'

/** The lists that filter what they already show, by name, with the `q` parameter of their own URL. */
export type ListView = 'favorites' | 'links' | 'duplicates' | 'albums' | 'inbox'

export type SearchScope =
  | { kind: 'global' }
  /** A space, or a folder of it (path '/' = the whole space), searched on the results page. */
  | { kind: 'folder'; spaceId: string; path: string }
  | { kind: 'photos' }
  | { kind: 'trash' }
  | { kind: 'list'; view: ListView }

/** Where the scope of the location comes from: its path and its query string ('?a=b'). */
export function scopeFromRoute(route: Route, search: string): SearchScope {
  switch (route.name) {
    case 'drive':
      return { kind: 'folder', spaceId: route.spaceId, path: route.path }
    case 'search': {
      const space = queryParam(search, 'space')
      return space ? { kind: 'folder', spaceId: space, path: queryParam(search, 'path') || '/' } : { kind: 'global' }
    }
    case 'photos':
      return queryParam(search, 'tab') === 'albums' ? { kind: 'list', view: 'albums' } : { kind: 'photos' }
    case 'trash':
    case 'spacetrash':
      return { kind: 'trash' }
    case 'favorites':
      return { kind: 'list', view: 'favorites' }
    case 'links':
      return { kind: 'list', view: 'links' }
    case 'duplicates':
      return { kind: 'list', view: 'duplicates' }
    case 'inbox':
      return { kind: 'list', view: 'inbox' }
    default:
      return { kind: 'global' }
  }
}

/** The same, from a raw pathname and query string. */
export function scopeFromLocation(pathname: string, search: string): SearchScope {
  return scopeFromRoute(parseRoute(pathname), search)
}

/** Where the text in the box currently comes from: the `q` of the location (the box follows the URL). */
export function queryOfLocation(pathname: string, search: string): string {
  const scope = scopeFromLocation(pathname, search)
  const route = parseRoute(pathname)
  // Drive pages are not results pages: only /search holds a query.
  if (scope.kind === 'folder' && route.name === 'drive') return ''
  if (scope.kind === 'global' && route.name !== 'search') return ''
  return normalizeQuery(queryParam(search, 'q') ?? '')
}

/** Names that the placeholder needs: the name of a space. */
export interface ScopeNames {
  spaceName: (id: string) => string
}

/** What the placeholder of the box says: where the search goes. */
export interface Placeholder {
  key: 'search.inPhotos' | 'search.inTrash' | 'search.inFavorites' | 'search.inLinks' | 'search.inDuplicates' | 'search.inAlbums' | 'search.inInbox' | 'search.inFolder' | 'search.placeholder'
  params?: { name: string }
}

const LIST_PLACEHOLDERS: Record<ListView, Placeholder['key']> = {
  favorites: 'search.inFavorites',
  links: 'search.inLinks',
  duplicates: 'search.inDuplicates',
  albums: 'search.inAlbums',
  inbox: 'search.inInbox',
}

export function placeholderOf(scope: SearchScope, names: ScopeNames): Placeholder {
  switch (scope.kind) {
    case 'photos':
      return { key: 'search.inPhotos' }
    case 'trash':
      return { key: 'search.inTrash' }
    case 'list':
      return { key: LIST_PLACEHOLDERS[scope.view] }
    case 'folder': {
      const folder = baseName(scope.path.replace(/\/+$/, ''))
      return { key: 'search.inFolder', params: { name: folder || names.spaceName(scope.spaceId) } }
    }
    default:
      return { key: 'search.placeholder' }
  }
}

/** The `path` and `search` of `pathname?search` with the `q` parameter set (or removed when q is empty). */
export function withQuery(pathname: string, search: string, q: string): string {
  const p = new URLSearchParams(search)
  if (q === '') p.delete('q')
  else p.set('q', q)
  const qs = p.toString().replace(/\+/g, '%20')
  return qs ? `${pathname}?${qs}` : pathname
}

/**
 * The location to go to when the text of the box becomes `q`, from the location `pathname` + `search`.
 * Photos, Trash and the lists filter themselves through their own URL; everything else goes to the results page.
 */
export function targetUrl(pathname: string, search: string, q: string): string {
  const scope = scopeFromLocation(pathname, search)
  switch (scope.kind) {
    case 'photos':
    case 'trash':
    case 'list':
      return withQuery(pathname, search, q)
    case 'folder':
      return searchUrl(q, parseRoute(pathname).name === 'search' ? (queryParam(search, 'kind') ?? undefined) : undefined, { spaceId: scope.spaceId, path: scope.path })
    default:
      return searchUrl(q, parseRoute(pathname).name === 'search' ? (queryParam(search, 'kind') ?? undefined) : undefined)
  }
}
