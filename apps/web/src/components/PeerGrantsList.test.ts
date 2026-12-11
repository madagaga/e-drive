import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import * as fedApi from '../api/federation'
import type { PeerGrant } from '../api/federation'
import PeerGrantsList from './PeerGrantsList.vue'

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
afterEach(() => vi.restoreAllMocks())

const grant = (id: string, state: PeerGrant['state'], over: Partial<PeerGrant> = {}): PeerGrant => ({
  id, link_id: 'l-' + id, peer_name: 'Bob', peer_url: 'https://bob.example', space_id: 's', node_id: 'n', name: `Share ${id}`, kind: 'folder',
  path: '/Photos', role: 'viewer', state, created_at: '2026-01-01T00:00:00Z', last_seen_at: null, ended_at: null, expires_at: null, ...over,
})

describe('PeerGrantsList', () => {
  it('shows the state of each share and the actions that fit it', async () => {
    vi.spyOn(fedApi, 'listPeerGrants').mockResolvedValue({
      items: [
        grant('a', 'active', { last_seen_at: '2026-03-01T10:00:00Z' }),
        grant('b', 'inactive'),
        grant('c', 'released', { path: '' }),
        grant('d', 'revoked'),
      ],
    })
    const w = mount(PeerGrantsList)
    await flushPromises()
    const rows = w.findAll('li.row')
    expect(rows).toHaveLength(4)
    expect(rows[0]?.text()).toContain('Active')
    expect(rows[0]?.text()).toContain('Last used')
    expect(rows[1]?.text()).toContain('Inactive')
    expect(rows[1]?.text()).toContain('Not used for 30 days.')
    expect(rows[2]?.text()).toContain('Removed by recipient')
    expect(rows[2]?.text()).toContain('No longer in the drive')
    // A live share can be revoked, an ended one only dropped from the list.
    expect(rows[0]?.find('[aria-label^="Revoke"]').exists()).toBe(true)
    expect(rows[1]?.find('[aria-label^="Revoke"]').exists()).toBe(true)
    expect(rows[2]?.find('[aria-label^="Revoke"]').exists()).toBe(false)
    expect(rows[2]?.find('[aria-label$="from the list"]').exists()).toBe(true)
    expect(rows[3]?.find('[aria-label$="from the list"]').exists()).toBe(true)
    w.unmount()
  })

  it('asks before revoking', async () => {
    vi.spyOn(fedApi, 'listPeerGrants').mockResolvedValue({ items: [grant('a', 'active')] })
    const revoke = vi.spyOn(fedApi, 'revokePeerGrant').mockResolvedValue()
    const w = mount(PeerGrantsList)
    await flushPromises()
    await w.find('[aria-label^="Revoke"]').trigger('click')
    expect(revoke).not.toHaveBeenCalled()
    const dlg = w.find('dialog')
    expect(dlg.text()).toContain('Bob loses access to Share a at once.')
    await dlg.findAll('button').find((b) => b.text() === 'Revoke')?.trigger('click')
    await flushPromises()
    expect(revoke).toHaveBeenCalledWith('a')
    w.unmount()
  })

  it('says when nothing was shared yet', async () => {
    vi.spyOn(fedApi, 'listPeerGrants').mockResolvedValue({ items: [] })
    const w = mount(PeerGrantsList)
    await flushPromises()
    expect(w.text()).toContain('No other e-drive has added one of your links yet.')
    w.unmount()
  })
})
