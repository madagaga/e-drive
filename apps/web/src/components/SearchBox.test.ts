import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as spacesApi from '../api/spaces'
import { navigate } from '../router/useRoute'
import SearchBox from './SearchBox.vue'

beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([])
})
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  navigate('/', { replace: true })
})

describe('SearchBox', () => {
  it('says where it searches', async () => {
    const at = async (url: string) => {
      navigate(url, { replace: true })
      const w = mount(SearchBox)
      await flushPromises()
      return w.get('input').attributes('placeholder')
    }
    expect(await at('/s/s1/Work/2024')).toBe('Search in 2024')
    expect(await at('/photos')).toBe('Search in Photos')
    expect(await at('/trash')).toBe('Search in Trash')
    expect(await at('/drive')).toBe('Search in e-drive')
  })

  it('searches the current folder on the results page, and Escape clears the text', async () => {
    navigate('/s/s1/Work', { replace: true })
    const w = mount(SearchBox)
    await flushPromises()
    const input = w.get('input')
    await input.setValue('report')
    vi.advanceTimersByTime(300)
    expect(window.location.pathname + window.location.search).toBe('/search?q=report&space=s1&path=%2FWork')
    await input.trigger('keydown', { key: 'Escape' })
    expect((input.element as HTMLInputElement).value).toBe('')
    expect(window.location.search).toBe('?space=s1&path=%2FWork')
  })

  it('filters Photos in place with ?q=', async () => {
    navigate('/photos', { replace: true })
    const w = mount(SearchBox)
    await flushPromises()
    await w.get('input').setValue('beach')
    vi.advanceTimersByTime(300)
    expect(window.location.pathname + window.location.search).toBe('/photos?q=beach')
    // Back/forward or a reload: the box shows what the URL says.
    navigate('/photos?q=sea', { replace: true })
    await flushPromises()
    expect((w.get('input').element as HTMLInputElement).value).toBe('sea')
  })
})