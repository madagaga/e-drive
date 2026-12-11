import { request } from './client'
import type { AuditPage, LinkRole, ShareLink, ShareLinkList } from './types'

const base = (id: string) => `/api/links/${encodeURIComponent(id)}`

export interface CreateLinkInput {
  space_id: string
  node_id: string
  /** RFC 3339; mandatory. */
  expires_at: string
  password?: string
  /** 0 or absent = unlimited. */
  max_downloads?: number
  allow_download?: boolean
  /** Let another e-drive claim the link (no password). */
  allow_federation?: boolean
  role?: LinkRole
}

export interface UpdateLinkInput {
  expires_at?: string
  max_downloads?: number
  /** Empty string removes the password. */
  password?: string
  allow_download?: boolean
  allow_federation?: boolean
  role?: LinkRole
}

export function listLinks(signal?: AbortSignal): Promise<ShareLinkList> {
  return request<ShareLinkList>('/api/links', signal ? { signal } : {})
}

/** The answer carries the token and the full URL once: they cannot be read again. */
export function createLink(input: CreateLinkInput): Promise<ShareLink> {
  return request<ShareLink>('/api/links', { method: 'POST', json: input })
}

export function updateLink(id: string, input: UpdateLinkInput): Promise<ShareLink> {
  return request<ShareLink>(base(id), { method: 'PATCH', json: input })
}

export function revokeLink(id: string): Promise<void> {
  return request<void>(base(id), { method: 'DELETE' })
}

/** Gives the link a new URL; the old one stops working at once. */
export function rotateLink(id: string): Promise<ShareLink> {
  return request<ShareLink>(`${base(id)}/token`, { method: 'POST' })
}

export interface AuditQuery {
  /** Exact action, or a prefix ending in a dot ("link."). */
  action?: string
  since?: string
  until?: string
  before?: number
  limit?: number
}

export function listAudit(q: AuditQuery, signal?: AbortSignal): Promise<AuditPage> {
  const p = new URLSearchParams()
  if (q.action) p.set('action', q.action)
  if (q.since) p.set('since', q.since)
  if (q.until) p.set('until', q.until)
  if (q.before) p.set('before', String(q.before))
  if (q.limit) p.set('limit', String(q.limit))
  const qs = p.toString()
  return request<AuditPage>(`/api/audit${qs ? `?${qs}` : ''}`, signal ? { signal } : {})
}
