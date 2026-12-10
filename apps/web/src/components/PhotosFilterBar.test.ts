import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import * as albumsApi from '../api/albums'
import * as photosApi from '../api/photos'
import { noFilters } from '../lib/photoFilters'
import PhotosFilterBar from './PhotosFilterBar.vue'

vi.spyOn(photosApi, 'listPhotoCameras').mockResolvedValue({ items: [{ name: 'Canon EOS R', count: 3 }], skipped_spaces: [] })
vi.spyOn(photosApi, 'listFolderAlbums').mockResolvedValue({ items: [], skipped_spaces: [] })
vi.spyOn(albumsApi, 'listAlbums').mockResolvedValue([])

describe('PhotosFilterBar', () => {
  it('toggles favourites and videos with pressed buttons', async () => {
    const w = mount(PhotosFilterBar, { props: { filters: noFilters } })
    const fav = w.findAll('button.chip').find((b) => b.text().includes('Favourites'))!
    expect(fav.attributes('aria-pressed')).toBe('false')
    await fav.trigger('click')
    expect(w.emitted('change')?.[0]).toEqual([{ favorite: true }])
    const vid = w.findAll('button.chip').find((b) => b.text() === 'Videos')!
    await vid.trigger('click')
    expect(w.emitted('change')?.[1]).toEqual([{ kind: 'video' }])
  })

  it('opens a labelled panel and offers the cameras', async () => {
    const w = mount(PhotosFilterBar, { props: { filters: noFilters } })
    const toggle = w.find('button[aria-expanded]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    await flushPromises()
    expect(w.find('select option[value="Canon EOS R"]').exists()).toBe(true)
    const select = w.findAll('label').find((l) => l.text().startsWith('Camera'))!.find('select')
    await select.setValue('Canon EOS R')
    expect(w.emitted('change')?.[0]).toEqual([{ camera: 'Canon EOS R' }])
    await w.find('input[type="date"]').setValue('2024-01-02')
    expect(w.emitted('change')?.[1]).toEqual([{ from: '2024-01-02' }])
  })

  it('shows active filters as removable chips and clears them all', async () => {
    const w = mount(PhotosFilterBar, { props: { filters: { ...noFilters, favorite: true, camera: 'Canon EOS R' } } })
    const chip = w.find('button[aria-label="Remove filter: Canon EOS R"]')
    await chip.trigger('click')
    expect(w.emitted('change')?.[0]).toEqual([{ camera: '' }])
    await w.findAll('button').find((b) => b.text() === 'Clear all filters')!.trigger('click')
    expect(w.emitted('clear')).toHaveLength(1)
  })
})