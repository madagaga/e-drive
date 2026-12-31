import { onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { largeUrl } from '../api/spaces'
import type { MediaInfo } from '../api/types'
import { largeRetryDelay } from '../lib/lightbox'

export interface LargeImageRef {
  spaceId: string
  nodeId: string
  media: MediaInfo
}

const MAX_ATTEMPTS = 20
const KEPT = 6

interface Load {
  ctl: AbortController
  url: Promise<string | null>
  done?: string
}

/**
 * The large version (about 1920 px) of the picture shown, null until it is there or when there is none. The server makes
 * it on demand (HTTP 202 while it works), so the picture that comes next is asked for ahead of time.
 */
export function useLargeImage(current: Ref<LargeImageRef | null>, next: Ref<LargeImageRef | null>): Ref<string | null> {
  const src = ref<string | null>(null)
  const loads = new Map<string, Load>()
  const keyOf = (r: LargeImageRef): string => `${r.spaceId}/${r.nodeId}/${r.media.thumb_key ?? ''}`

  function drop(key: string): void {
    const l = loads.get(key)
    if (!l) return
    loads.delete(key)
    l.ctl.abort()
    if (l.done) URL.revokeObjectURL(l.done)
  }

  async function fetchLarge(r: LargeImageRef, signal: AbortSignal): Promise<Blob | null> {
    try {
      for (let attempt = 0; attempt < MAX_ATTEMPTS && !signal.aborted; attempt++) {
        const res = await fetch(largeUrl(r.spaceId, r.nodeId, r.media.thumb_key), { credentials: 'same-origin', signal })
        if (res.status === 200) return await res.blob()
        if (res.status !== 202) return null
        await new Promise((resolve) => setTimeout(resolve, largeRetryDelay(attempt)))
      }
    } catch {
      // aborted, or the network failed: the thumbnail stays
    }
    return null
  }

  function load(r: LargeImageRef): Promise<string | null> {
    const key = keyOf(r)
    const known = loads.get(key)
    if (known) return known.url
    const ctl = new AbortController()
    const entry: Load = { ctl, url: Promise.resolve(null) }
    entry.url = fetchLarge(r, ctl.signal).then((blob) => {
      if (!blob || ctl.signal.aborted) return null
      entry.done = URL.createObjectURL(blob)
      return entry.done
    })
    loads.set(key, entry)
    return entry.url
  }

  watch(
    [current, next],
    async ([cur, nxt]) => {
      const pictures = [cur, nxt].filter((r): r is LargeImageRef => r?.media.kind === 'image')
      const keep = new Set(pictures.map(keyOf))
      for (const key of [...loads.keys()]) if (loads.size > KEPT && !keep.has(key)) drop(key)
      src.value = null
      if (cur?.media.kind !== 'image') {
        if (nxt?.media.kind === 'image') void load(nxt)
        return
      }
      const mine = load(cur)
      if (nxt?.media.kind === 'image') void load(nxt)
      const url = await mine
      if (current.value && keyOf(current.value) === keyOf(cur)) src.value = url
    },
    { immediate: true },
  )
  onBeforeUnmount(() => {
    for (const key of [...loads.keys()]) drop(key)
  })
  return src
}
