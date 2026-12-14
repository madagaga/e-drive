import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, describe, expect, it, vi, type MockInstance } from 'vitest'
import * as albumsApi from '../api/albums'
import * as spacesApi from '../api/spaces'
import type { AlbumView, AlbumApplyJob, AlbumApplyPreview, AlbumApplyState, FsNode, Space } from '../api/types'
import AlbumApplyDialog from './AlbumApplyDialog.vue'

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

const folder = (name: string): FsNode => ({ id: name, name, path: `/${name}`, kind: 'folder' }) as unknown as FsNode

const preview: AlbumApplyPreview = {
  space_id: 's1',
  path: 'Trips',
  dest_exists: true,
  movable: 42,
  sources: [
    { path: 'Camera', count: 30 },
    { path: '', count: 12 },
  ],
  already_there: 2,
  other_space: 1,
  missing: 0,
}

const doneJob: AlbumApplyJob = {
  id: 'j', space_id: 's1', path: 'Trips', status: 'done', total: 42, done: 42, moved: 40, skipped: 3, failed: 2,
  errors: [{ name: 'a.jpg', message: 'boom' }], started_at: '', finished_at: '',
}

const listSpaces = vi.spyOn(spacesApi, 'listSpaces') as unknown as MockInstance<() => Promise<Space[]>>
const listNodes = vi.spyOn(spacesApi, 'listNodes') as unknown as MockInstance<(s: string, p: string) => Promise<{ items: FsNode[] }>>
const previewApi = vi.spyOn(albumsApi, 'previewAlbumApply') as unknown as MockInstance<(id: string, d: { space_id: string; path: string }) => Promise<AlbumApplyPreview>>
const applyApi = vi.spyOn(albumsApi, 'applyAlbum') as unknown as MockInstance<(id: string, d: { space_id: string; path: string }) => Promise<AlbumApplyJob>>
const statusApi = vi.spyOn(albumsApi, 'getAlbumApply') as unknown as MockInstance<() => Promise<AlbumApplyState>>

afterEach(() => {
  listSpaces.mockReset()
  listNodes.mockReset()
  previewApi.mockReset()
  applyApi.mockReset()
  statusApi.mockReset()
  document.body.innerHTML = ''
})

function setup() {
  listSpaces.mockResolvedValue([space('s1', 'Photos'), space('s2', 'Archive', { read_only: true })])
  listNodes.mockImplementation(async (_s, p) => ({ items: p === '/' ? [folder('Trips'), folder('Other')] : [] }))
  return mount(AlbumApplyDialog, { attachTo: document.body, props: { albumId: 'a1', albumName: 'Summer' } })
}

describe('AlbumApplyDialog', () => {
  it('lists only writable spaces and browses folders', async () => {
    const w = setup()
    await flushPromises()
    expect(w.find('select').exists()).toBe(false) // a single writable space: nothing to choose
    expect(w.findAll('ul.list button.row').map((b) => b.text())).toEqual(['Trips', 'Other'])
    await w.findAll('ul.list button.row')[0]!.trigger('click')
    await flushPromises()
    expect(listNodes).toHaveBeenLastCalledWith('s1', '/Trips', expect.anything())
    expect(w.text()).toContain('Destination: /Trips')
    w.unmount()
  })

  it('previews, runs the job with its progress, and reports', async () => {
    const w = setup()
    await flushPromises()
    await w.findAll('ul.list button.row')[0]!.trigger('click') // Trips
    await flushPromises()
    await w.find('#apply-new').setValue('Best of')
    expect(w.text()).toContain('Destination: /Trips/Best of')
    previewApi.mockResolvedValue({ ...preview, path: 'Trips/Best of', dest_exists: false })
    await w.findAll('button.btn-primary')[0]!.trigger('click') // Preview
    await flushPromises()
    expect(previewApi).toHaveBeenCalledWith('a1', { space_id: 's1', path: 'Trips/Best of' })
    expect(w.text()).toContain('42 photos will leave 2 folders.')
    expect(w.text()).toContain('(will be created)')
    const rows = w.findAll('table.sources tbody tr').map((r) => r.text())
    expect(rows).toEqual(['/Camera30', 'the root of the space12'])
    expect(w.text()).toContain('2 photos are already in this folder')
    expect(w.text()).toContain('1 photo is in another space')

    applyApi.mockResolvedValue({ ...doneJob, status: 'running', done: 0, moved: 0, skipped: 0, failed: 0, errors: [] })
    statusApi.mockResolvedValueOnce({ job: { ...doneJob, status: 'running', done: 10, moved: 10 }, applied: null })
    statusApi.mockResolvedValue({ job: doneJob, applied: null })
    await w.findAll('button.btn-primary')[0]!.trigger('click') // Move the photos
    await flushPromises()
    expect(applyApi).toHaveBeenCalledWith('a1', { space_id: 's1', path: 'Trips/Best of' })
    await vi.waitFor(() => expect(w.emitted('done')).toBeTruthy(), { timeout: 3000 })
    expect(w.emitted('done')![0]![0]).toMatchObject({ moved: 40 })
    expect(w.text()).toContain('40 photos moved')
    expect(w.text()).toContain('3 skipped')
    expect(w.text()).toContain('2 failed')
    expect(w.text()).toContain('a.jpg: boom')
    w.unmount()
  })

  it('defaults to the space holding most photos of the album', async () => {
    listSpaces.mockResolvedValue([space('s0', 'Docs'), space('s1', 'Photos')])
    listNodes.mockResolvedValue({ items: [] })
    const pi = (sid: string) => ({ space_id: sid }) as unknown as AlbumView['items'][number]
    const getApi = vi.spyOn(albumsApi, 'getAlbum').mockResolvedValue({ items: [pi('s1'), pi('s1'), pi('s0')] } as unknown as AlbumView)
    const w = mount(AlbumApplyDialog, { attachTo: document.body, props: { albumId: 'a1', albumName: 'Summer' } })
    await flushPromises()
    expect((w.find('select').element as HTMLSelectElement).value).toBe('s1')
    getApi.mockRestore()
    w.unmount()
  })

  it('disables the move button when nothing can be moved', async () => {
    const w = setup()
    await flushPromises()
    previewApi.mockResolvedValue({ ...preview, movable: 0, sources: [], other_space: 2 })
    await w.findAll('button.btn-primary')[0]!.trigger('click')
    await flushPromises()
    expect(w.findAll('button.btn-primary')[0]!.attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('refuses a bad folder name and shows server errors', async () => {
    const w = setup()
    await flushPromises()
    await w.find('#apply-new').setValue('a/b')
    expect(w.find('#apply-new').attributes('aria-invalid')).toBe('true')
    expect(w.text()).toContain('A name cannot contain')
    expect(w.findAll('button.btn-primary')[0]!.attributes('disabled')).toBeDefined()
    await w.find('#apply-new').setValue('')
    previewApi.mockRejectedValue(new Error('nope'))
    await w.findAll('button.btn-primary')[0]!.trigger('click')
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(true)
    w.unmount()
  })

  it('tells the parent to keep watching when closed while running', async () => {
    const w = setup()
    await flushPromises()
    previewApi.mockResolvedValue(preview)
    await w.findAll('button.btn-primary')[0]!.trigger('click')
    await flushPromises()
    applyApi.mockResolvedValue({ ...doneJob, status: 'running', done: 0 })
    statusApi.mockResolvedValue({ job: { ...doneJob, status: 'running', done: 5 }, applied: null })
    await w.findAll('button.btn-primary')[0]!.trigger('click')
    await flushPromises()
    await w.find('button[aria-label="Close"]').trigger('click')
    expect(w.emitted('background')).toBeTruthy()
    expect(w.emitted('close')).toBeTruthy()
    w.unmount()
  })
})
