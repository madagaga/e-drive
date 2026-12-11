import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import * as fedApi from '../api/federation'
import { useRemoteDisks } from '../composables/useRemoteDisks'
import ImportRemoteShare from './ImportRemoteShare.vue'

afterEach(() => vi.restoreAllMocks())

const link = `https://alice.example/p/${'a'.repeat(32)}`

describe('ImportRemoteShare', () => {
  it('asks for a link before doing anything', async () => {
    const add = vi.spyOn(fedApi, 'addRemoteDisk')
    const w = mount(ImportRemoteShare)
    await w.find('form').trigger('submit')
    expect(add).not.toHaveBeenCalled()
    expect(w.text()).toContain('Paste the link first.')
  })

  it('claims the pasted link and adds the disk', async () => {
    const add = vi.spyOn(fedApi, 'addRemoteDisk').mockResolvedValue({
      id: 'new-disk', name: 'Holidays', kind: 'folder', role: 'viewer', state: 'active', issuer_name: 'Alice', issuer_url: 'https://alice.example',
      created_at: '2026-01-01T00:00:00Z', last_ok_at: null, last_error: '',
    })
    const w = mount(ImportRemoteShare)
    await w.find('input').setValue(`  ${link}  `)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(add).toHaveBeenCalledWith(link)
    expect(w.text()).toContain('Holidays was added to your Drive.')
    expect(useRemoteDisks().disks.value.some((d) => d.id === 'new-disk')).toBe(true)
    expect((w.find('input').element as HTMLInputElement).value).toBe('')
  })

  it('shows why a link could not be added', async () => {
    vi.spyOn(fedApi, 'addRemoteDisk').mockRejectedValue(new ApiError(404, 'link not available', { error: 'link not available', code: 'link_unavailable' }))
    const w = mount(ImportRemoteShare)
    await w.find('input').setValue(link)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('[role="alert"]').text()).toContain('not available')
  })
})
