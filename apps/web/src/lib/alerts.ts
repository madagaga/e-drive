import type { Alert } from '../api/settings'
import { toolEnables, translateServer } from '../i18n/server'

function lowerFirst(s: string): string {
  return s === '' ? s : s.charAt(0).toLowerCase() + s.slice(1)
}

/** The text of an instance alert in the language of the interface; the English text of the server for an unknown code. */
export function alertMessage(a: Pick<Alert, 'code' | 'params' | 'message'>): string {
  if (!a.code) return a.message
  let params: Record<string, unknown> | undefined = a.params
  if (a.code === 'tool.missing' && params && typeof params.tool === 'string') {
    // The feature is named after the tool, so that it is translated too.
    params = { ...params, feature: lowerFirst(toolEnables(params.tool, String(params.feature ?? ''))) }
  }
  return translateServer(`alert.${a.code}`, params, a.message)
}