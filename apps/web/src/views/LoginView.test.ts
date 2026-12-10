import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import LoginView from './LoginView.vue'

vi.mock('../api/auth', () => ({ login: vi.fn().mockResolvedValue(undefined) }))

let wrapper: ReturnType<typeof mount> | undefined
afterEach(() => wrapper?.unmount())

describe('LoginView autofill', () => {
  it('uses one real form with username and current-password fields', () => {
    wrapper = mount(LoginView, { attachTo: document.body })
    expect(wrapper.findAll('form')).toHaveLength(1)
    const user = wrapper.find('input[autocomplete="username"]')
    expect(user.exists()).toBe(true)
    expect(user.attributes('name')).toBe('username')
    const pw = wrapper.find('#pw')
    expect(pw.attributes('autocomplete')).toBe('current-password')
    expect(pw.attributes('name')).toBe('password')
  })

  it('keeps the same form, username and password in the DOM on the code step', async () => {
    wrapper = mount(LoginView, { attachTo: document.body })
    const form = wrapper.find('form').element
    await wrapper.find('#pw').setValue('correct horse battery')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('form').element).toBe(form)
    expect((wrapper.find('#pw').element as HTMLInputElement).value).toBe('correct horse battery')
    expect(wrapper.find('input[autocomplete="username"]').exists()).toBe(true)
    expect(wrapper.find('input[autocomplete="one-time-code"]').exists()).toBe(true)
  })
})
