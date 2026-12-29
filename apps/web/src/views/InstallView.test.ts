import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import * as appApi from '../api/app'
import { setLocalePref } from '../i18n'
import InstallView from './InstallView.vue'

afterEach(() => {
  vi.restoreAllMocks()
  setLocalePref('en')
})

describe('InstallView', () => {
  it('offers the APK with its version, size and the three steps', async () => {
    vi.spyOn(appApi, 'getAndroidApp').mockResolvedValue({
      available: true,
      version: '0.4.0',
      version_code: 400,
      size: 52_428_800,
      sha256: 'a'.repeat(64),
      min_app: '0.0.0',
    })
    const w = mount(InstallView)
    await flushPromises()
    const link = w.get('a.download')
    expect(link.attributes('href')).toBe('/api/app/android/apk')
    expect(w.text()).toContain('Version 0.4.0')
    expect(w.text()).toContain('50')
    expect(w.findAll('li')).toHaveLength(3)
    w.unmount()
  })

  it('says so when there is no app', async () => {
    vi.spyOn(appApi, 'getAndroidApp').mockResolvedValue({
      available: false,
      version: null,
      version_code: null,
      size: null,
      sha256: null,
      min_app: '0.0.0',
    })
    setLocalePref('fr')
    const w = mount(InstallView)
    await flushPromises()
    expect(w.find('a.download').exists()).toBe(false)
    expect(w.text()).toContain('n’a pas d’application Android')
    w.unmount()
  })
})
