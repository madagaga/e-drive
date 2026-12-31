import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import * as spacesApi from '../api/spaces'
import type { FsNode, InboxItem } from '../api/types'
import SortOneByOne from './SortOneByOne.vue'

beforeAll(() => {
  // jsdom has no <dialog> modal support.
  HTMLDialogElement.prototype.showModal = function () {
    this.setAttribute('open', '')
  }
})

const suggestion = (spaceId = 's1') => ({
  space_id: spaceId, space_name: spaceId === 's1' ? 'Docs' : 'Photos', path: '/Bills', new_folder: false, reason: 'r', reason_code: 'folderName', reason_params: { folder: 'Bills' },
})
const entry = (name: string, over: Partial<InboxItem> = {}): InboxItem => ({
  space_id: 's1', space_name: 'Docs', read_only: false, children: 0, added_at: '2026-06-10T11:55:00Z', suggestion: suggestion(),
  node: { id: `id-${name}`, name, path: `/To sort/${name}`, kind: 'file', size: 10, mtime: '2026-06-10T11:00:00Z', favorite: false },
  ...over,
})

let accept: MockInstance<typeof spacesApi.acceptInboxItem>
let trash: MockInstance<typeof spacesApi.trashNode>
let dismiss: MockInstance<typeof spacesApi.dismissInboxItem>
beforeEach(() => {
  accept = vi.spyOn(spacesApi, 'acceptInboxItem').mockResolvedValue({ node: {} as FsNode, job: null } as never)
  trash = vi.spyOn(spacesApi, 'trashNode').mockResolvedValue({ id: 'trash-1' } as never)
  dismiss = vi.spyOn(spacesApi, 'dismissInboxItem').mockResolvedValue(undefined)
})
afterEach(() => {
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

async function open(...items: InboxItem[]) {
  const w = mount(SortOneByOne, { props: { items }, attachTo: document.body })
  await flushPromises()
  const press = async (key: string, over: KeyboardEventInit = {}) => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...over }))
    await flushPromises()
  }
  const click = async (text: string) => {
    await w.findAll('button').find((b) => b.text().includes(text))!.trigger('click')
    await flushPromises()
  }
  return { w, press, click, name: () => w.find('.stage .name').text() }
}

describe('SortOneByOne', () => {
  it('goes from one file to the next with the keyboard, and sums up', async () => {
    const { w, press, name } = await open(entry('a.pdf'), entry('b.pdf'), entry('c.pdf'))
    expect(name()).toBe('a.pdf')
    await press('Enter')
    expect(accept).toHaveBeenCalledWith('s1', 'id-a.pdf')
    expect(name()).toBe('b.pdf')
    await press('Delete')
    expect(trash).toHaveBeenCalledWith('s1', '/To sort/b.pdf')
    expect(name()).toBe('c.pdf')
    await press('ArrowRight')
    expect(w.find('.summary').text()).toMatch(/1 sorted.*1 deleted.*1 skipped/)
    await w.findAll('button').find((b) => b.text() === 'Go through the skipped ones')!.trigger('click')
    expect(name()).toBe('c.pdf')
    w.unmount()
  })

  it('does not decide for the next files while a key is held down, nor from a button that kept the focus', async () => {
    const { w, press, click, name } = await open(entry('a.pdf'), entry('b.pdf'), entry('c.pdf'))
    await click('Delete')
    expect(document.activeElement).toBe(w.find('.stage').element)
    await press('Delete', { repeat: true })
    await press('Enter', { repeat: true })
    expect(trash).toHaveBeenCalledTimes(1)
    expect(accept).not.toHaveBeenCalled()
    expect(name()).toBe('b.pdf')
    w.unmount()
  })

  it('undoes the last decision and comes back to the file', async () => {
    const restore = vi.spyOn(spacesApi, 'restoreTrashItem').mockResolvedValue({} as never)
    const back = vi.spyOn(spacesApi, 'undoInboxItem').mockResolvedValue({} as never)
    const { w, press, click, name } = await open(entry('a.pdf'), entry('b.pdf'), entry('c.pdf'))
    await press('Delete')
    await click('Leave it here')
    expect(dismiss).toHaveBeenCalledWith('s1', 'id-b.pdf')
    await press('z', { ctrlKey: true })
    expect(back).toHaveBeenCalledWith('s1', 'id-b.pdf')
    expect(name()).toBe('b.pdf')
    await press('z', { ctrlKey: true })
    expect(restore).toHaveBeenCalledWith('s1', 'trash-1')
    expect(name()).toBe('a.pdf')
    w.unmount()
  })

  it('offers no undo for a move to another space', async () => {
    accept.mockResolvedValue({ node: null, job: { id: 'j', state: 'done', files: 1, failed: 0 } } as never)
    const { w, press } = await open(entry('a.pdf', { suggestion: suggestion('s2') }), entry('b.pdf'))
    await press('Enter')
    expect(w.find('.undo').attributes('disabled')).toBeDefined()
    await press('ArrowLeft')
    expect(w.text()).toContain('Moving to Photos')
    w.unmount()
  })

  it('gives a refused file back, and says why before leaving', async () => {
    let refuse: (e: Error) => void = () => {}
    trash.mockReturnValue(new Promise((_, reject) => (refuse = reject)) as never)
    const { w, press, click } = await open(entry('a.pdf'))
    await press('Delete')
    await click('Back to the list')
    expect(w.emitted('close')).toBeUndefined()
    refuse(new Error('disk full'))
    await flushPromises()
    expect(w.emitted('close')).toBeUndefined()
    expect(w.find('[role=alert]').text()).toContain('a.pdf')
    expect(w.find('.summary').text()).toContain('1 skipped')
    await click('Back to the list')
    expect(w.emitted('close')).toHaveLength(1)
    w.unmount()
  })

  it('only lets a read-only file be left where it is', async () => {
    const { w, press } = await open(entry('a.pdf', { read_only: true }))
    await press('Delete')
    await press('Enter')
    expect(trash).not.toHaveBeenCalled()
    expect(accept).not.toHaveBeenCalled()
    expect(w.findAll('.main button').map((b) => b.text())).toEqual(['Leave it here'])
    w.unmount()
  })
})
