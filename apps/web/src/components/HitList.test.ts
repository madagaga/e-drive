import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { SearchHit } from '../api/types'
import HitList from './HitList.vue'

function hit(over: Partial<SearchHit> = {}): SearchHit {
  return {
    space_id: 's1',
    space_name: 'Docs',
    parent_path: '/Reports',
    node: { id: 'n1', name: 'budget.pdf', path: '/Reports/budget.pdf', kind: 'file', size: 10, mtime: '2024-01-01T00:00:00Z', favorite: false },
    ...over,
  } as SearchHit
}

describe('HitList snippets', () => {
  it('highlights the matches of a content hit and labels it', () => {
    const w = mount(HitList, {
      props: { label: 'Results', items: [hit({ match: 'content', snippet: 'the yearly \u0002budget\u0003 was approved' })] },
    })
    const snippet = w.find('.snippet')
    expect(snippet.exists()).toBe(true)
    expect(snippet.find('.in-content').text()).toBe('In content')
    expect(snippet.findAll('mark').map((m) => m.text())).toEqual(['budget'])
    expect(snippet.text()).toContain('the yearly budget was approved')
  })

  it('never turns the text of a document into markup', () => {
    const w = mount(HitList, {
      props: {
        label: 'Results',
        items: [hit({ match: 'content', snippet: '<img src=x onerror=alert(1)> \u0002<b>x</b>\u0003 <script>alert(2)</script>' })],
      },
    })
    const snippet = w.find('.snippet')
    expect(snippet.find('img').exists()).toBe(false)
    expect(snippet.find('script').exists()).toBe(false)
    expect(snippet.find('b').exists()).toBe(false)
    expect(snippet.findAll('mark').map((m) => m.text())).toEqual(['<b>x</b>'])
    expect(snippet.text()).toContain('<img src=x onerror=alert(1)>')
    expect(snippet.html()).toContain('&lt;img')
  })

  it('shows no snippet for a name hit', () => {
    const w = mount(HitList, { props: { label: 'Results', items: [hit({ match: 'name' }), hit({ match: undefined })] } })
    expect(w.find('.snippet').exists()).toBe(false)
    expect(w.find('.in-content').exists()).toBe(false)
  })
})
