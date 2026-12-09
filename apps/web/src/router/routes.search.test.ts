import { beforeEach, describe, expect, it } from 'vitest'
import { favoritesUrl, inboxUrl, parseRoute, revealUrl, searchUrl } from './routes'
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
