import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as spacesApi from '../api/spaces'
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
