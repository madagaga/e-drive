import type { MediaInfo } from '../api/types'

/** Polling gives up after this many "still being generated" answers. */
export const MAX_THUMB_ATTEMPTS = 40

/**
 * Delay before asking again for a thumbnail that is being generated (HTTP 202): grows from the server's
 * Retry-After (seconds, default 1) up to 5 s so that a screenful of pending cards does not hammer the server.
 */
export function thumbRetryDelay(attempt: number, retryAfter?: string | null): number {
  const base = Number(retryAfter)
  const first = Number.isFinite(base) && base > 0 ? base * 1000 : 1000
  return Math.min(5000, Math.round(first * 1.5 ** attempt))
}

/** False when the server said no thumbnail will ever exist for this file (unsupported format, tool missing, failure). */
export function mayHaveThumb(media: MediaInfo): boolean {
  return media.thumb_status === 'pending' || media.thumb_status === 'done'
}

/** "0:07", "1:05", "1:02:03" for a duration in milliseconds; "" when unknown. */
export function formatDuration(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return ''
  const total = Math.max(1, Math.round(ms / 1000))
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const ss = String(s).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}
