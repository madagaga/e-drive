import { request } from './client'

// The in-app notification center (what the server wants the owner to know).

export type NotificationSeverity = 'info' | 'warning' | 'error'

export interface AppNotification {
  id: number
  /** Dotted name of the event ("import.done", "backup.rsync.failed", ...). */
  kind: string
  /** Stable code of the message ("import.done", ...): the client translates it with `params`; '' for old rows. */
  code?: string
  params?: Record<string, unknown>
  severity: NotificationSeverity
  title: string
  body: string
  /** App-relative path to open, or ''. */
  link: string
  created_at: string
  read_at: string | null
}

export interface NotificationPage {
  items: AppNotification[]
  next_before: number | null
  /** Unread notifications in all, not only on this page. */
  unread: number
}

export function listNotifications(params: { before?: number; limit?: number } = {}, signal?: AbortSignal): Promise<NotificationPage> {
  const q = new URLSearchParams()
  if (params.before !== undefined) q.set('before', String(params.before))
  if (params.limit !== undefined) q.set('limit', String(params.limit))
  const qs = q.toString()
  return request<NotificationPage>(`/api/notifications${qs ? `?${qs}` : ''}`, signal ? { signal } : {})
}

export function markNotificationRead(id: number): Promise<void> {
  return request<void>(`/api/notifications/${id}/read`, { method: 'POST' })
}

export function markAllNotificationsRead(): Promise<void> {
  return request<void>('/api/notifications/read-all', { method: 'POST' })
}

export function deleteNotification(id: number): Promise<void> {
  return request<void>(`/api/notifications/${id}`, { method: 'DELETE' })
}