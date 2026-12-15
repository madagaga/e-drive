<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { describeError } from '../api/client'
import { listFavorites } from '../api/spaces'
import type { SearchHit, SkippedSpace } from '../api/types'
import HitList from '../components/HitList.vue'
import Icon from '../components/Icon.vue'
import SkippedNotice from '../components/SkippedNotice.vue'
import { t } from '../i18n/drive'
import { hitLocation, matchesText, normalizeQuery, queryParam } from '../lib/search'
import { useRoute } from '../router/useRoute'

const { search } = useRoute()
const text = computed(() => normalizeQuery(queryParam(search.value, 'q') ?? ''))
const all = shallowRef<SearchHit[]>([])
// The header search box filters the list by name (and place), in the browser: the list is already loaded.
const items = computed(() => all.value.filter((h) => matchesText(text.value, h.node.name, hitLocation(h))))
const skipped = shallowRef<SkippedSpace[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
let ctrl: AbortController | null = null

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const res = await listFavorites(mine.signal)
    if (mine.signal.aborted) return
    all.value = res.items
    skipped.value = res.skipped_spaces
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    all.value = []
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void load()
onBeforeUnmount(() => ctrl?.abort())

// Removing a favourite takes it off this page at once.
function onFavoriteChanged(hit: SearchHit, favorite: boolean): void {
  if (favorite) {
    all.value = all.value.map((h) => (h === hit ? { ...h, node: { ...h.node, favorite } } : h))
  } else {
    all.value = all.value.filter((h) => h !== hit)
  }
}
</script>

<template>
  <section class="view">
    <div class="head">
      <h1>{{ t('favorites.title') }}</h1>
    </div>
    <SkippedNotice :spaces="skipped" />

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && all.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('common.loading') }}</p>
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="star" :size="40" />
      <p class="big">{{ text !== '' ? t('search.noMatches', { query: text }) : t('favorites.none') }}</p>
      <p v-if="text === ''">{{ t('favorites.hint') }}</p>
    </div>
    <HitList v-else :items="items" :label="t('favorites.title')" @favorite-changed="onFavoriteChanged" />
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
  padding: 20px 24px 8px;
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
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
