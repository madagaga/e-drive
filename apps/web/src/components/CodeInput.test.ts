import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import CodeInput from './CodeInput.vue'

const code = ref('')
const Host = defineComponent({
  render() {
    return h(CodeInput, {
      modelValue: code.value,
      'onUpdate:modelValue': (v: string) => {
        code.value = v
      },
    })
  },
})

let wrapper: ReturnType<typeof mount> | undefined
afterEach(() => {
  wrapper?.unmount()
  code.value = ''
})

describe('CodeInput autofill', () => {
  it('marks the first box as a one-time code and numeric', () => {
    wrapper = mount(Host, { attachTo: document.body })
    const boxes = wrapper.findAll('input')
    expect(boxes).toHaveLength(6)
    expect(boxes[0]?.attributes('autocomplete')).toBe('one-time-code')
    for (const b of boxes) expect(b.attributes('inputmode')).toBe('numeric')
  })

  it('spreads an autofilled full code across the boxes', async () => {
    wrapper = mount(Host, { attachTo: document.body })
    const first = wrapper.findAll('input')[0]!
    await first.setValue('123456')
    const values = wrapper.findAll('input').map((b) => (b.element as HTMLInputElement).value)
    expect(values).toEqual(['1', '2', '3', '4', '5', '6'])
    expect(code.value).toBe('123456')
  })

  it('ignores non-digits in an autofilled code', async () => {
    wrapper = mount(Host, { attachTo: document.body })
    await wrapper.findAll('input')[0]!.setValue('12 34-56')
    expect(code.value).toBe('123456')
  })
})
