<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { describeError } from '../api/client'
import { sortInbox } from '../api/sorting'
import { acceptInboxItem, dismissInboxItem, listInbox, undoInboxItem } from '../api/spaces'
import type { InboxItem, InboxResult } from '../api/types'
import ConflictDialog from '../components/ConflictDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import MoveToSpaceDialog from '../components/MoveToSpaceDialog.vue'
import NodeThumb from '../components/NodeThumb.vue'
import ReceivingFolderSetup from '../components/ReceivingFolderSetup.vue'
import SortingRulesDialog from '../components/SortingRulesDialog.vue'
import { useDriveUpload } from '../composables/drive/useDriveUpload'
import { refreshInboxCount, setInboxCount } from '../composables/useInbox'
import { onJobFinished, trackJob } from '../composables/useJobs'
import { moveFinishedTick, trackMoveJob } from '../composables/useMoveJobs'
import { loadReceiving, useReceiving } from '../composables/useReceiving'
import { pushToast } from '../composables/useToasts'
import { onUploadDone } from '../composables/useUploads'
import { acceptable, inboxKey, inboxSubtitle, isUnit, itemOrigin, landsInReceiving, relativeToFolder } from '../lib/inbox'
import { BATCH_CONCURRENCY, mapLimit } from '../lib/mapLimit'
import { suggestionReason } from '../lib/serverReasons'
import { t } from '../i18n/inbox'
import { t as tr } from '../i18n/sorting'
import { formatSize } from '../lib/format'

const { enabled, receiving } = useReceiving()

/** What was done with an entry during this visit: where it went, and whether it is still on its way. */
interface Decision {
  label: string
  moving: boolean
}

const items = shallowRef<InboxItem[]>([])
const folderPath = ref('/')
const problem = ref<InboxResult['problem']>(null)
const loading = ref(true)
const error = ref<string | null>(null)
/** Entries decided during this visit, by key: shown as "Sorted" until the next refresh. */
const decided = ref<ReadonlyMap<string, Decision>>(new Map())
const busy = ref<ReadonlySet<string>>(new Set())
/** Units that are open: their entries, or 'loading'. */
const expanded = ref<ReadonlyMap<string, readonly InboxItem[] | 'loading'>>(new Map())
const selectedKey = ref<string | null>(null)
const picking = ref<InboxItem | null>(null)
const acceptingAll = ref(false)
const showRules = ref(false)
let ctrl: AbortController | null = null

interface Row {
  item: InboxItem
  depth: number
  /** The row stands for the content of an open unit that is still being read. */
  loading?: boolean
}

/** The entries as rows: each open unit is followed by its own entries, indented. */
const rows = computed<Row[]>(() => {
  const out: Row[] = []
  const walk = (list: readonly InboxItem[], depth: number): void => {
    for (const item of list) {
      out.push({ item, depth })
      const open = expanded.value.get(inboxKey(item))
      if (open === 'loading') out.push({ item, depth: depth + 1, loading: true })
      else if (open) walk(open, depth + 1)
    }
  }
  walk(items.value, 0)
  return out
})
const flat = computed(() => rows.value.filter((r) => !r.loading).map((r) => r.item))
const decidedKeys = computed(() => new Set(decided.value.keys()))
const waiting = computed(() => items.value.filter((i) => !decided.value.has(inboxKey(i))))
const suggested = computed(() => acceptable(flat.value, decidedKeys.value))
const selected = computed(() => flat.value.find((i) => inboxKey(i) === selectedKey.value) ?? items.value[0] ?? null)

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const res = await listInbox(undefined, mine.signal)
    if (mine.signal.aborted) return
    items.value = res.items
    folderPath.value = res.path
    problem.value = res.problem
    decided.value = new Map()
    expanded.value = new Map()
    error.value = null
    setInboxCount(res.enabled ? res.count : 0)
  } catch (e) {
    if (mine.signal.aborted) return
    items.value = []
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void loadReceiving()
void load()
onBeforeUnmount(() => ctrl?.abort())
// Turning the folder on or off from this page (or elsewhere) changes what there is to list; so does a move to
// another space that ends in the background.
watch(enabled, () => void load())
watch(moveFinishedTick, () => void load())
onBeforeUnmount(onJobFinished((job) => {
  if (job.kind === 'inbox.sort') void load()
}))

function setBusy(key: string, on: boolean): void {
  const next = new Set(busy.value)
  if (on) next.add(key)
  else next.delete(key)
  busy.value = next
}

function decide(key: string, d: Decision): void {
  decided.value = new Map(decided.value).set(key, d)
}

/** Opens or closes a unit (a subfolder): its entries are listed, and can be sorted one by one. */
async function toggle(it: InboxItem): Promise<void> {
  const key = inboxKey(it)
  const next = new Map(expanded.value)
  if (next.has(key)) {
    next.delete(key)
    expanded.value = next
    return
  }
  next.set(key, 'loading')
  expanded.value = next
  try {
    const res = await listInbox(relativeToFolder(it.node.path, folderPath.value))
    expanded.value = new Map(expanded.value).set(key, res.items)
  } catch (e) {
    const rest = new Map(expanded.value)
    rest.delete(key)
    expanded.value = rest
    pushToast(describeError(e), { kind: 'error' })
  }
}

/** Moves the entry; throws when the server refuses (the callers report it). Returns what to tell the user. */
async function accept(it: InboxItem, destination?: string, destSpaceId?: string, destSpaceName?: string): Promise<{ text: string; moving: boolean }> {
  const key = inboxKey(it)
  setBusy(key, true)
  try {
    const res = await acceptInboxItem(it.space_id, it.node.id, destination, destSpaceId)
    const space = destSpaceName ?? it.suggestion?.space_name ?? ''
    let out: { text: string; moving: boolean }
    if (res.job) {
      trackMoveJob(res.job, space)
      out = { text: t('inbox.movingToSpace', { name: it.node.name, space }), moving: true }
      decide(key, { label: t('inbox.movingNow'), moving: true })
    } else {
      const path = res.node?.path ?? ''
      out = { text: t('inbox.moved', { name: it.node.name, path }), moving: false }
      decide(key, { label: path, moving: false })
    }
    void refreshInboxCount()
    return out
  } finally {
    setBusy(key, false)
  }
}

function report(it: InboxItem, r: { text: string; moving: boolean }): void {
  // A move to another space cannot be undone: its entry is no longer in the folder.
  pushToast(r.text, r.moving ? { kind: 'info' } : { kind: 'success', action: { label: t('inbox.undo'), run: () => undo(it) } })
}

async function acceptClicked(it: InboxItem): Promise<void> {
  try {
    report(it, await accept(it))
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}

/** Action of the folder picker: errors are shown in the dialog. */
async function acceptTo(it: InboxItem, destSpaceId: string, destSpaceName: string, destination: string): Promise<void> {
  report(it, await accept(it, destination, destSpaceId, destSpaceName))
}

/** From this many entries on, "Accept all" is a background job. */
const JOB_FROM = 30
/** Largest job the server accepts. */
const MAX_JOB_ITEMS = 5000

async function acceptAll(): Promise<void> {
  const todo = suggested.value
  if (todo.length === 0) return
  acceptingAll.value = true
  // Many entries, or a move to another space: one background job, which goes on when the page is closed.
  if (todo.length > JOB_FROM || todo.some((it) => it.suggestion?.space_id !== it.space_id)) {
    try {
      trackJob(await sortInbox(todo.slice(0, MAX_JOB_ITEMS).map((it) => it.node.id)))
      for (const it of todo.slice(0, MAX_JOB_ITEMS)) decide(inboxKey(it), { label: t('inbox.movingNow'), moving: true })
    } catch (e) {
      pushToast(describeError(e), { kind: 'error' })
    } finally {
      acceptingAll.value = false
    }
    return
  }
  let ok = 0
  let firstError: string | null = null
  const results = await mapLimit(todo, BATCH_CONCURRENCY, (it) => accept(it))
  for (const r of results) {
    if (r.status === 'fulfilled') ok++
    else firstError ??= describeError(r.reason)
  }
  acceptingAll.value = false
  const failed = todo.length - ok
  if (ok > 0) pushToast(t('inbox.sortedCount', { count: ok }), { kind: 'success' })
  if (failed > 0) pushToast(t('inbox.failed', { count: failed, error: firstError ?? '' }).trimEnd(), { kind: 'error' })
}

async function dismiss(it: InboxItem): Promise<void> {
  const key = inboxKey(it)
  setBusy(key, true)
  try {
    await dismissInboxItem(it.space_id, it.node.id)
    items.value = items.value.filter((i) => inboxKey(i) !== key)
    const open = new Map(expanded.value)
    for (const [k, list] of open) if (list !== 'loading') open.set(k, list.filter((i) => inboxKey(i) !== key))
    expanded.value = open
    void refreshInboxCount()
    pushToast(t('inbox.stays', { name: it.node.name }), { action: { label: t('inbox.undo'), run: () => undo(it) } })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    setBusy(key, false)
  }
}

/** Moves an accepted entry back or returns a dismissed one to the inbox. */
async function undo(it: InboxItem): Promise<void> {
  try {
    await undoInboxItem(it.space_id, it.node.id)
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
    return
  }
  await load() // the entry may have got another name: take the server's word
}

const dec = (it: InboxItem): Decision | undefined => decided.value.get(inboxKey(it))

// Uploads go to the receiving folder by its space and path (explicit, so that folders can be created in it).
const uploadProblem = computed(() => receiving.value?.problem ?? problem.value)
const canUpload = computed(() => enabled.value && receiving.value !== null && uploadProblem.value === null)
const uploadBlockedReason = computed(() => {
  if (uploadProblem.value === 'offline') return t('receiving.problemOffline')
  if (uploadProblem.value === 'read_only') return t('receiving.problemReadOnly')
  return ''
})
const upload = useDriveUpload({
  spaceId: () => receiving.value?.space_id ?? '',
  path: () => receiving.value?.path ?? '/',
  nodes: () => items.value.map((i) => i.node),
  canWrite: () => canUpload.value,
  reload: () => void load(),
})
const { fileInput, folderInput, dragging, conflict } = upload

// New uploads show up as items to sort once they are finished: refresh a moment after the last one landed.
let refreshTimer: ReturnType<typeof setTimeout> | undefined
const stopUploadWatch = onUploadDone((u) => {
  if (!receiving.value || !landsInReceiving(u, receiving.value)) return
  clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => void load(), 600)
})
onBeforeUnmount(() => {
  stopUploadWatch()
  clearTimeout(refreshTimer)
})
</script>

<template>
  <section class="view" v-on="upload.zoneHandlers">
    <div class="head">
      <div class="titles">
        <h1>{{ t('inbox.title') }}</h1>
        <p v-if="enabled" class="sub">{{ inboxSubtitle(waiting.length) }}</p>
      </div>
      <div v-if="enabled" class="head-actions">
        <button type="button" class="btn" :disabled="!canUpload" :title="uploadBlockedReason" @click="fileInput?.click()"><Icon name="upload" :size="16" />{{ t('inbox.upload') }}</button>
        <button type="button" class="btn" :disabled="!canUpload" :title="uploadBlockedReason" @click="folderInput?.click()"><Icon name="upload" :size="16" />{{ t('inbox.uploadFolder') }}</button>
        <button type="button" class="btn" @click="showRules = true"><Icon name="sliders" :size="16" />{{ tr('rules.open') }}</button>
        <button v-if="suggested.length > 0" type="button" class="btn btn-primary" :disabled="acceptingAll" @click="acceptAll">
          <Icon name="check" :size="16" />{{ acceptingAll ? t('inbox.sorting') : t('inbox.acceptAll') }}
        </button>
      </div>
    </div>

    <div v-if="!enabled" class="setup">
      <ReceivingFolderSetup />
    </div>
    <div v-else-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load">{{ t('inbox.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('inbox.loading') }}</p>
    </div>
    <div v-else-if="problem" class="state" role="status">
      <Icon name="alert" :size="32" />
      <p>{{ t('inbox.offline') }}</p>
    </div>
    <div v-else-if="items.length === 0" class="state">
      <Icon name="inbox" :size="40" />
      <p class="big">{{ t('inbox.emptyTitle') }}</p>
      <p>{{ t('inbox.emptyHint') }}</p>
    </div>
    <div v-else class="body">
      <div class="main">
        <table class="tbl">
          <thead>
            <tr>
              <th scope="col">{{ t('inbox.colFile') }}</th>
              <th scope="col">{{ t('inbox.colDestination') }}</th>
              <th scope="col"><span class="visually-hidden">{{ t('inbox.colActions') }}</span></th>
            </tr>
          </thead>
          <tbody>
            <template v-for="row in rows" :key="`${inboxKey(row.item)}${row.loading ? '#loading' : ''}`">
              <tr v-if="row.loading" class="loadingrow">
                <td colspan="3" :style="{ paddingLeft: `${row.depth * 24 + 8}px` }" role="status">{{ t('inbox.expandLoading', { name: row.item.node.name }) }}</td>
              </tr>
              <tr v-else :class="{ sel: selected && inboxKey(selected) === inboxKey(row.item), done: dec(row.item) }">
                <td class="file">
                  <div class="cell" :style="{ paddingLeft: `${row.depth * 24}px` }">
                    <button
                      v-if="isUnit(row.item)"
                      type="button"
                      class="icon-btn"
                      :aria-expanded="expanded.has(inboxKey(row.item))"
                      :aria-label="expanded.has(inboxKey(row.item)) ? t('inbox.collapse', { name: row.item.node.name }) : t('inbox.expand', { name: row.item.node.name })"
                      @click="toggle(row.item)"
                    >
                      <Icon :name="expanded.has(inboxKey(row.item)) ? 'chevronDown' : 'chevronRight'" :size="16" />
                    </button>
                    <button type="button" class="pick" :aria-label="t('inbox.showDetails', { name: row.item.node.name })" @click="selectedKey = inboxKey(row.item)">
                      <Icon v-if="isUnit(row.item)" name="folder" :size="22" class="fold" />
                      <span v-else class="thumbbox">
                        <FileIcon :name="row.item.node.name" size="sm" />
                        <NodeThumb v-if="row.item.node.media" :space-id="row.item.space_id" :node-id="row.item.node.id" :media="row.item.node.media" />
                      </span>
                      <span class="info">
                        <span class="name" :title="row.item.node.name">{{ row.item.node.name }}</span>
                        <span class="meta">{{ isUnit(row.item) ? t('inbox.unit', { count: row.item.children }) : itemOrigin(row.item) }}</span>
                      </span>
                    </button>
                  </div>
                </td>
                <td class="dest">
                  <template v-if="dec(row.item)">
                    <span class="ok"><Icon name="check" :size="16" />{{ dec(row.item)?.moving ? t('inbox.movingNow') : t('inbox.sorted') }}</span>
                    <span v-if="!dec(row.item)?.moving" class="reason">{{ dec(row.item)?.label }}</span>
                  </template>
                  <template v-else-if="row.item.suggestion">
                    <span class="path"><Icon name="folder" :size="16" class="fold" /><span class="p">{{ t('inbox.destinationIn', { path: row.item.suggestion.path, space: row.item.suggestion.space_name }) }}</span></span>
                    <span class="reason">{{ suggestionReason(row.item.suggestion) }}<span v-if="row.item.suggestion.new_folder" class="new">{{ t('inbox.newFolder') }}</span></span>
                  </template>
                  <span v-else class="reason none">{{ t('inbox.noSuggestion') }}</span>
                </td>
                <td class="actions">
                  <template v-if="dec(row.item)">
                    <button v-if="!dec(row.item)?.moving" type="button" class="btn" :disabled="busy.has(inboxKey(row.item))" @click="undo(row.item)">
                      <Icon name="restore" :size="16" />{{ t('inbox.undo') }}
                    </button>
                  </template>
                  <template v-else>
                    <span v-if="row.item.read_only" class="ro-note" :title="t('inbox.readOnlyTitle')">
                      <Icon name="lock" :size="14" />{{ t('inbox.readOnly') }}
                    </span>
                    <template v-else>
                      <button v-if="row.item.suggestion" type="button" class="btn btn-primary" :disabled="busy.has(inboxKey(row.item))" @click="acceptClicked(row.item)">
                        {{ t('inbox.accept') }}
                      </button>
                      <button type="button" class="btn" :disabled="busy.has(inboxKey(row.item))" @click="picking = row.item">
                        {{ row.item.suggestion ? t('inbox.elsewhere') : t('inbox.chooseFolder') }}
                      </button>
                    </template>
                    <button
                      type="button"
                      class="icon-btn"
                      :disabled="busy.has(inboxKey(row.item))"
                      :aria-label="t('inbox.dismiss', { name: row.item.node.name })"
                      :title="t('inbox.leave')"
                      @click="dismiss(row.item)"
                    >
                      <Icon name="x" :size="18" />
                    </button>
                  </template>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>

      <aside v-if="selected" class="panel" :aria-label="t('inbox.why')">
        <div v-if="selected.node.media" class="bigthumb">
          <FileIcon :name="selected.node.name" size="lg" />
          <NodeThumb :key="inboxKey(selected)" :space-id="selected.space_id" :node-id="selected.node.id" :media="selected.node.media" />
        </div>
        <h2>{{ t('inbox.why') }}</h2>
        <dl>
          <dt>{{ t('inbox.file') }}</dt>
          <dd>{{ selected.node.name }} <span v-if="!isUnit(selected)" class="muted">· {{ formatSize(selected.node.size) }}</span></dd>
          <dt>{{ t('inbox.origin') }}</dt>
          <dd>
            {{ t('inbox.descReceived') }}
            <span class="muted">· {{ itemOrigin(selected) }}</span>
          </dd>
          <dt>{{ t('inbox.reason') }}</dt>
          <dd>{{ selected.suggestion ? suggestionReason(selected.suggestion) : t('inbox.noReason') }}</dd>
          <dt>{{ t('inbox.destination') }}</dt>
          <dd>{{ selected.suggestion ? t('inbox.destinationIn', { path: selected.suggestion.path, space: selected.suggestion.space_name }) : '—' }}</dd>
        </dl>
      </aside>
    </div>

    <div v-if="dragging" class="drop" aria-hidden="true">
      <Icon name="upload" :size="36" />
      <span>{{ t('inbox.dropToUpload') }}</span>
    </div>

    <input ref="fileInput" class="visually-hidden" type="file" multiple tabindex="-1" aria-hidden="true" @change="upload.onFilesPicked" />
    <input ref="folderInput" class="visually-hidden" type="file" webkitdirectory tabindex="-1" aria-hidden="true" @change="upload.onFolderPicked" />
    <ConflictDialog v-if="conflict" :name="conflict.name" :remaining="conflict.remaining" @answer="(choice, all) => conflict?.resolve({ choice, all })" />

    <SortingRulesDialog v-if="showRules" @close="showRules = false" @changed="load" />
    <MoveToSpaceDialog
      v-if="picking"
      :space-id="picking.space_id"
      :items="[picking.node]"
      include-current
      :action="(spaceId, spaceName, dest) => acceptTo(picking as InboxItem, spaceId, spaceName, dest)"
      @close="picking = null"
    />
  </section>
</template>

<style scoped>
.thumbbox {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 48px;
  height: 48px;
  overflow: hidden;
  border-radius: 8px;
}
/* The length of a video does not fit in the small square. */
.thumbbox :deep(.badge) {
  bottom: 4px;
  left: 4px;
  padding: 3px;
}
.thumbbox :deep(.badge > span:not(.visually-hidden)) {
  display: none;
}
.bigthumb {
  position: relative;
  display: grid;
  place-items: center;
  aspect-ratio: 4 / 3;
  margin-top: 8px;
  overflow: hidden;
  border-radius: 12px;
  background: var(--color-surface-2);
}
.bigthumb :deep(img) {
  object-fit: contain;
  background: var(--color-surface-2);
}
.new {
  flex: none;
  align-self: center;
  margin-left: 8px;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
  font-size: 11px;
  font-weight: 600;
}
.cell {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.setup {
  max-width: 640px;
  padding: 8px 24px 24px;
}
.loadingrow td {
  color: var(--color-text-muted);
  font-size: 13px;
}
.head-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.drop {
  position: absolute;
  inset: 8px;
  z-index: 20;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  border: 2px dashed var(--color-accent);
  border-radius: var(--radius-xl);
  background: color-mix(in srgb, var(--color-accent-softer) 92%, transparent);
  color: var(--color-accent-text);
  font-size: 16px;
  font-weight: 600;
  pointer-events: none;
}
.view {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}
.ro-note {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--text-muted, inherit);
  font-size: 0.8125rem;
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 24px 12px;
}
.titles {
  display: flex;
  flex-direction: column;
  gap: 2px;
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
.body {
  display: flex;
  flex: 1;
  min-height: 0;
}
.main {
  flex: 1;
  min-width: 0;
  padding: 0 24px 24px;
  overflow: auto;
}
.tbl {
  width: 100%;
  border-collapse: collapse;
}
th {
  padding: 6px 8px;
  border-bottom: 1px solid var(--color-border);
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 600;
  text-align: left;
}
td {
  padding: 8px;
  border-bottom: 1px solid var(--color-border-subtle);
  vertical-align: middle;
}
tr.sel td {
  background: var(--color-hover);
}
.file {
  width: 38%;
  max-width: 0;
}
.pick {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  min-width: 0;
  padding: 0;
  border: none;
  background: transparent;
  color: inherit;
  text-align: left;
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
/* The end of the path tells the most: it wraps rather than being cut. */
.p {
  overflow-wrap: anywhere;
}
.name {
  font-size: 14px;
  font-weight: 600;
}
.meta,
.reason {
  color: var(--color-text-muted);
  font-size: 12px;
}
.dest {
  width: 34%;
  max-width: 0;
}
.dest > * {
  display: flex;
}
.path {
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: 14px;
}
.fold {
  flex: none;
  color: var(--color-accent);
}
.none {
  font-size: 13px;
}
.ok {
  align-items: center;
  gap: 6px;
  color: var(--color-ok);
  font-size: 14px;
  font-weight: 600;
}
.actions {
  white-space: nowrap;
  text-align: right;
}
.actions > * {
  margin-left: 6px;
}
tr.done .name {
  color: var(--color-text-muted);
}
.panel {
  flex: none;
  width: 280px;
  padding: 0 24px 24px 8px;
  overflow: auto;
}
.panel h2 {
  margin: 8px 0 12px;
  font-size: 15px;
  font-weight: 600;
}
dl {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0;
}
dt {
  margin-top: 8px;
  color: var(--color-text-muted);
  font-size: 12px;
  font-weight: 600;
}
dd {
  margin: 0;
  font-size: 13px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}
.muted {
  color: var(--color-text-muted);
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

@media (max-width: 1100px) {
  .panel {
    display: none;
  }
}
/* Narrow screens: the item, its destination and the buttons below each other. */
@media (max-width: 760px) {
  .tbl,
  .tbl tbody,
  .tbl tr,
  .tbl td {
    display: block;
  }
  .tbl thead {
    display: none;
  }
  .tbl tr {
    padding: 8px 0;
    border-bottom: 1px solid var(--color-border-subtle);
  }
  .tbl td {
    width: auto;
    max-width: none;
    padding: 4px 8px;
    border-bottom: none;
  }
  .tbl .dest {
    padding-left: 68px;
  }
}
</style>
