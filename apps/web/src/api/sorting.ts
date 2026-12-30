import { request } from './client'
import type { Job } from './jobs'
import type { Schemas } from './schema'

/** Where some files of the To sort folder belong. */
export type SortingRule = Schemas['SortingRule']

export type SortingRulePreview = Schemas['SortingRulePreview']

/** The rules, in order of priority. */
export async function listSortingRules(): Promise<SortingRule[]> {
  return (await request<{ items: SortingRule[] }>('/api/sorting-rules')).items
}

/** Replaces the whole list; the answer gives an id to the new rules. */
export async function setSortingRules(items: SortingRule[]): Promise<SortingRule[]> {
  return (await request<{ items: SortingRule[] }>('/api/sorting-rules', { method: 'PUT', json: { items } })).items
}

/** Tries a rule on what waits in the folder, and on a file name. Changes nothing. */
export function previewSortingRule(rule: SortingRule, sample: string, signal?: AbortSignal): Promise<SortingRulePreview> {
  return request<SortingRulePreview>('/api/sorting-rules/preview', { method: 'POST', json: { rule, sample }, ...(signal ? { signal } : {}) })
}

/** Starts the background job that accepts the suggestions of these entries. */
export function sortInbox(nodeIds: string[]): Promise<Job> {
  return request<Job>('/api/inbox/sort', { method: 'POST', json: { items: nodeIds } })
}
