import { beforeEach, describe, expect, it } from 'vitest'
import { favoritesUrl, inboxUrl, parseRoute, revealUrl, searchUrl, trashUrl } from './routes'
import { navigate, useRoute } from './useRoute'

describe('search and favourites routes', () => {
  beforeEach(() => navigate('/', { replace: true }))

  it('parses them', () => {
    expect(parseRoute('/search')).toEqual({ name: 'search' })
    expect(parseRoute('/favorites')).toEqual({ name: 'favorites' })
    expect(parseRoute('/inbox')).toEqual({ name: 'inbox' })
    expect(inboxUrl()).toBe('/inbox')
  })

  it('builds the search url with an encoded query', () => {
    expect(searchUrl('')).toBe('/search')
    expect(searchUrl('final docx')).toBe('/search?q=final%20docx')
    expect(searchUrl('a&b=c#d')).toBe('/search?q=a%26b%3Dc%23d')
    expect(favoritesUrl()).toBe('/favorites')
  })

  it('builds the scoped search url', () => {
    expect(searchUrl('rep', undefined, { spaceId: 's1', path: '/Docs/My Files/' })).toBe('/search?q=rep&space=s1&path=%2FDocs%2FMy%20Files')
    expect(searchUrl('rep', 'images', { spaceId: 's1', path: '/' })).toBe('/search?q=rep&kind=images&space=s1')
    expect(searchUrl('', 'images', { spaceId: 's1', path: '/a' })).toBe('/search?space=s1&path=%2Fa')
    expect(trashUrl('s1', 'old file')).toBe('/trash?space=s1&q=old%20file')
    expect(trashUrl(undefined, 'x')).toBe('/trash?q=x')
    expect(trashUrl()).toBe('/trash')
  })

  it('builds the reveal url of an item', () => {
    expect(revealUrl('sp1', '/Docs/My Files', 'n-1')).toBe('/s/sp1/Docs/My%20Files?select=n-1')
    expect(revealUrl('sp1', '/', 'n-1')).toBe('/s/sp1?select=n-1')
    expect(parseRoute('/s/sp1/Docs')).toEqual({ name: 'drive', spaceId: 'sp1', path: '/Docs' })
  })

  it('keeps the query string in the shared route state', () => {
    const { path, search } = useRoute()
    navigate('/search?q=rep')
    expect(path.value).toBe('/search')
    expect(search.value).toBe('?q=rep')
    navigate('/search?q=report', { replace: true })
    expect(search.value).toBe('?q=report')
    navigate('/photos')
    expect(search.value).toBe('')
  })
})
