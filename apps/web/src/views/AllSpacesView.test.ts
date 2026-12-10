import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as spacesApi from '../api/spaces'
import type { Space } from '../api/types'
import { loadSpaces } from '../composables/useSpaces'
import { navigate } from '../router/useRoute'
import { runAxe, describeViolations } from '../a11y/axe'
import AllSpacesView from './AllSpacesView.vue'

function space(id: string, over: Partial<Space> = {}): Space {
  return {
    id,
    name: `Space ${id}`,
    driver: 'local',
    root: `/data/${id}`,
    layout: 'native',
    read_only: false,
    read_only_reason: null,
    status: 'active',
    last_scan_at: null,
    scan_interval: '1h',
    created_at: '2026-01-01T00:00:00Z',
    ...over,
  }
}

async function render(spaces: Space[]) {
  vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue(spaces)
  await loadSpaces()
  const w = mount(AllSpacesView)
  await flushPromises()
  return w
}

beforeEach(() => navigate('/drive'))
afterEach(() => vi.restoreAllMocks())

describe('AllSpacesView', () => {
  it('lists every space as a link to its root, under one h1', async () => {
    const w = await render([
      space('a'),
      space('b', { status: 'offline' }),
      space('c', { read_only: true, read_only_reason: 'user' }),
    ])
    expect(w.findAll('h1')).toHaveLength(1)
    const items = w.findAll('ul[aria-label] > li a')
    expect(items.map((a) => a.attributes('href'))).toEqual(['/s/a', '/s/b', '/s/c'])
    expect(items[0]?.text()).toContain('Space a')
    expect(items[1]?.text()).toContain('offline')
    expect(items[2]?.text()).toContain('Read-only')
    expect(w.text()).toContain('Open a space to upload.')
    expect(window.location.pathname).toBe('/drive')
    w.unmount()
  })

  it('has no axe violations', async () => {
    const w = await render([space('a'), space('b', { status: 'offline' })])
    document.body.appendChild(w.element)
    const results = await runAxe({ disable: ['region', 'color-contrast'] })
    expect(results.violations, describeViolations(results)).toEqual([])
    w.unmount()
  })

  it('goes straight into the only space', async () => {
    const w = await render([space('only')])
    expect(window.location.pathname).toBe('/s/only')
    w.unmount()
  })

  it('points to Settings > Spaces when there is no space', async () => {
    const w = await render([])
    const link = w.find('a[href="/settings/spaces"]')
    expect(link.exists()).toBe(true)
    expect(w.find('ul').exists()).toBe(false)
    expect(window.location.pathname).toBe('/drive')
    w.unmount()
  })

  it('"/" lands on the combined root', async () => {
    navigate('/')
    const { default: HomeView } = await import('./HomeView.vue')
    const w = mount(HomeView)
    await flushPromises()
    expect(window.location.pathname).toBe('/drive')
    w.unmount()
  })
})
