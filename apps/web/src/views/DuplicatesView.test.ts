import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import * as api from '../api/duplicates'
import type { DuplicateGroup, DuplicateMember } from '../api/duplicates'
import * as spacesApi from '../api/spaces'
import { fireIntersection, installIntersectionObserver, removeIntersectionObserver } from '../test/intersectionObserver'
import DuplicatesView from './DuplicatesView.vue'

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

function member(i: number): DuplicateMember {
  return {
    space_id: 's1', space_name: 'Photos', id: `m${i}`, name: `img-${i}.jpg`, path: `/img-${i}.jpg`, size: 1000, mtime: '2026-01-01T00:00:00Z',
    width: 100, height: 100, taken_at: null, camera: null, has_gps: false, media: null, favorite: false, albums: 0,
    suggested: i === 0, reason: null,
  }
}

function group(kind: 'exact' | 'similar', n: number): DuplicateGroup {
  return {
    id: `${kind}-1`, kind, class: 'photos', size: kind === 'exact' ? 1000 : 0, reclaimable_bytes: 1000 * (n - 1),
    similarity: kind === 'similar' ? 54 : null, suggested_id: 'm0', members: Array.from({ length: n }, (_, i) => member(i)),
  }
}

function setup(g: DuplicateGroup) {
  vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([])
  vi.spyOn(api, 'getDuplicatesSummary').mockResolvedValue({
    groups: 1, exact_groups: g.kind === 'exact' ? 1 : 0, similar_groups: g.kind === 'similar' ? 1 : 0, reclaimable_bytes: 0, similar_bytes: 0,
    pending_fingerprints: 0, working: false, updated_at: null,
  })
  vi.spyOn(api, 'listDuplicates').mockResolvedValue({ items: [g], next_cursor: null, total: 1 })
  const keep = vi.spyOn(api, 'keepDuplicates').mockResolvedValue({ trashed: [], failed: [] } as unknown as api.KeepResult)
  return keep
}

async function open(g: DuplicateGroup) {
  const keep = setup(g)
  const w = mount(DuplicatesView, { attachTo: document.body })
  await flushPromises()
  if (g.kind === 'similar') {
    const tab = w.findAll('[role=tab]')[1]!
    await tab.trigger('click')
    await flushPromises()
  }
  return { w, keep }
}

const trashButton = (w: ReturnType<typeof mount>) => w.findAll('button.btn-primary').find((b) => /trash/i.test(b.text()))!

describe('DuplicatesView', () => {
  beforeEach(() => document.body.replaceChildren())
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('renders a bounded number of cards for a group of 1500 and loads the next 24 as the end is scrolled into view', async () => {
    installIntersectionObserver()
    const { w } = await open(group('exact', 1500))
    expect(w.findAll('.card')).toHaveLength(24)
    expect(w.find('.cards [role=status]').text()).toContain('24 of 1500')
    expect(w.find('.cards button.btn').exists()).toBe(false)
    fireIntersection(true)
    await flushPromises()
    expect(w.findAll('.card')).toHaveLength(48)
    // The title still counts every member.
    expect(w.find('h2').text()).toContain('1500')
    w.unmount()
  })

  it('offers a Show more button when the browser has no IntersectionObserver', async () => {
    removeIntersectionObserver()
    const { w } = await open(group('exact', 1500))
    expect(w.findAll('.card')).toHaveLength(24)
    await w.find('.cards button.btn').trigger('click')
    expect(w.findAll('.card')).toHaveLength(48)
    w.unmount()
  })

  it('has nothing to load for a small group', async () => {
    installIntersectionObserver()
    const { w } = await open(group('exact', 5))
    expect(w.findAll('.card')).toHaveLength(5)
    expect(w.find('.cards .infinite').exists()).toBe(false)
    w.unmount()
  })
  it('trashes a small exact group without asking', async () => {
    const { w, keep } = await open(group('exact', 3))
    await trashButton(w).trigger('click')
    await flushPromises()
    expect(document.querySelector('dialog')).toBeNull()
    expect(keep).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('asks before trashing more than 10 files of an exact group', async () => {
    const { w, keep } = await open(group('exact', 12))
    await trashButton(w).trigger('click')
    const dlg = document.querySelector('dialog')!
    expect(dlg.textContent).toContain('Send 11 files to the trash?')
    expect(dlg.textContent).toContain('restore')
    expect(keep).not.toHaveBeenCalled()
    w.unmount()
  })

  it('always asks for a similar group, and says the pictures are not identical', async () => {
    const { w, keep } = await open(group('similar', 3))
    await trashButton(w).trigger('click')
    const dlg = document.querySelector('dialog')!
    expect(dlg.textContent).toContain('similar, not identical')
    expect(keep).not.toHaveBeenCalled()
    const confirm = [...dlg.querySelectorAll('button')].find((b) => /Move 2 files/.test(b.textContent ?? ''))!
    confirm.click()
    await flushPromises()
    expect(keep).toHaveBeenCalledTimes(1)
    w.unmount()
  })
})
