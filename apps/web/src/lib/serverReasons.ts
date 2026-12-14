// The causes and reasons that the server explains in free text, in the language of the interface. The server sends a
// stable code and parameters beside its English text; each helper translates it and falls back to the English text
// (an older server, a code this client does not know, a cause that is the raw message of an underlying error).

import type { BackupRun } from '../api/backup'
import type { DuplicateMember } from '../api/duplicates'
import type { CopyJob } from '../api/federation'
import type { ImportJob, ImportReportError } from '../api/imports'
import type { InboxSuggestion } from '../api/types'
import { translateServer } from '../i18n/server'
import { formatSize } from './format'

/** Why the server suggests this destination for a file of the inbox. */
export function suggestionReason(s: Pick<InboxSuggestion, 'reason' | 'reason_code' | 'reason_params'>): string {
  return s.reason_code ? translateServer(`inboxReason.${s.reason_code}`, s.reason_params, s.reason) : s.reason
}

/** Why a file of a group of duplicates is the one to keep ('' when the member has no reason). */
export function keepReason(m: Pick<DuplicateMember, 'reason' | 'reason_code'>): string {
  if (!m.reason) return ''
  return m.reason_code ? translateServer(`dupReason.${m.reason_code}`, {}, m.reason) : m.reason
}

/** Why an entry or an archive of an import report failed. */
export function importReasonText(e: Pick<ImportReportError, 'reason' | 'reason_code' | 'reason_params'>): string {
  return e.reason_code ? translateServer(`importReason.${e.reason_code}`, e.reason_params, e.reason) : e.reason
}

/** Why an import job failed ('' when it did not). The sizes of "not enough room" are shown as sizes, not as bytes. */
export function importJobError(j: Pick<ImportJob, 'error' | 'error_code' | 'error_params'>): string {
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
export function backupRunNote(r: Pick<BackupRun, 'error' | 'error_code' | 'error_params'> | null | undefined): string {
  if (!r?.error) return ''
  return r.error_code ? translateServer(`backupNote.${r.error_code}`, r.error_params, r.error) : r.error
}

/** Why a copy from another e-drive failed or partly failed ('' when there is nothing to say). */
export function copyErrorText(j: Pick<CopyJob, 'error' | 'error_code' | 'error_params'>): string {
  if (!j.error) return ''
  return j.error_code ? translateServer(`copyError.${j.error_code}`, j.error_params, j.error) : j.error
}

/** Why a file could not be moved when an album is applied: the API error code of the cause, else its English text. */
export function applyErrorText(e: { message: string; code?: string }): string {
  return e.code ? translateServer(`apiError.${e.code}`, {}, e.message) : e.message
}
