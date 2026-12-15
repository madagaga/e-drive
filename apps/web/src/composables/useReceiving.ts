import { computed, readonly, ref } from 'vue'
import { getReceivingFolder, setReceivingFolder, type ReceivingFolderBody } from '../api/spaces'
import type { ReceivingFolder } from '../api/types'
import { setInboxCount } from './useInbox'

// The setting of the receiving folder ("To sort"): an opt-in feature, off by default. The sidebar shows its entry
// only while it is on.
const state = ref<ReceivingFolder | null>(null)
const loaded = ref(false)

/** Reads the setting. A failure keeps the previous value (the entry stays as it was). */
export async function loadReceiving(): Promise<void> {
  try {
    state.value = await getReceivingFolder()
  } catch {
    // keep the last known state
  } finally {
    loaded.value = true
  }
}

/** Turns the feature on or off; the new state is returned and shared (sidebar, settings, inbox). */
export async function saveReceiving(body: ReceivingFolderBody): Promise<ReceivingFolder> {
  const next = await setReceivingFolder(body)
  state.value = next
  loaded.value = true
  setInboxCount(next.enabled ? next.pending : 0)
  return next
}

export function useReceiving() {
  return {
    receiving: readonly(state),
    loaded: readonly(loaded),
    enabled: computed(() => state.value?.enabled === true),
    loadReceiving,
    saveReceiving,
  }
}
