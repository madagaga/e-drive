import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import { ApiError } from '../api/client'
import * as spacesApi from '../api/spaces'
import type { ReceivingFolder, Space } from '../api/types'
import { loadReceiving } from '../composables/useReceiving'
import { loadSpaces } from '../composables/useSpaces'
import { setLocalePref } from '../i18n'
import ReceivingFolderSetup from './ReceivingFolderSetup.vue'

beforeAll(() => {
  // jsdom has no <dialog> modal support.
  const proto = HTMLDialogElement.prototype as unknown as { showModal?: () => void; close?: () => void }
  proto.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  proto.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const space = (id: string, name: string, over: Partial<Space> = {}): Space =>
  ({ id, name, driver: 'local', root: '/x', layout: 'native', read_only: false, read_only_reason: null, status: 'active', last_scan_at: null, scan_interval: '1h', created_at: '', ...over }) as Space

const state = (over: Partial<ReceivingFolder> = {}): ReceivingFolder => ({
  enabled: false, space_id: '', space_name: '', path: '/', include_subfolders: false, problem: null, pending: 0,
  proposed: { space_id: 'big', space_name: 'Big disk', free_bytes: 500 * 1024 ** 3 }, ...over,
})

const get = vi.spyOn(spacesApi, 'getReceivingFolder') as unknown as MockInstance<() => Promise<ReceivingFolder>>
const put = vi.spyOn(spacesApi, 'setReceivingFolder') as unknown as MockInstance<(b: spacesApi.ReceivingFolderBody) => Promise<ReceivingFolder>>
const list = vi.spyOn(spacesApi, 'listSpaces') as unknown as MockInstance<() => Promise<Space[]>>

beforeEach(async () => {
  list.mockResolvedValue([space('small', 'Small'), space('big', 'Big disk'), space('ro', 'Archive', { read_only: true })])
  await loadSpaces()
})
afterEach(() => {
  get.mockReset()
  put.mockReset()
  setLocalePref('en')
  document.body.innerHTML = ''
})

async function mountSetup(initial: ReceivingFolder) {
  get.mockResolvedValue(initial)
  await loadReceiving()
  const w = mount(ReceivingFolderSetup, { attachTo: document.body })
  await flushPromises()
  return w
}

describe('ReceivingFolderSetup, off', () => {
  it('explains the folder, proposes the space with the most room and offers writable spaces only', async () => {
    const w = await mountSetup(state())
    expect(w.find('.intro').text()).toContain('To sort is one folder')
    expect(w.findAll('#receiving-space option').map((o) => o.text())).toEqual(['Small', 'Big disk'])
    expect((w.find('#receiving-space').element as HTMLSelectElement).value).toBe('big')
    expect(w.text()).toContain('Big disk is suggested')
    expect((w.find('#receiving-folder').element as HTMLInputElement).value).toBe('/To sort')
    expect(w.text()).toContain('automatic uploads from a phone need an explicit destination')
    w.unmount()
  })

  it('is explained in French too', async () => {
    setLocalePref('fr')
    const w = await mountSetup(state())
    expect(w.find('.intro').text()).toContain('À ranger est un dossier unique')
    expect((w.find('#receiving-folder').element as HTMLInputElement).value).toBe('/À ranger')
    w.unmount()
  })

  it('turns it on at the chosen place', async () => {
    put.mockResolvedValue(state({ enabled: true, space_id: 'small', space_name: 'Small', path: '/Phone', include_subfolders: true }))
    const w = await mountSetup(state())
    await w.find('#receiving-space').setValue('small')
    await w.find('#receiving-folder').setValue('/Phone')
    await w.find('input[type="checkbox"]').setValue(true)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(put).toHaveBeenCalledWith({ enabled: true, space_id: 'small', path: '/Phone', include_subfolders: true })
    expect(w.text()).toContain('The folder is /Phone in Small.')
    expect(w.find('.pill').text()).toBe('On')
    w.unmount()
  })

  it('shows why the server refused', async () => {
    put.mockRejectedValue(new ApiError(409, 'space offline', { error: 'space offline', code: 'offline' }))
    const w = await mountSetup(state())
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(true)
    expect(w.find('.pill').exists()).toBe(false)
    w.unmount()
  })

  it('says so when no space can hold the folder', async () => {
    list.mockResolvedValue([space('ro', 'Archive', { read_only: true })])
    await loadSpaces()
    const w = await mountSetup(state({ proposed: null }))
    expect(w.text()).toContain('No space can hold the folder')
    expect(w.find('form').exists()).toBe(false)
    w.unmount()
  })
})

describe('ReceivingFolderSetup, on', () => {
  const on = state({ enabled: true, space_id: 'small', space_name: 'Small', path: '/To sort', pending: 2 })

  it('shows where it is, what waits and a problem of the space', async () => {
    const w = await mountSetup({ ...on, problem: 'offline' })
    expect(w.text()).toContain('The folder is /To sort in Small.')
    expect(w.text()).toContain('2 items wait to be sorted.')
    expect(w.text()).toContain('offline: uploads without a destination are refused')
    w.unmount()
  })

  it('warns that nothing is touched before turning it off', async () => {
    put.mockResolvedValue(state({ space_id: 'small', space_name: 'Small', path: '/To sort' }))
    const w = await mountSetup(on)
    await w.findAll('button').find((b) => b.text() === 'Turn off')!.trigger('click')
    await flushPromises()
    const dialog = document.body.querySelector('dialog')!
    expect(dialog.textContent).toContain('Turn off the To sort folder?')
    expect(dialog.textContent).toContain('Nothing is moved or deleted. The 2 items still waiting stay in /To sort')
    expect(put).not.toHaveBeenCalled()
    const confirm = [...dialog.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Turn off')!
    confirm.click()
    await flushPromises()
    expect(put).toHaveBeenCalledWith({ enabled: false, include_subfolders: false })
    expect(w.find('form').exists()).toBe(true)
    w.unmount()
  })

  it('saves the subfolders choice in place', async () => {
    put.mockResolvedValue({ ...on, include_subfolders: true })
    const w = await mountSetup(on)
    await w.find('input[type="checkbox"]').setValue(true)
    await flushPromises()
    expect(put).toHaveBeenCalledWith({ enabled: true, space_id: 'small', path: '/To sort', include_subfolders: true })
    w.unmount()
  })
})
