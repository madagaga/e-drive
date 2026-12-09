<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import {
  applySuggestions,
  archiveNodes,
  dismissDuplicates,
  keepDuplicates,
  listDuplicates,
  maskNodes,
  unarchiveNodes,
  unmaskNodes,
  type BatchResult,
  type DuplicateGroup,
  type DuplicateKind,
  type DuplicateMember,
  type DuplicateType,
  type TrashedCopy,
} from '../api/duplicates'
import { describeError } from '../api/client'
import { restoreTrashItem } from '../api/spaces'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import NodeThumb from '../components/NodeThumb.vue'
import { markDuplicatesSeen, refreshDuplicates, useDuplicates } from '../composables/useDuplicates'
import { useSpaces } from '../composables/useSpaces'
import { pushToast } from '../composables/useToasts'
import {
  TRASH_NOTE,
  batchPreviewText,
  canArchive,
  choiceOf,
  choiceSummary,
  dimensionsText,
  groupMeta,
  groupName,
  headerLine,
  initialKeep,
  memberKey,
  memberRef,
  reclaimableText,
  toggleKeep,
} from '../lib/duplicates'
import { formatDateTime, formatSize } from '../lib/format'
import { hiddenUrl } from '../router/routes'
import { onLinkClick } from '../router/useRoute'

// Exact copies and similar pictures, group by group: a list of groups on the left, the side-by-side comparison of
// the selected one on the right. The suggested original is pre-selected; nothing happens until a button is pressed,
// and what is discarded goes to the trash (Undo in the toast).

const PAGE = 20

const { summary } = useDuplicates()
const { spaces } = useSpaces()

const tab = ref<DuplicateKind>('exact')
const type = ref<DuplicateType>('all')
const spaceFilter = ref('')
const groups = shallowRef<DuplicateGroup[]>([])
const cursor = ref<string | null>(null)
const total = ref(0)
const loading = ref(true)
const error = ref<string | null>(null)
const selectedId = ref<string | null>(null)
const choices = ref<ReadonlyMap<string, ReadonlySet<string>>>(new Map())
const busy = ref(false)
const batch = ref<BatchResult | null>(null)
let ctrl: AbortController | null = null

const selected = computed(() => groups.value.find((g) => g.id === selectedId.value) ?? groups.value[0] ?? null)
const selectedIndex = computed(() => (selected.value ? groups.value.findIndex((g) => g.id === selected.value?.id) : -1))
const keep = computed<ReadonlySet<string>>(() => {
  const g = selected.value
  return g ? (choices.value.get(g.id) ?? initialKeep(g)) : new Set()
})
const choice = computed(() => (selected.value ? choiceOf(selected.value, keep.value) : null))

async function load(reset: boolean): Promise<void> {
  ctrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  try {
    const page = await listDuplicates(
      { kind: tab.value, type: type.value, space: spaceFilter.value || undefined, cursor: reset ? undefined : (cursor.value ?? undefined), limit: PAGE },
      mine.signal,
    )
    if (mine.signal.aborted) return
    groups.value = reset ? page.items : [...groups.value, ...page.items]
    cursor.value = page.next_cursor
    total.value = page.total
    error.value = null
    if (reset) choices.value = new Map()
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

void load(true)
void refreshDuplicates()
watch([tab, type, spaceFilter], () => {
  selectedId.value = null
  void load(true)
})
// Whoever looks at the page has seen the groups that exist.
watch(() => summary.value?.groups, (n) => n !== undefined && markDuplicatesSeen(n), { immediate: true })
onBeforeUnmount(() => ctrl?.abort())

function setChoice(key: string): void {
  const g = selected.value
  if (!g) return
  choices.value = new Map(choices.value).set(g.id, toggleKeep(keep.value, key))
}

function go(delta: number): void {
  const g = groups.value[selectedIndex.value + delta]
  if (g) selectedId.value = g.id
}

/** Takes the group out of the list after a decision and selects its neighbour. */
function removeGroup(id: string): void {
  const i = groups.value.findIndex((g) => g.id === id)
  const next = groups.value[i + 1] ?? groups.value[i - 1]
  groups.value = groups.value.filter((g) => g.id !== id)
  total.value = Math.max(0, total.value - 1)
  selectedId.value = next?.id ?? null
  void refreshDuplicates()
}

async function undoTrash(items: TrashedCopy[]): Promise<void> {
  let failed = 0
  for (const t of items) {
    try {
      await restoreTrashItem(t.space_id, t.trash_id)
    } catch {
      failed++
    }
  }
  if (failed > 0) pushToast(`${failed} could not be restored from the trash`, { kind: 'error' })
  await load(true)
  void refreshDuplicates()
}

async function run(action: () => Promise<void>): Promise<void> {
  if (busy.value) return
  busy.value = true
  try {
    await action()
  } catch (e) {
    pushToast(describeError(e), { kind: 'error' })
  } finally {
    busy.value = false
  }
}

function sendToTrash(): Promise<void> {
  const g = selected.value
  const c = choice.value
  if (!g || !c || c.discarded.length === 0) return Promise.resolve()
  return run(async () => {
    const res = await keepDuplicates(g.id, c.kept.map(memberRef))
    if (res.failed.length > 0) pushToast(`${res.failed.length} could not be moved: ${res.failed[0]?.error ?? ''}`.trimEnd(), { kind: 'error' })
    if (res.trashed.length > 0) {
      const n = res.trashed.length
      pushToast(`${n === 1 ? '1 copy' : `${n} copies`} moved to the trash`, { kind: 'success', action: { label: 'Undo', run: () => undoTrash(res.trashed) } })
      removeGroup(g.id)
    }
  })
}

function keepAll(): Promise<void> {
  const g = selected.value
  if (!g) return Promise.resolve()
  return run(async () => {
    await dismissDuplicates(g.id)
    pushToast('Kept as they are. They come back only if a new identical file joins.')
    removeGroup(g.id)
  })
}

function flagDiscarded(kind: 'hide' | 'archive'): Promise<void> {
  const g = selected.value
  const c = choice.value
  if (!g || !c || c.discarded.length === 0) return Promise.resolve()
  const refs = c.discarded.map(memberRef)
  return run(async () => {
    if (kind === 'hide') await maskNodes(refs)
    else await archiveNodes(refs)
    const n = refs.length
    const what = n === 1 ? '1 file' : `${n} files`
    pushToast(kind === 'hide' ? `${what} hidden (still on disk)` : `${what} archived`, {
      action: {
        label: 'Undo',
        run: async () => {
          await (kind === 'hide' ? unmaskNodes(refs) : unarchiveNodes(refs))
          await load(true)
          void refreshDuplicates()
        },
      },
    })
    removeGroup(g.id)
  })
}

// ---- Batch ---------------------------------------------------------------------------------

async function openBatch(): Promise<void> {
  await run(async () => {
    const preview = await applySuggestions({ type: type.value, space: spaceFilter.value || undefined, dryRun: true })
    if (preview.groups === 0) {
      pushToast('There is no exact group to apply suggestions to.')
      return
    }
    batch.value = preview
  })
}

async function applyBatch(): Promise<void> {
  const trashed: TrashedCopy[] = []
  let failed = 0
  try {
    for (;;) {
      const r = await applySuggestions({ type: type.value, space: spaceFilter.value || undefined, limit: 100 })
      trashed.push(...r.trashed)
      failed += r.failed
      if (r.remaining === 0 || r.trashed.length === 0) break
    }
  } finally {
    if (trashed.length > 0) {
      const n = trashed.length
      pushToast(`${n === 1 ? '1 copy' : `${n} copies`} moved to the trash`, { kind: 'success', timeout: 15000, action: { label: 'Undo', run: () => undoTrash(trashed) } })
    }
    if (failed > 0) pushToast(`${failed} files were left alone (read-only space or changed since the analysis)`, { kind: 'error' })
    await load(true)
    void refreshDuplicates()
  }
}

function when(m: DuplicateMember): string {
  return m.taken_at ? formatDateTime(m.taken_at) : `${formatDateTime(m.mtime)} (file date)`
}

const showBatch = computed(() => tab.value === 'exact' && (summary.value?.exact_groups ?? 0) > 0)
const analysing = computed(() => (summary.value?.pending_fingerprints ?? 0) > 0)
</script>

<template>
  <section class="view">
    <div class="head">
      <div class="titles">
        <h1>Duplicates</h1>
        <p class="sub">
          <template v-if="summary">
            <strong>{{ headerLine(summary) }}</strong>
            <span v-if="analysing"> · analysing {{ summary.pending_fingerprints }} files…</span>
          </template>
          <span v-else>Loading…</span>
        </p>
      </div>
      <div class="head-actions">
        <a :href="hiddenUrl()" class="btn" @click="onLinkClick($event, hiddenUrl())"><Icon name="hide" :size="16" />Hidden items</a>
        <button v-if="showBatch" type="button" class="btn" :disabled="busy" @click="openBatch">
          Apply suggestions to the {{ summary?.exact_groups }} exact {{ summary?.exact_groups === 1 ? 'group' : 'groups' }}…
        </button>
      </div>
    </div>

    <div class="panes">
      <div class="list-pane">
        <div role="tablist" aria-label="Kind of duplicates" class="tabs">
          <button type="button" role="tab" :aria-selected="tab === 'exact'" :class="{ on: tab === 'exact' }" @click="tab = 'exact'">
            Exact · {{ summary?.exact_groups ?? 0 }}
          </button>
          <button type="button" role="tab" :aria-selected="tab === 'similar'" :class="{ on: tab === 'similar' }" @click="tab = 'similar'">
            Similar · {{ summary?.similar_groups ?? 0 }}
          </button>
        </div>
        <div class="filters">
          <label class="visually-hidden" for="dup-type">Type</label>
          <select id="dup-type" v-model="type" class="chip">
            <option value="all">All files</option>
            <option value="photos">Photos and videos</option>
            <option value="documents">Documents</option>
          </select>
          <label class="visually-hidden" for="dup-space">Space</label>
          <select id="dup-space" v-model="spaceFilter" class="chip">
            <option value="">All spaces</option>
            <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <span class="chip static">Biggest gain first</span>
        </div>

        <div v-if="error" class="state" role="alert">
          <Icon name="alert" :size="28" />
          <p>{{ error }}</p>
          <button type="button" class="btn" @click="load(true)">Try again</button>
        </div>
        <div v-else-if="loading && groups.length === 0" class="state" aria-busy="true">
          <Icon name="refresh" :size="24" class="spin" />
        </div>
        <div v-else-if="groups.length === 0" class="state">
          <Icon name="copy" :size="36" />
          <p class="big">{{ analysing ? 'Still looking…' : 'No duplicates to review' }}</p>
          <p v-if="tab === 'similar'">Pictures that look alike show up once their previews are ready.</p>
        </div>
        <ul v-else class="groups" aria-label="Groups of duplicates">
          <li v-for="g in groups" :key="g.id">
            <button type="button" class="grp" :class="{ sel: selected?.id === g.id }" :aria-current="selected?.id === g.id ? 'true' : undefined" @click="selectedId = g.id">
              <span class="gthumb" aria-hidden="true">
                <NodeThumb v-if="g.members.find((m) => m.suggested)?.media" :space-id="(g.members.find((m) => m.suggested) ?? g.members[0]!).space_id" :node-id="(g.members.find((m) => m.suggested) ?? g.members[0]!).id" :media="(g.members.find((m) => m.suggested) ?? g.members[0]!).media!" />
                <FileIcon v-else :name="groupName(g)" size="sm" />
              </span>
              <span class="ginfo">
                <span class="gname" :title="groupName(g)">{{ groupName(g) }}</span>
                <span class="gmeta">{{ groupMeta(g) }}</span>
              </span>
              <span class="ggain">{{ formatSize(g.reclaimable_bytes) }}</span>
            </button>
          </li>
          <li v-if="cursor" class="more">
            <button type="button" class="btn" :disabled="loading" @click="load(false)">{{ loading ? 'Loading…' : 'Load more' }}</button>
          </li>
        </ul>
      </div>

      <section v-if="selected && choice" class="detail" :aria-label="`Group: ${groupName(selected)}`">
        <div class="dhead">
          <div class="dtitle">
            <span class="dsub">
              Group {{ selectedIndex + 1 }} of {{ total }}
              <template v-if="selected.similarity !== null"> · similar at {{ selected.similarity }}%</template>
              <template v-else> · identical content</template>
            </span>
            <h2>{{ groupName(selected) }} — {{ selected.members.length }} {{ selected.kind === 'exact' ? 'copies' : 'versions' }}</h2>
          </div>
          <button type="button" class="icon-btn bordered" aria-label="Previous group" :disabled="selectedIndex <= 0" @click="go(-1)">
            <Icon name="chevronLeft" :size="18" />
          </button>
          <button type="button" class="icon-btn bordered" aria-label="Next group" :disabled="selectedIndex >= groups.length - 1" @click="go(1)">
            <Icon name="chevronRight" :size="18" />
          </button>
        </div>

        <div class="cards">
          <div v-for="m in selected.members" :key="memberKey(m)" class="card" :class="{ kept: keep.has(memberKey(m)) }">
            <div class="preview">
              <NodeThumb v-if="m.media" :space-id="m.space_id" :node-id="m.id" :media="m.media" />
              <FileIcon v-else :name="m.name" size="lg" />
              <span v-if="m.suggested" class="badge">Suggested original</span>
            </div>
            <div class="cbody">
              <button
                type="button"
                class="pickbtn"
                :class="{ on: keep.has(memberKey(m)) }"
                :aria-pressed="keep.has(memberKey(m))"
                :aria-label="`${keep.has(memberKey(m)) ? 'Keep' : 'Trash'} ${m.name}`"
                @click="setChoice(memberKey(m))"
              >
                <span class="dot" aria-hidden="true" />{{ keep.has(memberKey(m)) ? 'Keep' : 'Trash' }}
              </button>
              <p v-if="m.reason" class="why">{{ m.reason }}<template v-if="m.favorite"> · favourite</template><template v-if="m.albums > 0"> · in {{ m.albums }} {{ m.albums === 1 ? 'album' : 'albums' }}</template></p>
              <dl>
                <dt>Name</dt>
                <dd>{{ m.name }}</dd>
                <dt>Path</dt>
                <dd>{{ m.space_name }} › {{ m.path }}</dd>
                <dt>Size</dt>
                <dd>{{ formatSize(m.size) }}</dd>
                <template v-if="m.media">
                  <dt>Dimensions</dt>
                  <dd>{{ dimensionsText(m) }}</dd>
                  <dt>Taken</dt>
                  <dd>{{ when(m) }}</dd>
                  <dt>Camera</dt>
                  <dd>{{ m.camera ?? '—' }}<template v-if="m.has_gps"> · GPS</template></dd>
                </template>
                <template v-else>
                  <dt>Modified</dt>
                  <dd>{{ formatDateTime(m.mtime) }}</dd>
                </template>
              </dl>
            </div>
          </div>
        </div>

        <div class="foot">
          <div class="fsum">
            <span class="fmain">{{ choiceSummary(choice) }}</span>
            <span class="fnote">{{ TRASH_NOTE }} {{ selected.kind === 'similar' && selected.reclaimable_bytes > 0 ? `Estimated gain of the group: ${reclaimableText(selected.reclaimable_bytes)}.` : '' }}</span>
          </div>
          <button type="button" class="btn ghost" :disabled="busy || choice.discarded.length === 0" title="Hide the other copies from e-drive (they stay on disk)" @click="flagDiscarded('hide')">
            Hide
          </button>
          <button v-if="canArchive(selected)" type="button" class="btn ghost" :disabled="busy || choice.discarded.length === 0" title="Take the other copies out of the Photos timeline" @click="flagDiscarded('archive')">
            Archive
          </button>
          <button type="button" class="btn" :disabled="busy" @click="keepAll">Keep all · don't remind me</button>
          <button type="button" class="btn btn-primary" :disabled="busy || choice.discarded.length === 0" @click="sendToTrash">
            {{ choice.discarded.length === 0 ? 'Nothing to trash' : `Send ${choice.discarded.length} to the trash` }}
          </button>
        </div>
      </section>
    </div>

    <ConfirmDialog
      v-if="batch"
      title="Apply the suggestions?"
      :confirm="`Move ${batch.files} ${batch.files === 1 ? 'copy' : 'copies'} to the trash`"
      :action="applyBatch"
      @close="batch = null"
    >
      <p>{{ batchPreviewText(batch) }}</p>
      <p class="note">Every file is checked again just before it is moved, and one copy of each group always stays. {{ TRASH_NOTE }}</p>
    </ConfirmDialog>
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
  font-size: 14px;
}
.sub strong {
  color: var(--color-text);
}
.head-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.panes {
  display: flex;
  flex: 1;
  min-height: 0;
  margin: 0 16px 16px;
  overflow: hidden;
  border-radius: 20px;
  background: var(--color-surface);
}
.list-pane {
  display: flex;
  flex: 0 0 320px;
  flex-direction: column;
  min-height: 0;
  border-right: 1px solid var(--color-border-subtle);
}
.tabs {
  display: flex;
  gap: 4px;
  padding: 14px 14px 10px;
}
.tabs button {
  flex: 1;
  height: 36px;
  border: none;
  border-radius: 10px;
  background: var(--color-bg);
  color: inherit;
  font-size: 13px;
  font-weight: 500;
}
.tabs button.on {
  background: var(--color-inverse);
  color: var(--color-inverse-text);
  font-weight: 600;
}
.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 0 14px 10px;
}
.chip {
  height: 28px;
  padding: 0 10px;
  border: 1px solid var(--color-border-ctl);
  border-radius: 999px;
  background: var(--color-surface);
  color: inherit;
  font-size: 12px;
}
.chip.static {
  display: inline-flex;
  align-items: center;
}
.groups {
  flex: 1;
  margin: 0;
  padding: 0 8px 12px;
  overflow: auto;
  list-style: none;
}
.grp {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 10px;
  border: none;
  border-radius: 12px;
  background: transparent;
  color: inherit;
  text-align: left;
}
.grp:hover {
  background: var(--color-hover);
}
.grp.sel {
  background: var(--color-accent-softer);
}
.gthumb {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 44px;
  height: 44px;
  overflow: hidden;
  border-radius: 8px;
  background: var(--color-surface-2);
}
.ginfo {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.gname {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.gmeta {
  color: var(--color-text-muted);
  font-size: 12px;
}
.ggain {
  color: var(--color-accent-text);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}
.more {
  padding: 8px;
  text-align: center;
}
.detail {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.dhead {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  padding: 18px 24px 6px;
}
.dtitle {
  display: flex;
  flex: 1 1 280px;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.dsub {
  color: var(--color-text-muted);
  font-size: 12px;
}
h2 {
  margin: 0;
  overflow-wrap: anywhere;
  font-size: 18px;
  font-weight: 600;
}
.bordered {
  width: 40px;
  height: 40px;
  border: 1px solid var(--color-border-ctl);
  border-radius: 10px;
}
.cards {
  display: grid;
  flex: 1;
  grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
  align-content: start;
  gap: 14px;
  padding: 12px 24px 16px;
  overflow: auto;
}
.card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 16px;
  background: var(--color-surface);
}
.card.kept {
  border: 2px solid var(--color-accent);
}
.preview {
  position: relative;
  display: grid;
  place-items: center;
  aspect-ratio: 4 / 3;
  background: var(--color-surface-2);
}
.badge {
  position: absolute;
  top: 10px;
  left: 10px;
  padding: 4px 9px;
  border-radius: 999px;
  background: var(--color-accent);
  color: var(--color-accent-contrast);
  font-size: 11px;
  font-weight: 700;
}
.cbody {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px 16px 16px;
}
.pickbtn {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 44px;
  padding: 0 12px;
  border: 1px solid var(--color-border-ctl);
  border-radius: 10px;
  background: var(--color-surface);
  color: var(--color-text-muted);
  font-size: 14px;
  font-weight: 600;
}
.pickbtn.on {
  border-color: var(--color-accent);
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
}
.dot {
  width: 18px;
  height: 18px;
  box-sizing: border-box;
  border: 2px solid var(--color-border-strong);
  border-radius: 50%;
  background: var(--color-surface);
}
.pickbtn.on .dot {
  border: 5px solid var(--color-accent);
}
.why {
  margin: 0;
  color: var(--color-accent-text);
  font-size: 12px;
}
dl {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 6px 12px;
  margin: 0;
  font-size: 12px;
}
dt {
  color: var(--color-text-muted);
}
dd {
  margin: 0;
  overflow-wrap: anywhere;
}
.foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  padding: 14px 24px;
  border-top: 1px solid var(--color-border-subtle);
}
.fsum {
  display: flex;
  flex: 1 1 280px;
  flex-direction: column;
  gap: 2px;
}
.fmain {
  font-size: 14px;
  font-weight: 600;
}
.fnote {
  color: var(--color-text-muted);
  font-size: 12px;
}
.ghost {
  border-color: transparent;
  background: transparent;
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
.note {
  color: var(--color-text-muted);
  font-size: 13px;
}
@media (max-width: 900px) {
  .panes {
    flex-direction: column;
    overflow: auto;
  }
  .list-pane {
    flex: none;
    max-height: 40%;
    border-right: none;
    border-bottom: 1px solid var(--color-border-subtle);
  }
}
</style>
