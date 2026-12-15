import { describe, expect, it } from 'vitest'
import { canFlagHidden, hideAction, isDotName } from './hidden'

describe('hidden', () => {
  it('derives dotfiles from the name', () => {
    expect(isDotName('.env')).toBe(true)
    expect(isDotName('.git')).toBe(true)
    expect(isDotName('a.b')).toBe(false)
    expect(isDotName('')).toBe(false)
    expect(canFlagHidden({ name: '.env' })).toBe(false)
  })

  it('offers Hide when something visible is selected', () => {
    expect(hideAction([{ name: 'a.txt' }])).toBe('hide')
    expect(hideAction([{ name: 'a.txt', hidden: true }, { name: 'b.txt' }])).toBe('hide')
  })

  it('offers Unhide when everything that can be flagged is hidden', () => {
    expect(hideAction([{ name: 'a.txt', hidden: true }])).toBe('unhide')
    expect(hideAction([{ name: 'a.txt', hidden: true }, { name: '.env', hidden: true }])).toBe('unhide')
  })

  it('offers nothing for dotfiles only', () => {
    expect(hideAction([{ name: '.env', hidden: true }])).toBeNull()
    expect(hideAction([])).toBeNull()
  })
})
