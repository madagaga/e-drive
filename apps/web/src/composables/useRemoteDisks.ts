import { readonly, ref } from 'vue'
import { describeError } from '../api/client'
import { listRemoteDisks, type RemoteDisk } from '../api/federation'

// The shares received from other e-drives, shown next to the spaces in the drive.
const disks = ref<RemoteDisk[]>([])
const loaded = ref(false)
const loadError = ref<string | null>(null)

export async function loadRemoteDisks(): Promise<void> {
  try {
    disks.value = (await listRemoteDisks()).items
    loadError.value = null
  } catch (e) {
    loadError.value = describeError(e)
  } finally {
    loaded.value = true
  }
}

/** Puts a freshly added disk in the list without another round trip. */
export function addRemoteDiskLocally(d: RemoteDisk): void {
  disks.value = [...disks.value.filter((x) => x.id !== d.id), d]
}

export function dropRemoteDiskLocally(id: string): void {
  disks.value = disks.value.filter((d) => d.id !== id)
}

/** Keeps the state shown in the list in step with what a call just found out ("gone" after a 410). */
export function setRemoteDiskState(id: string, state: RemoteDisk['state']): void {
  disks.value = disks.value.map((d) => (d.id === id && d.state !== state ? { ...d, state } : d))
}

export function useRemoteDisks() {
  return { disks: readonly(disks), loaded: readonly(loaded), loadError: readonly(loadError), loadRemoteDisks }
}
