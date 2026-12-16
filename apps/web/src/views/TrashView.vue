<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { describeError } from '../api/client'
import { startEmptyTrash, startTrashJobs } from '../api/jobs'
import { listAllTrash, purgeTrashItems, restoreTrashItems, type SkippedSpace, type TrashEntry } from '../api/trash'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import InfiniteLoader from '../components/InfiniteLoader.vue'
import VirtualGrid from '../components/VirtualGrid.vue'
import { onJobFinished, trackJob } from '../composables/useJobs'
import { pushToast } from '../composables/useToasts'
import { useSpaces } from '../composables/useSpaces'
import { daysUntil, formatDateTime, formatSize } from '../lib/format'
import { normalizeQuery, queryParam } from '../lib/search'
import { SYNC_MAX, afterBatch, appendUnique, pruneSelection, skippedNames, toggleAll, toggleSelected, toRefs, trashKey } from '../lib/trash'
import { t } from '../i18n/drive'
import { trashUrl } from '../router/routes'
import { useRoute } from '../router/useRoute'

// The trash of every space in one list (each space keeps its own trash on the server), optionally filtered on one
// space with ?space=ID. Pages of 200 are loaded while scrolling; only the visible rows are rendered.

const PAGE = 200
const ROW = 60

const { search, navigate } = useRoute()
const { byId, spaces } = useSpaces()

const filter = computed(() => queryParam(search.value, 'space') ?? '')
const filterName = computed(() => byId.value.get(filter.value)?.name ?? '')
// The header search box filters the list by name, through ?q= (the server does the matching).
const text = computed(() => normalizeQuery(queryParam(search.value, 'q') ?? ''))

const scrollEl = ref<HTMLElement | null>(null)
const items = shallowRef<TrashEntry[]>([])
const cursor = ref<string | null>(null)
const skipped = ref<SkippedSpace[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const busy = ref(false)
const selected = shallowRef<ReadonlySet<string>>(new Set())
const confirming = ref<'purge' | 'empty' | null>(null)
let ctrl: AbortController | null = null

async function load(reset: boolean): Promise<void> {
  if (!reset && ctrl && loading.value) return
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  if (reset) {
    items.value = []
    cursor.value = null
    selected.value = new Set()
  }
  try {
    const page = await listAllTrash({ space: filter.value || undefined, q: text.value || undefined, cursor: reset ? undefined : (cursor.value ?? undefined), limit: PAGE }, mine.signal)
    if (mine.signal.aborted) return
    items.value = reset ? page.items : appendUnique(items.value, page.items)
    cursor.value = page.next_cursor || null
    skipped.value = page.skipped_spaces
    error.value = null
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

watch([filter, text], () => void load(true), { immediate: true })
// A job that changes the trash (this page started it, or another one did) ends: read the list again.
const offJobs = onJobFinished((job) => {
  if (job.kind.startsWith('trash.') || job.kind === 'duplicates.apply') void load(true)
})
onBeforeUnmount(() => {
  ctrl?.abort()
  offJobs()
})

function setFilter(id: string): void {
  navigate(trashUrl(id || undefined, text.value), { replace: true })
}

function purgeLabel(it: TrashEntry): string {
  const d = daysUntil(it.purge_after)
  if (d <= 0) return t('trash.purgeSoon')
  return d === 1 ? t('trash.purgeTomorrow') : t('trash.purgeIn', { count: d })
}

const chosen = computed(() => items.value.filter((e) => selected.value.has(trashKey(e))))
const allChosen = computed(() => items.value.length > 0 && chosen.value.length === items.value.length)

function toggle(e: TrashEntry): void {
  selected.value = toggleSelected(selected.value, trashKey(e))
}

function toggleEvery(): void {
  selected.value = toggleAll(items.value, selected.value)
}

// Runs a bulk operation on `targets`: what succeeded leaves the list, what failed stays and is reported.
async function bulk(targets: TrashEntry[], op: typeof restoreTrashItems, doneKey: 'trash.restoredCount' | 'trash.purgedCount'): Promise<void> {
  if (busy.value || targets.length === 0) return
  // Many items are a background job: the Activity panel follows it and the list reloads when it ends.
  if (targets.length > SYNC_MAX) {
    busy.value = true
    try {
      for (const job of await startTrashJobs(op === restoreTrashItems ? 'restore' : 'purge', toRefs(targets))) trackJob(job)
      selected.value = new Set()
    } catch (e) {
      pushToast(describeError(e), { kind: 'error' })
    } finally {
      busy.value = false
    }
    return
  }
  busy.value = true
  try {
    const res = await op(toRefs(targets))
    items.value = afterBatch(items.value, targets, res.failed)
    selected.value = pruneSelection(items.value, selected.value)
    if (res.done > 0) pushToast(t(doneKey, { count: res.done }), { kind: 'success' })
    if (res.failed.length > 0) pushToast(t('trash.someFailed', { count: res.failed.length, error: res.failed[0]?.error ?? '' }).trimEnd(), { kind: 'error' })
    // The list shrank: fetch more if the end is now in view.
    if (cursor.value === null && items.value.length === 0) void load(true)
  } finally {
    busy.value = false
  }
}

const restoreMany = (targets: TrashEntry[]) => bulk(targets, restoreTrashItems, 'trash.restoredCount')

async function purgeChosen(): Promise<void> {
  await bulk(chosen.value, purgeTrashItems, 'trash.purgedCount')
}

async function empty(): Promise<void> {
  try {
    trackJob(await startEmptyTrash(filter.value || undefined))
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}
</script>

<template>
  <section ref="scrollEl" class="view">
    <div class="head">
      <div class="titles">
        <h1>{{ t('trash.title') }}</h1>
      </div>
      <div class="tools">
        <label class="visually-hidden" for="trash-space">{{ t('trash.space') }}</label>
        <select v-if="spaces.length > 1" id="trash-space" class="chip" :value="filter" @change="setFilter(($event.target as HTMLSelectElement).value)">
          <option value="">{{ t('trash.allSpaces') }}</option>
          <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.name }}</option>
        </select>
        <button type="button" class="btn btn-danger" :disabled="items.length === 0 || busy || text !== ''" :title="text !== '' ? t('trash.emptyFiltered') : undefined" @click="confirming = 'empty'">
          <Icon name="trash" :size="16" />{{ t('trash.empty') }}
        </button>
      </div>
    </div>
    <p class="note">{{ t('trash.note') }}</p>
    <p v-if="skipped.length > 0" class="note warn" role="status">{{ t('trash.skipped', { names: skippedNames(skipped) }) }}</p>

    <div v-if="items.length > 0" class="bar">
      <label class="all">
        <input type="checkbox" :checked="allChosen" :aria-label="t('trash.selectAll')" @change="toggleEvery" />
      </label>
      <template v-if="chosen.length > 0">
        <span class="count">{{ t('trash.selected', { count: chosen.length }) }}</span>
        <button type="button" class="btn" :disabled="busy" @click="restoreMany(chosen)">
          <Icon name="restore" :size="16" />{{ t('trash.restoreSelected') }}
        </button>
        <button type="button" class="btn btn-danger" :disabled="busy" @click="confirming = 'purge'">
          <Icon name="trash" :size="16" />{{ t('trash.deleteSelected') }}
        </button>
      </template>
    </div>

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load(true)">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('common.loading') }}</p>
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="trash" :size="40" />
      <p class="big">{{ text !== '' ? t('search.noMatches', { query: text }) : t('trash.isEmpty') }}</p>
    </div>
    <template v-else>
      <VirtualGrid class="list" :items="items" :item-key="trashKey" :scroller="scrollEl" :row-height="ROW" :columns="1">
        <template #item="{ item: it }">
          <div class="row" :class="{ on: selected.has(trashKey(it)) }">
            <input type="checkbox" :checked="selected.has(trashKey(it))" :aria-label="t('trash.selectItem', { name: it.name })" @change="toggle(it)" />
            <FileIcon :name="it.name" :folder="it.is_dir" size="sm" />
            <div class="info">
              <span class="name" :title="it.name">{{ it.name }}</span>
              <span class="meta" :title="it.original_path">
                <span class="space">{{ it.space_name }}</span> · {{ t('trash.from', { path: it.original_path }) }}
              </span>
            </div>
            <span class="size">{{ it.is_dir ? '' : formatSize(it.size) }}</span>
            <div class="dates">
              <span>{{ t('trash.deleted', { when: formatDateTime(it.trashed_at) }) }}</span>
              <span class="purge" :title="formatDateTime(it.purge_after)">{{ purgeLabel(it) }}</span>
            </div>
            <div class="actions">
              <button type="button" class="btn" :disabled="busy" @click="restoreMany([it])">
                <Icon name="restore" :size="16" />{{ t('trash.restore') }}
              </button>
            </div>
          </div>
        </template>
      </VirtualGrid>
      <InfiniteLoader :load="() => load(false)" :done="cursor === null || error !== null" :label="t('trash.loadMore')" :loading-label="t('common.loading')" />
    </template>

    <ConfirmDialog
      v-if="confirming === 'purge'"
      :title="t('trash.purgeManyAsk', { count: chosen.length })"
      :confirm="t('trash.purgeConfirm')"
      :action="purgeChosen"
      @close="confirming = null"
    >
      <p class="msg">{{ t('trash.purgeManyMsg', { count: chosen.length }) }}</p>
    </ConfirmDialog>
    <ConfirmDialog
      v-else-if="confirming === 'empty'"
      :title="t('trash.emptyAsk')"
      :confirm="t('trash.emptyConfirm')"
      :action="empty"
      @close="confirming = null"
    >
      <p class="msg">{{ filter ? t('trash.emptySpaceMsg', { space: filterName }) : t('trash.emptyAllMsg') }}</p>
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
.tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.note.warn {
  color: var(--color-warn-text);
}
.bar {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 44px;
  padding: 0 32px;
}
.count {
  font-size: 13px;
  font-weight: 600;
}
.space {
  font-weight: 600;
}
.row.on {
  background: var(--color-surface-hover, transparent);
}
.list {
  margin: 0;
  padding: 0 24px 24px;
  list-style: none;
}
.row {
  display: grid;
  grid-template-columns: auto auto minmax(0, 1fr) 80px minmax(0, 220px) auto;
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
    grid-template-columns: auto auto minmax(0, 1fr) auto;
  }
  .size,
  .dates {
    display: none;
  }
}
</style>
