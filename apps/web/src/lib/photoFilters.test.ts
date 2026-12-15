import { describe, expect, it } from 'vitest'
import { activeFilterCount, filtersKey, noFilters, parsePhotoFilters, patchFilters, photosUrl, toApiFilter } from './photoFilters'
import { exclusionState } from './photoExclusions'

describe('photo filters in the URL', () => {
  it('has no filter by default', () => {
    expect(parsePhotoFilters('')).toEqual(noFilters)
    expect(activeFilterCount(noFilters)).toBe(0)
    expect(photosUrl(noFilters)).toBe('/photos')
  })

  it('round-trips through the query string', () => {
    const f = { ...noFilters, favorite: true, kind: 'video' as const, camera: 'Canon EOS R', album: 'a1', from: '2024-01-02', to: '2024-03-04', space: 's1', folder: '/Trips' }
    const url = photosUrl(f)
    expect(url).toContain('fav=1')
    expect(url).toContain('inalbum=a1')
    expect(parsePhotoFilters(url.slice(url.indexOf('?')))).toEqual(f)
    expect(activeFilterCount(f)).toBe(7)
  })

  it('ignores invalid values', () => {
    const f = parsePhotoFilters('?kind=audio&from=2024-02-31&to=yesterday&folder=/x')
    expect(f).toEqual(noFilters)
  })

  it('carries the search text of the header box, which is not a filter of the bar', () => {
    const f = parsePhotoFilters('?q=%20beach%20%20eos')
    expect(f.q).toBe('beach eos')
    expect(activeFilterCount(f)).toBe(0)
    expect(photosUrl(f)).toBe('/photos?q=beach+eos')
    expect(toApiFilter(f).q).toBe('beach eos')
    expect(toApiFilter(noFilters).q).toBeUndefined()
    expect(filtersKey(f)).not.toBe(filtersKey(noFilters))
  })

  it('maps the period to whole local days, end included', () => {
    const q = toApiFilter({ ...noFilters, from: '2024-05-01', to: '2024-05-02' })
    expect(q.from).toBe(new Date(2024, 4, 1).toISOString())
    expect(q.to).toBe(new Date(2024, 4, 3).toISOString())
  })

  it('drops the folder with the space and keeps the period ordered', () => {
    const f = { ...noFilters, space: 's1', folder: '/a' }
    expect(patchFilters(f, { space: 's2' }).folder).toBeNull()
    const p = patchFilters({ ...noFilters, from: '2024-01-01', to: '2024-02-01' }, { from: '2024-03-01' })
    expect(p.to).toBe('2024-03-01')
  })
})

describe('exclusionState', () => {
  const list = [
    { space_id: 's1', space_name: 'One', path: '/Trips' },
    { space_id: 's2', space_name: 'Two', path: '/' },
  ]
  it('tells the folder itself from what it inherits', () => {
    expect(exclusionState(list, 's1', '/Trips')).toBe('self')
    expect(exclusionState(list, 's1', '/Trips/Day1')).toBe('inherited')
    expect(exclusionState(list, 's1', '/Tripsy')).toBeNull()
    expect(exclusionState(list, 's2', '/any/where')).toBe('inherited')
    expect(exclusionState(list, 's2', '/')).toBe('self')
    expect(exclusionState(list, 's3', '/Trips')).toBeNull()
  })
})