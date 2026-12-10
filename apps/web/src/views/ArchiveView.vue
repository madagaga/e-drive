<script setup lang="ts">
import { onBeforeUnmount, ref, shallowRef } from 'vue'
import { archiveNodes, unarchiveNodes } from '../api/duplicates'
import { describeError } from '../api/client'
import { listPhotos } from '../api/photos'
import type { PhotoItem } from '../api/types'
import Icon from '../components/Icon.vue'
import NodeThumb from '../components/NodeThumb.vue'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/drive'
import { formatDate } from '../lib/format'
import { photoKey } from '../lib/photoLayout'

// The pictures taken out of the Photos timeline (they are still in the drive): browse them and bring them back.

const items = shallowRef<PhotoItem[]>([])
const cursor = ref<string | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)
const busy = ref<ReadonlySet<string>>(new Set())
let ctrl: AbortController | null = null

async function load(reset: boolean): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const page = await listPhotos({ archived: true, limit: 120, cursor: reset ? undefined : (cursor.value ?? undefined) }, mine.signal)
    if (mine.signal.aborted) return
    items.value = reset ? page.items : [...items.value, ...page.items]
    cursor.value = page.next_cursor
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void load(true)
onBeforeUnmount(() => ctrl?.abort())

async function restore(p: PhotoItem): Promise<void> {
  const key = photoKey(p)
  busy.value = new Set(busy.value).add(key)
  try {
    await unarchiveNodes([{ space_id: p.space_id, node_id: p.id }])
    items.value = items.value.filter((i) => photoKey(i) !== key)
    pushToast(t('archive.back', { name: p.name }), {
      action: {
        label: t('common.undo'),
        run: async () => {
          await archiveNodes([{ space_id: p.space_id, node_id: p.id }])
          await load(true)
        },
      },
    })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    const next = new Set(busy.value)
    next.delete(key)
    busy.value = next
  }
}
</script>

<template>
  <section class="view">
    <div class="head">
      <h1>{{ t('archive.title') }}</h1>
      <p class="sub">{{ t('archive.sub') }}</p>
    </div>
    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load(true)">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="archive" :size="40" />
      <p class="big">{{ t('archive.none') }}</p>
    </div>
    <div v-else class="body">
      <ul class="grid" :aria-label="t('archive.list')">
        <li v-for="p in items" :key="photoKey(p)" class="tile">
          <div class="pic"><NodeThumb :space-id="p.space_id" :node-id="p.id" :media="p" /></div>
          <div class="cap">
            <span class="name" :title="p.path">{{ p.name }}</span>
            <span class="date">{{ formatDate(p.taken_at) }}</span>
          </div>
          <button type="button" class="btn" :disabled="busy.has(photoKey(p))" @click="restore(p)">{{ t('archive.unarchive') }}</button>
        </li>
      </ul>
      <div v-if="cursor" class="more">
        <button type="button" class="btn" :disabled="loading" @click="load(false)">{{ loading ? t('common.loading') : t('archive.loadMore') }}</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.view {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}
.head {
  padding: 20px 24px 12px;
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.sub {
  margin: 2px 0 0;
  color: var(--color-text-muted);
  font-size: 13px;
}
.body {
  flex: 1;
  padding: 0 24px 24px;
  overflow: auto;
}
.grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
  gap: 14px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.tile {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pic {
  position: relative;
  aspect-ratio: 1;
  overflow: hidden;
  border-radius: 12px;
  background: var(--color-surface-2);
}
.cap {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.date {
  color: var(--color-text-muted);
  font-size: 12px;
}
.more {
  padding: 16px;
  text-align: center;
}
.state {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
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
