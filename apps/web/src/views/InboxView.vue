<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { describeError } from '../api/client'
import { acceptInboxItem, dismissInboxItem, listInbox, undoInboxItem } from '../api/spaces'
import type { InboxItem, SkippedSpace } from '../api/types'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import MoveDialog from '../components/MoveDialog.vue'
import SkippedNotice from '../components/SkippedNotice.vue'
import { refreshInboxCount, setInboxCount } from '../composables/useInbox'
import { pushToast } from '../composables/useToasts'
import { acceptable, inboxKey, inboxSubtitle, itemOrigin, originDescription, relativeTime } from '../lib/inbox'
import { BATCH_CONCURRENCY, mapLimit } from '../lib/mapLimit'
import { suggestionReason } from '../lib/serverReasons'
import { t } from '../i18n/inbox'
import { formatSize } from '../lib/format'

const items = shallowRef<InboxItem[]>([])
const skipped = shallowRef<SkippedSpace[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
/** Items accepted during this visit, by key, with their new path: shown as "Sorted" until the next refresh. */
const decided = ref<ReadonlyMap<string, string>>(new Map())
const busy = ref<ReadonlySet<string>>(new Set())
const selectedKey = ref<string | null>(null)
const picking = ref<InboxItem | null>(null)
const acceptingAll = ref(false)
let ctrl: AbortController | null = null

const decidedKeys = computed(() => new Set(decided.value.keys()))
const waiting = computed(() => items.value.filter((i) => !decided.value.has(inboxKey(i))))
const suggested = computed(() => acceptable(items.value, decidedKeys.value))
const selected = computed(() => items.value.find((i) => inboxKey(i) === selectedKey.value) ?? items.value[0] ?? null)

async function load(): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const res = await listInbox(mine.signal)
    if (mine.signal.aborted) return
    items.value = res.items
    skipped.value = res.skipped_spaces
    decided.value = new Map()
    error.value = null
    setInboxCount(res.count)
  } catch (e) {
    if (mine.signal.aborted) return
    items.value = []
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void load()
onBeforeUnmount(() => ctrl?.abort())

function setBusy(key: string, on: boolean): void {
  const next = new Set(busy.value)
  if (on) next.add(key)
  else next.delete(key)
  busy.value = next
}

/** Moves the file; throws when the server refuses (the callers report it). */
async function accept(it: InboxItem, destination?: string): Promise<string> {
  const key = inboxKey(it)
  setBusy(key, true)
  try {
    const node = await acceptInboxItem(it.space_id, it.node.id, destination)
    decided.value = new Map(decided.value).set(key, node.path)
    void refreshInboxCount()
    return node.path
  } finally {
    setBusy(key, false)
  }
}

async function acceptClicked(it: InboxItem): Promise<void> {
  try {
    const path = await accept(it)
    pushToast(t('inbox.moved', { name: it.node.name, path }), { kind: 'success', action: { label: t('inbox.undo'), run: () => undo(it) } })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  }
}

/** Action of the folder picker: errors are shown in the dialog. */
async function acceptTo(it: InboxItem, destination: string): Promise<void> {
  const path = await accept(it, destination)
  pushToast(t('inbox.moved', { name: it.node.name, path }), { kind: 'success', action: { label: t('inbox.undo'), run: () => undo(it) } })
}

async function acceptAll(): Promise<void> {
  const todo = suggested.value
  if (todo.length === 0) return
  acceptingAll.value = true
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
    void refreshInboxCount()
    pushToast(t('inbox.stays', { name: it.node.name }), { action: { label: t('inbox.undo'), run: () => undo(it) } })
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    setBusy(key, false)
  }
}

/** Moves an accepted file back or returns a dismissed one to the inbox. */
async function undo(it: InboxItem): Promise<void> {
  try {
    await undoInboxItem(it.space_id, it.node.id)
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
    return
  }
  await load() // the file may have got another name: take the server's word
}
</script>

<template>
  <section class="view">
    <div class="head">
      <div class="titles">
        <h1>{{ t('inbox.title') }}</h1>
        <p class="sub">{{ inboxSubtitle(waiting.length) }}</p>
      </div>
      <button type="button" class="btn btn-primary" :disabled="suggested.length === 0 || acceptingAll" @click="acceptAll">
        <Icon name="check" :size="16" />{{ acceptingAll ? t('inbox.sorting') : t('inbox.acceptAll') }}
      </button>
    </div>
    <SkippedNotice :spaces="skipped" />

    <div v-if="error" class="state" role="alert">
      <Icon name="alert" :size="32" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="load">{{ t('inbox.tryAgain') }}</button>
    </div>
    <div v-else-if="loading && items.length === 0" class="state" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('inbox.loading') }}</p>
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
            <tr v-for="it in items" :key="inboxKey(it)" :class="{ sel: selected && inboxKey(selected) === inboxKey(it), done: decided.has(inboxKey(it)) }">
              <td class="file">
                <button type="button" class="pick" :aria-label="t('inbox.showDetails', { name: it.node.name })" @click="selectedKey = inboxKey(it)">
                  <FileIcon :name="it.node.name" size="sm" />
                  <span class="info">
                    <span class="name" :title="it.node.name">{{ it.node.name }}</span>
                    <span class="meta">{{ itemOrigin(it) }}</span>
                  </span>
                </button>
              </td>
              <td class="dest">
                <template v-if="decided.has(inboxKey(it))">
                  <span class="ok"><Icon name="check" :size="16" />{{ t('inbox.sorted') }}</span>
                  <span class="reason">{{ decided.get(inboxKey(it)) }}</span>
                </template>
                <template v-else-if="it.suggestion">
                  <span class="path"><Icon name="folder" :size="16" class="fold" /><span class="p">{{ it.suggestion.path }}</span></span>
                  <span class="reason">{{ suggestionReason(it.suggestion) }}</span>
                </template>
                <span v-else class="reason none">{{ t('inbox.noSuggestion') }}</span>
              </td>
              <td class="actions">
                <template v-if="decided.has(inboxKey(it))">
                  <button type="button" class="btn" :disabled="busy.has(inboxKey(it))" @click="undo(it)">
                    <Icon name="restore" :size="16" />{{ t('inbox.undo') }}
                  </button>
                </template>
                <template v-else>
                  <span v-if="it.read_only" class="ro-note" :title="t('inbox.readOnlyTitle')">
                    <Icon name="lock" :size="14" />{{ t('inbox.readOnly') }}
                  </span>
                  <template v-else>
                    <button v-if="it.suggestion" type="button" class="btn btn-primary" :disabled="busy.has(inboxKey(it))" @click="acceptClicked(it)">
                      {{ t('inbox.accept') }}
                    </button>
                    <button type="button" class="btn" :disabled="busy.has(inboxKey(it))" @click="picking = it">
                      {{ it.suggestion ? t('inbox.elsewhere') : t('inbox.chooseFolder') }}
                    </button>
                  </template>
                  <button
                    type="button"
                    class="icon-btn"
                    :disabled="busy.has(inboxKey(it))"
                    :aria-label="t('inbox.dismiss', { name: it.node.name })"
                    :title="t('inbox.leave')"
                    @click="dismiss(it)"
                  >
                    <Icon name="x" :size="18" />
                  </button>
                </template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <aside v-if="selected" class="panel" :aria-label="t('inbox.why')">
        <h2>{{ t('inbox.why') }}</h2>
        <dl>
          <dt>{{ t('inbox.file') }}</dt>
          <dd>{{ selected.node.name }} <span class="muted">· {{ formatSize(selected.node.size) }}</span></dd>
          <dt>{{ t('inbox.origin') }}</dt>
          <dd>
            {{ originDescription(selected.source) }}
            <span class="muted">· {{ selected.space_name }}, {{ relativeTime(selected.added_at) }}</span>
          </dd>
          <dt>{{ t('inbox.reason') }}</dt>
          <dd>{{ selected.suggestion ? suggestionReason(selected.suggestion) : t('inbox.noReason') }}</dd>
          <dt>{{ t('inbox.destination') }}</dt>
          <dd>{{ selected.suggestion ? selected.suggestion.path : '—' }}</dd>
        </dl>
      </aside>
    </div>

    <MoveDialog
      v-if="picking"
      :space-id="picking.space_id"
      :space-name="picking.space_name"
      :items="[picking.node]"
      start="/"
      :action="(dest) => acceptTo(picking as InboxItem, dest)"
      @close="picking = null"
    />
  </section>
</template>

<style scoped>
.view {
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
.meta,
.p {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
@media (max-width: 760px) {
  .dest {
    display: none;
  }
  .file {
    width: auto;
    max-width: none;
  }
}
</style>
