import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, describe, expect, it, vi, type MockInstance } from 'vitest'
import * as movesApi from '../api/moves'
import * as spacesApi from '../api/spaces'
import type { FsNode, Space } from '../api/types'
import { loadSpaces } from '../composables/useSpaces'
import MoveToSpaceDialog from './MoveToSpaceDialog.vue'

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

const node = (name: string, kind: 'file' | 'folder', parent = '/'): FsNode =>
  ({ id: `id-${name}`, name, path: `${parent === '/' ? '' : parent}/${name}`, kind }) as unknown as FsNode

const listSpaces = vi.spyOn(spacesApi, 'listSpaces') as unknown as MockInstance<() => Promise<Space[]>>
const listNodes = vi.spyOn(spacesApi, 'listNodes') as unknown as MockInstance<(s: string, p: string) => Promise<{ items: FsNode[] }>>
const startJob = vi.spyOn(movesApi, 'startMoveJob') as unknown as MockInstance<typeof movesApi.startMoveJob>
const getJob = vi.spyOn(movesApi, 'getMoveJob') as unknown as MockInstance<typeof movesApi.getMoveJob>

afterEach(() => {
  listSpaces.mockReset()
  listNodes.mockReset()
  startJob.mockReset()
  getJob.mockReset()
  document.body.innerHTML = ''
})

const job = { id: 'j1', src_space_id: 'a', dest_space_id: 'b', dest_path: '/Docs', state: 'queued', total: 1, files: 0, folders: 0, failed: 0, bytes: 0, origin: '', created_at: '', updated_at: '', finished_at: null }

async function setup(spaces: Space[], items: FsNode[] = [node('report.pdf', 'file')]) {
  listSpaces.mockResolvedValue(spaces)
  await loadSpaces()
  listNodes.mockImplementation(async (_s, p) => ({ items: p === '/' ? [node('Docs', 'folder')] : [] }))
  const w = mount(MoveToSpaceDialog, { attachTo: document.body, props: { spaceId: 'a', items } })
  await flushPromises()
  return w
}

describe('MoveToSpaceDialog', () => {
  it('offers only the other spaces that accept changes', async () => {
    const w = await setup([space('a', 'Main'), space('b', 'Photos'), space('c', 'Archive', { read_only: true }), space('d', 'Gone', { status: 'offline' })])
    expect(w.findAll('select option').map((o) => o.text())).toEqual(['Photos'])
    w.unmount()
  })

  it('says so when there is no other space', async () => {
    const w = await setup([space('a', 'Main')])
    expect(w.text()).toContain('There is no other space that accepts changes.')
    expect(w.find('button.btn-primary').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('picks the space, then the folder, then starts the job', async () => {
    startJob.mockResolvedValue(job as never)
    const items = [node('report.pdf', 'file'), node('Albums', 'folder')]
    const w = await setup([space('a', 'Main'), space('b', 'Photos')], items)
    await w.find('button.btn-primary').trigger('click') // Next
    await flushPromises()
    expect(listNodes).toHaveBeenCalledWith('b', '/', expect.anything())
    expect(w.find('h2').text()).toBe('Move 2 items to Photos')
    // A folder with the same path as a moved folder is a valid destination here: it is in another space.
    const row = w.findAll('ul.list button.row').find((b) => b.text() === 'Docs')!
    await row.trigger('click')
    await flushPromises()
    await w.find('button.btn-primary').trigger('click') // Move here
    await flushPromises()
    expect(startJob).toHaveBeenCalledWith({ space_id: 'a', paths: ['/report.pdf', '/Albums'], dest_space_id: 'b', dest_path: '/Docs' })
    expect(w.emitted('started')).toHaveLength(1)
    expect(w.emitted('close')).toHaveLength(1)
    w.unmount()
  })

  it('shows why the server refused and stays open', async () => {
    const { ApiError } = await import('../api/client')
    startJob.mockRejectedValue(new ApiError(409, 'space offline', { error: 'space offline', code: 'offline' }))
    const w = await setup([space('a', 'Main'), space('b', 'Photos')])
    await w.find('button.btn-primary').trigger('click')
    await flushPromises()
    await w.find('button.btn-primary').trigger('click')
    await flushPromises()
    expect(w.find('[role="alert"]').text().length).toBeGreaterThan(0)
    expect(w.emitted('close')).toBeUndefined()
    w.unmount()
  })
})
