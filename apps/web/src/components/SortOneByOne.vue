<script setup lang="ts">
import { computed, nextTick, onMounted, ref, shallowRef } from 'vue'
import { describeError } from '../api/client'
import { acceptInboxItem, dismissInboxItem, fileUrl, restoreTrashItem, trashNode, undoInboxItem } from '../api/spaces'
import type { InboxItem } from '../api/types'
import { trackMoveJob } from '../composables/useMoveJobs'
import { useLargeImage, type LargeImageRef } from '../composables/useLargeImage'
import { t } from '../i18n/inbox'
import { opensInline } from '../lib/fileTypes'
import { formatSize } from '../lib/format'
import { inboxKey, isUnit, itemOrigin } from '../lib/inbox'
import { suggestionReason } from '../lib/serverReasons'
import FileIcon from './FileIcon.vue'
import Icon from './Icon.vue'
import MoveToSpaceDialog from './MoveToSpaceDialog.vue'
import NodeThumb from './NodeThumb.vue'

// "Sort one by one": the entries of To sort one after the other, each one large, with what to do with it. A decision is
// sent in the background and the next entry comes at once; when the server refuses it, the entry is to sort again and
// the reason is shown.
const props = defineProps<{ items: readonly InboxItem[] }>()
const emit = defineEmits<{ close: [] }>()

interface Outcome {
  kind: 'sorted' | 'deleted' | 'left'
  label: string
  /** Settles once the server has answered: how to undo the decision, or null when it cannot be. */
  sent: Promise<(() => Promise<unknown>) | null>
  undoable: boolean
}

interface Folder {
  spaceId: string
  spaceName: string
  path: string
}
/** Folders offered again after they were chosen. */
const RECENT = 3

const queue = shallowRef<readonly InboxItem[]>([...props.items])
const index = ref(0)
/** The end of the queue: what was done is shown. */
const finished = ref(false)
const outcomes = shallowRef<ReadonlyMap<string, Outcome>>(new Map())
/** Keys of the decisions, the latest last. */
const history = ref<string[]>([])
const recent = ref<Folder[]>([])
const picking = ref(false)
const undoing = ref(false)
const error = ref<string | null>(null)

const item = computed(() => (finished.value ? null : (queue.value[index.value] ?? null)))
const outcome = computed(() => (item.value ? outcomes.value.get(inboxKey(item.value)) : undefined))
const suggestion = computed(() => item.value?.suggestion ?? null)
const others = computed(() => recent.value.filter((f) => f.spaceId !== suggestion.value?.space_id || f.path !== suggestion.value.path))
const skipped = computed(() => queue.value.filter((i) => !outcomes.value.has(inboxKey(i))))
const count = (kind: Outcome['kind']): number => [...outcomes.value.values()].filter((o) => o.kind === kind).length
const canUndo = computed(() => history.value.length > 0 && outcomes.value.get(history.value[history.value.length - 1]!)?.undoable === true)

const pictureOf = (i: InboxItem | null | undefined): LargeImageRef | null => (i?.node.media ? { spaceId: i.space_id, nodeId: i.node.id, media: i.node.media } : null)
const large = useLargeImage(
  computed(() => pictureOf(item.value)),
  computed(() => pictureOf(finished.value ? null : queue.value[index.value + 1])),
)

const dialog = ref<HTMLDialogElement | null>(null)
const stage = ref<HTMLElement | null>(null)
// The focus leaves the buttons after each decision: Enter would press the last one again, on another file.
async function focusStage(): Promise<void> {
  await nextTick()
  stage.value?.focus()
}
onMounted(() => {
  if (dialog.value && !dialog.value.open) dialog.value.showModal()
  void focusStage()
})

function go(to: number): void {
  if (to < 0) return
  finished.value = to >= queue.value.length
  if (!finished.value) index.value = to
  void focusStage()
}
const previous = (): void => go(finished.value ? queue.value.length - 1 : index.value - 1)

/** The next entry without a decision, else the end. */
function advance(): void {
  const next = queue.value.findIndex((i, n) => n > index.value && !outcomes.value.has(inboxKey(i)))
  go(next < 0 ? queue.value.length : next)
}

function forget(key: string): void {
  const next = new Map(outcomes.value)
  next.delete(key)
  outcomes.value = next
  history.value = history.value.filter((k) => k !== key)
}

function decide(it: InboxItem, o: Omit<Outcome, 'sent'>, send: () => Promise<(() => Promise<unknown>) | null>): void {
  const key = inboxKey(it)
  if (outcomes.value.has(key)) return
  error.value = null
  const sent = send().catch((e: unknown) => {
    forget(key)
    error.value = t('one.failed', { name: it.node.name, error: describeError(e) })
    return null
  })
  outcomes.value = new Map(outcomes.value).set(key, { ...o, sent })
  history.value = [...history.value, key]
  advance()
}

function sortTo(it: InboxItem, dest: Folder, chosen: boolean): void {
  if (it.read_only) return
  const elsewhere = dest.spaceId !== it.space_id
  if (chosen) recent.value = [dest, ...recent.value.filter((f) => f.spaceId !== dest.spaceId || f.path !== dest.path)].slice(0, RECENT)
  const label = elsewhere ? t('one.movingTo', { space: dest.spaceName }) : t('one.sortedTo', { path: dest.path })
  // A move to another space is a background job that cannot be undone.
  decide(it, { kind: 'sorted', label, undoable: !elsewhere }, async () => {
    const res = await (chosen ? acceptInboxItem(it.space_id, it.node.id, dest.path, dest.spaceId) : acceptInboxItem(it.space_id, it.node.id))
    if (res.job) trackMoveJob(res.job, dest.spaceName)
    return res.job ? null : () => undoInboxItem(it.space_id, it.node.id)
  })
}

function accept(): void {
  const it = item.value
  if (!it || outcome.value) return
  if (suggestion.value) sortTo(it, { spaceId: suggestion.value.space_id, spaceName: suggestion.value.space_name, path: suggestion.value.path }, false)
  else if (!it.read_only) picking.value = true
}

function leave(): void {
  const it = item.value
  if (!it) return
  decide(it, { kind: 'left', label: t('one.left'), undoable: true }, async () => {
    await dismissInboxItem(it.space_id, it.node.id)
    return () => undoInboxItem(it.space_id, it.node.id)
  })
}

function remove(): void {
  const it = item.value
  if (!it || it.read_only) return
  decide(it, { kind: 'deleted', label: t('one.deleted'), undoable: true }, async () => {
    const trashed = await trashNode(it.space_id, it.node.path)
    return () => restoreTrashItem(it.space_id, trashed.id)
  })
}

function choose(spaceId: string, spaceName: string, path: string): Promise<void> {
  if (item.value) sortTo(item.value, { spaceId, spaceName, path }, true)
  return Promise.resolve()
}

async function undo(key: string | undefined): Promise<void> {
  const o = key === undefined ? undefined : outcomes.value.get(key)
  if (key === undefined || !o?.undoable || undoing.value) return
  undoing.value = true
  error.value = null
  const at = queue.value.findIndex((i) => inboxKey(i) === key)
  try {
    await (await o.sent)?.()
    forget(key)
    go(at)
  } catch (e) {
    error.value = t('one.failed', { name: queue.value[at]?.node.name ?? '', error: describeError(e) })
  } finally {
    undoing.value = false
  }
}
const undoLast = (): Promise<void> => undo(history.value[history.value.length - 1])

function again(): void {
  queue.value = skipped.value
  outcomes.value = new Map()
  history.value = []
  go(0)
}

/** The list is read again once everything has been sent. */
const leaving = ref(false)
async function close(): Promise<void> {
  if (leaving.value) return
  leaving.value = true
  const failed = error.value
  await Promise.all([...outcomes.value.values()].map((o) => o.sent))
  leaving.value = false
  if (error.value !== failed) return // a last decision was refused: say it before leaving
  emit('close')
}

function onKey(e: KeyboardEvent): void {
  if (picking.value || (e.target instanceof HTMLElement && e.target.closest('video, dialog dialog'))) return
  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'z') {
    e.preventDefault()
    void undoLast()
    return
  }
  if (e.ctrlKey || e.metaKey || e.altKey) return
  if (e.key === 'ArrowLeft') previous()
  else if (e.key === 'ArrowRight') {
    if (!finished.value) go(index.value + 1)
  } else if (e.repeat) return // a key held down must not decide for the files that follow
  else if (e.key === 'Delete') remove()
  else if (e.key === 'Enter' && !(e.target instanceof HTMLElement && e.target.closest('button, a'))) accept()
  else return
  e.preventDefault()
}
</script>

<template>
  <dialog ref="dialog" class="one" aria-labelledby="one-title" @cancel.prevent="close" @keydown="onKey">
    <header class="head">
      <h2 id="one-title">{{ t('one.title') }}</h2>
      <span v-if="item" class="pos">{{ t('one.position', { n: index + 1, total: queue.length }) }}</span>
      <button type="button" class="btn undo" :disabled="!canUndo || undoing" @click="undoLast"><Icon name="restore" :size="16" /><span class="wide">{{ t('one.undoLast') }}</span></button>
      <button type="button" class="btn" :disabled="leaving" @click="close"><Icon name="x" :size="16" />{{ t('one.close') }}</button>
    </header>
    <progress class="bar" :value="outcomes.size" :max="queue.length" aria-hidden="true" />
    <p v-if="error" class="alert alert-error err" role="alert">{{ error }}</p>

    <div ref="stage" class="stage" tabindex="-1">
      <template v-if="item">
        <div class="preview">
          <Icon v-if="isUnit(item)" name="folder" :size="96" class="fold" />
          <video v-else-if="item.node.media?.kind === 'video'" :key="inboxKey(item)" controls preload="metadata" :src="fileUrl(item.space_id, item.node.path, true)" :aria-label="item.node.name" />
          <template v-else>
            <FileIcon :name="item.node.name" size="lg" />
            <NodeThumb v-if="item.node.media" :key="inboxKey(item)" :space-id="item.space_id" :node-id="item.node.id" :media="item.node.media" />
            <img v-if="large" class="large" :src="large" :alt="item.node.name" />
          </template>
        </div>
        <div class="about" aria-live="polite">
          <p class="name">{{ item.node.name }}</p>
          <p class="meta">
            {{ isUnit(item) ? t('inbox.unit', { count: item.children }) : formatSize(item.node.size) }} · {{ itemOrigin(item) }}
            <a v-if="!isUnit(item) && opensInline(item.node.name)" :href="fileUrl(item.space_id, item.node.path, true)" target="_blank" rel="noopener">{{ t('one.openFile') }}</a>
          </p>
          <p v-if="outcome" class="dest ok"><Icon name="check" :size="18" />{{ outcome.label }}</p>
          <template v-else-if="suggestion">
            <p class="dest"><Icon name="folder" :size="18" class="fold" />{{ t('inbox.destinationIn', { path: suggestion.path, space: suggestion.space_name }) }}</p>
            <p class="meta">{{ suggestionReason(suggestion) }}<template v-if="suggestion.new_folder"> · {{ t('inbox.newFolder') }}</template></p>
          </template>
          <p v-else class="meta">{{ t('inbox.noSuggestion') }}</p>
        </div>
      </template>
      <div v-else class="summary">
        <Icon name="check" :size="48" class="ok" />
        <p class="name">{{ t('one.doneTitle') }}</p>
        <ul>
          <li v-if="count('sorted') > 0">{{ t('one.countSorted', { count: count('sorted') }) }}</li>
          <li v-if="count('deleted') > 0">{{ t('one.countDeleted', { count: count('deleted') }) }}</li>
          <li v-if="count('left') > 0">{{ t('one.countLeft', { count: count('left') }) }}</li>
          <li v-if="skipped.length > 0">{{ t('one.countSkipped', { count: skipped.length }) }}</li>
        </ul>
        <div class="row">
          <button v-if="skipped.length > 0" type="button" class="btn" @click="again">{{ t('one.again') }}</button>
          <button type="button" class="btn btn-primary" :disabled="leaving" @click="close">{{ t('one.finish') }}</button>
        </div>
      </div>
    </div>

    <footer v-if="item" class="foot">
      <div v-if="!outcome && !item.read_only && others.length > 0" class="row recent">
        <span class="meta">{{ t('one.recent') }}</span>
        <button v-for="f in others" :key="`${f.spaceId}${f.path}`" type="button" class="chip" @click="sortTo(item, f, true)">{{ t('inbox.destinationIn', { path: f.path, space: f.spaceName }) }}</button>
      </div>
      <div v-if="outcome" class="row main">
        <button v-if="outcome.undoable" type="button" class="btn" :disabled="undoing" @click="undo(inboxKey(item))"><Icon name="restore" :size="16" />{{ t('inbox.undo') }}</button>
      </div>
      <div v-else class="row main">
        <button v-if="!item.read_only" type="button" class="btn danger" @click="remove"><Icon name="trash" :size="18" />{{ t('one.delete') }}</button>
        <button type="button" class="btn" @click="leave">{{ t('one.leave') }}</button>
        <template v-if="!item.read_only">
          <button type="button" class="btn" :class="{ 'btn-primary': !suggestion }" @click="picking = true">{{ suggestion ? t('inbox.elsewhere') : t('inbox.chooseFolder') }}</button>
          <button v-if="suggestion" type="button" class="btn btn-primary" @click="accept"><Icon name="check" :size="18" />{{ t('inbox.accept') }}</button>
        </template>
      </div>
      <div class="row nav">
        <button type="button" class="btn" :disabled="index === 0" @click="previous"><Icon name="chevronLeft" :size="16" />{{ t('one.previous') }}</button>
        <span class="meta keys">{{ t('one.keys') }}</span>
        <button type="button" class="btn" @click="go(index + 1)">{{ outcome ? t('one.next') : t('one.skip') }}<Icon name="chevronRight" :size="16" /></button>
      </div>
    </footer>

    <MoveToSpaceDialog v-if="picking && item" :space-id="item.space_id" :items="[item.node]" include-current :action="choose" @close="picking = false" />
  </dialog>
</template>

<style scoped>
.one {
  width: 100vw;
  max-width: none;
  height: 100dvh;
  max-height: none;
  margin: 0;
  padding: 0;
  overflow: hidden;
  border: none;
  background: var(--color-surface);
  color: var(--color-text);
}
.one[open] {
  display: flex;
  flex-direction: column;
}
p {
  margin: 0;
}
.head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 20px;
}
.head h2 {
  font-family: var(--font-display);
  font-size: 18px;
  font-weight: 600;
}
.pos,
.meta {
  color: var(--color-text-muted);
  font-size: 13px;
}
.undo {
  margin-left: auto;
}
.bar {
  flex: none;
  width: 100%;
  height: 3px;
  border: none;
  background: var(--color-surface-2);
  appearance: none;
}
.bar::-webkit-progress-bar {
  background: var(--color-surface-2);
}
.bar::-webkit-progress-value {
  background: var(--color-accent);
}
.bar::-moz-progress-bar {
  background: var(--color-accent);
}
.err {
  margin: 12px 20px 0;
}
.stage {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
  padding: 16px 20px 8px;
  outline: none;
}
.preview {
  position: relative;
  display: grid;
  flex: 1;
  place-items: center;
  min-height: 0;
  overflow: hidden;
  border-radius: 16px;
  background: var(--color-surface-2);
}
.preview :deep(img),
.large,
video {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: contain;
  background: var(--color-surface-2);
}
.about {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 4px;
  overflow-wrap: anywhere;
  text-align: center;
}
.name {
  font-size: 17px;
  font-weight: 600;
}
.dest {
  font-size: 15px;
  font-weight: 500;
}
.dest svg {
  margin-right: 6px;
  vertical-align: -3px;
}
.ok {
  color: var(--color-ok-text);
}
.fold {
  color: var(--color-accent);
}
.summary {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  margin: auto;
}
.summary ul {
  margin: 0;
  padding: 0;
  list-style: none;
  text-align: center;
}
.foot {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 10px;
  padding: 8px 20px 16px;
}
.row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
.main .btn {
  min-width: 130px;
  height: 46px;
  font-size: 15px;
}
.danger {
  color: var(--color-danger);
}
.chip {
  max-width: 100%;
  min-height: 32px;
  padding: 4px 12px;
  border: 1px solid var(--color-border-ctl);
  border-radius: 999px;
  background: var(--color-surface);
  color: inherit;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.nav {
  justify-content: space-between;
}
/* Phones: two large buttons per line, under the thumb. */
@media (max-width: 760px) {
  .head {
    padding: 10px 12px;
  }
  .head h2,
  .wide,
  .keys {
    display: none;
  }
  .stage {
    padding: 10px 12px 4px;
  }
  .foot {
    padding: 8px 12px 14px;
  }
  .main .btn {
    flex: 1 1 40%;
    min-width: 0;
    height: 50px;
  }
}
</style>
