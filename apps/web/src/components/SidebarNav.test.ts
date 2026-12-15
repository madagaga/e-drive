import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as spacesApi from '../api/spaces'
import type { ReceivingFolder } from '../api/types'
import { setInboxCount } from '../composables/useInbox'
import { loadReceiving } from '../composables/useReceiving'
import { loadSpaces } from '../composables/useSpaces'
import { navigate } from '../router/useRoute'
import SidebarNav from './SidebarNav.vue'

beforeEach(async () => {
  vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue(
    ['a', 'b'].map((id) => ({
      id,
      name: `Space ${id}`,
      driver: 'local' as const,
      root: `/data/${id}`,
      layout: 'native' as const,
      read_only: false,
      read_only_reason: null,
      status: 'active' as const,
      last_scan_at: null,
      scan_interval: '1h',
      created_at: '2026-01-01T00:00:00Z',
    })),
  )
  await loadSpaces()
})
afterEach(() => vi.restoreAllMocks())

describe('SidebarNav', () => {
  it('has one Drive entry to the combined root and no per-space entries', async () => {
    navigate('/drive')
    const w = mount(SidebarNav)
    await flushPromises()
    const drive = w.findAll('a').filter((a) => a.text() === 'Drive')
    expect(drive).toHaveLength(1)
    expect(drive[0]?.attributes('href')).toBe('/drive')
    expect(drive[0]?.attributes('aria-current')).toBe('page')
    expect(w.text()).not.toContain('Space a')
    expect(w.find('a[href="/s/a"]').exists()).toBe(false)
    expect(w.find('button').exists()).toBe(false)
    w.unmount()
  })

  it('keeps Drive highlighted inside a space without claiming the current page', async () => {
    navigate('/s/a/docs')
    const w = mount(SidebarNav)
    const drive = w.findAll('a').find((a) => a.text() === 'Drive')
    expect(drive?.classes()).toContain('within')
    expect(drive?.attributes('aria-current')).toBeUndefined()
    w.unmount()
  })
})

const receiving = (over: Partial<ReceivingFolder> = {}): ReceivingFolder => ({
  enabled: false, space_id: '', space_name: '', path: '/', include_subfolders: false, problem: null, pending: 0, proposed: null, ...over,
})

describe('SidebarNav To sort entry', () => {
  it('is not shown while the receiving folder is off (not even greyed out)', async () => {
    vi.spyOn(spacesApi, 'getReceivingFolder').mockResolvedValue(receiving())
    await loadReceiving()
    const w = mount(SidebarNav)
    await flushPromises()
    expect(w.text()).not.toContain('To sort')
    expect(w.find('a[href="/inbox"]').exists()).toBe(false)
    expect(w.find('[aria-disabled="true"]').exists()).toBe(false)
    w.unmount()
  })

  it('is a link with the number of waiting items once it is on', async () => {
    vi.spyOn(spacesApi, 'getReceivingFolder').mockResolvedValue(receiving({ enabled: true, space_id: 'a', space_name: 'Space a', path: '/To sort', pending: 3 }))
    await loadReceiving()
    setInboxCount(3)
    navigate('/inbox')
    const w = mount(SidebarNav)
    await flushPromises()
    const link = w.find('a[href="/inbox"]')
    expect(link.exists()).toBe(true)
    expect(link.text()).toContain('To sort')
    expect(link.attributes('aria-current')).toBe('page')
    expect(link.text()).toContain('3')
    expect(link.text()).toContain('3 files to sort')
    w.unmount()
    setInboxCount(0)
  })
})