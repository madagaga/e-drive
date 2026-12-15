import { readonly, ref } from 'vue'
import { getInboxCount } from '../api/spaces'
import { onUploadDone } from './useUploads'

// Number of entries waiting to be sorted in the receiving folder, shown as a badge in the sidebar.
const count = ref(0)
let seq = 0
let installed = false

/** Asks the server for the count again; failures keep the previous value (it is only a badge). */
export async function refreshInboxCount(): Promise<void> {
  const mine = ++seq
  try {
    const n = await getInboxCount()
    if (mine === seq) count.value = n
  } catch {
    // ignore: the badge is not worth an error message
  }
}

/** The badge follows uploads (a file sent to the receiving folder lands in the inbox). Idempotent. */
export function installInboxRefresh(): void {
  if (installed) return
  installed = true
  onUploadDone(() => void refreshInboxCount())
}

/** Sets the count from a full listing (the inbox view already knows it). */
export function setInboxCount(n: number): void {
  seq++
  count.value = n
}

export function useInbox() {
  return { count: readonly(count), refreshInboxCount }
}
