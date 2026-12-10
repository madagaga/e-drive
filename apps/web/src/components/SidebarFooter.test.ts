import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { StorageReport } from '../api/settings'
import { setLocalePref } from '../i18n'
import SidebarFooter from './SidebarFooter.vue'

import { refreshInstanceStatus, stopInstanceStatus } from '../composables/useInstanceStatus'

function report(used: number, free: number): StorageReport {
  return { used_bytes: used, free_bytes: free, total_bytes: 10 * 1024 ** 4, spaces: [], state_disk: null } as unknown as StorageReport
}

async function render() {
  await refreshInstanceStatus()
  const w = mount(SidebarFooter, { props: { version: '1.0.0' } })
  await flushPromises()
  return w
}

/** Answers the alerts with an empty list and the storage report with the given figures. */
function stubApi(used: number, free: number): void {
  vi.stubGlobal('fetch', (url: string) => {
    const body = String(url).includes('/storage') ? report(used, free) : { items: [] }
    return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { 'content-type': 'application/json' } }))
  })
}

describe('SidebarFooter storage gauge', () => {
  beforeEach(() => {
    vi.unstubAllGlobals()
    stopInstanceStatus()
    setLocalePref('en')
  })

  it('shows the indexed usage and the free space, the bar being used / (used + free)', async () => {
    stubApi(1024 ** 3, 3 * 1024 ** 3)
    const w = await render()
    expect(w.find('.gauge small').text()).toBe('1.0 GB used · 3.0 GB free')
    const meter = w.find('[role="meter"]')
    expect(meter.attributes('aria-valuenow')).toBe('25')
    expect(w.find('.meter span').attributes('style')).toContain('width: 25%')
  })

  it('is locale-aware', async () => {
    setLocalePref('fr')
    stubApi(1024 ** 3, 3 * 1024 ** 3)
    const w = await render()
    expect(w.find('.gauge small').text()).toBe('1,0 Go utilisés · 3,0 Go libres')
  })

  it('is hidden when nothing is known', async () => {
    stubApi(0, 0)
    const w = await render()
    expect(w.find('.gauge').exists()).toBe(false)
  })
})
