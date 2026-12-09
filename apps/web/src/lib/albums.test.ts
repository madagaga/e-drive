import { describe, expect, it } from 'vitest'
import {
  albumsTabUrl,
  dropOn,
  folderAlbumUrl,
  moveItem,
  orderPayload,
  parsePhotosSource,
  refOf,
  sameOrder,
  sourceKey,
  virtualAlbumUrl,
  yearUrl,
  yearsOf,
} from './albums'

describe('photos source', () => {
  it('reads the timeline, albums and album views from the URL', () => {
    expect(parsePhotosSource('')).toEqual({ kind: 'timeline', year: null })
    expect(parsePhotosSource('?year=2023')).toEqual({ kind: 'timeline', year: 2023 })
    expect(parsePhotosSource('?year=abc')).toEqual({ kind: 'timeline', year: null })
    expect(parsePhotosSource('?tab=albums')).toEqual({ kind: 'albums' })
    expect(parsePhotosSource('?album=abc')).toEqual({ kind: 'album', id: 'abc' })
    expect(parsePhotosSource('?space=s1&folder=%2FTrips')).toEqual({ kind: 'folder', spaceId: 's1', path: '/Trips' })
    expect(parsePhotosSource('?space=s1&folder=')).toEqual({ kind: 'folder', spaceId: 's1', path: '/' })
  })

  it('lets an opened album win over the tab, and ignores a folder without a space', () => {
    expect(parsePhotosSource('?tab=albums&album=x')).toEqual({ kind: 'album', id: 'x' })
    expect(parsePhotosSource('?folder=%2FTrips')).toEqual({ kind: 'timeline', year: null })
    expect(parsePhotosSource('?view=s%3An')).toEqual({ kind: 'timeline', year: null }) // the lightbox parameter is not a source
  })

  it('builds URLs that parse back', () => {
    expect(parsePhotosSource(folderAlbumUrl('s 1', '/Trips/2024 été').split('?')[1] ?? '')).toEqual({ kind: 'folder', spaceId: 's 1', path: '/Trips/2024 été' })
    expect(parsePhotosSource(virtualAlbumUrl('id-1').split('?')[1] ?? '')).toEqual({ kind: 'album', id: 'id-1' })
    expect(parsePhotosSource(albumsTabUrl().split('?')[1] ?? '')).toEqual({ kind: 'albums' })
    expect(parsePhotosSource(yearUrl(2021).split('?')[1] ?? '')).toEqual({ kind: 'timeline', year: 2021 })
  })

  it('tells sources apart', () => {
    const keys = ['', '?year=2023', '?tab=albums', '?album=a', '?album=b', '?space=s&folder=%2Fa', '?space=s&folder=%2Fb'].map((s) => sourceKey(parsePhotosSource(s)))
    expect(new Set(keys).size).toBe(keys.length)
  })

  it('sums the months of each year', () => {
    expect(
      yearsOf([
        { year: 2024, month: 12, count: 3 },
        { year: 2024, month: 1, count: 2 },
        { year: 2022, month: 6, count: 7 },
      ]),
    ).toEqual([
      { year: 2024, count: 5 },
      { year: 2022, count: 7 },
    ])
    expect(yearsOf([])).toEqual([])
  })
})

describe('ordering', () => {
  const list = ['a', 'b', 'c', 'd']
  const id = (s: string): string => s

  it('moves an element', () => {
    expect(moveItem(list, 0, 2)).toEqual(['b', 'c', 'a', 'd'])
    expect(moveItem(list, 3, 0)).toEqual(['d', 'a', 'b', 'c'])
    expect(moveItem(list, 1, 1)).toEqual(list)
    expect(moveItem(list, 9, 0)).toEqual(list)
    expect(moveItem(list, 0, -1)).toEqual(list)
    expect(list).toEqual(['a', 'b', 'c', 'd']) // the input is not modified
  })

  it('drops an element on another one', () => {
    expect(dropOn(list, id, 'a', 'c')).toEqual(['b', 'c', 'a', 'd']) // from before: lands after the target
    expect(dropOn(list, id, 'd', 'b')).toEqual(['a', 'd', 'b', 'c']) // from after: lands before the target
    expect(dropOn(list, id, 'a', 'a')).toEqual(list)
    expect(dropOn(list, id, 'a', 'zz')).toEqual(list)
    expect(dropOn(list, id, 'zz', 'a')).toEqual(list)
  })

  it('compares orders and builds the request body', () => {
    expect(sameOrder(['a', 'b'], ['a', 'b'], id)).toBe(true)
    expect(sameOrder(['a', 'b'], ['b', 'a'], id)).toBe(false)
    expect(sameOrder(['a'], ['a', 'b'], id)).toBe(false)
    const items = [
      { space_id: 's', id: '1', name: 'x' },
      { space_id: 't', id: '2', name: 'y' },
    ]
    expect(orderPayload(items)).toEqual([
      { space_id: 's', id: '1' },
      { space_id: 't', id: '2' },
    ])
    expect(refOf(items[0] as (typeof items)[0])).toEqual({ space_id: 's', id: '1' })
  })
})