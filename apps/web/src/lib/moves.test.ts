import { afterEach, describe, expect, it } from 'vitest'
import { setLocalePref } from '../i18n'
import { isMoveFinished, moveErrorText, moveSucceeded } from './moves'

afterEach(() => setLocalePref('en'))

describe('move jobs', () => {
  it('knows when a job is over', () => {
    expect(['queued', 'running'].map((state) => isMoveFinished({ state } as never))).toEqual([false, false])
    expect(['done', 'failed', 'canceled'].map((state) => isMoveFinished({ state } as never))).toEqual([true, true, true])
  })

  it('succeeds only when nothing stayed behind', () => {
    expect(moveSucceeded({ state: 'done', failed: 0 })).toBe(true)
    expect(moveSucceeded({ state: 'done', failed: 2 })).toBe(false)
    expect(moveSucceeded({ state: 'failed', failed: 0 })).toBe(false)
  })

  it('translates the cause and falls back to the server text', () => {
    const j = { error: '2 files could not be moved', error_code: 'move.someFailed', error_params: { count: 2 } }
    expect(moveErrorText(j)).toBe('2 files could not be moved and stay where they were.')
    setLocalePref('fr')
    expect(moveErrorText(j)).toBe('2 fichiers n’ont pas pu être déplacés et restent où ils étaient.')
    expect(moveErrorText({ error: 'boom', error_code: 'move.unknown', error_params: {} })).toBe('boom')
    expect(moveErrorText({ error: 'boom' })).toBe('boom')
    expect(moveErrorText({})).toBe('')
  })
})
