import { request } from './client'
import type { Device, DevicePairing, DevicePairingStart } from './types'

export function createDevicePairing(): Promise<DevicePairingStart> {
  return request('/api/devices/pairings', { method: 'POST' })
}

export function getDevicePairing(id: string, signal?: AbortSignal): Promise<DevicePairing> {
  return request(`/api/devices/pairings/${encodeURIComponent(id)}`, signal ? { signal } : {})
}

export function approveDevicePairing(id: string): Promise<void> {
  return request(`/api/devices/pairings/${encodeURIComponent(id)}/approve`, { method: 'POST' })
}

export function denyDevicePairing(id: string): Promise<void> {
  return request(`/api/devices/pairings/${encodeURIComponent(id)}/deny`, { method: 'POST' })
}

export async function listDevices(signal?: AbortSignal): Promise<Device[]> {
  const res = await request<{ items: Device[] }>('/api/devices', signal ? { signal } : {})
  return res.items
}

export function revokeDevice(id: string): Promise<void> {
  return request(`/api/devices/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
