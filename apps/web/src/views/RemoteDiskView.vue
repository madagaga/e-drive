<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { ApiError, describeError, NetworkError } from '../api/client'
import {
  listRemoteFolder,
  remoteChanges,
  remoteContentUrl,
  remoteDelete,
  remoteMkdir,
  remoteRename,
  remoteThumbUrl,
  remoteUpload,
  removeRemoteDisk,
  type RemoteDisk,
  type RemoteEntry,
  type RemoteListing,
} from '../api/federation'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import CopyRemoteDialog from '../components/CopyRemoteDialog.vue'
import FileIcon from '../components/FileIcon.vue'
import Icon from '../components/Icon.vue'
import NameDialog from '../components/NameDialog.vue'
import { dropRemoteDiskLocally, loadRemoteDisks, setRemoteDiskState, useRemoteDisks } from '../composables/useRemoteDisks'
import { pushToast } from '../composables/useToasts'
import { t } from '../i18n/federation'
import { canWrite, crumbsOf, roleLabel, sortEntries } from '../lib/federation'
import { formatDateTime, formatSize } from '../lib/format'
import { allSpacesUrl, remoteUrl } from '../router/routes'
import { navigate, onLinkClick } from '../router/useRoute'

// A share received from another e-drive, browsed through this server. Reads, thumbnails and downloads are relayed to
// the other instance; with the editor role uploads, new folders, renames and deletions go straight to it (there is
// no offline queue). "Copy to my e-drive" copies into one of the spaces; "Remove from my e-drive" ends the share.
const props = defineProps<{ diskId: string; path: string }>()

const { disks, loaded } = useRemoteDisks()
const disk = computed<RemoteDisk | undefined>(() => disks.value.find((d) => d.id === props.diskId))
const writable = computed(() => (disk.value ? canWrite(disk.value) : false))

type Phase = 'loading' | 'ready' | 'unavailable' | 'gone' | 'error'
const phase = ref<Phase>('loading')
const listing = shallowRef<RemoteListing | null>(null)
const error = ref<string | null>(null)
const entries = computed(() => sortEntries(listing.value?.entries ?? []))
const crumbs = computed(() => crumbsOf(disk.value?.name ?? '', props.path))
const isFile = computed(() => listing.value?.node.kind === 'file')

const copying = ref<{ paths: string[]; label: string } | null>(null)
const removing = ref(false)
const creating = ref(false)
const renaming = ref<RemoteEntry | null>(null)
const deleting = ref<RemoteEntry | null>(null)
const uploadInput = ref<HTMLInputElement | null>(null)
const uploading = ref<string | null>(null)

let ctrl = new AbortController()

function classify(e: unknown): Phase {
  if (e instanceof ApiError && e.status === 410) return 'gone'
  if (e instanceof NetworkError || (e instanceof ApiError && (e.status === 502 || e.status === 503 || e.status === 504))) return 'unavailable'
  return 'error'
}

async function load(): Promise<void> {
  if (!disk.value) return
  const signal = ctrl.signal
  if (listing.value === null) phase.value = 'loading'
  try {
    const l = await listRemoteFolder(props.diskId, props.path, signal)
    if (signal.aborted) return
    listing.value = l
    phase.value = 'ready'
    error.value = null
  } catch (e) {
    if (signal.aborted) return
    phase.value = classify(e)
    error.value = describeError(e)
    if (phase.value === 'gone') setRemoteDiskState(props.diskId, 'gone')
  }
}

// ---- Live changes: a long poll relayed to the other e-drive ---------------------------------------------

let pollGen = 0
async function watchChanges(): Promise<void> {
  const gen = ++pollGen
  const signal = ctrl.signal
  let cursor = ''
  let failures = 0
  while (!signal.aborted && gen === pollGen) {
    try {
      const c = await remoteChanges(props.diskId, cursor, cursor === '' ? 0 : 20, signal)
      failures = 0
      if (signal.aborted || gen !== pollGen) return
      const first = cursor === ''
      cursor = c.cursor
      if (!first && (c.changes.length > 0 || c.reset)) void load()
    } catch (e) {
      if (signal.aborted || gen !== pollGen) return
      if (classify(e) === 'gone') {
        setRemoteDiskState(props.diskId, 'gone')
        phase.value = 'gone'
        return
      }
      failures++
      await new Promise((r) => setTimeout(r, Math.min(30_000, 2_000 * failures)))
    }
  }
}

function start(): void {
  ctrl.abort()
  ctrl = new AbortController()
  listing.value = null
  void load().then(() => {
    if (phase.value === 'ready') void watchChanges()
  })
}

onMounted(async () => {
  if (!loaded.value) await loadRemoteDisks()
  if (!disk.value) await loadRemoteDisks()
  if (disk.value) start()
  else phase.value = 'error'
})
watch(() => [props.diskId, props.path], () => {
  if (disk.value) start()
})
onBeforeUnmount(() => ctrl.abort())

// ---- Actions -----------------------------------------------------------------------------------------

function open(e: RemoteEntry): string {
  return e.kind === 'folder' ? remoteUrl(props.diskId, e.path) : remoteContentUrl(props.diskId, e.path, true)
}

function onOpen(ev: MouseEvent, e: RemoteEntry): void {
  if (e.kind === 'folder') onLinkClick(ev, remoteUrl(props.diskId, e.path))
}

async function doMkdir(name: string): Promise<void> {
  await remoteMkdir(props.diskId, props.path, name)
  await load()
}

async function doRename(name: string): Promise<void> {
  if (!renaming.value) return
  await remoteRename(props.diskId, renaming.value, name)
  await load()
}

async function doDelete(): Promise<void> {
  if (!deleting.value) return
  await remoteDelete(props.diskId, deleting.value)
  await load()
}

async function doRemove(): Promise<void> {
  const res = await removeRemoteDisk(props.diskId)
  dropRemoteDiskLocally(props.diskId)
  pushToast(res.queued ? t('fed.remove.queued') : t('fed.remove.done'), { kind: 'success' })
  navigate(allSpacesUrl())
}

async function onUpload(ev: Event): Promise<void> {
  const input = ev.target as HTMLInputElement
  const files = [...(input.files ?? [])]
  input.value = ''
  let done = 0
  for (const f of files) {
    uploading.value = f.name
    try {
      await remoteUpload(props.diskId, props.path, f, ctrl.signal)
      done++
    } catch (e) {
      pushToast(t('fed.view.uploadFailed', { error: describeError(e) }), { kind: 'error' })
      break
    }
  }
  uploading.value = null
  if (done > 0) {
    pushToast(t('fed.view.uploaded', { count: done }), { kind: 'success' })
    await load()
  }
}

function copyHere(): void {
  copying.value = { paths: [props.path], label: crumbs.value[crumbs.value.length - 1]?.name ?? '' }
}
</script>

<template>
  <section class="view">
    <header class="head">
      <nav class="crumbs" :aria-label="t('fed.view.crumbs')">
        <a :href="allSpacesUrl()" @click="onLinkClick($event, allSpacesUrl())">{{ t('fed.view.back') }}</a>
        <template v-for="(c, i) in crumbs" :key="c.path">
          <Icon name="chevronRight" :size="14" />
          <span v-if="i === crumbs.length - 1" class="cur" aria-current="page">{{ c.name }}</span>
          <a v-else :href="remoteUrl(diskId, c.path)" @click="onLinkClick($event, remoteUrl(diskId, c.path))">{{ c.name }}</a>
        </template>
      </nav>
      <div v-if="disk" class="tools">
        <span class="role">{{ roleLabel(disk.role) }}</span>
        <template v-if="phase === 'ready' && !isFile">
          <button v-if="writable" type="button" class="btn" @click="creating = true"><Icon name="folderPlus" :size="16" />{{ t('fed.view.newFolder') }}</button>
          <button v-if="writable" type="button" class="btn" :disabled="uploading !== null" @click="uploadInput?.click()"><Icon name="upload" :size="16" />{{ t('fed.view.upload') }}</button>
          <button type="button" class="btn" @click="copyHere"><Icon name="copy" :size="16" />{{ path === '' ? t('fed.view.copyAll') : t('fed.view.copy') }}</button>
        </template>
        <button type="button" class="btn" @click="removing = true"><Icon name="x" :size="16" />{{ t('fed.view.remove') }}</button>
        <input ref="uploadInput" class="hidden" type="file" multiple tabindex="-1" aria-hidden="true" @change="onUpload" />
      </div>
    </header>
    <p v-if="uploading" class="info" role="status">{{ t('fed.view.uploading', { name: uploading }) }}</p>
    <p v-else-if="writable && phase === 'ready'" class="info">{{ t('fed.view.editor') }}</p>

    <div v-if="phase === 'loading'" class="state" role="status" aria-busy="true">
      <Icon name="refresh" :size="28" class="spin" />
      <p>{{ t('fed.view.loading') }}</p>
    </div>
    <div v-else-if="phase === 'unavailable'" class="state" role="alert">
      <Icon name="alert" :size="36" />
      <p class="big">{{ t('fed.view.unavailableTitle') }}</p>
      <p>{{ t('fed.view.unavailableHint') }}</p>
      <button type="button" class="btn" @click="start">{{ t('fed.view.tryAgain') }}</button>
    </div>
    <div v-else-if="phase === 'gone'" class="state" role="alert">
      <Icon name="lock" :size="36" />
      <p class="big">{{ t('fed.view.goneTitle') }}</p>
      <p>{{ t('fed.view.goneHint') }}</p>
      <button type="button" class="btn btn-primary" @click="removing = true">{{ t('fed.view.remove') }}</button>
    </div>
    <div v-else-if="phase === 'error'" class="state" role="alert">
      <Icon name="alert" :size="36" />
      <p>{{ error }}</p>
      <button type="button" class="btn" @click="start">{{ t('fed.view.tryAgain') }}</button>
    </div>
    <template v-else-if="listing">
      <div v-if="isFile" class="state">
        <FileIcon :name="listing.node.name" size="lg" />
        <p class="big">{{ listing.node.name }}</p>
        <p>{{ formatSize(listing.node.size) }}</p>
        <div class="btns">
          <a class="btn btn-primary" :href="remoteContentUrl(diskId, path)"><Icon name="download" :size="16" />{{ t('fed.view.download') }}</a>
          <button type="button" class="btn" @click="copyHere"><Icon name="copy" :size="16" />{{ t('fed.view.copy') }}</button>
        </div>
      </div>
      <p v-else-if="entries.length === 0" class="state">{{ t('fed.view.empty') }}</p>
      <ul v-else class="list" :aria-label="t('fed.view.items')">
        <li v-for="e in entries" :key="e.path" class="row">
          <a class="main" :href="open(e)" :target="e.kind === 'file' ? '_blank' : undefined" rel="noopener" @click="onOpen($event, e)">
            <img v-if="e.has_thumb" class="thumb" :src="remoteThumbUrl(diskId, e)" alt="" loading="lazy" />
            <FileIcon v-else :name="e.name" :folder="e.kind === 'folder'" size="sm" />
            <span class="name" :title="e.name">{{ e.name }}</span>
          </a>
          <span class="meta size">{{ e.kind === 'file' ? formatSize(e.size) : '' }}</span>
          <span class="meta when">{{ formatDateTime(e.mtime) }}</span>
          <span class="actions">
            <a v-if="e.kind === 'file'" class="icon-btn" :href="remoteContentUrl(diskId, e.path)" :aria-label="t('fed.view.download')" :title="t('fed.view.download')"><Icon name="download" :size="18" /></a>
            <button type="button" class="icon-btn" :aria-label="t('fed.view.copyAria', { name: e.name })" :title="t('fed.view.copy')" @click="copying = { paths: [e.path], label: e.name }"><Icon name="copy" :size="18" /></button>
            <button v-if="writable" type="button" class="icon-btn" :aria-label="t('fed.view.renameAria', { name: e.name })" :title="t('fed.view.rename')" @click="renaming = e"><Icon name="pencil" :size="18" /></button>
            <button v-if="writable" type="button" class="icon-btn danger" :aria-label="t('fed.view.deleteAria', { name: e.name })" :title="t('fed.view.delete')" @click="deleting = e"><Icon name="trash" :size="18" /></button>
          </span>
        </li>
      </ul>
    </template>

    <CopyRemoteDialog v-if="copying" :disk-id="diskId" :paths="copying.paths" :label="copying.label" @close="copying = null" />
    <NameDialog v-if="creating" :title="t('fed.mkdir.title')" :label="t('fed.mkdir.label')" :confirm="t('fed.mkdir.create')" :action="doMkdir" @close="creating = false" />
    <NameDialog v-if="renaming" :title="t('fed.rename.title')" :label="t('fed.rename.label')" :confirm="t('fed.rename.save')" :initial="renaming.name" :action="doRename" @close="renaming = null" />
    <ConfirmDialog v-if="deleting" :title="t('fed.delete.title', { name: deleting.name })" :confirm="t('fed.delete.confirm')" :action="doDelete" @close="deleting = null">
      <p class="msg">{{ t('fed.delete.message') }}</p>
    </ConfirmDialog>
    <ConfirmDialog v-if="removing && disk" :title="t('fed.remove.title', { name: disk.name })" :confirm="t('fed.remove.confirm')" :action="doRemove" @close="removing = false">
      <p class="msg">{{ disk.state === 'gone' || phase === 'gone' ? t('fed.remove.messageGone') : t('fed.remove.messageActive') }}</p>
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
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  padding: 16px 24px 8px;
}
.crumbs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  font-size: 14px;
}
.crumbs a {
  color: var(--color-text-muted);
  text-decoration: none;
}
.crumbs a:hover {
  color: var(--color-text);
  text-decoration: underline;
}
.cur {
  font-weight: 600;
}
.tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.role {
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  background: var(--color-hover);
  font-size: 11px;
  font-weight: 600;
}
.hidden {
  display: none;
}
.info {
  margin: 0;
  padding: 0 24px 8px;
  color: var(--color-text-muted);
  font-size: 12px;
}
.list {
  margin: 0;
  padding: 0 24px 24px;
  list-style: none;
}
.row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 90px 170px auto;
  align-items: center;
  gap: 12px;
  min-height: 48px;
  border-bottom: 1px solid var(--color-border-subtle);
}
.main {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  color: var(--color-text);
  text-decoration: none;
}
.main:hover .name {
  text-decoration: underline;
}
.thumb {
  width: 32px;
  height: 32px;
  border-radius: 4px;
  object-fit: cover;
}
.name {
  overflow: hidden;
  font-size: 13px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meta {
  color: var(--color-text-muted);
  font-size: 12px;
}
.actions {
  display: flex;
  gap: 2px;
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
.big {
  color: var(--color-text);
  font-size: 16px;
  font-weight: 600;
}
.btns {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
.msg {
  margin: 0;
  font-size: 14px;
  line-height: 1.5;
}
@media (max-width: 900px) {
  .row {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .size,
  .when {
    display: none;
  }
}
</style>
