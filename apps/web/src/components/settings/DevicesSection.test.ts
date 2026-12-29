import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import * as appApi from '../../api/app'
import * as devicesApi from '../../api/devices'
import DevicesSection from './DevicesSection.vue'

afterEach(() => vi.restoreAllMocks())

function app(available: boolean) {
  return {
    available,
    version: available ? '0.4.0' : null,
    version_code: available ? 400 : null,
    size: available ? 1000 : null,
    sha256: available ? 'a'.repeat(64) : null,
    min_app: '0.0.0',
  }
}

async function render(available: boolean) {
  vi.spyOn(devicesApi, 'listDevices').mockResolvedValue([])
  vi.spyOn(appApi, 'getAndroidApp').mockResolvedValue(app(available))
  const w = mount(DevicesSection, { global: { stubs: { InstallAppDialog: true } } })
  await flushPromises()
  return w
}

describe('DevicesSection', () => {
  it('offers to install the app when the instance has one', async () => {
    const w = await render(true)
    const button = w.findAll('button').find((b) => b.text() === 'Install the Android app')
    expect(button).toBeDefined()
    await button!.trigger('click')
    expect(w.find('install-app-dialog-stub').exists()).toBe(true)
    w.unmount()
  })

  it('does not offer it otherwise', async () => {
    const w = await render(false)
    expect(w.text()).not.toContain('Install the Android app')
    expect(w.text()).toContain('Add a phone')
    w.unmount()
  })
})
