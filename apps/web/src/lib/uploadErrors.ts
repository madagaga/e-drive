// Why an upload failed, kept as a code so that it is translated when it is displayed (and follows a language change).

import { TusError, type TusErrorCode } from '../api/tus'
import { t } from '../i18n/dialogs'

export type UploadFailureCode = Exclude<TusErrorCode, 'stepFailed'> | 'createFailed' | 'sendFailed' | 'resumeFailed' | 'failed'

export interface UploadFailure {
  code: UploadFailureCode
  params: Record<string, string | number>
}

/** The failure to remember for an error thrown by an upload. */
export function toUploadFailure(e: unknown): UploadFailure {
  if (!(e instanceof TusError)) return { code: 'failed', params: {} }
  if (e.code !== 'stepFailed') return { code: e.code, params: e.params }
  const step = e.params.step
  const code = step === 'create' ? 'createFailed' : step === 'resume' ? 'resumeFailed' : 'sendFailed'
  return { code, params: { status: e.params.status ?? '' } }
}

/** The failure in the language of the interface. */
export function uploadErrorText(f: UploadFailure): string {
  if (f.code === 'failed') return t('uploads.failed')
  return t(`uploads.err.${f.code}`, f.params)
}
