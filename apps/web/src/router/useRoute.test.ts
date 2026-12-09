import { beforeEach, describe, expect, it } from 'vitest'
import { navigate, onLinkClick, useRoute } from './useRoute'

describe('useRoute', () => {
  beforeEach(() => {
    navigate('/', { replace: true })
  })

  it('exposes the current path', () => {
    expect(useRoute().path.value).toBe('/')
  })

  it('navigate updates the path and history', () => {
    const { path } = useRoute()
    navigate('/photos')
    expect(path.value).toBe('/photos')
    expect(window.location.pathname).toBe('/photos')
  })

  it('navigate with replace does not create a history entry', () => {
    const before = window.history.length
    navigate('/photos', { replace: true })
    expect(window.history.length).toBe(before)
    expect(useRoute().path.value).toBe('/photos')
  })

  it('reacts to popstate', () => {
    const { path } = useRoute()
    window.history.pushState(null, '', '/photos')
    window.dispatchEvent(new PopStateEvent('popstate'))
    expect(path.value).toBe('/photos')
    window.history.pushState(null, '', '/')
    window.dispatchEvent(new PopStateEvent('popstate'))
    expect(path.value).toBe('/')
  })

  it('onLinkClick intercepts a plain click but not Ctrl+click', () => {
    const plain = new MouseEvent('click', { button: 0, cancelable: true })
    onLinkClick(plain, '/photos')
    expect(plain.defaultPrevented).toBe(true)
    expect(useRoute().path.value).toBe('/photos')

    navigate('/', { replace: true })
    const ctrl = new MouseEvent('click', { button: 0, ctrlKey: true, cancelable: true })
    onLinkClick(ctrl, '/photos')
    expect(ctrl.defaultPrevented).toBe(false)
    expect(useRoute().path.value).toBe('/')
  })
})
