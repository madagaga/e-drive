import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import * as fedApi from '../api/federation'
import type { RemoteDisk, RemoteEntry, RemoteListing } from '../api/federation'
import { describeViolations, runAxe } from '../a11y/axe'
import { loadRemoteDisks } from '../composables/useRemoteDisks'
import { navigate } from '../router/useRoute'
import RemoteDiskView from './RemoteDiskView.vue'

function disk(over: Partial<RemoteDisk> = {}): RemoteDisk {
  return {
    id: 'd1', name: 'Holidays', kind: 'folder', role: 'viewer', state: 'active', issuer_name: 'Alice', issuer_url: 'https://alice.example',
    created_at: '2026-01-01T00:00:00Z', last_ok_at: null, last_error: '', ...over,
  }
}

const entry = (name: string, kind: 'file' | 'folder', over: Partial<RemoteEntry> = {}): RemoteEntry => ({
  name, path: name, kind, size: kind === 'file' ? 1500 : 0, mtime: '2026-02-01T10:00:00Z', version: 'v-' + name, has_thumb: false, ...over,
})

function listing(entries: RemoteEntry[], role: 'viewer' | 'editor' = 'viewer'): RemoteListing {
  return { node: entry('Holidays', 'folder', { path: '' }), role, entries }
}

async function render(d: RemoteDisk, path = '') {
  vi.spyOn(fedApi, 'listRemoteDisks').mockResolvedValue({ items: [d] })
  await loadRemoteDisks()
  const w = mount(RemoteDiskView, { props: { diskId: d.id, path } })
  await flushPromises()
  return w
}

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

beforeEach(() => {
  navigate('/r/d1')
  vi.spyOn(fedApi, 'remoteChanges').mockImplementation(() => new Promise(() => {})) // a long poll that never answers
})
afterEach(() => vi.restoreAllMocks())

describe('RemoteDiskView', () => {
  it('lists folders first, with links into the share and downloads', async () => {
    vi.spyOn(fedApi, 'listRemoteFolder').mockResolvedValue(listing([entry('b.txt', 'file'), entry('Photos', 'folder')]))
    const w = await render(disk())
    const rows = w.findAll('ul[aria-label] > li')
    expect(rows).toHaveLength(2)
    expect(rows[0]?.text()).toContain('Photos')
    expect(rows[0]?.find('a.main').attributes('href')).toBe('/r/d1/Photos')
    expect(rows[1]?.find('a.main').attributes('href')).toContain('/api/remote-disks/d1/content?path=b.txt')
    // A viewer cannot write: no rename, delete, upload nor new folder.
    expect(w.find('[aria-label="Rename b.txt"]').exists()).toBe(false)
    expect(w.find('[aria-label="Delete b.txt"]').exists()).toBe(false)
    expect(w.text()).not.toContain('New folder')
    expect(w.text()).toContain('Read only')
    expect(w.find('[aria-label="Copy b.txt to my e-drive"]').exists()).toBe(true)
    w.unmount()
  })

  it('offers the editor actions on a read-write share', async () => {
    vi.spyOn(fedApi, 'listRemoteFolder').mockResolvedValue(listing([entry('b.txt', 'file')], 'editor'))
    const w = await render(disk({ role: 'editor' }))
    expect(w.find('[aria-label="Rename b.txt"]').exists()).toBe(true)
    expect(w.find('[aria-label="Delete b.txt"]').exists()).toBe(true)
    expect(w.text()).toContain('New folder')
    expect(w.text()).toContain('Upload files')
    w.unmount()
  })

  it('says so when the other e-drive does not answer, and retries', async () => {
    const list = vi.spyOn(fedApi, 'listRemoteFolder').mockRejectedValueOnce(new ApiError(502, 'down', { code: 'remote_unavailable' }))
    const w = await render(disk())
    expect(w.text()).toContain('The other e-drive is not answering')
    list.mockResolvedValue(listing([]))
    await w.findAll('button.btn').find((b) => b.text() === 'Try again')?.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('This folder is empty.')
    w.unmount()
  })

  it('shows "No longer available" after a 410 and offers to remove the share', async () => {
    vi.spyOn(fedApi, 'listRemoteFolder').mockRejectedValue(new ApiError(410, 'gone', { code: 'remote_gone' }))
    const w = await render(disk())
    expect(w.text()).toContain('No longer available')
    expect(w.text()).toContain('Files you copied to your own e-drive stay yours.')
    w.unmount()
  })

  it('confirms the removal, reminding that copies are kept, then releases the share', async () => {
    vi.spyOn(fedApi, 'listRemoteFolder').mockResolvedValue(listing([]))
    const remove = vi.spyOn(fedApi, 'removeRemoteDisk').mockResolvedValue({ released: true, queued: false })
    const w = await render(disk())
    const btn = w.findAll('button.btn').find((b) => b.text().includes('Remove from my e-drive'))
    await btn?.trigger('click')
    await flushPromises()
    const dlg = w.find('dialog')
    expect(dlg.text()).toContain('Files you copied to your own e-drive are not touched.')
    await dlg.findAll('button').find((b) => b.text() === 'Remove')?.trigger('click')
    await flushPromises()
    expect(remove).toHaveBeenCalledWith('d1')
    expect(window.location.pathname).toBe('/drive')
    w.unmount()
  })

  it('has no axe violations', async () => {
    vi.spyOn(fedApi, 'listRemoteFolder').mockResolvedValue(listing([entry('Photos', 'folder'), entry('a.txt', 'file')], 'editor'))
    const w = await render(disk({ role: 'editor' }))
    document.body.appendChild(w.element)
    const results = await runAxe({ disable: ['region', 'color-contrast'] })
    expect(results.violations, describeViolations(results)).toEqual([])
    w.unmount()
  })
})
