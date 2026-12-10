import { afterEach, describe, expect, it, vi } from 'vitest'
import * as albumsApi from '../api/albums'
import type { AlbumApplyJob, AlbumApplyState } from '../api/types'
import { destinationPath, folderPathOf, jobFraction, newFolderNameProblem, waitForApply } from './albumApply'

function job(over: Partial<AlbumApplyJob> = {}): AlbumApplyJob {
  return {
    id: 'j',
    space_id: 's',
    path: 'Dest',
    status: 'running',
    total: 4,
    done: 0,
    moved: 0,
    skipped: 0,
    failed: 0,
    errors: [],
    started_at: '2026-01-01T00:00:00Z',
    finished_at: null,
    ...over,
  }
}

describe('destinationPath', () => {
  it('has no leading slash and joins the new folder to the one being browsed', () => {
    expect(destinationPath('/', '')).toBe('')
    expect(destinationPath('/', '  Trips 2024 ')).toBe('Trips 2024')
    expect(destinationPath('/Photos/2024', '')).toBe('Photos/2024')
    expect(destinationPath('/Photos', 'Best')).toBe('Photos/Best')
  })
})

describe('newFolderNameProblem', () => {
  it('accepts a plain or empty name and names the problems', () => {
    expect(newFolderNameProblem('')).toBeNull()
    expect(newFolderNameProblem('Summer')).toBeNull()
    expect(newFolderNameProblem('a/b')).toBe('slash')
    expect(newFolderNameProblem('a\\b')).toBe('slash')
    expect(newFolderNameProblem('..')).toBe('dots')
    expect(newFolderNameProblem('a\u0001')).toBe('control')
  })
})

describe('folderPathOf / jobFraction', () => {
  it('prefixes the path and computes the share done', () => {
    expect(folderPathOf('Dest/Sub')).toBe('/Dest/Sub')
    expect(folderPathOf('')).toBe('/')
    expect(jobFraction({ total: 0, done: 0 })).toBe(1)
    expect(jobFraction({ total: 4, done: 1 })).toBe(0.25)
  })
})

describe('waitForApply', () => {
  afterEach(() => vi.restoreAllMocks())

  it('reports the progress until the job is done', async () => {
    const states: AlbumApplyState[] = [
      { job: job({ done: 1 }), applied: null },
      { job: job({ done: 3 }), applied: null },
      { job: job({ done: 4, moved: 4, status: 'done' }), applied: null },
    ]
    const get = vi.spyOn(albumsApi, 'getAlbumApply').mockImplementation(async () => states.shift() ?? states[0]!)
    const seen: number[] = []
    const res = await waitForApply('a', (j) => seen.push(j.done), undefined, 1)
    expect(seen).toEqual([1, 3, 4])
    expect(res?.job?.status).toBe('done')
    expect(get).toHaveBeenCalledTimes(3)
  })

  it('stops when aborted', async () => {
    vi.spyOn(albumsApi, 'getAlbumApply').mockResolvedValue({ job: job(), applied: null })
    const ctrl = new AbortController()
    const p = waitForApply('a', () => ctrl.abort(), ctrl.signal, 1)
    expect(await p).toBeNull()
  })
})
