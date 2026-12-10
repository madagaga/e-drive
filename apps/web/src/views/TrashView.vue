<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { describeError } from '../api/client'
import { emptyTrash, listTrash, purgeTrashItem, restoreTrashItem } from '../api/spaces'
import type { TrashItem } from '../api/types'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import { pushToast } from '../composables/useToasts'
import { rememberSpace, useSpaces } from '../composables/useSpaces'
import { daysUntil, formatDateTime, formatSize } from '../lib/format'
import { t } from '../i18n/drive'
import { allSpacesUrl, driveUrl } from '../router/routes'
import { onLinkClick } from '../router/useRoute'

const props = defineProps<{ spaceId: string }>()

const { byId, spaces } = useSpaces()
const space = computed(() => byId.value.get(props.spaceId))

const items = shallowRef<TrashItem[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const busyId = ref<string | null>(null)
const confirming = ref<{ kind: 'purge'; item: TrashItem } | { kind: 'empty' } | null>(null)
let ctrl: AbortController | null = null

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const list = await listTrash(props.spaceId, mine.signal)
    if (mine.signal.aborted) return
    items.value = list
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    items.value = []
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

watch(
  () => props.spaceId,
  () => {
    rememberSpace(props.spaceId)
    void load()
  },
  { immediate: true },
)
onBeforeUnmount(() => ctrl?.abort())

function purgeLabel(it: TrashItem): string {
  const d = daysUntil(it.purge_after)
  if (d <= 0) return t('trash.purgeSoon')
  return d === 1 ? t('trash.purgeTomorrow') : t('trash.purgeIn', { count: d })
}

async function restore(it: TrashItem): Promise<void> {
  busyId.value = it.id
  try {
    const node = await restoreTrashItem(props.spaceId, it.id)
    items.value = items.value.filter((x) => x.id !== it.id)
    pushToast(t('trash.restoredTo', { path: node.path }), { kind: 'success' })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    busyId.value = null
  }
}

async function purge(it: TrashItem): Promise<void> {
  await purgeTrashItem(props.spaceId, it.id)
  items.value = items.value.filter((x) => x.id !== it.id)
  pushToast(t('trash.purged', { name: it.name }))
}

async function empty(): Promise<void> {
  const res = await emptyTrash(props.spaceId)
  items.value = []
  pushToast(t('trash.emptied', { count: res.purged }))
}
</script>

<template>
  <section class="view">
    <div class="head">
      <div class="titles">
        <nav :aria-label="t('drive.breadcrumb')" class="crumbs">
          <template v-if="spaces.length > 1">
            <a :href="allSpacesUrl()" @click="onLinkClick($event, allSpacesUrl())">{{ t('drive.allSpaces') }}</a>
            <Icon name="chevronRight" :size="14" />
          </template>
          <a :href="driveUrl(spaceId)" @click="onLinkClick($event, driveUrl(spaceId))">{{ space?.name ?? t('drive.space') }}</a>
          <Icon name="chevronRight" :size="14" />
          <span aria-current="page">{{ t('trash.title') }}</span>
        </nav>
        <h1>{{ t('trash.title') }}</h1>
      </div>
      <button type="button" class="btn btn-danger" :disabled="items.length === 0" @click="confirming = { kind: 'empty' }">
        <Icon name="trash" :size="16" />{{ t('trash.empty') }}
      </button>
    </div>
    <p class="note">{{ t('trash.note') }}</p>

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('common.loading') }}</p>
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="trash" :size="40" />
      <p class="big">{{ t('trash.isEmpty') }}</p>
    </div>
    <ul v-else class="list" :aria-label="t('trash.items')">
      <li v-for="it in items" :key="it.id" class="row">
        <FileIcon :name="it.name" :folder="it.is_dir" size="sm" />
        <div class="info">
          <span class="name" :title="it.name">{{ it.name }}</span>
          <span class="meta" :title="it.original_path">{{ t('trash.from', { path: it.original_path }) }}</span>
        </div>
        <span class="size">{{ it.is_dir ? '' : formatSize(it.size) }}</span>
        <div class="dates">
          <span>{{ t('trash.deleted', { when: formatDateTime(it.trashed_at) }) }}</span>
          <span class="purge" :title="formatDateTime(it.purge_after)">{{ purgeLabel(it) }}</span>
        </div>
        <div class="actions">
          <button type="button" class="btn" :disabled="busyId === it.id" @click="restore(it)">
            <Icon name="restore" :size="16" />{{ t('trash.restore') }}
          </button>
          <button
            type="button"
            class="icon-btn danger"
            :aria-label="t('trash.deleteAria', { name: it.name })"
            :title="t('trash.deleteTitle')"
            @click="confirming = { kind: 'purge', item: it }"
          >
            <Icon name="trash" :size="18" />
          </button>
        </div>
      </li>
    </ul>

    <ConfirmDialog
      v-if="confirming?.kind === 'purge'"
      :title="t('trash.purgeAsk')"
      :confirm="t('trash.purgeConfirm')"
      :action="() => purge((confirming as { item: TrashItem }).item)"
      @close="confirming = null"
    >
      <p class="msg">
        {{ t('trash.purgeMsg', { name: confirming.item.name }) }}
      </p>
    </ConfirmDialog>
    <ConfirmDialog
      v-else-if="confirming?.kind === 'empty'"
      :title="t('trash.emptyAsk')"
      :confirm="t('trash.emptyConfirm')"
      :action="empty"
      @close="confirming = null"
    >
      <p class="msg">
        {{ t('trash.emptyMsg', { count: items.length }) }}
      </p>
    </ConfirmDialog>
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
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 24px 4px;
}
.titles {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.crumbs {
  display: flex;
  align-items: center;
  gap: 4px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.crumbs a {
  color: var(--color-text-muted);
  text-decoration: none;
}
.crumbs a:hover {
  color: var(--color-text);
  text-decoration: underline;
}
h1 {
  font-family: var(--font-display);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.note {
  margin: 4px 24px 12px;
  color: var(--color-text-muted);
  font-size: 13px;
}
.list {
  margin: 0;
  padding: 0 24px 24px;
  list-style: none;
}
.row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) 80px minmax(0, 220px) auto;
  align-items: center;
  gap: 16px;
  min-height: 60px;
  padding: 8px 8px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.info {
  display: flex;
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
  font-size: 13px;
  font-weight: 600;
}
.meta,
.size,
.dates {
  color: var(--color-text-muted);
  font-size: 12px;
}
.size {
  text-align: right;
}
.dates {
  display: flex;
  flex-direction: column;
}
.purge {
  color: var(--color-warn-text);
}
.actions {
  display: flex;
  align-items: center;
  gap: 4px;
}
.danger {
  color: var(--color-danger);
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
.msg {
  margin: 0;
  font-size: 14px;
  line-height: 1.5;
}

@media (max-width: 900px) {
  .row {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }
  .size,
  .dates {
    display: none;
  }
}
</style>
