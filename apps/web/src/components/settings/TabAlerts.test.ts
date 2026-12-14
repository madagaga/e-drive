import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { Alert } from '../../api/settings'
import TabAlerts from './TabAlerts.vue'

const alert = (over: Partial<Alert>): Alert => ({ id: 'x', severity: 'warning', code: '', params: {}, message: 'English text', tab: 'storage', ...over })

describe('TabAlerts', () => {
  it('shows only the alerts of its tab, translated when the code is known', () => {
    const w = mount(TabAlerts, {
      props: {
        tab: 'storage',
        alerts: [
          alert({ id: '1', code: 'disk.full', params: { percent: 90, space: 'Docs' }, message: 'fallback' }),
          alert({ id: '2', tab: 'security', message: 'Other tab' }),
          alert({ id: '3', code: 'unknown.code', message: 'Server English' }),
        ],
      },
    })
    const items = w.findAll('li').map((l) => l.text())
    expect(items).toHaveLength(2)
    expect(items[0]).toContain('Docs')
    expect(items[0]).not.toContain('fallback')
    expect(items[1]).toBe('Server English')
  })

  it('renders nothing without a matching alert', () => {
    const w = mount(TabAlerts, { props: { tab: 'backup', alerts: [alert({})] } })
    expect(w.find('ul').exists()).toBe(false)
  })
})
