<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { thumbUrl } from '../api/spaces'
import type { MediaInfo } from '../api/types'
import { MAX_THUMB_ATTEMPTS, formatDuration, mayHaveThumb, thumbRetryDelay } from '../lib/thumbs'
import { t } from '../i18n/drive'
import Icon from './Icon.vue'

// The thumbnail of an image or video card. It fills its (positioned) parent and fades in over the type
// icon that the parent keeps as a placeholder. Nothing is requested before the card comes near the
// viewport. A thumbnail the listing knows to be ready is a plain cached <img>; one still being generated
// is polled (HTTP 202 -> retry) and shown from a blob once it exists.

const props = defineProps<{ spaceId: string; nodeId: string; media: MediaInfo }>()

const root = ref<HTMLElement | null>(null)
const src = ref<string | null>(null)
const loaded = ref(false)

let visible = false
let timer: ReturnType<typeof setTimeout> | undefined
let controller: AbortController | undefined
let objectUrl: string | undefined
let observer: IntersectionObserver | undefined

const duration = computed(() => (props.media.kind === 'video' ? formatDuration(props.media.duration_ms) : ''))

function stop(): void {
  clearTimeout(timer)
  controller?.abort()
  controller = undefined
}

function release(): void {
  if (objectUrl) URL.revokeObjectURL(objectUrl)
  objectUrl = undefined
}

function reset(): void {
  retried = false
  stop()
  release()
  src.value = null
  loaded.value = false
  if (visible) start()
}

function start(): void {
  if (!mayHaveThumb(props.media)) return
  if (props.media.has_thumb && props.media.thumb_key) {
    src.value = thumbUrl(props.spaceId, props.nodeId, props.media.thumb_key)
    return
  }
  void poll(0)
}

async function poll(attempt: number): Promise<void> {
  controller = new AbortController()
  try {
    const res = await fetch(thumbUrl(props.spaceId, props.nodeId), { credentials: 'same-origin', signal: controller.signal })
    if (res.status === 200) {
      objectUrl = URL.createObjectURL(await res.blob())
      src.value = objectUrl
    } else if (res.status === 202 && attempt < MAX_THUMB_ATTEMPTS) {
      timer = setTimeout(() => void poll(attempt + 1), thumbRetryDelay(attempt, res.headers.get('Retry-After')))
    }
    // 404 (unsupported or failed) and anything else: keep the type icon.
  } catch {
    // aborted, or the network failed: keep the type icon
  }
}

let retried = false
function onError(): void {
  src.value = null // a broken image: fall back to the type icon
  // The listing said it was ready but the server is still making it (HTTP 202: a rotation was just applied):
  // ask once the polling way, which waits for it.
  if (!retried && visible && !objectUrl && mayHaveThumb(props.media)) {
    retried = true
    void poll(0)
  }
}

onMounted(() => {
  if (typeof IntersectionObserver === 'undefined' || !root.value) {
    visible = true
    start()
    return
  }
  observer = new IntersectionObserver(
    (entries) => {
      if (!entries.some((e) => e.isIntersecting)) return
      visible = true
      observer?.disconnect()
      start()
    },
    { rootMargin: '200px' },
  )
  observer.observe(root.value)
})

// A rescan replaced the file or finished its thumbnail: the listing then carries a new key or status.
// One getter per value: a listing read again with the same ones must not start over (the address of the image would not
// change, so its load event would never come).
watch([() => props.media.thumb_key, () => props.media.thumb_status, () => props.nodeId], reset)

onBeforeUnmount(() => {
  observer?.disconnect()
  stop()
  release()
})
</script>

<template>
  <span ref="root" class="thumb">
    <img
      v-if="src"
      :src="src"
      :class="{ on: loaded }"
      alt=""
      loading="lazy"
      decoding="async"
      draggable="false"
      @load="loaded = true"
      @error="onError"
    />
    <span v-if="media.kind === 'video'" class="badge">
      <Icon name="play" :size="11" filled />
      <span v-if="duration">{{ duration }}</span>
      <span v-else class="visually-hidden">{{ t('common.video') }}</span>
    </span>
  </span>
</template>

<style scoped>
.thumb {
  position: absolute;
  inset: 0;
  display: block;
  overflow: hidden;
}
img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
  opacity: 0;
  transition: opacity 0.25s ease;
}
img.on {
  opacity: 1;
}
.badge {
  position: absolute;
  left: 8px;
  bottom: 8px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 7px 2px 6px;
  border-radius: 999px;
  background: rgb(0 0 0 / 0.62);
  color: #ffffff;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  line-height: 1.4;
}
@media (prefers-reduced-motion: reduce) {
  img {
    transition: none;
  }
}
</style>
