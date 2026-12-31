import { describe, expect, it } from 'vitest'
import { placeholderOf, queryOfLocation, scopeFromLocation, targetUrl, withQuery } from './searchScope'

const names = { spaceName: (id: string) => (id === 's1' ? 'Docs' : '') }

describe('scopeFromLocation', () => {
  it('scopes a Drive folder to itself and its subfolders', () => {
    expect(scopeFromLocation('/s/s1/Work/2024', '')).toEqual({ kind: 'folder', spaceId: 's1', path: '/Work/2024' })
    expect(scopeFromLocation('/s/s1', '')).toEqual({ kind: 'folder', spaceId: 's1', path: '/' })
  })

  it('searches everything from the all spaces root and from views without a scope of their own', () => {
    for (const p of ['/drive', '/', '/settings/account', '/import']) expect(scopeFromLocation(p, '')).toEqual({ kind: 'global' })
  })

  it('keeps the scope of the results page, and drops it once widened', () => {
    expect(scopeFromLocation('/search', '?q=a&space=s1&path=%2FWork')).toEqual({ kind: 'folder', spaceId: 's1', path: '/Work' })
    expect(scopeFromLocation('/search', '?q=a&space=s1')).toEqual({ kind: 'folder', spaceId: 's1', path: '/' })
    expect(scopeFromLocation('/search', '?q=a')).toEqual({ kind: 'global' })
  })

  it('picks Photos, Albums, Trash and the lists', () => {
    expect(scopeFromLocation('/photos', '')).toEqual({ kind: 'photos' })
    expect(scopeFromLocation('/photos', '?space=s1&folder=%2FTrips&q=x')).toEqual({ kind: 'photos' })
    expect(scopeFromLocation('/photos', '?tab=albums')).toEqual({ kind: 'list', view: 'albums' })
    expect(scopeFromLocation('/trash', '?space=s1')).toEqual({ kind: 'trash' })
    expect(scopeFromLocation('/s/s1/trash', '')).toEqual({ kind: 'trash' })
    expect(scopeFromLocation('/favorites', '')).toEqual({ kind: 'list', view: 'favorites' })
    expect(scopeFromLocation('/links', '')).toEqual({ kind: 'list', view: 'links' })
    expect(scopeFromLocation('/duplicates', '')).toEqual({ kind: 'list', view: 'duplicates' })
    expect(scopeFromLocation('/inbox', '')).toEqual({ kind: 'list', view: 'inbox' })
  })
})

describe('placeholderOf', () => {
  it('says where the search goes', () => {
    expect(placeholderOf({ kind: 'photos' }, names)).toEqual({ key: 'search.inPhotos' })
    expect(placeholderOf({ kind: 'trash' }, names)).toEqual({ key: 'search.inTrash' })
    expect(placeholderOf({ kind: 'global' }, names)).toEqual({ key: 'search.placeholder' })
    expect(placeholderOf({ kind: 'list', view: 'links' }, names)).toEqual({ key: 'search.inLinks' })
  })

  it('names the folder, or the space at its root', () => {
    expect(placeholderOf({ kind: 'folder', spaceId: 's1', path: '/Work/2024/' }, names)).toEqual({ key: 'search.inFolder', params: { name: '2024' } })
    expect(placeholderOf({ kind: 'folder', spaceId: 's1', path: '/' }, names)).toEqual({ key: 'search.inFolder', params: { name: 'Docs' } })
  })
})

describe('queryOfLocation', () => {
  it('reads the text from the page that holds it', () => {
    expect(queryOfLocation('/search', '?q=%20final%20%20docx')).toBe('final docx')
    expect(queryOfLocation('/photos', '?q=beach')).toBe('beach')
    expect(queryOfLocation('/trash', '?space=s1&q=old')).toBe('old')
  })

  it('is empty on pages that do not search', () => {
    expect(queryOfLocation('/s/s1/Work', '?q=ignored')).toBe('')
    expect(queryOfLocation('/drive', '')).toBe('')
    expect(queryOfLocation('/search', '')).toBe('')
  })
})

describe('targetUrl', () => {
  it('goes to the scoped results page from a folder', () => {
    expect(targetUrl('/s/s1/Work', '', 'report')).toBe('/search?q=report&space=s1&path=%2FWork')
    expect(targetUrl('/s/s1', '', 'report')).toBe('/search?q=report&space=s1')
  })

  it('keeps the scope and the type filter while refining the results page', () => {
    expect(targetUrl('/search', '?q=a&kind=images&space=s1&path=%2FWork', 'ab')).toBe('/search?q=ab&kind=images&space=s1&path=%2FWork')
    expect(targetUrl('/search', '?q=a&space=s1&path=%2FWork', '')).toBe('/search?space=s1&path=%2FWork')
  })

  it('searches everything from the other pages', () => {
    expect(targetUrl('/drive', '', 'a b')).toBe('/search?q=a%20b')
    expect(targetUrl('/settings', '', 'x')).toBe('/search?q=x')
  })

  it('filters Photos, Trash and the lists in place and keeps their other parameters', () => {
    expect(targetUrl('/photos', '?fav=1', 'beach')).toBe('/photos?fav=1&q=beach')
    expect(targetUrl('/trash', '?space=s1&q=old', 'new')).toBe('/trash?space=s1&q=new')
    expect(targetUrl('/trash', '?space=s1&q=old', '')).toBe('/trash?space=s1')
    expect(targetUrl('/favorites', '', 'a')).toBe('/favorites?q=a')
    expect(targetUrl('/photos', '?tab=albums', 'trip')).toBe('/photos?tab=albums&q=trip')
  })
})

describe('withQuery', () => {
  it('sets and removes the q parameter', () => {
    expect(withQuery('/links', '', 'a&b')).toBe('/links?q=a%26b')
    expect(withQuery('/links', '?q=a', '')).toBe('/links')
  })
})