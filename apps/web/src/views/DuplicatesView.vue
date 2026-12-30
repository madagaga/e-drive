<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import {
  applySuggestions,
  archiveNodes,
  dismissDuplicates,
  keepDuplicates,
  trashDuplicateGroup,
  listDuplicates,
  maskNodes,
  previewSuggestions,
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
import { restoreTrashItems } from '../api/trash'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import InfiniteLoader from '../components/InfiniteLoader.vue'
import NodeThumb from '../components/NodeThumb.vue'
import { onJobFinished, trackJob } from '../composables/useJobs'
import { markDuplicatesSeen, noteGroupResolved, refreshDuplicates, useDuplicates } from '../composables/useDuplicates'
import { useSpaces } from '../composables/useSpaces'
import { pushToast } from '../composables/useToasts'
import { t as ts } from '../i18n/drive'
import { t } from '../i18n/duplicates'
import {
  batchPreviewText,
  canArchive,
  CARDS_PAGE,
  choiceOf,
  choiceSummary,
  dimensionsText,
  groupMeta,
  groupName,
  headerLine,
  initialKeep,
  memberKey,
  memberRef,
  needsTrashConfirmation,
  reclaimableText,
  toggleKeep,
  trashButtonLabel,
  trashesAll,
  trashNote,
} from '../lib/duplicates'
import { formatNumber } from '../i18n'
import { formatDateTime, formatSize } from '../lib/format'
import { keepReason } from '../lib/serverReasons'
import { hiddenUrl } from '../router/routes'
import { matchesText, normalizeQuery, queryParam } from '../lib/search'
import { onLinkClick, useRoute } from '../router/useRoute'

// Exact copies and similar pictures, group by group: a list of groups on the left, the side-by-side comparison of
// the selected one on the right. The suggested original is pre-selected; nothing happens until a button is pressed,
// and what is discarded goes to the trash (Undo in the toast).

const PAGE = 20
// Largest page the server accepts.
const MAX_PAGE = 100
// How often the counters are asked for while the page is on screen.
const POLL_MS = 10_000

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
const confirmTrash = ref(false)
// How many member cards of the selected group are rendered (a group can have over a thousand members).
const shown = ref(CARDS_PAGE)
let ctrl: AbortController | null = null
let refreshCtrl: AbortController | null = null
// When the server had last computed the groups (updated_at) as the shown list was asked for.
const shownAt = ref<string | null>(null)

// Per group, the suggested member when it has media (its thumbnail); computed once instead of several times per row.
const thumbs = computed(() => {
  const m = new Map<string, (typeof groups.value)[number]['members'][number]>()
  for (const g of groups.value) {
    const s = g.members.find((x) => x.suggested)
    if (s?.media) m.set(g.id, s)
  }
  return m
})
// The header search box filters the loaded groups by the names and paths of their members.
const { search } = useRoute()
const text = computed(() => normalizeQuery(queryParam(search.value, 'q') ?? ''))
const listed = computed(() => (text.value === '' ? groups.value : groups.value.filter((g) => matchesText(text.value, groupName(g), ...g.members.map((m) => m.path)))))
const selected = computed(() => listed.value.find((g) => g.id === selectedId.value) ?? listed.value[0] ?? null)
const selectedIndex = computed(() => (selected.value ? listed.value.findIndex((g) => g.id === selected.value?.id) : -1))
const keep = computed<ReadonlySet<string>>(() => {
  const g = selected.value
  return g ? (choices.value.get(g.id) ?? initialKeep(g)) : new Set()
})
const choice = computed(() => (selected.value ? choiceOf(selected.value, keep.value) : null))
const visibleMembers = computed(() => selected.value?.members.slice(0, shown.value) ?? [])
const hiddenCount = computed(() => (selected.value?.members.length ?? 0) - visibleMembers.value.length)
watch(() => selected.value?.id, () => {
  shown.value = CARDS_PAGE
  confirmTrash.value = false
})

function showMoreCards(): void {
  shown.value += CARDS_PAGE
}

async function load(reset: boolean): Promise<void> {
  ctrl?.abort()
  refreshCtrl?.abort()
  const mine = new AbortController()
  ctrl = mine
  loading.value = true
  const at = summary.value?.updated_at ?? null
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
    if (reset) {
      choices.value = new Map()
      shownAt.value = at
    }
  } catch (e) {
    if (mine.signal.aborted) return
    error.value = describeError(e)
  } finally {
    if (!mine.signal.aborted) loading.value = false
  }
}

const memberKeys = (g: DuplicateGroup): string => g.members.map(memberKey).sort().join('\n')

/**
 * Takes the groups the server has recomputed meanwhile, without disturbing the user: as many groups as were loaded, the
 * same group on screen, and the choices already made, except for a group whose files are not the same any more.
 */
async function refreshList(): Promise<void> {
  if (refreshCtrl) return
  const mine = new AbortController()
  refreshCtrl = mine
  const at = summary.value?.updated_at ?? null
  const want = Math.max(PAGE, groups.value.length)
  try {
    const fresh = new Map<string, DuplicateGroup>()
    let next: string | null = null
    let count = 0
    do {
      const page = await listDuplicates(
        { kind: tab.value, type: type.value, space: spaceFilter.value || undefined, cursor: next ?? undefined, limit: Math.min(MAX_PAGE, want - fresh.size) },
        mine.signal,
      )
      if (mine.signal.aborted) return
      for (const g of page.items) fresh.set(g.id, g)
      next = page.items.length > 0 ? page.next_cursor : null
      count = page.total
    } while (next !== null && fresh.size < want)
    const before = new Map(groups.value.map((g) => [g.id, g]))
    const current = selected.value
    const index = selectedIndex.value
    choices.value = new Map(
      [...choices.value].filter(([id]) => {
        const a = before.get(id)
        const b = fresh.get(id)
        return a !== undefined && b !== undefined && memberKeys(a) === memberKeys(b)
      }),
    )
    groups.value = [...fresh.values()]
    cursor.value = next
    total.value = count
    error.value = null
    shownAt.value = at
    if (current) selectedId.value = fresh.has(current.id) ? current.id : (listed.value[Math.min(index, listed.value.length - 1)]?.id ?? null)
  } catch {
    // The list on screen stays; the next poll tries again.
  } finally {
    if (refreshCtrl === mine) refreshCtrl = null
  }
}

void load(true)
void refreshDuplicates()
watch([summary, loading, busy, confirmTrash, batch], () => {
  // Not while something is being decided: the list would change under the user's hand.
  if (loading.value || busy.value || confirmTrash.value || batch.value) {
    refreshCtrl?.abort()
    refreshCtrl = null
    return
  }
  const at = summary.value?.updated_at
  if (at && at !== shownAt.value) void refreshList()
})
const poll = setInterval(() => {
  if (document.visibilityState === 'visible') void refreshDuplicates()
}, POLL_MS)
watch([tab, type, spaceFilter], () => {
  selectedId.value = null
  void load(true)
})
// Whoever looks at the page has seen the groups that exist.
watch(() => summary.value?.groups, (n) => n !== undefined && markDuplicatesSeen(n), { immediate: true })
// A job that moves files to or from the trash changes the groups (the Activity panel follows it).
const offJobs = onJobFinished((job) => {
  if (job.kind === 'duplicates.apply' || job.kind.startsWith('trash.')) {
    void load(true)
    void refreshDuplicates()
  }
})
onBeforeUnmount(() => {
  clearInterval(poll)
  refreshCtrl?.abort()
  ctrl?.abort()
  offJobs()
})

function setChoice(key: string): void {
  const g = selected.value
  if (!g) return
  choices.value = new Map(choices.value).set(g.id, toggleKeep(keep.value, key))
}

function go(delta: number): void {
  const g = listed.value[selectedIndex.value + delta]
  if (g) selectedId.value = g.id
}

/** Takes the group out of the list after a decision and selects its neighbour. */
function removeGroup(id: string): void {
  const i = groups.value.findIndex((g) => g.id === id)
  const gone = groups.value[i]
  const next = groups.value[i + 1] ?? groups.value[i - 1]
  groups.value = groups.value.filter((g) => g.id !== id)
  total.value = Math.max(0, total.value - 1)
  selectedId.value = next?.id ?? null
  if (gone) noteGroupResolved(gone.kind, gone.reclaimable_bytes)
  else void refreshDuplicates()
}

async function undoTrash(items: TrashedCopy[]): Promise<void> {
  // One bulk request per 1000 copies instead of one request per copy.
  const res = await restoreTrashItems(items.map((c) => ({ space_id: c.space_id, trash_id: c.trash_id })))
  if (res.failed.length > 0) pushToast(t('duplicates.restoreFailed', { count: res.failed.length }), { kind: 'error' })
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

/** The trash button: asks first for a similar group or many files, else goes straight on. */
function requestTrash(): void {
  const g = selected.value
  const c = choice.value
  if (!g || !c || c.discarded.length === 0) return
  // Trashing every copy always asks first.
  if (needsTrashConfirmation(g, c.discarded.length, c.kept.length)) confirmTrash.value = true
  else void sendToTrash()
}

function sendToTrash(): Promise<void> {
  const g = selected.value
  const c = choice.value
  if (!g || !c || c.discarded.length === 0) return Promise.resolve()
  return run(async () => {
    const res = trashesAll(c) ? await trashDuplicateGroup(g.id) : await keepDuplicates(g.id, c.kept.map(memberRef))
    if (res.failed.length > 0) pushToast(t('duplicates.moveFailed', { count: res.failed.length, error: res.failed[0]?.error ?? '' }).trimEnd(), { kind: 'error' })
    if (res.trashed.length > 0) {
      const n = res.trashed.length
      pushToast(t('duplicates.movedToTrash', { count: n }), { kind: 'success', action: { label: t('duplicates.undo'), run: () => undoTrash(res.trashed) } })
      removeGroup(g.id)
    }
  })
}

function keepAll(): Promise<void> {
  const g = selected.value
  if (!g) return Promise.resolve()
  return run(async () => {
    await dismissDuplicates(g.id)
    pushToast(t('duplicates.keptAsTheyAre'))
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
    pushToast(t(kind === 'hide' ? 'duplicates.hiddenToast' : 'duplicates.archivedToast', { count: n }), {
      action: {
        label: t('duplicates.undo'),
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
    const preview = await previewSuggestions({ type: type.value, space: spaceFilter.value || undefined })
    if (preview.groups === 0) {
      pushToast(t('duplicates.noExactGroup'))
      return
    }
    batch.value = preview
  })
}

// Every matching group is handled by one background job: the Activity panel shows its progress, and its end comes with a
// toast (Undo restores what it trashed). The user can leave the page meanwhile.
async function applyBatch(): Promise<void> {
  trackJob(await applySuggestions({ type: type.value, space: spaceFilter.value || undefined }))
}

function when(m: DuplicateMember): string {
  return m.taken_at ? formatDateTime(m.taken_at) : t('duplicates.fileDate', { date: formatDateTime(m.mtime) })
}

const showBatch = computed(() => tab.value === 'exact' && (summary.value?.exact_groups ?? 0) > 0)
const analysing = computed(() => (summary.value?.hashing_pending ?? 0) > 0)
</script>

<template>
  <section class="view">
    <div class="head">
      <div class="titles">
        <h1>{{ t('duplicates.title') }}</h1>
        <p class="sub">
          <template v-if="summary">
            <strong>{{ headerLine(summary) }}</strong>
          </template>
          <span v-else>{{ t('duplicates.loading') }}</span>
        </p>
      </div>
      <div class="head-actions">
        <a :href="hiddenUrl()" class="btn" @click="onLinkClick($event, hiddenUrl())"><Icon name="hide" :size="16" />{{ t('duplicates.hidden') }}</a>
        <button v-if="showBatch" type="button" class="btn" :disabled="busy" @click="openBatch">
          {{ t('duplicates.applyAll', { count: summary?.exact_groups ?? 0 }) }}
        </button>
      </div>
    </div>

    <div v-if="analysing && summary" class="analysis">
      <Icon name="refresh" :size="20" class="spin" />
      <p>
        <strong>{{ t('duplicates.analysing', { count: summary.hashing_pending, n: formatNumber(summary.hashing_pending) }) }}</strong>
        <span>{{ t('duplicates.analysingHint') }}</span>
      </p>
    </div>

    <div class="panes">
      <div class="list-pane">
        <div role="tablist" :aria-label="t('duplicates.kindAria')" class="tabs">
          <button type="button" role="tab" :aria-selected="tab === 'exact'" :class="{ on: tab === 'exact' }" @click="tab = 'exact'">
            {{ t('duplicates.tabExact', { count: summary?.exact_groups ?? 0 }) }}
          </button>
          <button type="button" role="tab" :aria-selected="tab === 'similar'" :class="{ on: tab === 'similar' }" @click="tab = 'similar'">
            {{ t('duplicates.tabSimilar', { count: summary?.similar_groups ?? 0 }) }}
          </button>
        </div>
        <div class="filters">
          <label class="visually-hidden" for="dup-type">{{ t('duplicates.type') }}</label>
          <select id="dup-type" v-model="type" class="chip">
            <option value="all">{{ t('duplicates.typeAll') }}</option>
            <option value="photos">{{ t('duplicates.typePhotos') }}</option>
            <option value="documents">{{ t('duplicates.typeDocuments') }}</option>
          </select>
          <label class="visually-hidden" for="dup-space">{{ t('duplicates.space') }}</label>
          <select id="dup-space" v-model="spaceFilter" class="chip">
            <option value="">{{ t('duplicates.allSpaces') }}</option>
            <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <span class="chip static">{{ t('duplicates.biggest') }}</span>
        </div>

        <div v-if="error" class="state" role="alert">
          <Icon name="alert" :size="28" />
          <p>{{ error }}</p>
          <button type="button" class="btn" @click="load(true)">{{ t('duplicates.tryAgain') }}</button>
        </div>
        <div v-else-if="loading && groups.length === 0" class="state" aria-busy="true">
          <Icon name="refresh" :size="24" class="spin" />
        </div>
        <div v-else-if="groups.length > 0 && listed.length === 0" class="state">
          <Icon name="search" :size="36" />
          <p class="big">{{ ts('search.noMatches', { query: text }) }}</p>
        </div>
        <div v-else-if="groups.length === 0" class="state">
          <Icon name="copy" :size="36" />
          <p class="big">{{ analysing ? t('duplicates.stillLooking') : t('duplicates.nothingToReview') }}</p>
          <p v-if="tab === 'similar'">{{ t('duplicates.similarHint') }}</p>
        </div>
        <ul v-else class="groups" :aria-label="t('duplicates.groupsAria')">
          <li v-for="g in listed" :key="g.id">
            <button type="button" class="grp" :class="{ sel: selected?.id === g.id }" :aria-current="selected?.id === g.id ? 'true' : undefined" @click="selectedId = g.id">
              <span class="gthumb" aria-hidden="true">
                <NodeThumb v-if="thumbs.get(g.id)" :space-id="thumbs.get(g.id)!.space_id" :node-id="thumbs.get(g.id)!.id" :media="thumbs.get(g.id)!.media!" />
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
            <InfiniteLoader :load="() => load(false)" :done="!cursor || error !== null" :label="t('duplicates.loadMore')" :loading-label="t('duplicates.loading')" />
          </li>
        </ul>
      </div>

      <section v-if="selected && choice" class="detail" :aria-label="t('duplicates.groupAria', { name: groupName(selected) })">
        <div class="dhead">
          <div class="dtitle">
            <span class="dsub">
              {{
                selected.similarity !== null
                  ? t('duplicates.groupSimilar', { n: selectedIndex + 1, total: text !== '' ? listed.length : total, pct: selected.similarity })
                  : t('duplicates.groupIdentical', { n: selectedIndex + 1, total: text !== '' ? listed.length : total })
              }}
            </span>
            <h2>{{ t(selected.kind === 'exact' ? 'duplicates.titleCopies' : 'duplicates.titleVersions', { name: groupName(selected), count: selected.members.length }) }}</h2>
          </div>
          <button type="button" class="icon-btn bordered" :aria-label="t('duplicates.prev')" :disabled="selectedIndex <= 0" @click="go(-1)">
            <Icon name="chevronLeft" :size="18" />
          </button>
          <button type="button" class="icon-btn bordered" :aria-label="t('duplicates.next')" :disabled="selectedIndex >= listed.length - 1" @click="go(1)">
            <Icon name="chevronRight" :size="18" />
          </button>
        </div>

        <div class="cards">
          <div v-for="m in visibleMembers" :key="memberKey(m)" class="card" :class="{ kept: keep.has(memberKey(m)) }">
            <div class="preview">
              <NodeThumb v-if="m.media" :space-id="m.space_id" :node-id="m.id" :media="m.media" />
              <FileIcon v-else :name="m.name" size="lg" />
              <span v-if="m.suggested" class="badge">{{ t('duplicates.suggested') }}</span>
            </div>
            <div class="cbody">
              <button
                type="button"
                class="pickbtn"
                :class="{ on: keep.has(memberKey(m)) }"
                :aria-pressed="keep.has(memberKey(m))"
                :aria-label="t(keep.has(memberKey(m)) ? 'duplicates.keepAria' : 'duplicates.trashAria', { name: m.name })"
                @click="setChoice(memberKey(m))"
              >
                <span class="dot" aria-hidden="true" />{{ keep.has(memberKey(m)) ? t('duplicates.keep') : t('duplicates.trash') }}
              </button>
              <p v-if="m.reason" class="why">{{ keepReason(m) }}<template v-if="m.favorite"> · {{ t('duplicates.favourite') }}</template><template v-if="m.albums > 0"> · {{ t('duplicates.inAlbums', { count: m.albums }) }}</template></p>
              <dl>
                <dt>{{ t('duplicates.name') }}</dt>
                <dd>{{ m.name }}</dd>
                <dt>{{ t('duplicates.path') }}</dt>
                <dd>{{ m.space_name }} › {{ m.path }}</dd>
                <dt>{{ t('duplicates.size') }}</dt>
                <dd>{{ formatSize(m.size) }}</dd>
                <template v-if="m.media">
                  <dt>{{ t('duplicates.dimensions') }}</dt>
                  <dd>{{ dimensionsText(m) }}</dd>
                  <dt>{{ t('duplicates.taken') }}</dt>
                  <dd>{{ when(m) }}</dd>
                  <dt>{{ t('duplicates.camera') }}</dt>
                  <dd>{{ m.camera ?? '—' }}<template v-if="m.has_gps"> · GPS</template></dd>
                </template>
                <template v-else>
                  <dt>{{ t('duplicates.modified') }}</dt>
                  <dd>{{ formatDateTime(m.mtime) }}</dd>
                </template>
              </dl>
            </div>
          </div>
          <InfiniteLoader
            :key="selected.id"
            :load="showMoreCards"
            :done="hiddenCount <= 0"
            :label="t('duplicates.showMore')"
            :loading-label="t('duplicates.loading')"
            :info="t('duplicates.shown', { shown: visibleMembers.length, total: selected.members.length })"
          />
        </div>

        <div class="foot">
          <div class="fsum">
            <span class="fmain">{{ choiceSummary(choice) }}</span>
            <span class="fnote">{{ trashNote() }} {{ selected.kind === 'similar' && selected.reclaimable_bytes > 0 ? t('duplicates.estimated', { size: reclaimableText(selected.reclaimable_bytes) }) : '' }}</span>
          </div>
          <button type="button" class="btn ghost" :disabled="busy || choice.discarded.length === 0 || choice.kept.length === 0" :title="t('duplicates.hideTitle')" @click="flagDiscarded('hide')">
            {{ t('duplicates.hide') }}
          </button>
          <button v-if="canArchive(selected)" type="button" class="btn ghost" :disabled="busy || choice.discarded.length === 0 || choice.kept.length === 0" :title="t('duplicates.archiveTitle')" @click="flagDiscarded('archive')">
            {{ t('duplicates.archive') }}
          </button>
          <button type="button" class="btn" :disabled="busy" @click="keepAll">{{ t('duplicates.keepAll') }}</button>
          <button type="button" class="btn btn-primary" :disabled="busy || choice.discarded.length === 0" @click="requestTrash">
            {{ trashButtonLabel(choice) }}
          </button>
        </div>
      </section>
    </div>

    <ConfirmDialog
      v-if="confirmTrash && selected && choice"
      :title="trashesAll(choice) ? t('duplicates.trashAllTitle', { count: choice.discarded.length }) : t('duplicates.trashConfirmTitle', { count: choice.discarded.length })"
      :confirm="trashesAll(choice) ? t('duplicates.trashAllButton', { count: choice.discarded.length }) : t('duplicates.trashConfirmButton', { count: choice.discarded.length })"
      :action="sendToTrash"
      @close="confirmTrash = false"
    >
      <p v-if="trashesAll(choice)">{{ t('duplicates.trashAllMsg', { size: formatSize(choice.bytes) }) }}</p>
      <p v-else>{{ t(selected.kind === 'similar' ? 'duplicates.trashConfirmSimilar' : 'duplicates.trashConfirmExact', { kept: choice.kept.length, size: formatSize(choice.bytes) }) }}</p>
    </ConfirmDialog>

    <ConfirmDialog
      v-if="batch"
      :title="t('duplicates.confirmTitle')"
      :confirm="t('duplicates.confirmMove', { count: batch.files })"
      :action="applyBatch"
      @close="batch = null"
    >
      <p>{{ batchPreviewText(batch) }}</p>
      <p class="note">{{ t('duplicates.confirmNote') }} {{ trashNote() }}</p>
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
.analysis {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 0 16px 12px;
  padding: 12px 16px;
  border-radius: 14px;
  background: var(--color-accent-soft);
  color: var(--color-accent-text);
}
.analysis .spin {
  flex: none;
  animation-duration: 2.5s;
}
.analysis p {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 12px;
  margin: 0;
  font-size: 14px;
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
  /* Rows keep the height of their content: with the default auto rows, cards (overflow: hidden) would shrink to
     their minimum contribution, zero, once the content exceeds the panel, instead of letting it scroll. */
  grid-auto-rows: max-content;
  align-content: start;
  gap: 14px;
  padding: 12px 24px 16px;
  overflow: auto;
}
.card {
  display: flex;
  flex-direction: column;
  min-height: min-content;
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
  border: 2px solid var(--color-border-input);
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
