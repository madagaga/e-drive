<script setup lang="ts">
import { useInfiniteScroll } from '../composables/useInfiniteScroll'

// The end of a list that loads more as it is scrolled into view. Without IntersectionObserver (or for anyone who
// prefers it) the button loads the next chunk; while loading, a polite status line says so.

const props = defineProps<{
  /** Loads the next chunk. */
  load: () => Promise<void> | void
  /** Nothing more to load, or loading is paused (an error is shown). The component renders nothing then. */
  done: boolean
  /** Text of the fallback button. */
  label: string
  /** Text announced while loading. */
  loadingLabel: string
  /** Optional progress text kept visible under the list ("Showing 24 of 1500"). */
  info?: string
  /** Distance before the end at which the next chunk is requested, as a CSS margin (default 400px 0px). */
  rootMargin?: string
}>()

// The nearest scrolling ancestor is the observation root; none (the page itself) means the viewport.
function scrollParent(el: HTMLElement | null): Element | null {
  for (let p = el?.parentElement ?? null; p; p = p.parentElement) {
    const o = getComputedStyle(p).overflowY
    if (o === 'auto' || o === 'scroll') return p
  }
  return null
}

const { sentinel, loading, supported, loadMore } = useInfiniteScroll({
  loadMore: () => props.load(),
  done: () => props.done,
  root: () => scrollParent(sentinel.value),
  rootMargin: props.rootMargin,
})
</script>

<template>
  <div v-if="!done" class="infinite">
    <div ref="sentinel" class="sentinel" aria-hidden="true" />
    <p class="status" role="status">{{ loading ? loadingLabel : info }}</p>
    <button v-if="!supported" type="button" class="btn" :disabled="loading" @click="loadMore()">{{ label }}</button>
  </div>
</template>

<style scoped>
.infinite {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  grid-column: 1 / -1;
  padding: 8px;
  color: var(--color-text-muted);
  font-size: 13px;
  text-align: center;
}
.sentinel {
  width: 100%;
  height: 1px;
  margin-bottom: -1px;
}
p {
  margin: 0;
}
</style>
