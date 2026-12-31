import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import * as sortingApi from '../api/sorting'
import type { SortingRule, SortingRulePreview } from '../api/sorting'
import * as spacesApi from '../api/spaces'
import type { Space } from '../api/types'
import { loadSpaces } from '../composables/useSpaces'
import { groupNames, joinTarget, splitTarget } from '../lib/sorting-rules'
import SortingRulesDialog from './SortingRulesDialog.vue'

beforeAll(() => {
  // jsdom has no <dialog> modal support.
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '')
  }
})

const rule = (id: string, over: Partial<SortingRule> = {}): SortingRule => ({
  id, name: `Rule ${id}`, enabled: true, mode: 'simple', kind: 'photos', contains: '', pattern: '', space_id: 's1', target: 'Photos/<year>', ...over,
})
const ok: SortingRulePreview = { problem: null, matches: 2, total: 5, examples: [{ name: 'a.jpg', path: '/Photos/2026' }], sample_path: '/Photos/2026' }

describe('targets', () => {
  it('split into a folder and a ready-made layout, and back', () => {
    for (const [target, folder, layout] of [
      ['Photos/<year>/<year>-<month>-<day>', 'Photos', 'yearFullDay'],
      ['Photos/<year>/<month>', 'Photos', 'yearMonth'],
      ['A/B/<year>', 'A/B', 'year'],
      ['<year>', '', 'year'],
      ['Admin', 'Admin', 'none'],
      ['', '', 'none'],
      ['<client>/<year>', '<client>/<year>', 'custom'],
      ['Photos/<day>', 'Photos/<day>', 'custom'],
    ] as const) {
      expect(splitTarget(target)).toEqual({ folder, layout })
      expect(joinTarget(folder, layout)).toBe(target)
    }
  })

  it('finds the named groups of a pattern', () => {
    expect(groupNames(String.raw`^(?<client>\w+)_(?P<year>\d{4})(?:x)(?<client>y)`)).toEqual(['client', 'year'])
  })
})

describe('SortingRulesDialog', () => {
  beforeEach(async () => {
    vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([{ id: 's1', name: 'Photos', read_only: false } as Space])
    await loadSpaces()
    vi.useFakeTimers()
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  async function open(rules: SortingRule[]) {
    vi.spyOn(sortingApi, 'listSortingRules').mockResolvedValue(rules)
    const save = vi.spyOn(sortingApi, 'setSortingRules').mockImplementation((r) => Promise.resolve(r))
    const w = mount(SortingRulesDialog, { attachTo: document.body })
    await flushPromises()
    return { w, save }
  }
  const settle = async () => {
    vi.advanceTimersByTime(400)
    await flushPromises()
  }

  it('changes the order, turns a rule off and deletes one', async () => {
    const { w, save } = await open([rule('1'), rule('2')])
    await w.find('[aria-label="Move Rule 2 up"]').trigger('click')
    await flushPromises()
    expect(save.mock.lastCall![0].map((r) => r.id)).toEqual(['2', '1'])
    await w.find('[aria-label="Use Rule 1"]').trigger('change')
    await flushPromises()
    expect(save.mock.lastCall![0].map((r) => r.enabled)).toEqual([true, false])
    await w.find('[aria-label="Delete Rule 2"]').trigger('click')
    await flushPromises()
    expect(save.mock.lastCall![0].map((r) => r.id)).toEqual(['1'])
    expect(w.emitted('changed')).toHaveLength(3)
    w.unmount()
  })

  it('adds a photo rule by date', async () => {
    const preview = vi.spyOn(sortingApi, 'previewSortingRule').mockResolvedValue(ok)
    const { w, save } = await open([])
    await w.find('.foot .btn-primary, footer .btn-primary').trigger('click')
    await w.find('#rule-name').setValue('Phone')
    await settle()
    expect(preview.mock.lastCall![0].target).toBe('Photos/<year>/<year>-<month>-<day>')
    expect(w.text()).toContain('Goes to /Photos/2026')
    expect(w.text()).toContain('2 of the 5 files waiting fit')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(save.mock.lastCall![0]).toEqual([expect.objectContaining({ id: '', name: 'Phone', kind: 'photos', space_id: 's1' })])
    expect(w.find('form').exists()).toBe(false)
    w.unmount()
  })

  it.each([
    ['pattern', '<year>/<year>-<month>-<day>'],
    ['pattern', 'Bills/<client>/<year>'],
    ['pattern', 'Photos/<year>/<month>'],
    ['simple', '<year>/<year>-<month>-<day>'],
    ['simple', 'Photos/<year>'],
  ] as const)('keeps the target of a %s rule that is edited: %s', async (mode, target) => {
    vi.spyOn(sortingApi, 'previewSortingRule').mockResolvedValue(ok)
    const { w, save } = await open([rule('1', { mode, target, pattern: mode === 'pattern' ? String.raw`^(?<client>\w+)` : '' })])
    await w.find('[aria-label="Edit Rule 1"]').trigger('click')
    if (mode === 'pattern') expect((w.find('#rule-folder').element as HTMLInputElement).value).toBe(target)
    await w.find('#rule-name').setValue('Renamed')
    await settle()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(save.mock.lastCall![0]).toEqual([expect.objectContaining({ name: 'Renamed', mode, target })])
    w.unmount()
  })

  it('offers the groups of a pattern as variables, and refuses to save one that is wrong', async () => {
    const preview = vi.spyOn(sortingApi, 'previewSortingRule').mockResolvedValue({ ...ok, problem: { code: 'pattern', params: { detail: 'missing closing )' }, error: '' } })
    const { w } = await open([rule('1')])
    await w.find('[aria-label="Edit Rule 1"]').trigger('click')
    await w.findAll('.modes button')[1]!.trigger('click')
    expect((w.find('#rule-folder').element as HTMLInputElement).value).toBe('Photos/<year>')
    await w.find('#rule-pattern').setValue(String.raw`^(?<client>\w+`)
    await settle()
    expect(w.text()).toContain('This pattern is not valid: missing closing )')
    expect(w.find('button[type=submit]').attributes('disabled')).toBeDefined()
    preview.mockResolvedValue(ok)
    await w.find('#rule-folder').setValue('Bills/')
    await w.findAll('.var').find((b) => b.text() === '<client>')!.trigger('click')
    await settle()
    expect(preview.mock.lastCall![0]).toMatchObject({ mode: 'pattern', target: 'Bills/<client>' })
    expect(w.find('button[type=submit]').attributes('disabled')).toBeUndefined()
    w.unmount()
  })
})
