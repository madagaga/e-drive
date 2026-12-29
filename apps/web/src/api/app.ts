import { request } from './client'
import type { AndroidApp } from './types'

/** Where the APK of the instance is downloaded from (public). */
export const ANDROID_APK_URL = '/api/app/android/apk'

/** The Android app this instance offers; public, so it also works signed out. */
export function getAndroidApp(signal?: AbortSignal): Promise<AndroidApp> {
  return request('/api/app/android', signal ? { signal } : {})
}
