import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { h } from 'vue'
import * as devicesApi from '../../api/devices'
import AddPhoneDialog from './AddPhoneDialog.vue'

afterEach(() => vi.restoreAllMocks())

// <dialog>.showModal() does not exist in jsdom: replace the shell with a plain container.
const AppDialog = {
  setup:
    (_: unknown, { slots }: { slots: Record<string, (() => unknown) | undefined> }) =>
    () =>
      h('div', [slots.default?.() as never, slots.footer?.() as never]),
}

describe('AddPhoneDialog', () => {
  it('shows the pairing code as text under the QR code for phones that cannot scan', async () => {
    vi.spyOn(devicesApi, 'createDevicePairing').mockResolvedValue({
      id: 'p1',
      code: 'ABCDEFGHIJKLMNOPQRSTUVWXYZ',
      expires_at: new Date(Date.now() + 300_000).toISOString(),
      qr: 'edrive://pair?u=http%3A%2F%2Fnas.local%3A8080&c=ABCDEFGHIJKLMNOPQRSTUVWXYZ',
    })
    const w = mount(AddPhoneDialog, { global: { stubs: { AppDialog, QrCode: true } } })
    await flushPromises()
    const manual = w.get('[data-testid="manual-code"]')
    expect(manual.find('code').text()).toBe('ABCDEFGHIJKLMNOPQRSTUVWXYZ')
    w.unmount()
  })
})
