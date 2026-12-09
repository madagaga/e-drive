import { onBeforeUnmount, ref, shallowRef, type Ref, type ShallowRef } from 'vue'
import { describeError } from '../api/client'

export interface Loader<T> {
  data: ShallowRef<T | null>
  loading: Ref<boolean>
  error: Ref<string | null>
  /** Loads again; a call that is superseded or aborted by unmounting leaves the state alone. */
  reload: () => Promise<void>
}

/** Loads a resource when the component is created, and again on demand; aborts what is in flight on unmount. */
export function useLoader<T>(fetcher: (signal: AbortSignal) => Promise<T>): Loader<T> {
  const data = shallowRef<T | null>(null)
  const loading = ref(true)
  const error = ref<string | null>(null)
  let ctrl: AbortController | null = null

  async function reload(): Promise<void> {
    ctrl?.abort()
    const mine = new AbortController()
    ctrl = mine
    loading.value = true
    try {
      const res = await fetcher(mine.signal)
      if (mine.signal.aborted) return
      data.value = res
      error.value = null
    } catch (e) {
      if (!mine.signal.aborted) error.value = describeError(e)
    } finally {
      if (!mine.signal.aborted) loading.value = false
    }
  }

  void reload()
  onBeforeUnmount(() => ctrl?.abort())
  return { data, loading, error, reload }
}
