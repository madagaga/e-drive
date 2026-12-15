import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi, type MockInstance } from 'vitest'
import * as clientApi from '../api/client'
import * as duplicatesApi from '../api/duplicates'
import * as importsApi from '../api/imports'
import * as notificationsApi from '../api/notifications'
import * as photosApi from '../api/photos'
import * as spacesApi from '../api/spaces'
import type { MediaDetail } from '../api/types'
import AppShell from '../components/AppShell.vue'
import AlbumApplyDialog from '../components/AlbumApplyDialog.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import Lightbox from '../components/Lightbox.vue'
import NameDialog from '../components/NameDialog.vue'
import NotificationBell from '../components/NotificationBell.vue'
import PhotoTile from '../components/PhotoTile.vue'
import ToastHost from '../components/ToastHost.vue'
import { dismissToast, holdToasts, pushToast, releaseToasts, useToasts } from '../composables/useToasts'
import { clearLightboxContext, lightboxClosedByUrl, openLightbox, setLightboxContext } from '../composables/useLightbox'
import { refreshNotifications } from '../composables/useNotifications'
import type { LightboxItem } from '../lib/lightbox'
import { navigate } from '../router/useRoute'
import ImportView from '../views/ImportView.vue'
import LoginView from '../views/LoginView.vue'
import SettingsView from '../views/SettingsView.vue'
import { describeViolations, runAxe } from './axe'

// Automated accessibility checks (axe-core) on a representative set of screens.
// Contrast cannot be computed in jsdom: see tokens.test.ts.

beforeAll(() => {
  // axe measures text with a canvas to spot icon ligatures; jsdom has none.
  HTMLCanvasElement.prototype.getContext = (() => ({ font: '', measureText: () => ({ width: 1 }) })) as unknown as HTMLCanvasElement['getContext']
  // jsdom has no <dialog> modal support.
  const proto = HTMLDialogElement.prototype as unknown as { showModal?: () => void; close?: () => void }
  proto.showModal = function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  proto.close = function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

let wrapper: VueWrapper | null = null
afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

async function expectNoViolations(opts: Parameters<typeof runAxe>[0] = {}): Promise<void> {
  const results = await runAxe(opts)
  expect(results.violations, describeViolations(results)).toEqual([])
}

describe('harness', () => {
  it('reports real violations', async () => {
    document.body.innerHTML = '<button><svg></svg></button><img src="x.png">'
    const ids = (await runAxe({ disable: ['region'] })).violations.map((v) => v.id)
    expect(ids).toEqual(expect.arrayContaining(['button-name', 'image-alt']))
  })
})

describe('app shell', () => {
  beforeEach(() => {
    vi.spyOn(clientApi, 'getVersion').mockResolvedValue({ version: '1.0.0' } as Awaited<ReturnType<typeof clientApi.getVersion>>)
  })

  it('has landmarks, a skip link and accessible controls', async () => {
    wrapper = mount(AppShell, { attachTo: document.body, slots: { default: '<h1>Page title</h1>' } })
    await flushPromises()
    expect(document.querySelectorAll('main')).toHaveLength(1)
    expect(document.querySelector('a.skip')?.getAttribute('href')).toBe('#main')
    expect(document.querySelectorAll('nav').length).toBeGreaterThanOrEqual(1)
    await expectNoViolations()
  })
})

describe('login', () => {
  it('password step', async () => {
    wrapper = mount(LoginView, { attachTo: document.body })
    await flushPromises()
    await expectNoViolations()
  })
})

describe('dialogs', () => {
  it('apply album dialog, folder step', async () => {
    vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([{ id: 's1', name: 'Photos', status: 'active', read_only: false } as never])
    vi.spyOn(spacesApi, 'listNodes').mockResolvedValue({ items: [{ id: 'f1', name: 'Trips', path: '/Trips', kind: 'folder' } as never] } as never)
    wrapper = mount(AlbumApplyDialog, { attachTo: document.body, props: { albumId: 'a1', albumName: 'Summer' } })
    await flushPromises()
    await expectNoViolations({ disable: ['region'] })
  })

  it('confirm dialog', async () => {
    wrapper = mount(ConfirmDialog, {
      attachTo: document.body,
      props: { title: 'Delete forever?', confirm: 'Delete', action: () => Promise.resolve() },
      slots: { default: '<p>This cannot be undone.</p>' },
    })
    await flushPromises()
    const dlg = document.querySelector('dialog')!
    expect(dlg.getAttribute('aria-labelledby')).toBeTruthy()
    expect(document.getElementById(dlg.getAttribute('aria-labelledby')!)?.textContent).toBe('Delete forever?')
    await expectNoViolations({ disable: ['region'] })
  })

  it('name dialog with an error', async () => {
    wrapper = mount(NameDialog, {
      attachTo: document.body,
      props: { title: 'Rename', label: 'Name', confirm: 'Rename', initial: 'a.txt', action: () => Promise.reject(new Error('Name taken')) },
    })
    await flushPromises()
    await wrapper.find('input').setValue('b.txt')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    const input = document.querySelector('input')!
    expect(input.getAttribute('aria-invalid')).toBe('true')
    expect(document.getElementById(input.getAttribute('aria-describedby')!)).not.toBeNull()
    await expectNoViolations({ disable: ['region'] })
  })
})

describe('notification bell', () => {
  it('open panel with items', async () => {
    vi.spyOn(notificationsApi, 'listNotifications').mockResolvedValue({
      items: [
        { id: 2, kind: 'import.done', severity: 'info', title: 'Import finished', body: '12 files', link: '/import', created_at: new Date().toISOString(), read_at: null },
        { id: 1, kind: 'backup.failed', severity: 'error', title: 'Backup failed', body: '', link: '', created_at: new Date().toISOString(), read_at: new Date().toISOString() },
      ],
      unread: 1,
      next_before: null,
    } as Awaited<ReturnType<typeof notificationsApi.listNotifications>>)
    await refreshNotifications()
    wrapper = mount(NotificationBell, { attachTo: document.body })
    await wrapper.find('button.trigger').trigger('click')
    await flushPromises()
    expect(document.querySelector('[role="dialog"]')).not.toBeNull()
    await expectNoViolations({ disable: ['region'] })
  })
})

describe('import wizard', () => {
  it('source step', async () => {
    vi.spyOn(importsApi, 'getImports').mockResolvedValue({
      settings: { import_dir: '/import', writable: true, allow_http: false, max_download: 1 << 30, max_upload: 1 << 30, drive_available: false },
      running: null,
      jobs: [],
    })
    vi.spyOn(spacesApi, 'listSpaces').mockResolvedValue([])
    wrapper = mount(ImportView, { attachTo: document.body })
    await flushPromises()
    await expectNoViolations({ disable: ['region'] })
    await wrapper.find('button.btn-primary').trigger('click')
    await flushPromises()
    expect(document.querySelector('ol')).not.toBeNull()
    await expectNoViolations({ disable: ['region'] })
  })
})

describe('settings', () => {
  it('appearance tab', async () => {
    wrapper = mount(SettingsView, { attachTo: document.body, props: { tab: 'appearance' } })
    await flushPromises()
    expect(document.querySelectorAll('h1')).toHaveLength(1)
    await expectNoViolations({ disable: ['region'] })
  })
})

describe('settings archive tab', () => {
  it('lists archived pictures and hidden files under one h1', async () => {
    vi.spyOn(photosApi, 'listPhotos').mockResolvedValue({ items: [], next_cursor: null } as unknown as Awaited<ReturnType<typeof photosApi.listPhotos>>)
    vi.spyOn(duplicatesApi, 'listHidden').mockResolvedValue([])
    wrapper = mount(SettingsView, { attachTo: document.body, props: { tab: 'archive' } })
    await flushPromises()
    expect(document.querySelectorAll('h1')).toHaveLength(1)
    expect(document.querySelectorAll('h2')).toHaveLength(2)
    expect(document.body.textContent).toContain('Nothing archived')
    expect(document.body.textContent).toContain('Nothing is hidden')
    await expectNoViolations({ disable: ['region'] })
  })

  it('is no longer an entry of the sidebar', async () => {
    wrapper = mount(AppShell, { attachTo: document.body })
    await flushPromises()
    const hrefs = [...document.querySelectorAll('nav a')].map((a) => a.getAttribute('href'))
    expect(hrefs).not.toContain('/archive')
    expect(hrefs).not.toContain('/hidden')
    expect(hrefs).not.toContain('/settings/archive')
  })
})

describe('toasts', () => {
  afterEach(() => {
    vi.useRealTimers()
    for (const t of [...useToasts().toasts.value]) dismissToast(t.id)
  })

  it('live region with an action', async () => {
    pushToast('Moved to trash', { action: { label: 'Undo', run: () => {} } })
    pushToast('Upload failed', { kind: 'error' })
    wrapper = mount(ToastHost, { attachTo: document.body })
    await flushPromises()
    expect(document.querySelector('[aria-live="polite"]')).not.toBeNull()
    await expectNoViolations({ disable: ['region'] })
  })

  it('does not dismiss while held, then dismisses', () => {
    vi.useFakeTimers()
    pushToast('Saved')
    holdToasts()
    vi.advanceTimersByTime(60_000)
    expect(useToasts().toasts.value).toHaveLength(1)
    releaseToasts()
    vi.advanceTimersByTime(5001)
    expect(useToasts().toasts.value).toHaveLength(0)
  })
})

describe('photo tile', () => {
  it('has no nested interactive controls', async () => {
    wrapper = mount(PhotoTile, {
      attachTo: document.body,
      props: {
        item: { space_id: 's1', id: 'n1', name: 'IMG_1.jpg', path: '/IMG_1.jpg', kind: 'image', mime: 'image/jpeg', taken_at: '2026-12-07T10:00:00Z', taken_source: 'exif', width: 400, height: 300, duration_ms: null, has_thumb: false, thumb_status: 'pending', thumb_key: null, rotation: 0, favorite: true },
        x: 0,
        w: 200,
        h: 150,
        selected: false,
        selecting: false,
      },
    })
    await flushPromises()
    await expectNoViolations({ disable: ['region'] })
  })
})

describe('lightbox', () => {
  const item = (i: number): LightboxItem => ({
    space_id: 's1',
    id: `n${i}`,
    name: `photo${i}.jpg`,
    path: `/photo${i}.jpg`,
    kind: 'image',
    mime: 'image/jpeg',
    taken_at: new Date(2026, 11, 7, 12 - i).toISOString(),
    width: 800,
    height: 600,
    duration_ms: null,
    has_thumb: true,
    thumb_key: `k${i}`,
    thumb_status: 'done',
    favorite: false,
    rotation: 0,
  })
  let token: symbol
  let getMediaDetail: MockInstance
  beforeEach(() => {
    lightboxClosedByUrl()
    getMediaDetail = vi.spyOn(spacesApi, 'getMediaDetail').mockResolvedValue({
      kind: 'image',
      mime: 'image/jpeg',
      taken_at: new Date(2026, 11, 7, 11).toISOString(),
      taken_source: 'exif',
      width: 800,
      height: 600,
      duration_ms: null,
      has_thumb: true,
      thumb_status: 'done',
      thumb_key: 'k1',
      rotation: 0,
      id: 'n1',
      space_id: 's1',
      space_name: 'Photos',
      name: 'photo1.jpg',
      path: '/photo1.jpg',
      folder_path: '/',
      size: 1024,
      mtime: '2026-12-07T00:00:00Z',
      camera_make: null,
      camera_model: null,
      favorite: false,
      albums: [],
    } as unknown as MediaDetail)
    token = setLightboxContext({ items: [item(0), item(1), item(2)], onChange: () => {} })
    navigate('/photos')
  })
  afterEach(() => {
    clearLightboxContext(token)
    navigate('/photos')
    getMediaDetail.mockRestore()
  })

  it('open viewer', async () => {
    wrapper = mount(Lightbox, { attachTo: document.body })
    openLightbox({ space_id: 's1', id: 'n1' })
    await flushPromises()
    expect(document.querySelector('[role="dialog"][aria-modal="true"]')).not.toBeNull()
    await expectNoViolations({ disable: ['region'] })
  })
})
