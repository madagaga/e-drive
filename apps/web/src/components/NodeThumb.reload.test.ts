import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import type { MediaInfo } from '../api/types'
import NodeThumb from './NodeThumb.vue'

const media = (key: string): MediaInfo => ({ kind: 'image', mime: 'image/jpeg', has_thumb: true, thumb_key: key, thumb_status: 'done' }) as unknown as MediaInfo

it('stays visible when the listing is read again without a change, and starts over with a new thumbnail', async () => {
  const w = mount(NodeThumb, { props: { spaceId: 's1', nodeId: 'n1', media: media('k1') } })
  await w.vm.$nextTick()
  await w.find('img').trigger('load')
  expect(w.find('img').classes()).toContain('on')
  await w.setProps({ media: media('k1') })
  expect(w.find('img').classes()).toContain('on')
  await w.setProps({ media: media('k2') })
  expect(w.find('img').classes()).not.toContain('on')
  expect(w.find('img').attributes('src')).toContain('k2')
})
