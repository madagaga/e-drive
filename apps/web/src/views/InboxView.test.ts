import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import * as movesApi from '../api/moves'
import * as sortingApi from '../api/sorting'
import * as spacesApi from '../api/spaces'
import type { FsNode, InboxItem, InboxResult, ReceivingFolder, Space } from '../api/types'
import { loadReceiving } from '../composables/useReceiving'
import { loadSpaces } from '../composables/useSpaces'
import { dismissToast, useToasts } from '../composables/useToasts'
import { navigate } from '../router/useRoute'
import InboxView from './InboxView.vue'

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

const space = (id: string, name: string): Space =>
  ({ id, name, driver: 'local', root: '/x', layout: 'native', read_only: false, read_only_reason: null, status: 'active', last_scan_at: null, scan_interval: '1h', created_at: '' }) as Space

const folderState = (enabled: boolean): ReceivingFolder => ({
  enabled, space_id: 's1', space_name: 'Docs', path: '/To sort', include_subfolders: true, problem: null, pending: 0,
  proposed: { space_id: 's1', space_name: 'Docs', free_bytes: 1024 ** 3 },
})

function entry(name: string, kind: 'file' | 'folder', over: Partial<InboxItem> = {}, parent = '/To sort'): InboxItem {
  return {
    space_id: 's1', space_name: 'Docs', read_only: false, children: kind === 'folder' ? 2 : 0, added_at: '2026-06-10T11:55:00Z', suggestion: null,
    node: { id: `id-${name}`, name, path: `${parent}/${name}`, kind, size: 10, mtime: '2026-06-10T11:00:00Z', favorite: false },
    ...over,
  }
}

const result = (items: InboxItem[], over: Partial<InboxResult> = {}): InboxResult => ({
  enabled: true, space_id: 's1', path: '/To sort', parent: '/', include_subfolders: true, problem: null, items, count: items.length, ...over,
})

const suggestion = (spaceId: string, spaceName: string) => ({
  space_id: spaceId, space_name: spaceName, path: '/Admin/Bank', new_folder: false, reason: 'r', reason_code: 'folderName', reason_params: { folder: 'Bank' },
})

const getReceiving = vi.spyOn(spacesApi, 'getReceivingFolder') as unknown as MockInstance<() => Promise<ReceivingFolder>>
const listInbox = vi.spyOn(spacesApi, 'listInbox') as unknown as MockInstance<(parent?: string) => Promise<InboxResult>>
const acceptApi = vi.spyOn(spacesApi, 'acceptInboxItem') as unknown as MockInstance<typeof spacesApi.acceptInboxItem>
const countApi = vi.spyOn(spacesApi, 'getInboxCount') as unknown as MockInstance<() => Promise<number>>
const listSpaces = vi.spyOn(spacesApi, 'listSpaces') as unknown as MockInstance<() => Promise<Space[]>>
const getJob = vi.spyOn(movesApi, 'getMoveJob') as unknown as MockInstance<typeof movesApi.getMoveJob>

beforeEach(async () => {
  listSpaces.mockResolvedValue([space('s1', 'Docs'), space('s2', 'Photos')])
  await loadSpaces()
  countApi.mockResolvedValue(0)
})
afterEach(() => {
  getReceiving.mockReset()
  listInbox.mockReset()
  acceptApi.mockReset()
  getJob.mockReset()
  navigate('/inbox')
  document.body.innerHTML = ''
})

async function mountView(enabled: boolean, res: InboxResult) {
  getReceiving.mockResolvedValue(folderState(enabled))
  await loadReceiving()
  listInbox.mockResolvedValue(res)
  const w = mount(InboxView, { attachTo: document.body })
  await flushPromises()
  return w
}

describe('InboxView', () => {
  it('while the folder is off explains it and lists nothing', async () => {
    const w = await mountView(false, result([], { enabled: false }))
    expect(w.find('.setup').exists()).toBe(true)
    expect(w.text()).toContain('To sort is one folder')
    expect(w.find('table').exists()).toBe(false)
    w.unmount()
  })

  it('lists loose files and subfolders as units', async () => {
    const w = await mountView(true, result([entry('phone.jpg', 'file'), entry('Holiday', 'folder')]))
    const rows = w.findAll('tbody tr')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('phone.jpg')
    expect(rows[1]!.text()).toContain('Holiday')
    expect(rows[1]!.text()).toContain('Folder · 2 items')
    expect(rows[1]!.find('[aria-expanded]').exists()).toBe(true)
    expect(rows[0]!.find('[aria-expanded]').exists()).toBe(false)
    w.unmount()
  })

  it('expands a unit into its own entries', async () => {
    const w = await mountView(true, result([entry('Holiday', 'folder')]))
    listInbox.mockResolvedValueOnce(result([entry('a.jpg', 'file', {}, '/To sort/Holiday'), entry('b.jpg', 'file', {}, '/To sort/Holiday')], { parent: '/Holiday' }))
    await w.find('[aria-expanded]').trigger('click')
    await flushPromises()
    expect(listInbox).toHaveBeenLastCalledWith('Holiday')
    expect(w.findAll('tbody tr').map((r) => r.find('.name').text())).toEqual(['Holiday', 'a.jpg', 'b.jpg'])
    await w.find('[aria-expanded]').trigger('click') // collapse
    expect(w.findAll('tbody tr')).toHaveLength(1)
    w.unmount()
  })

  it('accepts a suggestion in the same space', async () => {
    acceptApi.mockResolvedValue({ node: { id: 'id-a.pdf', name: 'a.pdf', path: '/Admin/Bank/a.pdf', kind: 'file', size: 10, mtime: '', favorite: false } as FsNode, job: null })
    const w = await mountView(true, result([entry('a.pdf', 'file', { suggestion: suggestion('s1', 'Docs') })]))
    await w.find('button.btn-primary:not([disabled])').trigger('click')
    await flushPromises()
    expect(acceptApi).toHaveBeenCalledWith('s1', 'id-a.pdf', undefined, undefined)
    expect(w.find('tbody').text()).toContain('Sorted')
    expect(w.find('tbody').text()).toContain('/Admin/Bank/a.pdf')
    expect(w.findAll('tbody button').some((b) => b.text().includes('Undo'))).toBe(true)
    w.unmount()
  })

  it('shows a suggestion made in another space and follows its move job without an undo', async () => {
    acceptApi.mockResolvedValue({ node: null, job: { id: 'job1', state: 'queued' } as never })
    getJob.mockResolvedValue({ id: 'job1', state: 'done', files: 1, failed: 0 } as never)
    const w = await mountView(true, result([entry('a.pdf', 'file', { suggestion: suggestion('s2', 'Photos') })]))
    expect(w.find('.path').text()).toBe('/Admin/Bank · Photos')
    await w.find('tbody .btn-primary').trigger('click')
    await flushPromises()
    expect(acceptApi).toHaveBeenCalledWith('s1', 'id-a.pdf', undefined, undefined)
    expect(w.find('tbody').text()).toContain('Moving…')
    expect(w.findAll('tbody button').some((b) => b.text().includes('Undo'))).toBe(false)
    w.unmount()
  })

  it('shows the picture of a photo, in the row and in the panel', async () => {
    const photo = entry('a.jpg', 'file')
    photo.node.media = { kind: 'image', mime: 'image/jpeg', has_thumb: true, thumb_key: 'k1', thumb_status: 'ready' } as unknown as FsNode['media']
    const w = await mountView(true, result([photo, entry('b.pdf', 'file')]))
    expect(w.findAll('tbody .thumb')).toHaveLength(1)
    expect(w.findAll('.panel .thumb')).toHaveLength(1)
    w.unmount()
  })

  it('accepts everything with one job when a suggestion is in another space', async () => {
    const sort = vi.spyOn(sortingApi, 'sortInbox').mockResolvedValue({ id: 'j1', kind: 'inbox.sort', status: 'done' } as never)
    const w = await mountView(true, result([entry('a.pdf', 'file', { suggestion: suggestion('s2', 'Photos') }), entry('b.pdf', 'file', { suggestion: suggestion('s1', 'Docs') }), entry('c.pdf', 'file')]))
    await w.findAll('.head-actions button').find((b) => b.text().includes('Accept all'))!.trigger('click')
    await flushPromises()
    expect(sort).toHaveBeenCalledWith(['id-a.pdf', 'id-b.pdf'])
    expect(acceptApi).not.toHaveBeenCalled()
    expect(w.findAll('tbody .ok')).toHaveLength(2)
    w.unmount()
  })

  it('filters the list, and only acts on what is shown', async () => {
    const trash = vi.spyOn(spacesApi, 'trashNode').mockImplementation((_, p) => Promise.resolve({ id: `trash-${p}` } as never))
    acceptApi.mockResolvedValue({ node: { path: '/Admin/Bank/x' } as FsNode, job: null })
    const sug = { suggestion: suggestion('s1', 'Docs') }
    const w = await mountView(true, result([entry('bill 1.pdf', 'file', sug), entry('bill 2.pdf', 'file'), entry('bill.jpg', 'file', sug), entry('other.pdf', 'file', sug), entry('Bills', 'folder')]))
    const names = () => w.findAll('tbody tr').map((r) => r.find('.name').text())
    const button = (text: string) => w.findAll('button').find((b) => b.text().includes(text))
    expect(button('Delete the')).toBeUndefined()
    navigate('/inbox?q=bill')
    await flushPromises()
    expect(names()).toEqual(['bill 1.pdf', 'bill 2.pdf', 'bill.jpg', 'Bills'])
    await w.find('#inbox-kind').setValue('documents')
    expect(names()).toEqual(['bill 1.pdf', 'bill 2.pdf'])
    expect(w.text()).toContain('2 of 5 shown')
    await button('Accept the 1 shown')!.trigger('click')
    await flushPromises()
    expect(acceptApi.mock.calls.map((c) => c[1])).toEqual(['id-bill 1.pdf'])
    // The one just sorted is no longer to delete.
    await button('Delete the 1 shown')!.trigger('click')
    expect(trash).not.toHaveBeenCalled()
    await w.findAll('dialog button').find((b) => b.text() === 'Delete')!.trigger('click')
    await flushPromises()
    expect(trash.mock.calls).toEqual([['s1', '/To sort/bill 2.pdf']])
    await button('Show everything')!.trigger('click')
    await flushPromises()
    expect(names()).toHaveLength(5)
    await w.find('#inbox-suggestion').setValue('without')
    expect(names()).toEqual(['bill 2.pdf', 'Bills'])
    w.unmount()
  })

  it('counts a series of accepted files in one notification, which undoes them all', async () => {
    const { toasts } = useToasts()
    for (const x of [...toasts.value]) dismissToast(x.id)
    acceptApi.mockResolvedValue({ node: { path: '/Admin/Bank/x' } as FsNode, job: null })
    const undo = vi.spyOn(spacesApi, 'undoInboxItem').mockResolvedValue({} as never)
    const w = await mountView(true, result(['a', 'b', 'c', 'd'].map((n) => entry(`${n}.pdf`, 'file', { suggestion: suggestion('s1', 'Docs') }))))
    for (let i = 0; i < 4; i++) {
      await w.find('tbody .btn-primary').trigger('click')
      await flushPromises()
    }
    expect(toasts.value.map((x) => x.message)).toEqual(['Sorted 4 items'])
    await toasts.value[0]!.action!.run()
    expect(undo.mock.calls.map((c) => c[1]).sort()).toEqual(['id-a.pdf', 'id-b.pdf', 'id-c.pdf', 'id-d.pdf'])
    expect(listInbox).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it('deletes one entry, and takes it out of the trash again', async () => {
    vi.spyOn(spacesApi, 'trashNode').mockResolvedValue({ id: 'trash-1' } as never)
    const restore = vi.spyOn(spacesApi, 'restoreTrashItem').mockResolvedValue({} as never)
    const w = await mountView(true, result([entry('a.pdf', 'file')]))
    await w.find('[aria-label="Delete a.pdf"]').trigger('click')
    await flushPromises()
    expect(w.find('tbody').text()).toContain('In the trash')
    await w.findAll('tbody button').find((b) => b.text().includes('Undo'))!.trigger('click')
    await flushPromises()
    expect(restore).toHaveBeenCalledWith('s1', 'trash-1')
    w.unmount()
  })

  it('says when the space of the folder is offline', async () => {
    const w = await mountView(true, result([], { problem: 'offline' }))
    expect(w.text()).toContain('The space of the To sort folder is offline')
    expect(w.find('table').exists()).toBe(false)
    w.unmount()
  })
})
