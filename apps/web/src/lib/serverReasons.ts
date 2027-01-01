// The causes and reasons that the server explains in free text, in the language of the interface. The server sends a
// stable code and parameters beside its English text; each helper translates it and falls back to the English text
// (an older server, a code this client does not know, a cause that is the raw message of an underlying error).

import type { BackupRun } from '../api/backup'
import type { CopyJob } from '../api/federation'
import type { ImportJob, ImportReportError } from '../api/imports'
import type { InboxSuggestion } from '../api/types'
import { translateServer } from '../i18n/server'
import { formatSize } from './format'

/** Why the server suggests this destination for a file of the inbox. */
export function suggestionReason(s: { reason: string; reason_code?: string; reason_params?: InboxSuggestion['reason_params'] }): string {
  return s.reason_code ? translateServer(`inboxReason.${s.reason_code}`, s.reason_params, s.reason) : s.reason
}

/** Why a file of a group of duplicates is the one to keep ('' when the member has no reason). */
export function keepReason(m: { reason: string | null; reason_code?: string | null }): string {
  if (!m.reason) return ''
  return m.reason_code ? translateServer(`dupReason.${m.reason_code}`, {}, m.reason) : m.reason
}

/** Why an entry or an archive of an import report failed. */
export function importReasonText(e: { reason: string; reason_code?: string; reason_params?: ImportReportError['reason_params'] }): string {
  return e.reason_code ? translateServer(`importReason.${e.reason_code}`, e.reason_params, e.reason) : e.reason
}

/** Why an import job failed ('' when it did not). The sizes of "not enough room" are shown as sizes, not as bytes. */
export function importJobError(j: { error: string | null; error_code?: string | null; error_params?: ImportJob['error_params'] }): string {
  if (!j.error) return ''
  if (!j.error_code) return j.error
  let params: Record<string, unknown> = j.error_params ?? {}
  if (j.error_code === 'import.notEnoughRoom') {
    const { needed, free } = params
    if (typeof needed !== 'number' || typeof free !== 'number') return j.error
    params = { ...params, needed: formatSize(needed), free: formatSize(free) }
  }
  return translateServer(`importFailure.${j.error_code}`, params, j.error)
}

/** What a finished backup run says: the failure, the warnings, the files skipped ('' when there is nothing to say). */
export function backupRunNote(r: { error: string | null; error_code?: string | null; error_params?: BackupRun['error_params'] } | null | undefined): string {
  if (!r?.error) return ''
  return r.error_code ? translateServer(`backupNote.${r.error_code}`, r.error_params, r.error) : r.error
}

/** The outcome of the test of a backup destination. */
export function backupTestText(r: { message: string; code?: string; params?: unknown }): string {
  return r.code ? translateServer(`backupTest.${r.code}`, r.params, r.message) : r.message
}

/** Why a copy from another e-drive failed or partly failed ('' when there is nothing to say). */
export function copyErrorText(j: { error?: string; error_code?: string; error_params?: CopyJob['error_params'] }): string {
  if (!j.error) return ''
  return j.error_code ? translateServer(`copyError.${j.error_code}`, j.error_params, j.error) : j.error
}

/** Why a file could not be moved when an album is applied: the API error code of the cause, else its English text. */
export function applyErrorText(e: { message: string; code?: string }): string {
  return e.code ? translateServer(`apiError.${e.code}`, {}, e.message) : e.message
}
