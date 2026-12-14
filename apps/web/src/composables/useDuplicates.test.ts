import { afterEach, describe, expect, it, vi } from 'vitest'
import * as api from '../api/duplicates'
import type { DuplicatesSummary } from '../api/duplicates'
import { noteGroupResolved, refreshDuplicates, useDuplicates } from './useDuplicates'

const base: DuplicatesSummary = {
  groups: 4,
  exact_groups: 2,
  similar_groups: 2,
  reclaimable_bytes: 1000,
  similar_bytes: 500,
  pending_fingerprints: 0,
  working: false,
  updated_at: null,
}

describe('noteGroupResolved', () => {
  afterEach(() => vi.restoreAllMocks())

  it('updates the counters at once, then takes the numbers of the server', async () => {
    const get = vi.spyOn(api, 'getDuplicatesSummary').mockResolvedValue(base)
    await refreshDuplicates()
    const { summary } = useDuplicates()
    expect(summary.value?.groups).toBe(4)

    get.mockResolvedValue({ ...base, groups: 3, exact_groups: 1, reclaimable_bytes: 600 })
    noteGroupResolved('exact', 400)
    expect(summary.value).toMatchObject({ groups: 3, exact_groups: 1, similar_groups: 2, reclaimable_bytes: 600, similar_bytes: 500 })

    noteGroupResolved('similar', 100)
    expect(summary.value).toMatchObject({ groups: 2, exact_groups: 1, similar_groups: 1, similar_bytes: 400 })
    await vi.waitFor(() => expect(get).toHaveBeenCalledTimes(3))
    await vi.waitFor(() => expect(summary.value?.groups).toBe(3))
  })
})
