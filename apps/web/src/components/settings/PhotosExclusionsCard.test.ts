import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import * as photosApi from '../../api/photos'
import PhotosExclusionsCard from './PhotosExclusionsCard.vue'

describe('PhotosExclusionsCard', () => {
  it('lists the exclusions and puts one back', async () => {
    const items = [
      { space_id: 's1', space_name: 'Family', path: '/Trips' },
      { space_id: 's2', space_name: 'Work', path: '/' },
    ]
    vi.spyOn(photosApi, 'listPhotoExclusions').mockResolvedValue({ items, defaults: ['@eaDir', 'Thumbs'], skipped_spaces: [] })
    const include = vi.spyOn(photosApi, 'includeInPhotos').mockResolvedValue(undefined)
    const w = mount(PhotosExclusionsCard)
    await flushPromises()
    expect(w.text()).toContain('Family/Trips')
    expect(w.text()).toContain('Work (whole space)')
    expect(w.text()).toContain('@eaDir, Thumbs')
    await w.find('button[aria-label="Include Family/Trips in Photos again"]').trigger('click')
    await flushPromises()
    expect(include).toHaveBeenCalledWith('s1', '/Trips')
  })

  it('says when nothing is left out', async () => {
    vi.spyOn(photosApi, 'listPhotoExclusions').mockResolvedValue({ items: [], defaults: [], skipped_spaces: [] })
    const w = mount(PhotosExclusionsCard)
    await flushPromises()
    expect(w.text()).toContain('Nothing is left out')
  })
})