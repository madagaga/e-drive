import { request } from './client'

// Update channels of the instance: the binary (replaced by the server itself), the image and the mobile app.

export interface BinaryUpdate {
  current: string
  /** Latest release; empty before the first successful check. */
  latest: string
  available: boolean
  can_update: boolean
  /** Why an available update cannot be installed here (see describeBlockReason). */
  reason: string
  /** The running binary is an updated one from the state directory, not the one of the image. */
  override: boolean
  /** An updated binary is stored in the state directory. */
  installed: boolean
  /** After failed starts the image binary runs again instead of the updated one. */
  reverted: boolean
}

export interface UpdateStatus {
  binary: BinaryUpdate
  image: { current: string; latest_min: string; required: boolean }
  app: { min_app: string; latest: string }
  /** The daily background check is on. */
  check_enabled: boolean
  checked_at: string | null
  /** Why the last check failed. */
  error: string | null
}

export function getUpdates(signal?: AbortSignal): Promise<UpdateStatus> {
  return request<UpdateStatus>('/api/admin/updates', signal ? { signal } : {})
}

export function checkUpdates(): Promise<UpdateStatus> {
  return request<UpdateStatus>('/api/admin/updates/check', { method: 'POST' })
}

/** Installs the latest binary; the server answers, then restarts a moment later. */
export function updateBinary(): Promise<{ version: string; restarting: boolean }> {
  return request('/api/admin/updates/binary', { method: 'POST' })
}

/** Removes the updated binary; the server answers, then restarts on the binary of the image. */
export function revertBinary(): Promise<{ restarting: boolean }> {
  return request('/api/admin/updates/binary/revert', { method: 'POST' })
}
