<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { describeError } from '../api/client'
import { searchNodes } from '../api/spaces'
import type { SearchHit, SkippedSpace } from '../api/types'
import HitList from '../components/HitList.vue'
import Icon from '../components/Icon.vue'
import SkippedNotice from '../components/SkippedNotice.vue'
import { hasSearchableText, kindParam, normalizeQuery, queryParam, SEARCH_KINDS } from '../lib/search'
import { searchUrl } from '../router/routes'
import { navigate, useRoute } from '../router/useRoute'

const LIMIT = 100

const { search } = useRoute()
const query = computed(() => normalizeQuery(queryParam(search.value, 'q') ?? ''))
const kind = computed(() => kindParam(search.value))
const searchable = computed(() => hasSearchableText(query.value))

function pickKind(id: string): void {
  navigate(searchUrl(query.value, id), { replace: true })
}

const items = shallowRef<SearchHit[]>([])
const skipped = shallowRef<SkippedSpace[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
let ctrl: AbortController | null = null

async function run(): Promise<void> {
  ctrl?.abort()
  items.value = []
  skipped.value = []
  error.value = null
  if (!searchable.value) {
    loading.value = false
    return
  }
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const res = await searchNodes(query.value, { limit: LIMIT, ...(kind.value ? { kind: kind.value } : {}) }, mine.signal)
    if (mine.signal.aborted) return
    items.value = res.items
    skipped.value = res.skipped_spaces
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

watch([query, kind], () => void run(), { immediate: true })
onBeforeUnmount(() => ctrl?.abort())

function onFavoriteChanged(hit: SearchHit, favorite: boolean): void {
  items.value = items.value.map((h) => (h === hit ? { ...h, node: { ...h.node, favorite } } : h))
}
</script>

<template>
  <section class="view">
    <div class="head">
      <h1>Search</h1>
      <p v-if="searchable" class="sub">
        <template v-if="!loading && !error">
          {{ items.length === 1 ? '1 result' : `${items.length}${items.length >= LIMIT ? '+' : ''} results` }} for “{{ query }}”
        </template>
        <template v-else>“{{ query }}”</template>
      </p>
    </div>
    <div v-if="searchable" class="kinds" role="group" aria-label="Type of results">
      <button
        v-for="k in SEARCH_KINDS"
        :key="k.id"
        type="button"
        class="chip"
        :class="{ on: kind === k.id }"
        :aria-pressed="kind === k.id"
        @click="pickKind(k.id)"
      >
        {{ k.label }}
      </button>
    </div>
    <SkippedNotice :spaces="skipped" />

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="run">Try again</button>
    </div>
    <div v-else-if="!searchable" class="state">
      <Icon name="search" :size="40" />
      <p class="big">{{ query === '' ? 'Search your files and folders' : 'Nothing to search for' }}</p>
      <p>{{ query === '' ? 'Type a name, part of a name or a word from a document in the box above. Press / to jump to it.' : 'Use letters or digits.' }}</p>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>Searching…</p>
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="search" :size="40" />
      <p class="big">No results for “{{ query }}”</p>
      <p>Only items already indexed are found: rescan a space if its files changed recently.</p>
    </div>
    <HitList v-else :items="items" :label="`Results for ${query}`" :aria-busy="loading" @favorite-changed="onFavoriteChanged" />
  </section>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: auto;
}
.head {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 20px 24px 8px;
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.sub {
  margin: 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.kinds {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 4px 24px 8px;
}
.chip {
  padding: 4px 12px;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  background: transparent;
  color: var(--color-text-muted);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.chip:hover {
  background: var(--color-hover);
}
.chip.on {
  border-color: var(--color-accent);
  background: var(--color-hover);
  color: var(--color-text);
  font-weight: 600;
}
.state {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px;
  color: var(--color-text-muted);
  text-align: center;
}
.state p {
  margin: 0;
}
.state .big {
  color: var(--color-text);
  font-size: 16px;
  font-weight: 600;
}
</style>
