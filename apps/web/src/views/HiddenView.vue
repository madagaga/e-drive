<script setup lang="ts">
import { onBeforeUnmount, ref, shallowRef } from 'vue'
import { listHidden, maskNodes, unmaskNodes, type HiddenItem } from '../api/duplicates'
import { describeError } from '../api/client'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import NodeThumb from '../components/NodeThumb.vue'
import { refreshDuplicates } from '../composables/useDuplicates'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/drive'
import { formatDate, formatSize } from '../lib/format'

// Files hidden from the e-drive views (drive, photos, search). They are still on the disk: show them again here.

const items = shallowRef<HiddenItem[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const busy = ref<ReadonlySet<string>>(new Set())
let ctrl: AbortController | null = null

const key = (h: HiddenItem): string => `${h.space_id}/${h.id}`

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const res = await listHidden(mine.signal)
    if (mine.signal.aborted) return
    items.value = res
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void load()
onBeforeUnmount(() => ctrl?.abort())

async function show(h: HiddenItem): Promise<void> {
  busy.value = new Set(busy.value).add(key(h))
  try {
    await unmaskNodes([{ space_id: h.space_id, node_id: h.id }])
    items.value = items.value.filter((i) => key(i) !== key(h))
    void refreshDuplicates()
    pushToast(t('hidden.visible', { name: h.name }), {
      action: {
        label: t('common.undo'),
        run: async () => {
          await maskNodes([{ space_id: h.space_id, node_id: h.id }])
          await load()
          void refreshDuplicates()
        },
      },
    })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    const next = new Set(busy.value)
    next.delete(key(h))
    busy.value = next
  }
}
</script>

<template>
  <section class="view">
    <div class="head">
      <h1>{{ t('hidden.title') }}</h1>
      <p class="sub">{{ t('hidden.sub') }}</p>
    </div>
    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="hide" :size="40" />
      <p class="big">{{ t('hidden.none') }}</p>
    </div>
    <div v-else class="body">
      <ul class="rows" :aria-label="t('hidden.title')">
        <li v-for="h in items" :key="key(h)" class="row">
          <span class="thumb">
            <NodeThumb v-if="h.media" :space-id="h.space_id" :node-id="h.id" :media="h.media" />
            <FileIcon v-else :name="h.name" size="sm" />
          </span>
          <span class="info">
            <span class="name" :title="h.name">{{ h.name }}</span>
            <span class="meta">{{ t('hidden.meta', { space: h.space_name, path: h.path, size: formatSize(h.size), date: formatDate(h.masked_at) }) }}</span>
          </span>
          <button type="button" class="btn" :disabled="busy.has(key(h))" @click="show(h)">{{ t('hidden.show') }}</button>
        </li>
      </ul>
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
.rows {
  margin: 0;
  padding: 0;
  list-style: none;
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 0;
  border-bottom: 1px solid var(--color-border-subtle);
}
.thumb {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 48px;
  height: 48px;
  overflow: hidden;
  border-radius: 8px;
  background: var(--color-surface-2);
}
.info {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.name,
.meta {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.name {
  font-size: 14px;
  font-weight: 600;
}
.meta {
  color: var(--color-text-muted);
  font-size: 12px;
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
